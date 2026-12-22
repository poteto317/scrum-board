# #367 プロダクトコードとテストコードの行数記録 設計

## 目的

各リポジトリのプロダクトコードとテストコードの行数を記録し、前回の記録からの増減が分かるページを作る。

## 決めたこと（利用者の回答）

- 記録はスクリプトと CI からのアップロードで行う。画面は閲覧と削除だけにする。
- プロジェクトをリポジトリとみなす。記録は `project_id` にひも付け、選択中のプロジェクトのものだけを表示する。リポジトリの実体や名前の列は増やさない。

## 決めたこと（推奨案の採用）

- 構成はカバレッジ記録（`coverage_*`）にならう。
- ページの名前は「コード行数」、パスは `/code-lines`。左のサイドメニューで「計測」（`/perf`）の次、「繰り返し」の前に置く。
- 行数は**空白だけの行を除いた行**を数える。コメント行は数える（言語ごとの解析はしない）。
- 差分は**同じブランチの 1 つ前の記録**との差。前の記録が無ければ `—`。一覧は最大 200 件なので、範囲外にしか前の記録が無い場合も `—`。
- グラフ、言語・ディレクトリ別の内訳、記録の詳細 API と更新 API、手入力、MCP ツール、プロジェクトスコープ API キーの対応は作らない。

## データ

テーブル `code_line_records`（`database/init/001_schema.sql` と起動時の初期化の両方に追加する。起動時は `CREATE TABLE IF NOT EXISTS`）。

| 列 | 型 | 内容 |
| --- | --- | --- |
| id | BIGINT AUTO_INCREMENT | 主キー |
| project_id | BIGINT | `projects` への外部キー（ON DELETE CASCADE） |
| product_lines | BIGINT | プロダクトコードの行数 |
| test_lines | BIGINT | テストコードの行数 |
| branch | VARCHAR(200) | 必須（前後の空白を除いて 1〜200 文字） |
| commit_sha | VARCHAR(64) | 任意 |
| note | VARCHAR(500) | 任意 |
| created_by_user_id | BIGINT | 記録者 |
| created_at | DATETIME(3) | サーバーが付ける |

索引は `(project_id, created_at DESC, id DESC)`。

## API

認証とプロジェクトの扱いはカバレッジ記録と同じ（ログイン必須、`projectId` クエリ必須）。

- `GET /api/code-line-records?projectId=` → `{items}`。新しい順、最大 200 件。
- `POST /api/code-line-records?projectId=` → 201。本文は `{productLines, testLines, branch, commitSha?, note?}`。
  - `productLines` と `testLines` は必須の整数で 0〜1,000,000,000。省略・null・小数・範囲外は 400。
- `DELETE /api/code-line-records/{id}?projectId=` → 204。無い記録と他プロジェクトの記録は 404。

記録の POST と DELETE はボードの revision を進めない（`revisionBumpExclusions`）。

## 行数を数えてアップロードするスクリプト

`scripts/upload-code-lines-record.mjs`。数える処理は `scripts/count-code-lines.mjs` に分ける。

- 引数: `--dir`（対象リポジトリ。既定はカレント）、`--project-id`（または `CODE_LINES_PROJECT_ID`）、`--branch`、`--commit`、`--note`、`--dry-run`（数えた結果を表示するだけで、ログインも送信もしない）。認証と接続先はカバレッジのアップロードと同じ。
- `--branch` と `--commit` を省くと `--dir` の git から取る。detached HEAD で `--branch` が無ければエラーにする。
- `--dir` がリポジトリのサブディレクトリなら、`git rev-parse --show-toplevel` のルートに寄せて全体を数える。
- 投稿時に `--commit` が無く、追跡中のファイルに未コミットの変更があればエラーにする（数えるのは作業ツリーの内容なので、HEAD の行数と食い違わないようにする）。
- 対象は `git ls-files` が返す追跡中の通常ファイルだけ。シンボリックリンク、サブモジュール、NUL を含むファイルは数えない。
- 対象の拡張子: go, ts, tsx, js, jsx, mjs, cjs, py, rb, java, kt, swift, rs, c, h, cc, cpp, hpp, cs, php, sh, sql, html, css, scss, vue, svelte, dart, m, mm, scala
- 除外: パスに `node_modules`・`vendor`・`dist`・`build`・`.angular` のディレクトリを含むもの、`*.min.js`・`*.min.css`、`*.pb.go`、`*.generated.*`
- テストコードの判定（どれかに当てはまればテスト）:
  - ディレクトリ名が `test`・`tests`・`__tests__`・`testdata`・`e2e`・`spec`、または `Tests`・`UITests` で終わる
  - ファイル名が `*_test.*`、`*.test.*`、`*.spec.*`、`test_*.py`、`*Test.java`・`*Test.kt`・`*Tests.swift`・`*Test.swift`・`*Tests.cs`
- git の実行に失敗した場合と、読めないファイルがある場合は、少ない行数を記録せずにエラーで終了する。
- 数えた対象ファイルが 0 件ならエラーで終了する（`--dir` の指定誤りで 0 行を記録しない）。

## CI

`.github/workflows/code-lines-upload.yml`。`main` への push と手動実行で動く。プロジェクト ID は `vars.CODE_LINES_PROJECT_ID`、無ければ `vars.COVERAGE_PROJECT_ID`。設定が足りなければ何もせず成功で終わる（`coverage-upload.yml` と同じ）。

## 画面

- 表: 記録日時、ブランチ、プロダクト行数（差分）、テスト行数（差分）、合計（差分）、テスト／プロダクト比、コミット、メモ、記録者、削除。
- 差分は `+120`・`-30`・`±0` の形で符号を付ける。色だけに頼らない。
- 比は `testLines / productLines` を小数第 2 位まで。プロダクトが 0 行なら `—`。
- 読み込み中・失敗（再読み込みボタン）・0 件・プロジェクト切り替え中の扱いはカバレッジページと同じ。古い応答は世代番号で捨てる。

## テストと文書

- Go: 入力の検証、ハンドラ、メモリと MySQL の repository 契約、migration、ルート一覧、revision の除外。
- スクリプト: 判定と行数の数え方（一時 git リポジトリ）、引数とエラー、配線。
- フロント: 差分の計算（純関数）、ページ、API のリクエスト、サイドメニュー・画面名の一覧。
- `docs/openapi.yaml`、`docs/api.md`、`README.md` に追記する。
