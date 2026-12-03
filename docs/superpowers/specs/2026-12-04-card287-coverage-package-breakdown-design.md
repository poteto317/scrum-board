# #287 カバレッジ記録のパッケージ別内訳

## 問題
#282 で推移グラフは出たが、記録ごとのパッケージ別％が無い。

## 方針
- `coverage_records.packages_json`（JSON 配列、NULL=無し）を追加。要素は `{ "name": string, "percent": number }`。
- `name` は表示用パス文字列（例: `github.com/org/repo/pkg`）。Go cover からはファイルパスの dirname（最後の `/` より前）。
- 制約: 最大 80 件（API は超過を 400）。`--from-go-cover` 側はソート後に先頭 80 件へ truncate（大きなツリーでも upload を落とさない）。name 1〜200 文字。percent は全体と同じ 0〜100・小数第1位。重複 name は許可。内訳合計と全体 percent の一致は検証しない。
- create/list の JSON に `packages`（常に配列。無しは `[]`）。API 直 POST で packages 可。手入力フォームには入力欄を置かない。
- UI: `/coverage` 一覧行の下に内訳があるときだけパッケージ表を出す。
- CI/`--from-go-cover`: 関数カバレッジ％を dirname 単位で平均。同期するスクリプトは `scripts/upload-coverage-record.mjs` と `scripts/parse-go-cover-packages.mjs`。
- OpenAPI・migrate・schema を同期。

## 非ゴール
フロントエンド専用カバレッジ、推移グラフのパッケージ系列、手入力フォームでの packages 編集。

## 完了条件
packages 付き記録が API で保存・一覧でき、`/coverage` ページで内訳が見える。`--from-go-cover` upload が packages を送る。空内訳の既存記録は従来どおり。
