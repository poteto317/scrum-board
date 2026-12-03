# Plan: #269 ensure recurring-run Scheduler

## Goal

本番 `scrum-board-recurring-run` を ENABLED＋200 にし、ensure 4 本のヘッダ/API enable バグを直してマージする。

## 気をつける知見

- gcloud `--headers` は繰り返し不可 → 1 本の KEY=VALUE,...
- update は `--update-headers`
- 定期ジョブ POST は `Content-Type: application/json` 必須（欠けると 415）
- トークンをログ・PR・チャットに出さない
- describe だけでは HTTP 成功を証明しない → `jobs run` + Cloud Run 200 が必要
- enable API 伝播遅延で create が失敗しうる → 非ゼロ終了・再実行で回復

## Tasks

注: 設計どおりフェーズ B/C（Task 4–5）は A（Task 1–3）のマージ前に先行してよい（本番ジョブ欠落時）。

- [ ] 1. 4 ensure スクリプト改修
  - 先頭: `gcloud services enable cloudscheduler.googleapis.com --project="$GCP_PROJECT"`（完了を待ってから create/update。失敗は非ゼロ）
  - create: `--headers="Content-Type=application/json,X-Scheduler-Token=…"` 1 本
  - update: `--update-headers=…`（`--headers` 禁止）
  - stdout/stderr にトークン値を出さない
- [ ] 2. README.md の `gcloud services enable` 一覧に `cloudscheduler.googleapis.com`
- [ ] 3. `bash -n` で 4 スクリプトの構文チェック（ensure 実行前）
- [ ] 4. 本番 ensure
  - 必須 env: `GCP_PROJECT` / `SCHEDULER_JOB_TOKEN` / `PUBLIC_ORIGIN`
  - `PUBLIC_ORIGIN`: `https://` オリジンのみ（パス不可）。末尾 `/` はスクリプトが除去
  - `SCHEDULER_JOB_TOKEN` は本番 Secret Manager（`scrum-board-scheduler-job-token`）latest と一致
  - `ensure-recurring-run-scheduler.sh` 実行
  - `describe`: state=ENABLED、URI、cron=`*/15 * * * *`、TZ=Asia/Tokyo、`Content-Type=application/json`（値）と `X-Scheduler-Token`（キー存在・値は出さない）
- [ ] 5. `jobs run` → Cloud Run ログで `/api/recurring/run` が 200（未達なら止める）
- [ ] 6. （dev-flow）責務コミット → PR → レビュー → マージ → カード Done → digest → lessons-push

## 非タスク

- archive / trash / sessions の本番 ensure / `jobs run`（設計: 3 本は本番未証明のままスクリプト修正をマージしてよい）
- アプリコード変更
