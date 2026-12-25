# #405 AI の全体の 1 日の上限 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 自分で登録した人とお試しの人の AI の利用に、合計で 1 日 200 件の上限を付ける。

**Architecture:** 1 行の表 `ai_self_signup_usage` を 1 つの `UPDATE` で数える。`reserveAIUse` が 1 人ごとの予約の後に全体の予約をし、ここを通る 4 つの経路すべてに 1 か所で効かせる。画面へは「達したか」だけを返し、件数は管理者にだけ返す。

**Tech Stack:** Go、MySQL 8.4、Angular + Vitest、bash。依存は足さない。

## Global Constraints

- 仕様は `docs/superpowers/specs/2026-12-25-card405-ai-shared-daily-limit-design.md`。文と名前は、仕様の値をそのまま使う。
- 管理者と、管理者が追加した人の動きは変えない。
- 先に失敗するテストを書く。コミットは最後にまとめて分ける。

### Task 1: 表と数え方

**Files:** Create `backend/internal/kanban/ai_shared_usage.go`（3 つの処理）、`ai_shared_usage_migrate.go`、`ai_shared_usage_test.go`。Modify `database/init/001_schema.sql`、`model.go`（Repository）、`user_signup.go`（`SignedUpThemselves`）、`backend/cmd/server/migrations.go`・`migrations_test.go`・`wiring_test.go`（偽物）、`handler_test.go`（`memoryRepo`）。`mysql_test.go`（`mysqlTestDB` の DROP の一覧に `ai_self_signup_usage` を足す。足さないと件数と日付が次のテストへ残る）、`users_memory_test.go`（`memorySignUp`）。

```go
func (r MySQLRepository) ReserveSharedAIUse(ctx context.Context, day string, limit int) (used int, ok bool, err error) {
	res, err := r.DB.ExecContext(ctx, `UPDATE ai_self_signup_usage
 SET used = LAST_INSERT_ID(IF(usage_date < ?, 1, used + 1)), usage_date = GREATEST(usage_date, CAST(? AS DATE))
 WHERE id = 1 AND (usage_date < ? OR used < ?)`, day, day, day, limit)
	// RowsAffected が 1 なら LastInsertId が加算の後の件数
}
```

- [ ] `checkSharedAIUsage(t, r)` を書き、メモリと実 MySQL の両方で呼ぶ（仕様の「確かめ方」の 1 つ目）。同時の検査は `TestAIDailyUsageConcurrentMySQL` の形。
- [ ] `used` の値も確かめる: 1、2、3、日が変わると 1、時計の遅れた呼び出しは続きの数。同時の検査では、返った値が 1 から上限まで重ならずに揃うこと。
- [ ] 偽物の `ReleaseSharedAIUse` も `ctx.Err()` を返す。
- [ ] 表を消して 2 回作り、最初の予約が `used=1` で通ること（行が入っている）、件数が残ること、`001_schema.sql` と同じ形であること。
- [ ] `SignedUpThemselves` は、登録した人が true、追加した人とお試しと居ない人が false。`memoryRepo` の `signups` に利用者の ID を持たせる。

### Task 2: 予約と断り方

**Files:** Modify `ai_limits_env.go`（`AILimits.SelfSignUpPerDay`、既定 200）、`handler.go`（`sharedAILimit int`）、`ai_daily_limit.go`。Test `ai_shared_limit_test.go`、`ai_limits_env_test.go`。

```go
// sharedAILimitFor is how many uses a day the people who came by themselves share, or 0 when u is not one of them.
func (h handler) sharedAILimitFor(ctx context.Context, u User) (int, error) {
	if h.sharedAILimit == 0 || u.Role == RoleAdmin {
		return 0, nil
	}
	if u.Trial == nil {
		if signedUp, err := h.repo.SignedUpThemselves(ctx, u.ID); err != nil || !signedUp {
			return 0, err
		}
	}
	return h.sharedAILimit, nil
}
```

- `reserveAIUse` は、`reserveOwnAIUse` の後に `reserveSharedAIUse` を呼ぶ。断るか失敗したら 1 人ごとの予約を返す。1 人ごとの上限が 0 のときの早い戻りを、全体の確認の後にする。
- `sharedAILimit` は `NewHandler` と `WithAILimits` の 2 か所で `SelfSignUpPerDay` を入れる。
- 全体の日と戻る時刻は `h.now()` から作る。`aiAllowance` の `day` と `resetAt` は、お試しでは始めた日と空なので使わない。返すときは予約した日を使う。
- 返す処理は `aiRelease`（`func(context.Context) error`）とし、`aiUse` が `own` と `shared` で持つ。1 つが失敗しても残りを返す。
- 断る code は `ai_shared_daily_limit`、文は `sharedAILimitMessage(trial bool, reset time.Time)`。
- 警告は純粋関数 `sharedAIUseIsWorthAWarning(used, limit int) bool`（`used == limit || used == ceil(limit*0.8)`）で決める。
- [ ] 4 つの経路: 上限 1 で、登録した人が使うとお試しが断られ、管理者と追加した人は通り、数えない。断ったときの code と文は完全一致（登録した人、お試し、12/31 の「1月1日」）。モデルを呼ばない。
- [ ] 1 人ごとの上限が 0 でも、4 つの経路の 2 回目が `ai_shared_daily_limit`。
- [ ] 順番: 両方の上限が 1 なら `ai_daily_limit`。1 人ごとに断られても全体は増えない。
- [ ] 全体に 2 回続けて断られても、1 人ごとの件数（前もって 1）と全体の件数は変わらない。
- [ ] 途中で断られた分（枠なし、列の取得の失敗）は、1 人ごとの上限の有無のどちらでも全体に戻る。失敗したモデルの呼び出しは数える。
- [ ] 返すとき、片方が失敗しても他方は返る（両方向）。クライアントが切れても返る。
- [ ] 日の境目: 23 時に始めたお試しが翌 1 時に使うと、翌日の件数が 1 になり、返すと 0 になる。UTC 14:59:59 は断り、15:00 は通る。
- [ ] 対象の境目: 登録した後に管理者にした人は断られず、数えない。`SignedUpThemselves` の失敗は 500 でモデルを呼ばず、予約が戻る。管理者・お試し・上限 0 では呼ばない。
- [ ] 全体の件数の保存だけが失敗したとき 500 で、1 人ごとの件数と 1 分あたりの枠が戻る。
- [ ] お試しの掃除の後も件数が残る（実 MySQL。`trial_purge_integration_test.go` の形）。
- [ ] 警告: 上限 11 は 9 と 11、3 は 3 だけ、1 は 1 だけ、200 は 160 と 200。ログを捕まえ、Warn、`shared ai daily limit`、`used`、`limit` を確かめる。断っても行は増えない。
- [ ] 設定値: 無し 200、0、10000、10001・-1・数でない値は 200。

### Task 3: credits

**Files:** Modify `ai_chat.go`（`AICreditsView.SelfSignUpDaily *AIDailyQuota`）、`ai_daily_limit.go`（`AIDailyView.SharedUsedUp bool`、`aiDailyView`）、`ai_credits_handler.go`、`docs/openapi.yaml`。Test `ai_shared_limit_test.go`。

- `sharedUsedUp` はいつも出し、構造体の最後に置く。`ai_daily_limit_test.go` の完全一致の期待値にも足す。
- [ ] 上限の 1 つ前は false、上限で true。1 人ごとの上限が 0 の登録した人には `chat` と `format` が null の `daily`。お試しの `resetAt` は空のまま。管理者以外の `selfSignUpDaily` は null。
- [ ] 管理者: 会員登録だけ、お試しだけが有効なら 0 件でも返す。両方無効なら 0 件は null、1 件以上は返す。上限 0 は null。`used > limit` のとき `remaining` は 0。PUT の応答も同じ。読み込みの失敗は 500。

### Task 4: 設定とデプロイ

**Files:** `compose.yaml`、`.env.example`、`scripts/deploy-gcp.sh`（説明と、渡したときだけ書く行）、`scripts/check-deploy-anthropic-optional.sh`（`check_switches` の grep に `AI_SELF_SIGNUP_` を足す。渡したとき、`0`、渡さないときの 3 つを確かめる）。

### Task 5: 画面

**Files:** `frontend/src/app/api-ai.ts`、`ai-daily-quota.ts`＋spec、`project-ai-todo.ts`＋spec、`project-ai-chat-copy.ts`＋spec、`project-ai-chat.ts`、`settings.html`、`ai-credits-settings-copy.ts`、`settings.ts`＋spec、`project-ai-chat.spec.ts`。

- `ai-daily-quota.ts`: `isDailyLimitError` を `dailyLimitOf(err)`（`'own' | 'shared' | null`）に替える（入力欄へ戻す処理が使う）。`isDailyQuotaUsedUp` は `daily?.sharedUsedUp === true || daily?.[kind]?.remaining === 0`（`proofreadHint` が使う）。`dailyQuotaMessage` は仕様の 3 つの順に決める。
- `project-ai-todo.ts`: `proofreadLimited: boolean` を `proofreadLimit: AIDailyLimit | null` に替える。`project-ai-chat-copy.ts` の `todoCreatedMessage` に全体の文を足す。
- 設定の表示は `selfSignUpDailyNotice(quota)` で決める（空、少ない、使い切り）。8 割の判定は `ai-credits-state.ts` の `dailyUsageLevel`。

- 型は `sharedUsedUp?: boolean`、`selfSignUpDaily?: AIDailyQuota | null`（前の版の応答には無い）。
- [ ] `dailyQuotaMessage`: 自分の使い切りと全体の両方なら自分の文、上限が null でも全体の文、残りのあるお試しでも全体の文（chat に「0時」を付けない。校正は「AIでの校正: 今日は、会員登録した人とお試しの合計の上限に達しました。原文のまま作成します。」）、項目が無ければ今までの文。
- [ ] `proofreadHint` は `format: null` と `sharedUsedUp` の組でも出さない。`createChatTodo` は 2 つの code を `'shared'` と `'own'` に分ける。`todoCreatedMessage` の `'shared'` は、お試しでも全体の文。断られた文は 2 つの code で入力欄へ戻る。
- [ ] `selfSignUpDailyNotice`: 上限 11 で 8 は空、9 は「近づいています」、上限以上は「達しました」、null と undefined は空。画面では管理者に「12 / 200 件」、null と項目なしでは欄ごと出さない。

### Task 6: 文書と確認

- 仕様の「文書」の節のとおりに書く。`docs/verification.md` に確かめたことを足す。
- 全部のテスト、`scripts/check-*.sh`、`check-openapi-routes.py`、ブラウザーでの確認（登録した人で上限に達した表示、管理者の設定画面）、主な分岐を壊してテストが落ちること。
