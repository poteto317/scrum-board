# #403 AI の 1 人ごとの 1 日の上限 実装プラン

> **For agentic workers:** superpowers:executing-plans で、上から順に進める。

**Goal:** 「AIに聞く」を 1 人 1 日 20 件、校正と AI での起票を合わせて 1 日 20 件までにし、残りと戻る時刻を画面に出す。

**Architecture:** 件数は MySQL の新しい表に、利用者と種類ごとに 1 行で持つ。モデルを呼ぶ前に 1 文の `UPDATE` で予約し、呼ばずに終わったら戻す。残りは `GET /api/ai/credits` に足し、画面は今の読み込みに乗せる。

**設計書:** `docs/superpowers/specs/2026-12-24-card403-ai-daily-limit-design.md`

## 決まりごと

- 種類は `chat` と `format`。既定はどちらも 20。0 は上限なし。環境変数は `AI_CHAT_DAILY_LIMIT` と `AI_FORMAT_DAILY_LIMIT`、最大 10000。
- 管理者は対象外。日付は日本時間で、DB には `2026-12-24` の形の文字列で渡す。
- 429 の `code` は `ai_daily_limit`。
- handler の中で `time.Now` を直接呼ばない（`h.now()` を使う。今のテストが見張っている）。
- どの作業も、失敗するテストを先に書く。Go は `gofmt` を触ったファイルだけに掛ける。

---

### Task 1: 件数の保存

**Files:** Create `backend/internal/kanban/ai_daily_usage.go`、`ai_daily_usage_migrate.go`、`ai_daily_usage_test.go`（MySQL）。Modify `database/init/001_schema.sql`（`user_active_projects` の後）、`backend/cmd/server/migrations.go` と `migrations_test.go`（`InitializeUserActiveProjects` の後に `InitializeUserAIDailyUsage`）、`model.go`（`Repository`）、`handler_test.go`（`memoryRepo`）、`backend/cmd/server/wiring_test.go`（`smallRepo`）、`mysql_test.go` と `users_migrate_test.go`（表を消す一覧で、`users` より前に足す。外部キーがあるので、無いと `DROP TABLE users` が失敗する。`mysqlTestDB` の `Initialize…` には足さず、足さない理由のコメントに名前を加える）。

**Produces:**

```go
type AIDailyKind string
const (
	AIDailyChat   AIDailyKind = "chat"
	AIDailyFormat AIDailyKind = "format"
)
// day は日本時間の日付（2006-01-02）。limit は 1 以上。
ReserveAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string, limit int) (bool, error)
ReleaseAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string) error
AIDailyUses(ctx context.Context, userID int64, day string) (map[AIDailyKind]int, error)
```

- [ ] 失敗するテストを書く（`mysqlTestDB` と `apiKeyTestUser` を使う）。
  - 上限 3 で 3 回は true、4 回目は false。`format` と別の人は影響を受けない。
  - 次の日を渡すと 1 から数える。その後に前の日を渡すと、新しい日の件数に足し、日付は戻らない。
  - 取り消すと 1 件戻る。日付が違うとき、0 件のとき、行が無いときは何も変えない。
  - `AIDailyUses` は、行が無い、または前の日の行なら 0。保存された日付が渡した日より新しければその値。
  - 30 個の goroutine で同時に上限 20 を予約し、true がちょうど 20、エラーが 0。行が無い状態から始める。
  - 利用者を消すと行も消える。
  - 表を消して `InitializeUserAIDailyUsage` を 2 回流し、`tableShape` が 001_schema.sql と同じ。
- [ ] 使い捨ての DB を指す `KANBAN_TEST_DSN` を付けて `go test ./internal/kanban -run AIDaily` を流し、落ちることを確かめる。DSN が無いと MySQL のテストは飛ばされ、確かめたことにならない。
- [ ] 実装する。

```go
func (r MySQLRepository) ReserveAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string, limit int) (bool, error) {
	ok, err := r.takeAIDailyUse(ctx, userID, kind, day, limit)
	if ok || err != nil {
		return ok, err
	}
	// 0 行: 行が無いか、上限に達している。行を作ってからもう一度だけ試す。
	if _, err := r.DB.ExecContext(ctx, `INSERT INTO user_ai_daily_usage (user_id, kind, usage_date, used) VALUES (?, ?, ?, 0)
 ON DUPLICATE KEY UPDATE user_id = VALUES(user_id)`, userID, kind, day); err != nil {
		return false, err
	}
	return r.takeAIDailyUse(ctx, userID, kind, day, limit)
}

func (r MySQLRepository) takeAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string, limit int) (bool, error) {
	// MySQL は左から代入するので、used は変わる前の usage_date で決まる。
	res, err := r.DB.ExecContext(ctx, `UPDATE user_ai_daily_usage
 SET used = IF(usage_date < ?, 1, used + 1), usage_date = GREATEST(usage_date, CAST(? AS DATE))
 WHERE user_id = ? AND kind = ? AND (usage_date < ? OR used < ?)`, day, day, userID, kind, day, limit)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
```

  取り消しは `UPDATE ... SET used = used - 1 WHERE user_id = ? AND kind = ? AND usage_date = ? AND used > 0`。読み取りは `SELECT kind, used FROM user_ai_daily_usage WHERE user_id = ? AND usage_date >= ?`。`memoryRepo` は同じ規則を mutex の中で行い、失敗を起こすための `aiDailyErr error` を持つ。`smallRepo` は予約が常に true、件数が空。

- [ ] テストが通ることを確かめる。コミット: `feat(api): AI の利用件数を 1 人ごと・1 日ごとに数える`

### Task 2: 設定と、上限での断り

**Files:** Create `backend/internal/kanban/ai_daily_limit.go`、`ai_use_reservation.go`、`ai_daily_limit_test.go`。Modify `ai_limits_env.go` とそのテスト、`handler.go`、`ai_chat_handler.go`、`refined_handler.go`、`ai_project_chat_post.go`。

**Produces:**

```go
// AILimits に ChatPerDay, FormatPerDay int を足す（0 = 上限なし。DefaultAILimits は 20）。
// handler に aiDailyLimits map[AIDailyKind]int を足す。NewHandler の既定は DefaultAILimits の値、WithAILimits が上書きする。
type aiDailyReservation struct { /* repo, userID, kind, day。ゼロ値は何も持たない */ }
func (h handler) reserveAIDailyUse(w http.ResponseWriter, r *http.Request, kind AIDailyKind, writeErr func(http.ResponseWriter, int, string, string)) (aiDailyReservation, bool)
func (a aiDailyReservation) release()
// ai_use_reservation.go
func (h handler) reserveAIUse(w http.ResponseWriter, r *http.Request, kind AIDailyKind, writeErr func(http.ResponseWriter, int, string, string)) (*aiUse, bool)
func (u *aiUse) count()
func (u *aiUse) release()
func (h handler) aiDailyLimitFor(u User, kind AIDailyKind) int // 管理者と上限なしは 0
```

- [ ] 失敗するテストを書く。`WithClock` で時刻を固定し、一般の利用者のセッションで呼ぶ。
  - 4 つの経路それぞれで、上限 1 の 2 件目が 429・`ai_daily_limit`・設計書どおりの文になり、モデルの呼び出し回数が増えない。
  - アイテムとプロジェクトのチャットを合計で数え、`chat` を使い切っても `format` は使える。校正と起票も合計で数える。
  - 日本時間 23:59:59 に使い切り、0:00:00 に使える。文の日付は 12 月 31 日なら 1 月 1 日になる。
  - 枠が無い（`ai_busy`）、列の読み込みの失敗、チャットの読み込みの失敗、残り時間なしでは数えない。モデルの失敗では数える。
  - 1 日の上限で断ったとき、毎分の予約が戻り（`countingAIRateLimiter`）、プロジェクトのチャットの実行中の印も戻る。
  - 要求が切断されていても取り消しが行われる（予約の後に要求の context を取り消してから `release` を呼ぶ）。
  - 管理者は上限 1 でも断られず、件数も増えない。`WithAILimits` の 0 は上限なし。
  - API キーで呼んでも持ち主の件数に数える。
  - DB の失敗では 500 になり、モデルを呼ばない。
  - 共有のトークンの上限（`ai_credit_limit`）、毎分の上限（`ai_rate_limit`）、同じ人のチャットの実行中（`ai_busy`）で断られたときは、件数が増えない。
  - 環境変数: 未設定は 20、`0` は 0、`-1`・`abc`・`10001` は 20。
- [ ] 落ちることを確かめ、実装する。毎分の予約と 1 日の予約は `aiUse` にまとめ、3 つのハンドラが同じ形で使う。

```go
	use, ok := h.reserveAIUse(w, r, AIDailyChat, aiChatError) // 断ったときは、応答まで済ませて何も持たない
	if !ok {
		return
	}
	defer use.release() // count() の後は何もしない
	// …
	use.count() // モデルを呼ぶ直前
```

  プロジェクトのチャットは `projectChatAdmission` に `use *aiUse` を持たせる。取り消しは、切断された要求でも行えるように要求の context を使わず、3 秒の時間制限だけを付ける。失敗は種類だけを `slog.Error` に残す。
- [ ] テスト、`go vet` が通ることを確かめる。コミット: `feat(api): AI の利用に 1 人ごとの 1 日の上限を付ける`

### Task 3: 残りの件数と文書

**Files:** Modify `ai_chat.go`（`AICreditsView`）、`ai_credits_handler.go` とそのテスト、`docs/openapi.yaml`、`docs/api.md`、`docs/ai-ops-limits.md`、`README.md`、`.env.example`、`compose.yaml`、`scripts/deploy-gcp.sh`。

**Produces:**

```go
type AIDailyQuota struct {
	Limit     int `json:"limit"`
	Used      int `json:"used"`
	Remaining int `json:"remaining"`
}
type AIDailyView struct {
	ResetAt string        `json:"resetAt"` // 2026-12-25T00:00:00+09:00
	Chat    *AIDailyQuota `json:"chat"`
	Format  *AIDailyQuota `json:"format"`
}
// AICreditsView に Daily *AIDailyView `json:"daily"` を足す
```

- [ ] 失敗するテスト: 一般の利用者の `daily`（使う前、使った後、前の日の行だけのとき、上限を下げて `used > limit` のとき `remaining` が 0）、片方が上限なしなら `null`、管理者は `daily: null`、`PUT` の応答にも `daily` がある。件数の読み込みの失敗は 500。時計を日本時間の 0 時の前後と 12 月 31 日に固定し、`resetAt` の値と、0 時を過ぎると `used` が 0 になることも確かめる。
- [ ] 実装する。`daily` は `replyAICredits` で足し、`BuildAICreditsView` は変えない。
- [ ] 文書を直す。openapi は `AICredits.daily`（必須、null 可）、`AIError.code` に `ai_daily_limit`、4 経路の 429 と確認の順。`compose.yaml` は `${AI_CHAT_DAILY_LIMIT:-}` の形、`deploy-gcp.sh` は `GOOGLE_CLIENT_ID` と同じく、値があるときだけ書き出す。`docs/ai-ops-limits.md` には、数え方、管理者が対象外であること、`0` の意味、前の版に戻すと数えないことを書く。README の、バックアップから戻すときに消す表の一覧にも `user_ai_daily_usage` を足す。
- [ ] `python3 scripts/check-openapi-routes.py`、`bash -n scripts/deploy-gcp.sh`、`scripts/check-deploy-*.sh`、`docker compose config -q` を流す。コミット: `feat(api): AI の今日の残り件数を返す` と `docs: AI の 1 日の上限を書く`

### Task 4: 画面に残りを出す

**Files:** Create `frontend/src/app/ai-daily-quota.ts` と spec。Modify `api-ai.ts`、`project-ai-chat.ts/.html`、`project-ai-chat-copy.ts`、`project-ai-todo.ts` と各 spec、`AICredits` を作っている spec の偽物。

**Produces:**

```ts
// api-ai.ts
export type AIDailyQuota = { limit: number; used: number; remaining: number };
export type AIDaily = { resetAt: string; chat: AIDailyQuota | null; format: AIDailyQuota | null };
// AICredits に daily?: AIDaily | null（前の版の応答には無いので任意）
// ai-daily-quota.ts
export type AIDailyKind = 'chat' | 'format';
export function isDailyQuotaUsedUp(daily: AIDaily | null | undefined, kind: AIDailyKind): boolean;
export function dailyQuotaMessage(daily: AIDaily | null | undefined, kind: AIDailyKind): string; // 出さないときは ''
export function isDailyLimitError(err: unknown): boolean; // status 429 かつ error.code === 'ai_daily_limit'
```

- [ ] 失敗するテスト: 設計書の 4 つの文、`null` と `undefined` で空、`Intl.DateTimeFormat` に `timeZone: 'Asia/Tokyo'` を渡していること（`resetAt` を UTC の表記で渡しても同じ文になる）。
- [ ] 失敗するテスト（チャット）: 残りが入力欄の上に出て `aria-describedby` で結ばれる。「Todoアイテムの作成」で `format` に変わり、0 件なら今の校正の文が消える。`daily` が無い・読み込みの失敗では出ず、送れる。0 件でも送信の要求が飛ぶ。残りの要素に `role` と `aria-live` が無い。
- [ ] 失敗するテスト（読み直し）: 送信の成功と失敗の後に `getAICredits` を呼び直す。返るまで表示が残り、入力欄は無効にならず、待っている送信が続けて送られる。読み直しの失敗では前の値が残る。最初の読み込みを読み直しが追い越しても、`creditsLoading` が残らない。Todo の作成の成功（画像だけのときも）と失敗の後も同じ。
- [ ] 失敗するテスト（Todo）: 校正が `ai_daily_limit` のときだけ「今日のAIでの校正の上限に達したため、原文でTodo #5 を作成しました。」と出す。`chat` が 0 件でも作れ、`format` が 0 件でも原文で作れる。
- [ ] 実装する。`loadCredits(scope)` を `loadCredits(scope, { keep: false })` にし、`keep` のときは `credits` と `creditsLoading` を先に変えず、失敗でも `credits` を消さない。成功と失敗のどちらでも `creditsLoading` を false にする。`createChatTodo` と `createChatTodoWithImages` の結果に `proofreadLimited: boolean` を足す。送信と Todo の作成の後は、どれも `keep: true` で呼ぶ。`getAICredits` の偽物が 2 回分しか値を返さない既存のテスト（`clears blocked state when credits request fails after success`）には、既定の値を足す。読み直しで共有のトークンの上限に達したと分かると、待っている送信は画面で取り消される。今もサーバーが断って文は残らないので、結果は変わらない。
- [ ] コミット: `feat(frontend): AI の今日の残り件数を表示する`

### Task 5: 断られた文を戻す

**Files:** Create `frontend/src/app/project-ai-chat-restore.ts` と spec。Modify `project-ai-chat.ts` と spec。

**Produces:**

```ts
export type RefusedSend = { text: string; replaceFrom: number | null; images: readonly PendingChatImage[] };
export type RestoredCompose = { draft: string; images: PendingChatImage[]; dropped: PendingChatImage[]; editingFrom: number | null };
/** sends は送った順。current は今の入力欄。 */
export function restoreRefusedSends(
  sends: readonly RefusedSend[],
  current: { draft: string; images: readonly PendingChatImage[] },
  maxImages: number,
): RestoredCompose;
```

- [ ] 失敗するテスト（純粋な関数）: 文は送った順、打ちかけの文はその後。空の文は改行を増やさない。画像は先頭から `maxImages` 個で、残りが `dropped`。編集の再送信が 1 件だけで、文も画像も無ければ `editingFrom` が残る。ほかと混ざれば null。
- [ ] 失敗するテスト（アップロード中）: 編集の再送信が断られたら新しいメッセージとして戻る。アップロードの案内が、断られた理由を消さない。
- [ ] 失敗するテスト（チャット）: `ai_daily_limit` で文、待ちの文、画像が戻り、待ちの要求が飛ばず、`queuedCount` が 0、エラーにサーバーの文が出る。画像が多いと「添付は4件までのため、1件を外しました。」を足す。戻した画像の `previewUrl` は解放されず、外した画像は解放される。戻した画像をもう一度送れる。アップロードの途中で断られても、添付が 4 件を超えない。ほかの失敗（502、`ai_busy`、`ai_rate_limit`）では今までどおり戻さず、待ちも続く。
- [ ] 実装する。`onError` で `stillCurrent` を確かめた後、`isDailyLimitError(err)` で表示中の会話が送った先なら、`restorePreStreamMessages` → `onSendFailed`（送信中を解き、サーバーの文を出す）→ `restoreRefused(job)` の順に呼ぶ。`releaseJobPreviews` と `drainSendQueue` は呼ばない。`attachImagesAfterPrepare` の `onUploaded` は、すでに 4 件あれば足さず、外したことを出す。`restoreRefused` は待ちを取り出して空にし（画像は解放しない）、`draft`・`pendingImages`・`editingFromMessageId` を差し替え、`dropped` だけを解放する。
- [ ] コミット: `feat(frontend): 1 日の上限で断られた文を入力欄に戻す`

### Task 6: 全体の確認

- [ ] Go（普通と MySQL）、フロントエンド（テスト、型、ビルド、整形）、MCP のテストを並べて流す。
- [ ] 使い捨ての MySQL とサーバー、偽の Anthropic で、ブラウザから確かめる: 残りが減る、使い切ると断られて文が残る、校正が原文になる、管理者には出ない、狭い幅で崩れない。
