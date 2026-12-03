# #274 未送信 AIチャット画像の TTL 掃除 — 設計

## 背景

`project_ai_chat_images` の `message_id IS NULL`（pending）はユーザー×プロジェクトあたり 20 枚上限はあるが、期限切れ掃除が無い。実体は MySQL `MEDIUMBLOB`。会話クリアでも pending は残る。

## 決めたこと

1. **手段**: TTL 削除ジョブを採用。カード完了条件の「または同等の容量上限」は今回は採らず、容量上限・オブジェクトストレージは非ゴール（TTL で完了条件を満たす）。
2. **TTL**: `created_at` から **24 時間以上**経過した pending を削除。定数 `projectAIChatImagePendingTTL = 24 * time.Hour`。SQL は `message_id IS NULL AND created_at <= cutoff`（ちょうど 24h も削除）。
3. **API**: `POST /api/ai-chat-images/purge`。認証は `requireJobRunnerAuth`（`X-Scheduler-Token`）。応答 `{ "purged": <int64> }`。ログイン時の opportunistic purge は行わない（Scheduler 専用）。
4. **実装**: Repo `PurgeExpiredPendingProjectAIChatImages(ctx, cutoff time.Time)`（`model.Repository` + MySQL + `memoryRepo`）。handler が `cutoff := time.Now().UTC().Add(-TTL)` を渡し、`handler.go` に mux 登録。行 DELETE だけで実体も消える（MEDIUMBLOB 列）。sessions と違い login 時 best-effort は無い。日時は UTC 前提。
5. **Scheduler**: `scripts/ensure-ai-chat-images-purge-scheduler.sh`（sessions と同型・単一 headers）。既定 cron `40 3 * * *` Asia/Tokyo。**デプロイ後に ensure 推奨**（sessions と同ラベル）。`.env.example` / `deploy-gcp.sh` の推奨 echo に URL を足す。
6. **契約・配線**: OpenAPI（定期ジョブ件数 5→6）、`docs/api.md`（4→6、sprints 含む）、`auth_middleware` sessionExempt、`csrf_origin_test`、`check-openapi-routes.py` の **EXEMPT と SCHEDULER_EXEMPT 両方**、`auth_handler_test`、README、`.env.example`、`deploy-gcp.sh`、`check-no-gcp-project-fallback.sh` TARGETS、SECURITY.md（ジョブ1行）。
7. **非ゴール**: オブジェクトストレージ、ユーザー向け DELETE、会話クリア時 pending 掃除、バイト合計上限、login 時 best-effort。

## 受け入れ

- `created_at <= now-24h` の pending が purge で削除される（境界ちょうどを含む）。
- リンク済みと `created_at > now-24h` の pending は残る。
- Scheduler ensure が `/api/ai-chat-images/purge` を叩く。

## 知見

- ジョブ認証と ensure の単一 `--headers`（L-1646）。
- 期限掃除エンドポイントは trash/sessions と同型。
