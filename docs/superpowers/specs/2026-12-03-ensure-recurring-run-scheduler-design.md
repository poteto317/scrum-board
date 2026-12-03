# Design: Cloud Scheduler recurring/run ensure（#269）＋ ensure スクリプト横断修正

## 目的

本番で `POST /api/recurring/run` を定期呼び出しする Cloud Scheduler ジョブ `scrum-board-recurring-run` を確実に用意し、繰り返し起票が動く状態にする。

## 背景

- デプロイは Scheduler ジョブを作らない。`scripts/ensure-recurring-run-scheduler.sh` をデプロイ後に実行する運用。
- 認証は `X-Scheduler-Token`（Cloud Run の環境変数 / Secret Manager の `SCHEDULER_JOB_TOKEN` と一致）。Basic / セッションではない。
- 既定: `*/15 * * * *` Asia/Tokyo → `{PUBLIC_ORIGIN}/api/recurring/run`、`Content-Type: application/json` 必須（本文空でも）。

## フェーズ（実施順）

| 順 | 内容 | 実施者 |
|----|------|--------|
| A | リポジトリ修正（ensure 4 本 + README.md）→ PR → マージ | エージェント / 通常のレビュー |
| B | （必要なら）最新スクリプトを手元で実行して本番ジョブ create/update | エージェント（gcloud 権限あり） |
| C | 本番検証: describe + `jobs run` + Cloud Run 200 | エージェント |

**注:** 本セッションでは B/C を A と並行して先行実施済みでもよい（ジョブ欠落が本番障害のため）。A は同型バグの恒久修正。マージ前に C が未了なら C を完了させてからカード Done。

## 決めたこと

### 本番オペ（#269 本体・フェーズ B/C）

1. 必須 env: `GCP_PROJECT`、`SCHEDULER_JOB_TOKEN`、`PUBLIC_ORIGIN`。
2. `PUBLIC_ORIGIN` は `https://…` のみ（スキーム必須）。末尾 `/` はスクリプトが削る。パス付きは不可（オリジンのみ）。
3. `SCHEDULER_JOB_TOKEN` は実行シェルの env。値は本番 Secret Manager（既定 `scrum-board-scheduler-job-token`）latest と一致させる。
4. 手順: (a) ensure 実行 → (b) `describe` で ENABLED・URI・cron・TZ・ヘッダキー → (c) `jobs run` 後 Cloud Run で `/api/recurring/run` **HTTP 200**（describe だけでは不足）。
5. 他ジョブ（archive / trash / sessions）の本番 ensure / `jobs run` は **しない**（スクリプトを直しても本番未証明のままリリースしてよい）。

### リポジトリ（フェーズ A）

6. **ヘッダバグ修正（4 本）**: create は `--headers="Content-Type=application/json,X-Scheduler-Token=…"` の 1 本。update は `--update-headers=…`。二重 `--headers` 禁止。
7. **API enable（4 本）**: 各 ensure 先頭で `gcloud services enable cloudscheduler.googleapis.com --project="$GCP_PROJECT"`（idempotent）。README の初回一覧にも同 API を載せる。**正**: スクリプトが実行時に enable（運用者が README を飛ばしても動く）。README は初回セットアップの発見容易性。二重で問題ない。
8. enable 完了を待ってから create/update。失敗は非ゼロ終了・利用者が再実行（長時間ポーリングなし）。
9. スクリプトの stdout/stderr にトークン値を出さない（URI・ジョブ名・cron のみ可）。マニュアル curl 例は `$SCHEDULER_JOB_TOKEN` 参照のまま。

## 受け入れ

### 本番（カード Done 前に必須）

- [ ] `scrum-board-recurring-run` が ENABLED、URI / cron（`*/15 * * * *`）/ TZ（Asia/Tokyo）が仕様どおり
- [ ] ヘッダに `Content-Type: application/json` と `X-Scheduler-Token`（キー＋ CT 値）
- [ ] `jobs run` 後、Cloud Run で `/api/recurring/run` が 200

### リポジトリ（PR）

- [ ] 4 ensure スクリプト: 単一 headers / update-headers / 先頭 enable / トークン非出力
- [ ] README.md に `cloudscheduler.googleapis.com`

## リスク

- enable 伝播遅延 → 非ゼロ終了・再実行。
- トークンを describe yaml・チャット・PR に貼らない。
