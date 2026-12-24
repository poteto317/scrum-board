# 送信スクリプトの直接実行の判定と割合の確認を共通化する 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/391?project=1

## 目的

`scripts/` で複数のファイルに書かれている「直接実行されたかの判定」と「割合の確認と丸め」を、それぞれ 1 か所にまとめる。

## 変えないこと

- 各スクリプトの引数、環境変数、出力、終了コード、エラー文言(`invalid --percent: <値>`、`invalid total percent in cover output: <行>`)。
- 範囲外のときの動き。`parseGoCoverTotal` は例外、`parseGoCoverBreakdown` は読み飛ばし、`upload-coverage-record` は `die`。
- 丸めの式 `Math.round(x * 10) / 10` と、`main().catch` の中身(`err.stack` と `err.message` の違いはそのまま)。
- ワークフローの起動のしかた(`node scripts/<名前>.mjs ...`)。`.github/workflows/` は変更しない。

## 変わること(決めたこと)

`upload-perf-record.mjs` と `measure-perf-record.mjs` も `isDirectRun` を使う。今の判定はシンボリックリンクを解決しないので、リンク経由で起動すると何も送らずに終了コード 0 で終わり、気づけない。

Node v24.15.0 で、写しを 127.0.0.1 の偽のサーバーに向けて測った(表は「終了コード / 受けたリクエスト数」)。

| 起動のしかた | upload-perf 前 → 後 | measure-perf 前 → 後 |
| --- | --- | --- |
| 実体のパス | 0 / 2 → 0 / 2 | 0 / 3 → 0 / 3 |
| ファイルのシンボリックリンク | 0 / 0 → 0 / 2 | 0 / 0 → 0 / 3 |
| ディレクトリのシンボリックリンク | 0 / 0 → 0 / 2 | 0 / 0 → 0 / 3 |
| ディレクトリのリンク + `--preserve-symlinks-main` | 0 / 2 → 0 / 0 | 0 / 3 → 0 / 0 |
| `node -e` で import(`argv[1]` なし) | 1(`ERR_INVALID_ARG_TYPE`)/ 0 → 0 / 0 | 0 / 0 → 0 / 0 |
| import(`argv[1]` が存在しないファイル) | 0 / 0 → 0 / 0 | 0 / 0 → 0 / 0 |
| import(`argv[1]` がファイルの下のパス) | 0 / 0 → 0 / 0 | 0 / 0 → 0 / 0 |

`--preserve-symlinks-main` を付けて、ディレクトリのリンクか、`scripts/` の中に置いたファイルのリンクから起動する場合は、送れていたものが送れなくなる(`import.meta.url` がリンクのパスのままになるため)。同じフラグを付けて、別のディレクトリに置いたファイルのリンクから起動した場合は、前後とも隣のモジュールが見つからず終了コード 1 になる。ワークフローはこのフラグもリンクも使わない。残りの 2 つのスクリプトは今もこの動きなので、そろえることを優先し、対応は足さない。

`node -e` からの import で、`argv[1]` に `ENOENT` / `ENOTDIR` 以外の理由で解決できないパスを渡した場合は、終了コード 0 から 1 に変わる(例: `EACCES`、`ENAMETOOLONG`、`ELOOP`)。無視するのは「パスが存在しない」場合だけという、残りの 2 つと同じ動きである。スクリプトをこの形で使う場所は無いので、対応は足さない。

コミットは次の順に分ける。
1. 置き換える前のコードで通るテストを足す(「テスト」の A)。
2. まとめるだけの変更(`isDirectRun` の移動と 2 スクリプトの置き換え、`coverage-percent.mjs` とそのテスト、3 スクリプトの置き換え)。
3. 振る舞いの変更(perf の 2 スクリプトの判定の置き換えと、「テスト」の B のうちその分)。

## 新しい関数・ファイル

`scripts/scrum-board-upload-cli.mjs` に足す(`realpathSync` と `pathToFileURL` を import する)。

```js
/**
 * True when the module at moduleUrl (pass import.meta.url) is the script node was started with.
 * Importing must not upload. realpath: import.meta.url has symlinks resolved but argv[1] does not,
 * and a mismatch would exit 0 without uploading.
 */
export function isDirectRun(moduleUrl) {
  const entry = process.argv[1];
  if (!entry) return false;
  try {
    return moduleUrl === pathToFileURL(realpathSync(entry)).href;
  } catch (error) {
    // With node -e the first argument can be arbitrary data instead of a script path.
    if (error.code === 'ENOENT' || error.code === 'ENOTDIR') return false;
    throw error;
  }
}
```

- 引数は呼び出し側の URL の 1 つだけにし、`process.argv[1]` は関数の中で読む。2 引数にすると、順を取り違えたとき `realpathSync` に `file://` の文字列が渡って `ENOENT` になり、`false`(何もせず終了コード 0)になる。1 引数なら順の取り違えは起きない。
- 渡し忘れや URL でない値(`import.meta.filename` など)は、今回も同じく黙って終了コード 0 になる(写しで `--help` の出力が空になることを確かめた)。4 スクリプトそれぞれの起動のテストで防ぐ。実行時の引数の検査は足さない。

新しい `scripts/coverage-percent.mjs`:

```js
/** Range check and rounding of coverage percents. What to do with a bad value is up to the caller. */
export function isPercent(value) {
  return Number.isFinite(value) && value >= 0 && value <= 100;
}

/** Rounds to one decimal place. */
export function roundPercent(value) {
  return Math.round(value * 10) / 10;
}
```

- 確認と丸めを分けるのは、`parse-go-cover-packages.mjs` が確認を関数ごとの値に、丸めを平均に掛けるため。
- `coverage-limits.mjs` には置かない。あちらはバックエンドと値をそろえる定数の場所(コメントとテストもその前提)で、解析と丸めの処理とは変わる理由が違う。

## 置き換える場所

| ファイル | 場所 | 置き換え後 | コミット |
| --- | --- | --- | --- |
| `upload-coverage-record.mjs` `upload-code-lines-record.mjs` | `isDirectRun` と末尾の呼び出し | 関数を削除し `isDirectRun(import.meta.url)`。`node:fs` と `node:url` の import を削除 | 2 |
| `upload-coverage-record.mjs` `parse-go-cover-total.mjs` | `resolvePercentAndPackages`、`parseGoCoverTotal` | `!isPercent(percent)` と `roundPercent(percent)` | 2 |
| `parse-go-cover-packages.mjs` | `parseGoCoverBreakdown`、`toSortedLines` | `!isPercent(percent)`、`roundPercent(sum / n)` | 2 |
| `upload-perf-record.mjs` `measure-perf-record.mjs` | 末尾の判定 | `isDirectRun(import.meta.url)`。`node:url` の import を削除 | 3 |

## 触らない場所と理由

`scripts/` と `frontend/scripts/` を `isDirectRun|import.meta.url|argv[1]|realpath|isFinite|toFixed|Math.round` などで検索した。他に同じ処理は無い。対象外は、`medianInt` の `Math.round`(ミリ秒の整数への丸め)、`frontend/scripts/` の `import.meta.url`(親ディレクトリを求めるだけ)、`*.sh` 内の Python の `sys.argv[1]`(引数の受け取り)。

## テスト

実行はリポジトリのルートで `node --test scripts/*.test.mjs`(テストが `scripts/...` の相対パスを使う)。変更前は 60 件成功。`.github/workflows/` にこのテストを走らせる手順は無いので、手元で実行する。

既にあるもの: `coverage` と `code-lines` の、import しても実行しないこととシンボリックリンク経由の起動。`upload-scripts-wiring.test.mjs` の、偽のサーバーへの送信。

A. 置き換える前に足して通す(L-296)。
- `parse-go-cover-total.test.mjs`: `72.46%` が `72.5` になる。
- `parse-go-cover-packages.test.mjs`: 100 を超える行を読み飛ばす。100、100、50 の平均が `83.3` になる。
- `upload-scripts-wiring.test.mjs`: `--percent 88.46` の送信する本文が `88.5`。`--percent 100.1`、`-0.1`(`--percent=-0.1` の形)、`abc` は終了コード 1、`invalid --percent: <値>`、ログインもリクエストもなし。
- `upload-coverage-record.test.mjs`: `argv[1]` が長すぎる名前とリンクの循環のときは、import が `ENAMETOOLONG` / `ELOOP` で失敗する(無視する例外を広げると落ちるようにするため)。

B. まとめた後に足す。
- 新しい `coverage-percent.test.mjs`(コミット 2): `isPercent` は 0 と 100 が真、-0.1、100.1、`NaN`、`Infinity`、文字列の `'50'` が偽。`roundPercent(72.46)` は 72.5、`roundPercent(72.44)` は 72.4(切り上げとの取り違えを見つけるため)。
- `upload-scripts-wiring.test.mjs`(コミット 3): perf の 2 スクリプトをシンボリックリンクから起動すると偽のサーバーにリクエストが届く(実体のパスからの起動は既存のテストが確かめている)。
- 同じファイル(コミット 3): perf の 2 スクリプトを `node --input-type=module -e` で import すると、終了コード 0、出力なし、リクエストなし。コミット 3 の前は `upload-perf-record` の分が失敗する。

写しに上の関数と置き換えを当てた状態で、既存の 60 件は通った。A と B を足した件数はプランに書く。

## 気をつける知見

- L-296: A を置き換える前に通し、足したテストは呼び出し側の行も 1 つずつ壊して落ちることを確かめる。
- L-236: 丸めの式をそのまま移す。L-7600 / L-309: 範囲外の動きは呼び出し側に残し、まとめない理由を残す。

## 範囲外

- `--percent ""` や空白だけの値が 0 として送られること(`Number('')` が 0)。今の振る舞いなので変えない。直すなら別のカード。
- スクリプトのテストを CI で走らせること。
