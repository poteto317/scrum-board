# AI の全体の使用量と、コマンドのテンプレートの見える範囲（#409）実装プラン

**Goal:** AI の全体の使用量を管理者だけに、共通のコマンドのテンプレートを管理者と「管理者が作ったプロジェクトの参加者」だけに見せる。

**設計書:** `docs/superpowers/specs/2026-12-25-card409-visibility-design.md`

**守ること:** テーブルと応答の形は変えない（中身を空か既定の値にする）。お試しの答えは今のまま。コミットは commit-ja の手順まで行わない。確認は Go のテスト、`-race` なしの全件、MySQL の結合テスト、フロントエンドの全件、`openapi` の検査。

## Task 1: AI の使用量（サーバー）

- 変更: `backend/internal/kanban/ai_chat_handler.go`（`getAIUsage` の `requireUser` を `requireAdmin` にする）、`ai_credits_handler.go`、`trial_gate.go`、`ai_credits_visibility.go`（新規。隠す関数を置く）
- テスト: `ai_credits_handler_test.go`、`ai_chat_handler_test.go`（一般の利用者の期待を 200 から 403 へ）、`trial_gate_test.go`、`route_access_test.go`（`GET /api/ai/usage` を `routeAdmin` へ移す）

```go
// ai_credits_handler.go の replyAICredits
if u, ok := CurrentUser(r.Context()); !ok || u.Role != RoleAdmin {
	view = hideWorkspaceUsage(view)
}

// ai_credits_visibility.go
// hideWorkspaceUsage hides what the whole workspace used, except that nothing is left. Only admins see it.
func hideWorkspaceUsage(v AICreditsView) AICreditsView { /* trialAICredits の中身を移す */ }
```

- `TestTrialSeesNothingOfTheWorkspace` は、一般の利用者に全体の値が見えることを前提にしている。見えない形に直す。
- [ ] テストを先に書く: 上限なし・残りあり・使い切った、の 3 つを管理者と一般の利用者で比べる。一般の利用者の `GET /api/ai/usage` は 403。
- [ ] 失敗を確かめ、実装し、通す。

## Task 2: テンプレート（サーバー）

- 新規: `command_template_access.go`、`command_template_access_test.go`
- 変更: `model.go`（`Repository` に 1 つ追加）、`command_template_handler.go`、`card_command_template_handler.go`、`limits_memory_test.go`（メモリー版。`m.projects` に在り、`memberCreatedProject` でないプロジェクトの参加者か）

```go
// UserInAdminProject answers whether the user is a member of a project of an admin.
func (r MySQLRepository) UserInAdminProject(ctx context.Context, userID int64) (bool, error) {
	var sees bool
	err := r.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM project_members m JOIN projects p ON p.id = m.project_id
WHERE m.user_id = ? AND NOT `+memberCreatedProjectSQL+`)`, userID).Scan(&sees)
	return sees, err
}

// seesCommandTemplates answers whether the caller may see the command templates, which admins wrote for
// their team: admins, and the members of their projects.
func (h handler) seesCommandTemplates(r *http.Request) (bool, error) {
	u, ok := CurrentUser(r.Context())
	switch {
	case !ok || callerOnTrial(r):
		return false, nil
	case u.Role == RoleAdmin:
		return true, nil
	}
	return h.repo.UserInAdminProject(r.Context(), u.ID)
}
```

テンプレートを返す 2 つの GET は、`callerOnTrial(r)` の分岐を次に置き換える（アイテムの分は `requireView` の後）。`GET /api/command-template-defaults` は形が違うので、同じ分岐で `map[string][]int64{"templateIds": {}}` を返す。

```go
if sees, err := h.seesCommandTemplates(r); err != nil {
	fail(w, err)
	return
} else if !sees {
	reply(w, 200, map[string][]CommandTemplate{"templates": {}})
	return
}
```

`PUT /api/items/by-number/{number}/command-templates` は、`requireActiveEdit` の後、本文を読む前に確かめ、見られない人に `reply(w, 403, map[string]string{"message": msgForbidden})` を返す。

- [ ] テストを先に書く。`eachLimitsWorld`（参加者を空から始め、メモリーと MySQL の両方で動く）に乗せる。人の種類は、どこにも参加していない管理者・管理者のプロジェクトの参加者・管理者のプロジェクトと自分のプロジェクトの両方にいる人・作成者の記録が無いプロジェクトの参加者・自分のプロジェクトだけ・管理者以外に招待された人・参加者から外れた人・お試し。4 つの API の答えを表で確かめる。見られない人の PUT の後に、管理者から見た選択が残ること。DB の失敗は 500 で、テンプレートを出さないこと。利用者全体の API キーは持ち主と同じ。
- [ ] 同じ表で、管理者の降格・登録した人の昇格・プロジェクトの削除の後も確かめる。
- [ ] 管理者以外のプロジェクトに、見られる人と見られない人の両方を入れ、同じアイテムの GET と PUT を比べる（人で決め、アイテムの場所では決めない）。
- [ ] 見られない人が作ったアイテムに初期の組が写り、管理者のプロジェクトに参加した後に見えること。
- [ ] 失敗を確かめ、実装し、通す。

## Task 3: 設定とチャット（画面）

- 変更: `ai-daily-quota.ts`、`ai-unavailable-copy.ts`、`ai-credits-settings-copy.ts`、`settings.ts`、`settings.html`、`project-ai-chat.ts`、`project-ai-chat.html`、`project-ai-chat-rules.ts` と、それぞれの spec

```ts
// ai-daily-quota.ts。label は 2 つの関数で KIND_LABELS を使う
/** 設定に並べる、今日の残り。校正が使えないときは、校正の行を出さない */
export function dailyQuotaSummary(credits: Pick<AICredits, 'daily' | 'formatConfigured'>): string[] {
  const kinds: AIDailyKind[] = credits.formatConfigured === false ? ['chat'] : ['chat', 'format'];
  return kinds.map(
    (kind) => dailyQuotaMessage(credits.daily, kind) || `${KIND_LABELS[kind]}: 1日の上限なし`,
  );
}

// project-ai-chat-rules.ts
export function blockedReasonMessage(reason: BlockedReason | null, isAdmin: boolean): string {
  if (reason === 'unconfigured') return AI_UNCONFIGURED_MESSAGE;
  if (reason === 'exhausted') return isAdmin ? AI_EXHAUSTED_MESSAGE : AI_EXHAUSTED_MEMBER_MESSAGE;
  return '';
}
```

- `AI_CREDITS_EXHAUSTED_MEMBER` は、チャットでも使うので `ai-unavailable-copy.ts` へ移し、`AI_EXHAUSTED_MEMBER_MESSAGE` にする。文は変えない。
- `settings.ts` の `reload()` は、管理者のときだけ `reloadUsage()` を呼ぶ。`ownDaily = computed(() => 使えない理由があるか credits が null なら [] 、ほかは dailyQuotaSummary(credits))`。
- `settings.html`: 「AI 利用状況」の section は `@if (isAdmin)` で囲む。「AIクレジット」の表と注意書きは、今ある `@if (isAdmin)`（上限の変更）の中へ移し、`@else` で `ownDaily()` を `<ul class="own-daily">` に並べる（空なら出さない）。見出しは、管理者に「AIクレジット」、ほかの人に「AI の残り」。冒頭の説明は、ほかの人に「API キーの管理、パスワードの変更、今日の AI の残りの確認ができます。」
- `project-ai-chat.ts` に `readonly isAdmin = computed(() => this.auth.user()?.role === 'admin')` を足し、`blockedMessage` とテンプレート（「設定を開く」）で使う。
- 直す既存のテスト: `project-ai-chat.spec.ts` の unconfigured と exhausted（`setup` で役割を選べるようにする）、`settings.spec.ts` の `usage` を読む前提のもの（`isAdmin: true`）。
- [ ] テストを先に書く（設計書の「テスト」の画面の項目）。全体の値を期待している今のテストは、`isAdmin: true` にする。

## Task 4: アイテム詳細とメニュー（画面）

- 変更: `item-detail.ts`、`item-detail.html`、`command-template.ts` と、`item-detail.spec.ts`、`item-detail-move.spec.ts`、`command-template.spec.ts`

```ts
/** 共通のコマンドを出すか。見られない人には空の一覧が返る。読み込みの失敗は、空と区別して伝える */
readonly showCommands = computed(
  () =>
    this.canAdministerCommandTemplates() ||
    this.commands.templates().length > 0 ||
    this.commands.listError() !== '',
);
```

- 「コマンド」と「コマンド一覧」のボタン、「このアイテムで出すコマンド」の欄を `@if (showCommands())` で囲む。`trial` は使わなくなるので消す。
- 欄の中に `commands.listError()` を出す。`@empty` の文は管理者のときだけなので、「カタログが空です。「コマンドを管理」から追加できます。」だけにし、失敗のときは出さない。
- `COMMAND_ITEM_MENU_EMPTY` は「このアイテムにコマンドがありません。」にする。
- [ ] テストを先に書く: 管理者と空の一覧、一般の利用者と空の一覧、一般の利用者と 1 件（選択 0 件）、一般の利用者と読み込みの失敗。それぞれで 3 つの要素（2 つのボタンと欄）を個別に確かめ、失敗の文は `.card-commands-picker` の中で確かめる。`item-detail-move.spec.ts` のお試しのテストは、一般の利用者と空の一覧に置き換える。

## Task 5: 文書

- `README.md`: 会員登録の節の「全員に見えるもの」を消し、上の決まりの一覧に「AI の全体の使用量は管理者だけ」「テンプレートは管理者と、管理者が作ったプロジェクトの参加者だけ」を足す。見えなくなる今の利用者を調べる SQL と対処を書く。お試しの項目は変えない。

```sql
SELECT u.id, u.login_name, u.display_name FROM users u
WHERE u.role <> 'admin' AND u.disabled = 0
  AND NOT EXISTS (SELECT 1 FROM user_signups s WHERE s.user_id = u.id)
  AND NOT EXISTS (SELECT 1 FROM trial_users t WHERE t.user_id = u.id)
  AND NOT EXISTS (
    SELECT 1 FROM project_members m JOIN projects p ON p.id = m.project_id
    LEFT JOIN users creator ON creator.id = p.created_by_user_id
    WHERE m.user_id = u.id AND (creator.id IS NULL OR creator.role = 'admin'));
```

- `docs/api.md`、`docs/openapi.yaml`（`usage` の 403 と説明、テンプレートの GET の説明、PUT の 403、`credits` の説明）、`docs/verification.md`（空のメニューの文と、見える範囲の節）、`docs/ai-ops-limits.md`（残りを見られる場所）。

## Task 6: 全体の確認

- [ ] Go 全件、MySQL の結合テスト、フロントエンド全件とビルド、`go vet`、文書の検査。
- [ ] 主な条件を壊して、テストが落ちることを確かめる（役割の判定、`NOT`、参加者の条件、PUT の 403、使い切りの表示、`showCommands` の 3 つの条件、3 つの要素の `@if`）。
