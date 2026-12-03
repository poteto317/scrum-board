# #274 pending AIチャット画像 TTL — 実装プラン

**Design:** docs/superpowers/specs/2026-12-04-card274-ai-chat-pending-image-ttl-design.md

**Goal:** 24h 以上経過した未リンク AIチャット画像を Scheduler 経由で削除する。

**注:** Scheduler 未設定では自動削除されない（sessions と同様・推奨）。容量上限は非採用。

## Task 1: Repo + 定数

- [x] `projectAIChatImagePendingTTL = 24 * time.Hour`
- [x] `PurgeExpiredPendingProjectAIChatImages(ctx, cutoff)`（interface + MySQL + memoryRepo）
- [x] テスト: 古い pending 削除、境界ちょうど削除、新しい pending・linked は残す（memory）

## Task 2: Handler + ルート + 契約

- [x] `ai_project_chat_image_handler.go` に `purgeAIChatImages` + mux
- [x] HTTP 統合（scheduler → `{purged:n}`）+ csrf_origin path 一覧
- [x] sessionExempt / EXEMPT+SCHEDULER_EXEMPT / auth テスト
- [x] OpenAPI（24h TTL + 件数 5→6）+ api.md 4→6（sprints 含む）
- [x] README + .env.example + deploy-gcp.sh + SECURITY.md + check-no-gcp-project-fallback TARGETS

## Task 3: ensure スクリプト

- [x] `scripts/ensure-ai-chat-images-purge-scheduler.sh`（create=`--headers` / update=`--update-headers`・L-1646）
- [x] `bash -n`

## 検証

- go test 関連
- `python3 scripts/check-openapi-routes.py`
- `bash -n scripts/ensure-ai-chat-images-purge-scheduler.sh`
- `bash scripts/check-no-gcp-project-fallback.sh`（通れば）
