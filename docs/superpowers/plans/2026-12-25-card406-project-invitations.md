# #406 参加者の招待と承認 Implementation Plan

> **For agentic workers:** 1 つのセッションで順に進める。コミットは最後の工程でまとめて分ける。

**Goal:** 作成者がログイン名で招待し、相手が承認すると参加者になる。招待した人には、相手が居るかを見せない。

**Architecture:** 表 `project_invitations` を足す。招待の作成・承認・断り・取り消しは `project_invitation_repo.go` に、HTTP は `project_invitation_handler.go` に置く。参加者を増減する 2 つの関数は、招待も消す。画面は、届いた招待を 1 つのサービスが持ち、ヘッダーの下の知らせとプロジェクト画面が読む。

**Tech Stack:** Go 1.26、MySQL 8.4、Angular 22、Vitest

## 実装中に変えた点

下の手順より、設計書と実装を正とする。

- 招待し直したときの更新から `AND declined_at IS NULL` を、招待を消す文から `i.user_id = u.id OR` を外した。どちらも結果に差が出ない（ログイン名は変わらない）。
- 利用者が替わったときの読み直しは、`App` ではなく `ProjectInvitations` のコンストラクターに置いた。プロジェクト画面を開いたときの読み込みは `ReceivedInvitations` が行う。古い応答は、世代の番号ではなく `takeUntil` で捨てる。
- 招待中の一覧と招待の欄は `sent-invitations.ts` に分けた。ほかに `header-band.ts`（お試しの帯と共通の、ヘッダーの下の帯）、`repeated-press.ts`、`tokyo-time.ts` を足した。

## Global Constraints

- 設計書: `docs/superpowers/specs/2026-12-25-card406-project-invitations-design.md`。文言は設計書のとおり。
- 期限 14 日、1 プロジェクト 20 件、招待と追加を合わせて 1 人 1 時間に 30 回（今ある `memberAdds`）。
- 招待した人への応答に、相手が居るかで変わるものを入れない。
- ロックの順: プロジェクト（必ず `FOR UPDATE`）→ 招待 → 参加者。
- 先にテストを書き、落ちることを見てから実装する。

---

### Task 1: 表とリポジトリ

**Files:** Create `backend/internal/kanban/project_invitation.go`（型と定数）、`project_invitation_migrate.go`、`project_invitation_repo.go`、`project_invitation_repo_test.go`。Modify `model.go`、`project_member_repo.go`、`cmd/server/migrations.go`＋test、`database/init/001_schema.sql`、偽のリポジトリ（`handler_test.go`）、`mysql_test.go`（テスト用の DB の準備。`users`・`projects` より前）、`users_migrate_test.go`・`project_integration_test.go`（`users`・`projects` を落とす前に新しい表を落とす）、`trial_purge_integration_test.go`（`addEverything` に行を足す）。

```go
const (
	invitationTTL         = 14 * 24 * time.Hour
	maxProjectInvitations = 20
)

// ProjectInvitation is an invitation as those who manage the project see it. It must not tell whether
// anyone has the login name.
type ProjectInvitation struct {
	ID        int64     `json:"id"`
	LoginName string    `json:"loginName"` // as it was typed
	ExpiresAt time.Time `json:"expiresAt"`
	userID    int64     // 0 when nobody had the name; for the audit log only
}

// ReceivedInvitation is an invitation as the invited person sees it.
type ReceivedInvitation struct {
	ID          int64     `json:"id"`
	ProjectName string    `json:"projectName"`
	InvitedBy   Inviter   `json:"invitedBy"` // loginName, displayName
	ExpiresAt   time.Time `json:"expiresAt"`
}

// Repository
InviteToProject(ctx, projectID, inviterID int64, loginName string, now time.Time) (inv ProjectInvitation, created bool, err error) // ErrNotFound, ErrAlreadyMember, ErrInvitationLimit
ListProjectInvitations(ctx, projectID int64, now time.Time) ([]ProjectInvitation, error)
CancelProjectInvitation(ctx, projectID, id int64) error // ErrNotFound
ListReceivedInvitations(ctx, userID int64, now time.Time) ([]ReceivedInvitation, error)
AcceptInvitation(ctx, id, userID int64, now time.Time) (projectID int64, err error) // ErrNotFound
DeclineInvitation(ctx, id, userID int64, now time.Time) (projectID int64, err error) // ErrNotFound
```

**招待**（READ COMMITTED のトランザクション。居ても居なくても同じ文を同じ順に流す）:

1. `SELECT id FROM projects WHERE id=? FOR UPDATE`（無ければ `ErrNotFound`）
2. `SELECT EXISTS(SELECT 1 FROM project_members m JOIN users u ON u.id=m.user_id WHERE m.project_id=? AND u.login_name=?)` → `ErrAlreadyMember`
3. `DELETE FROM project_invitations WHERE project_id=? AND created_at <= ?`
4. 同じ名前の行があれば、断られていないときだけ結び付け直して、その行を返す。

   ```sql
   UPDATE project_invitations
      SET user_id = COALESCE(user_id, (SELECT u.id FROM users u WHERE u.login_name=? AND NOT <お試し>)), invited_by_user_id = ?
    WHERE id = ? AND declined_at IS NULL
   ```

5. `SELECT COUNT(*)` が 20 以上なら `ErrInvitationLimit`
6. `INSERT INTO project_invitations(project_id, login_name, user_id, invited_by_user_id, created_at) VALUES(?, ?, (SELECT …同じ副問い合わせ…), ?, ?)`

**受け取った側の条件**は 1 つの定数にし、一覧・承認・断りで使う:

```sql
FROM project_invitations i
JOIN projects p ON p.id = i.project_id
JOIN users inviter ON inviter.id = i.invited_by_user_id
WHERE i.user_id = ? AND i.declined_at IS NULL AND i.created_at > ?
  AND inviter.disabled = 0 AND (inviter.role = 'admin' OR p.created_by_user_id = inviter.id)
```

**承認と断り**: トランザクションの外で `SELECT project_id … WHERE id=? AND user_id=?` → `SELECT id FROM projects WHERE id=? FOR UPDATE` → 上の条件＋`i.id=?` を `FOR UPDATE OF i` で読む（無ければ `ErrNotFound`）。承認は `project_members` へ入れて（今の `ON DUPLICATE KEY UPDATE`）招待を消す。断りは `declined_at` を入れる。取り消しも同じくプロジェクトをロックしてから、`DELETE … WHERE id=? AND project_id=?`（招待し直しが読んだ行を、更新の前に消さない）。

**参加者の増減**: `AddProjectMember` と `RemoveProjectMember` は、参加者の行を書く前に次を流す。どちらもプロジェクトを `FOR UPDATE` で先に取る（`AddProjectMember` の今の `FOR SHARE` も替える）。`RemoveProjectMember` はトランザクションにする。参加者でなければ今までどおり `ErrNotFound` で、招待も消さない（戻す）。

```sql
DELETE i FROM project_invitations i JOIN users u ON u.id = ?
 WHERE i.project_id = ? AND (i.user_id = u.id OR i.login_name = u.login_name)
```

- [ ] 契約のテスト `checkProjectInvitations(t, repo)` を書き、偽と実 MySQL の両方で通す: 作成と、時刻を進めた 2 回目（`id` と期限が同じ）、招待し直すと招待者が替わる（A を無効にして管理者が招待し直すと出る）、期限が切れた後の招待し直し（断られた行でも、新しい `id` と期限で届く。切れた行は一覧に出ず、20 件に数えない）、大文字違い、参加者、20 件と取り消しで空く、断られた分も数える、居ない名前 → 登録 → 届かない → 招待し直すと届く、お試しは `user_id` なし、断った後の一覧（招待した側は同じ、相手は空、招待し直しても空）、期限の 1 マイクロ秒前と丁度、ほかの人の承認・断り、別のプロジェクトの ID での取り消し、招待者の無効・有効・降格、承認で参加者になり行が消える、既に参加者の承認、追加・外す・抜けるで消える（`user_id` なしの行も）。
- [ ] 実 MySQL だけ: 移行を 2 回、`tableShape` が `001_schema.sql` と同じ、外部キー（利用者を消すと `user_id` が NULL、招待者を消すと行ごと消える）。
- [ ] 実 MySQL で同時: (a) 30 個の別々のプロジェクトで同時に招待（**招待の表が空の状態から**。行があると、分離レベルを戻しても落ちない）、(b) 同じプロジェクトで 30 人を同時に招待して 20 件、(c) 承認 × 別の人の追加と外す、(d) 同じ招待の承認 × 取り消し × 管理者の追加 × 外す × プロジェクトの削除を 20 回。どれも `ErrNotFound` のほかの失敗が無い。(a) は手順の分離レベルを既定に戻すと落ちることを一度見る（落ちなければ、設計書の理由を直す）。

### Task 2: HTTP

**Files:** Create `project_invitation_handler.go`＋test。Modify `project_member_handler.go`＋test、`handler.go`（経路）、`security_audit.go`、`testdata/routes.golden.txt`（`UPDATE_ROUTES_GOLDEN=1` で作り直す）、`trial_gate.go`＋test、`route_access_test.go`、`project_outsider_routes_test.go`、`project_outsider_integration_test.go`、`docs/openapi.yaml`、`scripts/check-openapi-routes.py`（要れば）。

- `GET|POST /api/projects/{id}/invitations`、`DELETE …/{invitationId}` は `requireProjectManager`（403 の文は今の `msgMemberManageForbidden`）。`routeProject` に分類する。
- `GET /api/invitations`、`POST /api/invitations/{id}/accept`、`…/decline` は `routeSelf`。
- 6 つとも `trialForbiddenRoutes` に足す。プロジェクトの API キーの許可には足さない。
- `POST …/invitations`: 本文を読む → 前後の空白を除く → 1〜80 文字で制御文字なし（400）→ `memberAdds.Try` → `InviteToProject`。201 か 200。`ErrAlreadyMember` は 409 `already_member`「既に参加者です。」、`ErrInvitationLimit` は 409 `invitation_limit`「招待中は 20 件までです。使わない招待を取り消してください。」。
- `POST …/members`: `requireProjectManager` の後に、管理者でなければ 403「参加者の追加は、招待に変わりました。画面を再読み込みしてください。」。参加していない人の 404 は変えない。
- [ ] 居る・居ない・お試し・無効の 4 人で、状態コード、ヘッダー、本文（id・名前・期限を除く）が同じ。
- [ ] 作成者でない参加者 403、外の人 404、お試し 403、プロジェクトのキー 403、30 回の後 429（追加と合わせて数える）、本文の未知の項目 400、空・81 文字・改行 400。
- [ ] 作成者の `POST …/members` が 403 で、参加者が増えない。今あるテストのうち作成者で追加していたものは、管理者で追加するか招待に替える。
- [ ] 409 の 2 つのコードと文、2 回目の 200、前後の空白の除去、承認・断りの 404（ほかの人あてと、無い ID で本文が同じ）、`GET /api/invitations` のキーが 4 つだけ、6 経路それぞれの断り。
- [ ] 監査の 4 つの行。入力した名前がログに出ない。

### Task 3: 画面

**Files:** Create `frontend/src/app/project-invitations.ts`（サービス）、`received-invitations.ts`（届いた招待の欄）、`invitation-notice.ts`（ヘッダーの下）、各 spec。Modify `api-board.ts`、`api.ts`、`models.ts`、`project-members.ts`＋spec、`projects.html/ts`＋spec、`app.html/ts`＋spec、`api-requests.spec.ts`。

- サービス（`providedIn: 'root'`）: `received`、`error`、`saving` の signal と、`refresh()`、`clear()`、`accept(inv)`、`decline(inv)`。`refresh`・`accept`・`decline` は世代の番号で古い応答を捨て、`clear` は世代を進めて `saving`・`error`・`message` も戻す。`accept`・`decline` は、成功と 404 の両方で、その招待をすぐ `received` から除いてから `refresh()` を呼ぶ。`accept` は `ProjectSession.load()` も呼ぶ。結果の文 `message` はサービスが持つ（最後の 1 件に参加すると欄が消えるため）。
- `App` の effect: `computed(() => auth.user()?.id ?? null)` だけを読み、替わるたびに `untracked` の中で `clear()` し、お試しでない利用者なら `refresh()`。`user` は画面を移るたびに新しい物に差し替わるので、直接は読まない。
- `ProjectsPage` は開いたときにも `refresh()` を呼ぶ。読めなければ、理由と「再読み込み」を出す。
- 知らせ: `received().length > 0` で、プロジェクト画面（`/projects`）以外で出す。`role="region"`。
- 届いた招待の欄: 見出し「届いた招待」（`tabindex="-1"`）。ボタンは `saving()` の間は全部無効、`event.detail > 1` と `keydown` の `repeat` を無視する。終わったら見出しへ、招待が無くなったらプロジェクト画面の見出しへフォーカスを移す。結果は、欄の外にいつもある `role="status"` で出す。
- `ProjectMembers`: `auth.isAdmin()` なら今までの追加、そうでない作成者なら招待。招待中の一覧にも見出しを付け、同じ決まり（全部無効、`detail`、`repeat`、見出しへフォーカス）にする。一覧は `project().canManage && !trial.active()` のときだけ読む。参加者を増減したとき、招待・取り消しをしたとき、404 のときは、参加者と招待の両方を読み直す。201 と 200 の文を分けるため、API は `observe: 'response'` で `created` も返す。
- 直す文: 抜けるときの案内、`projects.html` の説明、断る前の確認、招待の欄の 2 つの注意書き。
- [ ] 設計書の「テスト」の画面の項目を、上の部品ごとに書く。文言は完全一致。断る確認をやめたら要求 0 回。プロジェクトが 0 件でも知らせが出て、プロジェクト画面では出ない。応答を保留したまま利用者を替えても、前の人の一覧・文・`saving` が残らない。同じ ID の利用者の差し替えでは読み直さない。最後の 1 件に参加しても文が残る。開いたときに読む。

### Task 4: 文書と確認

- `docs/api.md`（参加者の説明と、お試しで使えないもの）、`SECURITY.md`（お試しとプロジェクトの行、監査の名前の列挙と表、既知の制限 2 か所。招待の承認で参加しても `project.member.add` は出ないことも書く）、`README.md`（参加者の説明、記録用の利用者の追加、復元の文と `DROP` の両方、既知の制限、お試し）、`docs/verification.md`。
- [ ] 全テスト（実 MySQL を含む）、`ng build`、`scripts/check-*.sh`、`check-openapi-routes.py`。
- [ ] 主な分岐を 1 つずつ壊し、テストが落ちることを見る（承認の条件の各項、結び付け直し、`declined_at` の保持、2 つの条件の取り消し、追加・外すでの削除）。
- [ ] 実ブラウザ: 登録した 2 人で、招待 → 知らせ → 参加、断る、居ない名前、管理者の追加。
