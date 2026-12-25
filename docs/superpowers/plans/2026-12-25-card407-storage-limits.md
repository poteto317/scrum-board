# #407 数と容量の上限 Implementation Plan

> **For agentic workers:** 1 つのセッションで順に進める。コミットは最後の工程でまとめて分ける。

**Goal:** 管理者以外のプロジェクトで、1 人の添付を合計 100 MiB、アイテムを 2,000 件、繰り返しルールを 20 件までにする。

**Architecture:** 誰に上限が付くかの判定を `limit_scope.go` に、件数の上限の値・エラー・文を `project_content_limit.go` に、1 人の添付の合計とロックを `attachment_user_quota.go` に置く。判定は、行を入れるのと同じトランザクションで、入れる処理を直列にするロックの後に行う。

**Tech Stack:** Go 1.26、MySQL 8.4

## Global Constraints

- 設計書: `docs/superpowers/specs/2026-12-25-card407-storage-limits-design.md`。文言は設計書のとおり。
- 数えるのは、`lockColumnRows` か名前付きロックの後。名前付きロックは、行のロックを持ったまま取らない。
- gofmt は、触ったファイルだけにかける（main で整形されていないファイルは整形しない）。

### Task 1: アイテムと繰り返しルール

**Files:** Create `project_content_limit.go`、`project_content_limit_test.go`、`limit_scope.go`、`limits_memory_test.go`、`limits_world_test.go`（両方のリポジトリに同じ確かめをかける道具）。Modify `refined_handler.go`、`http_transport.go`（`fail`）、`repository.go`（`createItemInTx`、`UpdateItem`）、`recurring.go`、`recurring_run.go`、`recurring_handler.go`（`failRecurring` が `fail` に渡すか確かめる）、メモリーのリポジトリ。

- [ ] `checkItemRoom(ctx, tx, projectID)` と `checkRecurringRuleRoom(ctx, tx, projectID)` を `checkRoom` で作る。
- [ ] `createItemInTx`: `scopedProjectID` の検査の直後に `checkItemRoom`。`UpdateItem`: `projectChanged = true` の直前に、行き先で `checkItemRoom`。
- [ ] `CreateRecurringRule`: 列を確かめた後、INSERT の前に `checkRecurringRuleRoom`。
- [ ] `runOneRecurringRule`: 利用者を外した ctx で `createItemInTx` を呼び、`ErrItemLimit` なら Info のログを出して `0, 1, 0`（コミットしない）。

- [ ] `fail` に `ErrItemLimit` → 409 `item_limit`、`ErrRecurringRuleLimit` → 409 `recurring_rule_limit`。
- [ ] メモリーのリポジトリに同じ決まりを入れる（作成者の役割は `m.users` から引く）。
- [ ] テスト: 設計書の「テスト」のうち、アイテム・ルール・実行・同時・HTTP。MySQL の 1,999 件は、再帰 CTE（`SET_VAR(cte_max_recursion_depth=3000)`）で入れる。管理者は「管理者が一般の人のプロジェクトで」と「一般の人が管理者のプロジェクトで」を分ける。止めたルールを混ぜて 20 件にする。移動は、元が満杯で行き先が空き、元が空きで行き先が満杯、の両方。別の接続で `lockColumnRows` を持って最後の 1 件を入れ、待たせた作成が断られることも見る。
- [ ] `refined_handler.go`: `CreateItem` の `ErrItemLimit` は `fail` に渡す（今は全部 500 にしている）。
- [ ] 判定は純関数 `roomForOne(count, max, full)` と `limitedCaller(ctx)` に分け、メモリーのリポジトリからも使う。DB の無い CI では、これと HTTP のテストだけが残る。

### Task 2: 1 人の添付の合計

**Files:** Create `attachment_user_quota.go`、`attachment_user_quota_test.go`、`tx.go`（`withTx`）。Modify `attachment.go`、`attachment_handler.go`（`failAttachment`）、`attachment_migrate.go`、`ai_project_chat_image_repo.go`、`ai_project_chat_image_handler.go`、`ai_project_chat_image_migrate.go`、`database/init/001_schema.sql`、メモリーのリポジトリ、`ai_project_chat_image_lock_test.go`（ロックの名前）。

- [ ] `CreateAttachment`: トランザクションの中を `insertAttachment(ctx, tx, …)` に切り出す。`userID` があれば `withUserAttachmentsTx`、無ければ今のトランザクションで呼ぶ。プロジェクトの容量の検査の後に `makeUserAttachmentRoom`。
- [ ] `CreateProjectAIChatImage`: `withUserAttachmentsTx` に替え、`checkPendingLimits` の後に `checkUserAttachmentRoom`。INSERT に `byte_size`。送っていない分の合計も `byte_size` で数える。`errProjectAIChatImageBusy` は `errUserAttachmentsBusy` に替える。
- [ ] `failAttachment` と「AIに聞く」のハンドラー（`fail` に落とすと 500 になる）: `ErrAttachmentUserQuota` → 400、`errUserAttachmentsBusy` → 503 `attachmentSlotBusyMsg`。
- [ ] 移行: `InitializeProjectAIChat` のロックの中で、列を足し、`SELECT id … WHERE byte_size = 0` の 1 行ずつを主キーで更新する。`attachments_created_by` は、移行のロック（`migrate_lock.go`）の中で足す。
- [ ] `createAttachmentsFromAIChatImages`: 最初に断った理由を `message` に入れる。文は `failAttachment` と同じ表から取る（状態コードと文を返す関数 `attachmentRefusal(err)` に分ける）。
- [ ] フロントエンド: `attached`・`failed` を使う 2 か所（提案の適用、`project-ai-todo.ts`）で、`message` があれば`attachImagesFailureMessage` の理由の引数に渡す。型は `api-item.ts`、提案は `project-ai-proposal-chat-images.ts`（`project-ai-proposal-card.ts` は、今の `reason` のまま）、Todo は `project-ai-todo.ts` と `project-ai-chat.ts`。どちらも、文の有る場合と無い場合の spec を足す。
- [ ] 数える前に、`fillChatImageSizesOfUser` で `byte_size = 0` の行を埋める（移行と同じ `fillChatImageSizes` を使う。`UPDATE` に `bytes` を書くと `ai_project_chat_image_etag_premise_test.go` が落ちるので、大きさは `SELECT` で取る）。期限の切れた送っていない分は、`deleteExpiredPendingImagesOfUser` が ID で消す。画像を送るときは数える前に、アイテムに添付するときは足りないときだけ消す（`makeUserAttachmentRoom`）。`checkUserAttachmentRoom` は読むだけにする。
- [ ] `attachmentRefusal` は、添付の断りだけを返す。`ErrNotFound` と内部のエラーでは、`message` を付けない。
- [ ] テスト: 期限切れの掃除で、送った分・ほかの人の分・24 時間たっていない分が残り、別のプロジェクトの本人の分は消える。{アイテム, AI} × {ほかの人, 抜けたプロジェクト, 管理者のプロジェクト} を表にする。同時の要求は、別々のアイテムと 2 つのプロジェクトで、2 種類を混ぜる。ロックを別の接続で持つと 503。追加した行の `byte_size` が本体の大きさと同じ。`ai_project_chat_image_limits_test.go` のエラーの名前も替える。
- [ ] テスト: 設計書の「テスト」のうち、添付・同時・移行・HTTP。大きさは、行を入れた後に `byte_size` を書き換えて作る。

### Task 3: 文書

- [ ] `docs/openapi.yaml`（`POST /api/items`、`POST /api/items/refined`、`PATCH /api/items/{id}`、`POST /api/recurring-rules` の 409、添付と AI チャットの画像の 400 と 503、`/api/recurring/run` の `skipped`）、`docs/api.md`、`SECURITY.md`、`README.md`（会員登録の「公開する前に決めること」、「全員に適用します」の一覧、332 行付近の「上限は設けていません」）、`docs/verification.md`。`SECURITY.md` と `README.md` には、設計書の「残る弱点」と、公開のときにゴミ箱の掃除のジョブが必須なことを書く。
- [ ] 全テスト（MySQL を含む）、`go vet`、`scripts/check-*`、主な分岐の変異。
