# #281 カバレッジ記録の CI / 自動アップロード

## 問題
#268 で手入力の coverage API はあるが、CI／手元から自動投稿する手段が無い。

## 方針
- **スクリプト** `scripts/upload-coverage-record.mjs` が `POST /api/coverage-records?projectId=` する（`Content-Type: application/json`）。
- 認証（採用）: `POST /api/auth/login` 本文 `{"loginName","password"}` → `Set-Cookie: sb_session=…` を以降の POST に付与。アプリ users の HTTP Basic でも `CurrentUser` は取れるが、**本スクリプトは login+cookie に限定**（ゲートウェイ Basic とは別）。
- ゲートウェイ Basic があるホストでは、login / POST の両方に `Authorization: Basic` を付ける（env: `SCRUM_BOARD_AUTH_USER` / `SCRUM_BOARD_AUTH_PASSWORD`）。`SCRUM_BOARD_AUTH_*` を使うとき base URL は **https** またはループバック http（MCP と同型。平文リモート http は拒否）。
- 入力: `--percent` 直接、または `--from-go-cover <profile>`（`go tool cover -func` の `total:` 行）。`branch` 必須、`commitSha` / `note` 任意。
- env 既定: `SCRUM_BOARD_BASE_URL`、`SCRUM_BOARD_LOGIN_NAME`、`SCRUM_BOARD_LOGIN_PASSWORD`、`COVERAGE_PROJECT_ID`、任意 Basic 上記。
- Origin / Sec-Fetch-Site は送らない（curl 相当）。
- **GitHub Actions** `.github/workflows/coverage-upload.yml`: `workflow_dispatch` と `main` push。`cd backend && go test ./internal/kanban/ -coverprofile=coverage.out` → スクリプト。
  - `branch` = `github.ref_name`、`commitSha` = `github.sha`、`note` = `ci kanban cover`。
  - upload は `SCRUM_BOARD_LOGIN_PASSWORD` と `COVERAGE_PROJECT_ID`（および base URL / login name）が secrets/vars に揃っているときだけ実行。未設定なら skip（テストは実行）。

## 非ゴール
フロントカバレッジ自動投稿、パッケージ別内訳（#282）、専用 CI トークン API、カバレッジファイルのサーバ保存、アプリ users Basic での投稿。

## 完了条件
スクリプトで percent または go cover から投稿できる。ワークフローがある。パース単体テスト。`--help` に使い方。
