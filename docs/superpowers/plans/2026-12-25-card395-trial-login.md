# #395 テストログイン（お試し） Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 登録せずに、見本のデータが入った自分専用の環境を 24 時間試せるようにする（設定するまで無効）。

**Architecture:** `trial_users` に載った一般利用者を一時アカウントとする。認証で読む `User` に `Trial` を持たせ、認証の後の 1 か所（`trialGate`）で、使えない経路と書き込みの数を断る。管理者からは `projectAccess` の「除くもの」で隠す。見本は今あるリポジトリの処理で作り、掃除は専用の処理で消す。

**Tech Stack:** Go、MySQL 8、Angular + Vitest、nginx、bash。依存は足さない。

## Global Constraints

- 仕様は `docs/superpowers/specs/2026-12-25-card395-trial-login-design.md`。文と code は、仕様の値をそのまま使う。
- 24 時間、同じ接続元 5 回、全体 50 回（1〜1000）、書き込み 500 回、AI 3 回、開始の処理の期限 20 秒、開始時の掃除 3 件。
- お試しでない人の動きは変えない。
- 先に失敗するテストを書く。コミットは最後にまとめて分ける。

## 型と名前

```go
// trial_env.go
type TrialConfig struct { Enabled bool; PerDay int }
func ParseTrialConfig(getenv func(string) string) TrialConfig
func WithTrial(cfg TrialConfig) Option

// trial_user.go
type Trial struct { StartedAt, EndsAt time.Time }      // User.Trial *Trial（JSON には出さない）
type TrialQuota struct { PerNetwork, PerDay int }
ErrTrialNetworkLimit, ErrTrialDailyLimit, ErrTrialBusy, ErrTrialWriteLimit

// Repository に足す
StartTrial(ctx, ipBucket string, quota TrialQuota, now time.Time) (User, error)
CountTrialWrite(ctx, userID int64) error               // 500 回を超えたら ErrTrialWriteLimit
PurgeTrials(ctx, endedBy *time.Time, max int) (int64, error) // nil は全部、max 0 は数の制限なし

// trial_sample.go
func createTrialSample(ctx context.Context, repo Repository, user User, now time.Time) error
```

### Task 1: 設定、表、一時アカウント

**Files:** Create `trial_env.go`、`trial_user.go`、`trial_users_migrate.go` と各テスト（`backend/internal/kanban/`）。Modify `user.go`（`User.Trial`、`UserBySessionID`、`ListUsers`、`UserPublic.TrialEndsAt`）、`model.go`、`handler.go`、`public_config.go`、`users_memory_test.go`、`cmd/server/migrations.go`、`wiring.go` と各テスト、`database/init/001_schema.sql`。

- [ ] `ParseTrialConfig` の表のテスト（`TestParseSignUpConfig` と同じ行。範囲は 1〜1000、既定 50）。Firebase を設定しても有効なままであることを `wiring_test.go` で確かめる。`true` 以外を無効にする読み方は、`ParseSignUpConfig` と 1 つの関数（`parseOptIn(getenv, key string) bool`）にまとめる。
- [ ] 実 MySQL のテスト: 5 回目まで成功し 6 回目が `ErrTrialNetworkLimit`、全体の上限、24 時間ちょうどの境目、同時に 10 件始めても上限を超えない、古い `ip_bucket` が空になる、`password_hash` が `!` でログインできない。
- [ ] `StartTrial` を `SignUpUser` と同じ形で書く。ロックの名前は `scrum_board_trial`。ログイン名は `crypto/rand` の 8 バイトを 16 進にして `trial-` に続ける。`SignUpUser` と共通の「名前付きロックを取った接続でトランザクションを始める」部分は、`withNamedLockTx(ctx, db, name, wait, busyErr, func(tx) error) error` に取り出して両方で使う。
- [ ] `UserBySessionID` は `LEFT JOIN trial_users` で `created_at` と `expires_at` を読み、`expires_at <= now` なら `ErrUnauthorized`。ほかの利用者の読み方（`scanUser`）は変えない。
- [ ] `UserPublic.TrialEndsAt string json:"trialEndsAt,omitempty"`（RFC 3339、UTC）。`me` と開始の応答に入る。
- [ ] `ListUsers` は `NOT EXISTS (SELECT 1 FROM trial_users t WHERE t.user_id = users.id)`。呼び出し元が管理者の一覧だけであることを確かめ、ほかにあれば分ける。

- [ ] `StartTrial` の戻り値に `Trial` を詰める。期限は実 MySQL で確かめる: 1 マイクロ秒前は成功して `Trial` が入り、ちょうどで `ErrUnauthorized`。普通の利用者は `Trial == nil`。同時の開始は「ちょうど 5 件成功」を見る。
- [ ] `mysql_test.go` の、消す表の一覧に、`trial_users` を `users` より前に足す。
- [ ] メモリーのリポジトリ（`handler_test.go`、`users_memory_test.go`）: `StartTrial` で参加者の表を作り（`nil` の間は全員が全部に参加している扱いのため）、`CreateProject` で既定の 5 列を作り、`withProjectAccess` で管理者の「除くもの」を入れる。
- [ ] `GET /api/public-config`: 有効なら `trial: true`、無効ならキーが無い。`GET /api/users`: 管理者に出ず、お試しの人自身には本人が出る。

### Task 2: 管理者から隠す、巻き込まない

**Files:** Modify `project_access.go`、`project_member_repo.go`、`ai_project_search.go`、`user.go`（`UpdateUser`）と各テスト。

- [ ] `projectAccess` に `except map[int64]struct{}` を足す。`allows` は `all` のとき `except` に無いもの、`key()` は `except` があれば `"all-" + 並べた番号`。表形式のテスト: 全部、除くものあり、一部だけ、0 と負の番号。
- [ ] `User` に `trialProjects map[int64]struct{}` を足す。`User.projects()` は管理者のとき `projectAccess{all: true, except: u.hidden}`。`withProjectAccess` は、管理者のとき参加の代わりに `SELECT p.id FROM projects p JOIN trial_users t ON t.user_id = p.created_by_user_id` を読む。
- [ ] `itemSearchViewSQL` は、`all` で `except` があるとき `c.project_id NOT IN (…) AND` を付ける。CanView と突き合わせる今の実 MySQL のテストに、除くものがある管理者の行を足す。
- [ ] 実 MySQL + ハンドラーのテスト: お試しを 1 つ始めた後、管理者の `GET /api/projects`、`/api/board/meta`、`/api/todo-count`、`/api/item-titles`、`POST /api/item-search`、`GET /api/labels`、AI の横断検索、番号での取得、並べ替えに、お試しのものが出ない・触れない。セッションと API キーの両方。始める前と後で、これらの応答が同じであることを比べる。同じ要求をお試しの人が出すと 1 件以上当たることも確かめる（検索語が当たっていないだけ、を防ぐ）。
- [ ] `AddProjectMember` は、足す相手が `trial_users` にいれば `ErrNotFound`。`UpdateUser` は、対象がいれば `ErrNotFound`。どちらも、いない人と同じ状態と本文になることを確かめる。
- [ ] `assertProjectDeletable` の「最後の 1 件は消せない」は、消した後に、お試しの人が作ったものを除いて 1 件以上残るかで見る。管理者に見えるものが 1 件のとき、お試しがいても断る。お試しの人は、自分のものを消せる。
- [ ] お試しを 2 人始め、互いのプロジェクト、アイテム、検索、利用者の一覧が見えないこと（実 MySQL）。
- [ ] `except` が空の管理者は、`key()` が `"all"` のまま、SQL に `NOT IN` が付かないこと。

### Task 3: 使えない経路と、中身を変える経路

**Files:** Create `trial_gate.go`、`trial_gate_test.go`。Modify `auth_middleware.go`（`withSessionAuth` の成功した所）、`handler.go`、`item_acl_handler.go`、`link_preview_handler.go`、`command_template_handler.go`、`card_command_template_handler.go`、`ai_credits_handler.go`、`ai_daily_limit.go`。

- [ ] `trialGate(w, r, user) bool`: お試しでなければ通す。無効なら 401（`msgLoginRequired`）。`trialForbiddenRoutes` に当たれば 403 `trial_forbidden`。`GET` `HEAD` と `trialUncountedRoutes` 以外は `CountTrialWrite` を呼び、超えたら 429 `trial_write_limit`。経路の照合は `revision_bump.go` の `newPatternMatcher` を使う。Cookie と API キーの両方の成功の所で呼ぶ。`requireCookieUser` は認証の後にだけ呼ばれることを確かめる。
- [ ] テスト: 許す経路の一覧をテストに書き、`routeSelf`・`routeShared`・`routeProject` の全経路が、許す・断るのちょうど一方に入ること。断る経路は全件 403 で、リポジトリに書かれない。
- [ ] 断る経路と、数えない経路の一覧は、仕様の表からテストに文字列で書き、実装の一覧と完全に一致させる。許す経路の全件が `trial_forbidden` にならないこと、数えない経路以外の書き込みの全件で `writes` が 1 増えること。
- [ ] 無効にすると、途中のお試しは読む経路でも 401。
- [ ] 外部アカウントの連携の callback（`oauth_login.go`）は `sessionExempt` でゲートを通らず、state の Cookie は自分で作れる。お試しの人なら、提供元を呼ぶ前と `linkAccount` の両方で失敗にする。GitHub・Apple・X のそれぞれで、連携されず、提供元への通信が 0 回であることを確かめる。
- [ ] 500 回目は通り 501 回目は 429。実 MySQL で、490 回から 20 件同時に送り、ちょうど 10 件が成功して 500 になる。数えない経路は数が増えない。
- [ ] `h.prTitles(ctx)` と `h.linkPreviews(ctx)` を作り、お試しなら `nil` を返す。`h.prTitleResolver` と `h.linkPreviewResolver` を直接使う所を無くす。数える偽の HTTP の接続先で、アイテムの取得 2 種、公開範囲の変更、PR のタイトル、リンクの 5 経路で通信が 0 回であること、普通の利用者では 5 経路それぞれで通信することを確かめる。取得の結果は覚えられるので、経路と利用者ごとに別の URL を使う。
- [ ] テンプレートの一覧 3 つは、お試しなら空の配列。`replyAICredits` は、お試しなら `trialAICredits(view)` を通す（仕様の値。使い切りは `remainingTokens: 0`、`unlimited: false`）。テストでは、共通のテンプレート、初期のテンプレート、0 でない使用量と上限を用意しておく。
- [ ] AI: `func (h handler) aiAllowance(u User, kind AIDailyKind, now time.Time) (countAs AIDailyKind, day string, limit int)` にまとめる。お試しは `("trial", tokyoDay(StartedAt), 3)`、ほかは今の値。予約、取り消し、残りの表示、断る文がすべてこれを使う。テスト: chat 2 回と format 1 回で 4 回目が 429、日本時間 23 時に始めて 2 時間進めても戻らず表示も 0、翌日に予約してモデルを呼ばずに断られたら 1 回戻る、`AI_*_DAILY_LIMIT=0` でも 3、普通の利用者は今のまま。

### Task 4: 見本と、始める API

**Files:** Create `trial_sample.go`、`trial_handler.go` と各テスト。Modify `auth_handler.go`（登録）、`auth_middleware.go`（`sessionExempt`）、`revision_bump.go`、`security_audit.go`、`route_access_test.go`、`testdata/routes.golden.txt`、`cmd/server/wiring.go`。

- [ ] 見本のデータのテスト: 12 件、5 列すべてにある、題 200 文字以内、説明 10000 文字以内、`http` を含まない、ラベル名の重複が無い、対応者は空か「お試し」。最初の題、お気に入り、期限、対応者のあるものが 1 件以上、説明に見出し・チェックリスト・箇条書きがある。
- [ ] `createTrialSample`: `withUser(ctx, user)` で `CreateProject` → `user.memberOf` を作ったプロジェクトだけにして `withUser` をやり直す → 列を名前で引く → ラベル → アイテム（`CreatedByUserID` を入れる）→ 期限（`UpdateItem`）→ コメント → スプリント（作る、アイテムを入れる、始める）→ 定期ルール（`Enabled` は偽）。お気に入りと対応者は、アイテムを作るときに入れる。
- [ ] 実 MySQL で作った結果: アイテム 12 件、コメント 3 件、ラベル 4 つ、進行中のスプリントに 6 件、定期ルールは `enabled = 0`。
- [ ] `startTrial` ハンドラー: 仕様の順。`h.trials.begin(network)` で接続元ごとに 1 件。`context.WithTimeout(context.WithoutCancel(r.Context()), 20*time.Second)` で開始と見本を作る。成功は `issueSessionAndReply(…, "trial", now, 201)`。
- [ ] テスト: 無効 403、成功 201（Cookie、`trialEndsAt`、見本が読める）、`{}` 以外の項目は 400、各上限の code と文、要求の context を取り消しても 1 回に数える、見本の失敗は 500 で Cookie なし・数に入る、同時の 2 件目は 503、revision が進まない、別の Origin は断る、監査のログ。

### Task 5: 掃除

**Files:** Create `trial_purge.go`、`trial_purge_integration_test.go`、`scripts/ensure-trials-purge-scheduler.sh`。Modify `trial_handler.go`、`auth_middleware.go`、`revision_bump.go`、`project.go`、`README.md`。

- [ ] 実 MySQL のテストを先に書く。お試し 2 人（期限切れと期限内）と普通の利用者に、仕様の「テスト」にある全種類のデータを入れる。掃除の後、`information_schema.columns` から `project_id`・`user_id`・`item_id`・`created_by_user_id`・`node_id` の列を持つ全表を調べ、期限切れの人の番号が 0 行、ほかの 2 人の行数が前と同じであること。掃除の前に、調べる表のすべてに期限切れの人の行が 1 行以上あることも確かめる（入れられない表は、理由を付けて除く一覧に書く）。期限切れの人を、普通の利用者のプロジェクトの参加者に直接入れ、そのプロジェクトが残ることを見る。
- [ ] `DeleteProject` の、確認の後の削除を `deleteProjectRowsTx(ctx, tx, id)` に取り出す。掃除は、その前にアイテム（`DELETE FROM items WHERE project_id = ?`）と `sprint_weekly_rules` を消す。1 人 1 トランザクションで、最初に `lockColumnRows`、次に対象の行を `SELECT … FROM trial_users WHERE user_id = ? AND (期限) FOR UPDATE` で確かめ直してから消す。
- [ ] 途中の 1 人が失敗しても次へ進み、消した数と、まとめた誤り（`errors.Join`）を返す。無効のときは期限内も全部消える。開始のときは 3 件までで、失敗しても開始は成功する。掃除の API は、トークンも管理者のセッションも無ければ断る。この 5 つをテストする。
- [ ] `POST /api/trials/purge`: `requireJobRunnerAuth`。有効なら期限切れだけ、無効なら全部。`sessionExempt`、`revisionBumpExclusions`、`routeJob` に足す。
- [ ] スクリプトは `ensure-ai-chat-images-purge-scheduler.sh` を写し、名前 `scrum-board-trials-purge`、`10 * * * *`、経路だけを変える。

### Task 6: 画面

**Files:** Create `trial-banner.ts` `.html` `.css`、`trial-start.ts`（ログイン画面の部品）と各 spec、`trial-copy.ts`。Modify `auth.ts`、`auth-session.ts`、`api-auth.ts`、`api.ts`、`login.html` `login.ts`、`app.html` `app.ts`、`settings.*`、`users.ts`、`project-members.*`、`ai-daily-quota.ts`、`project-ai-chat-copy.ts`、添付の 5 か所。

- [ ] `UserPublic.trialEndsAt?: string`、`PublicConfig.trial?: boolean`、`Api.startTrial()`（`POST /api/auth/trial`、本文 `{}`）、`AuthSession.startTrial()`、`AuthSession.trial = computed(() => !!this.user()?.trialEndsAt)`。
- [ ] `app-trial-start`: ボタン、説明、いつも置いてある `role="status"`、誤りの `role="alert"`。`[(busy)]` で、ほかのログインと互いに押せなくする。成功は `projects.load()` などログインと同じ処理だが、行き先は `/` に固定する（`login-flow.ts` の `injectAfterLogin` に引数を足す）。`trial` が有効なときだけ出す。`/signup` には出さない。文の無い 429 は会員登録と同じ文。
- [ ] `app-trial-banner`: 文（日本時間）、「お試しを終える」、会員登録が有効なら「アカウントを作る」。確認の後に `auth.logout()` し、`/login` か `/signup` へ移る。帯は `<header>` の中に置き、ヘッダーと一緒に上に留まる。高さを `ResizeObserver` で測り、`--app-header-height` を「67px + 帯」にする。外れたら元に戻す。`67px` を直接書いている画面の CSS（backlog、archive、coverage、code-lines、perf、app）は、変数に替える。確認を取り消したらログアウトしないこともテストする。
- [ ] 期限: `trialEndsAt` までの時計と `visibilitychange` で確かめ、過ぎたら `/me` を読み直し、401 のときだけ `NAVIGATE_OUT('/login?trial=ended')`。端末の時計が進んでいて 200 が返る間は移らず、1 分ごとに確かめ直す（すぐ移ると、ログイン画面がボードへ戻し、移動を繰り返す）。ログイン画面は `trial=ended` で「お試しの期限が切れました。」。偽の時計で、直前は移らず、過ぎて 401 なら 1 回だけ移り、200 なら移らないことを確かめる。
- [ ] 設定画面: 仕様の欄を隠し、読み込みの要求も出さない。ログアウト 2 つは残し、お試し中は確認を出す。ユーザー画面のログアウトも同じ。
- [ ] 添付: 5 か所でボタンを出さず、ドラッグと貼り付けのファイルは送らずに「お試しでは、ファイルを添付できません。」。文字の貼り付けは今のまま。5 か所（コメントの編集を含む）で、送信が 0 回であることを確かめる。
- [ ] プロジェクトの参加者の画面では、追加の欄を出さない。設定画面の冒頭の文を合わせる。
- [ ] AI の残りの文と、作成後の通知の文を、分ける。残りの文は `resetAt` が空か、通知の文は `auth.trial()` で決める（残りを読む前でも正しく出すため）。
- [ ] お試しでない利用者の今の spec が、変更なしで通ること。

### Task 7: 配備と文書

**Files:** `deploy/nginx.conf`、`scripts/deploy-gcp.sh`、`scripts/check-*.sh`、`compose.yaml`、`.env.example`、`docs/openapi.yaml`、`docs/api.md`、`README.md`、`SECURITY.md`、`scripts/check-openapi-routes.py`。

- [ ] 検査を先に広げて失敗を確認する（nginx の枠 `api_trial`、`TRIAL_ENABLED` と `TRIAL_DAILY_LIMIT` が環境変数のファイルに書かれること）。
- [ ] nginx の検査に、`api_trial` の速さ、`limit_req`、`X-Real-IP` を渡していることを足す（渡さないと、全員が同じ接続元に数えられる）。
- [ ] `scripts/check-scheduler-token-strength.sh` の対象に、掃除のスクリプトを足す。`scripts/check-openapi-routes.py` の除外の一覧に 2 経路を足す。
- [ ] ほかに直す所: `scripts/deploy-gcp.sh` の冒頭の説明と末尾の案内（ジョブ）、`.env.example` のジョブの説明、`SECURITY.md` のジョブの数と監査の表、`docs/api.md` と `docs/openapi.yaml` のジョブの数、`resetAt` に空があること、`trialEndsAt`、`trial`、`docs/ai-ops-limits.md`、`README.md` のジョブの一覧・環境変数と API の表。復元の手順は `DROP TABLE` のコマンドにも `trial_users` を足す（残ると、番号の重なった本物の利用者が掃除の対象になる）。
- [ ] README に「お試し」の節: 有効にする手順（掃除のジョブを必ず作る）、使えない機能、公開する前に決めること、止め方、戻し方、調べる SQL 3 つ、復元で消す表。`SECURITY.md` に、名乗らない人が使える経路と守り。

### Task 8: 全体の確認

- [ ] Go の全件（MySQL あり・なし）、画面の全件、`ng build`、`scripts/check-*.sh`、`python3 scripts/check-openapi-routes.py`、`nginx -t`。
- [ ] 守りを 1 か所ずつ壊し、テストが失敗することを確かめる（期限、無効時の 401、断る経路、書き込みの数、除くもの、SQL の `NOT IN`、AI の日付、外部への通信、掃除の対象の条件）。
- [ ] 使い捨ての環境のブラウザーで、始める、編集、使えない機能、終える、期限切れ、幅 320px、管理者の一覧に出ないことを通す。
