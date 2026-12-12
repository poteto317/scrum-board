# アップロード系スクリプトの共通部分を共有モジュールに移す（カード #328）

## 目的

`scripts/upload-perf-record.mjs`・`upload-coverage-record.mjs`・`measure-perf-record.mjs` に、オプション定義、環境変数の既定値、認証の検査が写されている。1 か所にまとめる。出力と終了コードは変えない（エラーのスタックトレースの `at …` 行は、関数の場所が移るので対象外。1 行目のメッセージは一致させる）。

## 決めたこと

- 新しいモジュール `scripts/scrum-board-upload-cli.mjs` に置く。`scrum-board-upload-auth.mjs`（ログインと Basic の部品）はそのまま使う。CLI の解析と設定の解決は、認証の部品とは変更理由が違うので分ける。
- `parseUploadCli`・`resolveLoginConfig`・`openSession` は 3 本で使う。`postRecord` は upload の 2 本だけで使う（measure は記録を POST せず、GET で計測してファイルに書く）。
- 共有する関数:
  - `die(msg, code = 1)`
  - `parseUploadCli(ownOptions, args)`: 共通のオプション（`help`、`base-url`、`project-id`、`login-name`、`password`、`login-password`、`basic-user`、`basic-password`）に各スクリプトの固有のオプションを足して `parseArgs` する。
  - `resolveLoginConfig(values, { env, projectIdEnv, required, basicPairMessage, die })`: 環境変数の既定値を解決し、今と同じ順（base-url、project-id、固有の必須、ログイン、Basic の組）で検査して、`{ baseUrl, projectId, loginName, password, basicUser, basicPass }` を返す。project-id の欠けの文言は `missing --project-id / ` に `projectIdEnv`（配列）を ` / ` でつないで組み立てる。`required` はオプション名で、値が無ければ `missing --<名前>`（3 本とも固有の必須は 1 つ: `branch`・`file`・`out`）。
  - `openSession(config, die)`: `Content-Type`・`Accept`・Basic のヘッダーを作ってログインし、`Cookie` を足したヘッダーを返す。
  - `postRecord({ url, headers, body, failure, die })`: `body` はオブジェクトで受けて `JSON.stringify` し、POST する。失敗なら `<failure>: <status>` で終了、成功なら応答の JSON を返す。
- スクリプトごとの違いは引数で残す。project-id の環境変数の順（perf と measure は `PERF_PROJECT_ID`、`COVERAGE_PROJECT_ID`。coverage は `COVERAGE_PROJECT_ID` だけ）、Basic の片方だけのときの文言（upload は `basic auth needs both user and password`、measure は `basic user/password must both be set or both omitted`）。
- `assertSafeBasicTransport` の呼び出しは各スクリプトに残す。呼ぶ位置が、入力ファイルの読み込みや割合の解決との順序を決めているため。
- `printHelp`、`main` の末尾の `catch`（upload は stack、measure は message）、固有の入力の処理は各スクリプトに残す。
- `upload-coverage-record.mjs` の `main()` に、直接実行のときだけの保護をかける。`process.argv[1]` があり、その `realpathSync` が自分のファイルのときに実行する（今はシンボリックリンク経由でも実行されるので、それを保つ）。perf と measure の保護は変えない。

## テスト

- `scripts/scrum-board-upload-cli.test.mjs` に、共有の関数のテスト（環境変数の順、検査の順と文言、POST の失敗）を足す。`upload-coverage-record.mjs` を import しても何も実行されないことは `scripts/upload-coverage-record.test.mjs` で確かめる。直接のパスとシンボリックリンク経由の `--help` で、ヘルプが出ることも子プロセスで確かめる（保護の条件が常に偽だと、何も送らず成功してしまうため）。
- 分割の前後で、3 本を同じ引数の組（help、未知のオプション、各必須の欠け、Basic の片方、平文の HTTP、ローカルの偽サーバーでのログインの成功・失敗。upload は POST の成功・失敗、measure は GET とファイル出力）で実行し、標準出力・標準エラー・終了コード・サーバーが受けた要求（メソッド、パスとクエリ、`Authorization`・`Cookie`・`Content-Type`・`Accept`、本文）が一致することを確かめる。組には、measure の `--paths`・`--tries`・`--source`・`--note` の全指定と全省略と空の `--paths`、Basic の両方指定での成功、環境変数だけの指定とフラグの優先、末尾 `/` 付きの base-url、coverage の `--commit`・`--note` の有無と `--from-go-cover`、平文の HTTP と不正な `--file`・`--percent` の組み合わせ、シンボリックリンク経由の `--help` を含める。`medianMs` は固定の値に置き換え、measure の `--label` は固定で指定する（一時スクリプトで比べ、コミットしない）。
- `node --test scripts/*.test.mjs` が通る。

## 範囲外

ワークフローの変更、出力の文言の変更、deploy 系のスクリプト。
