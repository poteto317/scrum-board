# 脆弱性と秘密情報の検査を手元で実行する 実装プラン（#420）

設計: [2026-12-26-card420-local-security-checks-design.md](../specs/2026-12-26-card420-local-security-checks-design.md)

気をつける点（知見集）: CI の権限の隔離を引き継ぐ（L-8361）。本番の Go の版でも検査する（L-8360）。イメージはダイジェストで固定する（L-1057 と同じ考え）。

### Task 1: デプロイの設定の検査をまとめる

- [x] `scripts/deploy-guards.sh`: `scripts/check-*.sh` と `scripts/lib/*.sh` の構文を調べ、`check-*.sh` を全部実行し、使い方に `--selftest` があるものはそれも実行する
- [x] `.github/workflows/secret-scan.yml` の `deploy-guards` から呼ぶ
- [x] 移す前の一覧と、実行する検査が同じ（13 本、`--selftest` は 7 本に `check-deploy-anthropic-optional.sh` が加わる）

### Task 2: 手元の検査

- [x] `scripts/security-checks.sh`: コミットの履歴だけのリポジトリを一時フォルダに作り、`govulncheck`、`npm audit`（frontend、mcp）、mcp のテストとビルド、`deploy-guards.sh`、`gitleaks` をコンテナで同時に実行する
- [x] 落ちた検査のログの終わりを表示し、終了コードを 1 にする
- [x] 途中で止めたときも、コンテナ（実行ごとのラベルで探す）と一時フォルダを片付ける
- [x] `origin/main` を含まないコミットを断る
- [x] `gitleaks` に履歴だけを渡し、除く一覧は実行する側のものを使う
- [x] `.gitleaksignore`

### Task 3: 文書

- [x] `AGENTS.md`、`README.md`、`SECURITY.md`、`docs/verification.md`

### Task 4: 確認

- [x] 今のコミットで全部が通る
- [x] 壊した履歴（消したトークンとそれを隠す設定、2 か所の古い Go、脆弱な npm の依存、lock ファイルのずれ、nginx の設定）で、6 つの検査がそれぞれ落ちる
- [x] 無いコミットと、`origin/main` を含まないコミットは、検査せずに断る
- [x] 実行中に TERM を送ると、コンテナと一時フォルダが残らない
