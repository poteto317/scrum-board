# 絞り込みとヘッダーメニューをプロジェクトごと、利用者ごとに保存する（#402 第 1 段階）実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 一覧の絞り込みとヘッダーメニューの設定を、全員で共有する 1 件から、利用者とプロジェクトの組ごとの保存に変える。

**Architecture:** 表を 2 つ足し、起動時に共有の値を今いる利用者へ 1 回だけ写す。API は `projectId` のクエリを受け取る。画面は、今の同期の部品をプロジェクトごとに 1 つずつ持ち、表示中のプロジェクトのものを使う。

**Tech Stack:** Go、MySQL 8.4、Angular 22（signals）、Vitest

設計: `docs/superpowers/specs/2026-12-24-card402-project-columns-design.md` の「1. 絞り込みとヘッダーメニュー」

## Global Constraints

- 本文と応答の JSON の形は変えない。`projectId` はクエリで受け取り、省くと使用中のプロジェクト。
- 参加していないプロジェクトと無いプロジェクトは、同じ 400（`resolveQueryProjectID`）。
- 絞り込みの列とラベルの id は、そのプロジェクトで使えるものだけを残し、ほかは黙って落とす。
- 共有の値を写すのは、今いる利用者と、その人が使えるプロジェクトの組へ 1 回だけ。
- 古い表（`workspace_list_filter`、`workspace_header_menu`）は消さず、新しい版は移行のほかでは使わない。
- 2 つの `PUT` は今と同じく版番号を進めない。
- コードのコメントは英語、文書と画面の文言は日本語。

---

### Task 1: 表と、共有の値の引き継ぎ

**Files:**
- Create: `backend/internal/kanban/user_view_settings_migrate.go`
- Create: `backend/internal/kanban/user_view_settings_test.go`
- Modify: `database/init/001_schema.sql`（`user_active_projects` の後）、`backend/cmd/server/migrations.go`（`InitializeUserActiveProjects` の後）、`backend/cmd/server/migrations_test.go`、`backend/internal/kanban/mysql_test.go`（消す表の一覧）、`backend/internal/kanban/project_integration_test.go`（`projects` を消す前に 2 つの表を消す）

**Interfaces:**
- Produces: `func (r MySQLRepository) InitializeUserViewSettings(ctx context.Context) error`、表 `user_list_filters`、`user_header_menus`

- [ ] **Step 1: 失敗するテストを書く**（実 MySQL）
  - 移行で作る 2 つの表と `001_schema.sql` の表が同じ形（`tableShape`）。
  - 準備: プロジェクト 2 つ（利用者の id と重ならない id にする）、どこにも参加していない管理者、1 だけの参加者、2 だけの参加者、どこにも参加していない利用者。共有の行に、検索語、列、ラベル、隠すメニューを入れる。結果は `SELECT user_id, project_id, …` で表を直接引く。
    - 管理者は 1 と 2、参加者は自分のプロジェクトだけに、6 つの値がそのまま入る。参加していない利用者の行は無い。
    - `updated_at` などほかの表は変わらない。
  - 2 回目の起動では何も変わらない。1 回目の後に、行を変える、行を消す、利用者とプロジェクトを足す、をしてから起動し直し、どれも上書きも追加もされないこと。
  - 絞り込みだけ済んで止まった状態（印が 1 つだけ）から起動すると、メニューだけを写す。
  - 共有の行が無くても、失敗せず印が付く。
  - 写す途中で失敗したら、印も行も残らない。
  - 4 つ同時に起動しても失敗しない。名前付きロックを別の接続で握ると待つ。
- [ ] **Step 2: 落ちることを確かめる**（関数が無くコンパイルできない）
- [ ] **Step 3: 実装**

```go
package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (user_list_filters, user_header_menus).
const userListFiltersDDL = `CREATE TABLE IF NOT EXISTS user_list_filters (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 board_query_text VARCHAR(200) NOT NULL DEFAULT '',
 board_status_ids JSON NOT NULL,
 board_label_ids JSON NOT NULL,
 backlog_query_text VARCHAR(200) NOT NULL DEFAULT '',
 backlog_status_ids JSON NOT NULL,
 backlog_label_ids JSON NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_list_filters_project_id (project_id),
 CONSTRAINT fk_user_list_filters_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_list_filters_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

const userHeaderMenusDDL = `CREATE TABLE IF NOT EXISTS user_header_menus (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 payload JSON NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_header_menus_project_id (project_id),
 CONSTRAINT fk_user_header_menus_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_header_menus_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// everyoneWithAccess pairs the shared row w with each user and each project the user may use.
const everyoneWithAccess = ` JOIN users u JOIN projects p
LEFT JOIN project_members m ON m.project_id=p.id AND m.user_id=u.id
WHERE w.id=1 AND (u.role='` + RoleAdmin + `' OR m.user_id IS NOT NULL)`

// sharedViewSettings are the settings that used to be one row for everybody. The key marks in
// board_settings that the row was handed out: it holds search words, so users and projects that
// come later must not get it.
var sharedViewSettings = []struct{ marker, handOut string }{
	{"list_filter_split", `INSERT INTO user_list_filters(user_id, project_id,
 board_query_text, board_status_ids, board_label_ids, backlog_query_text, backlog_status_ids, backlog_label_ids)
SELECT u.id, p.id,
 w.board_query_text, w.board_status_ids, w.board_label_ids, w.backlog_query_text, w.backlog_status_ids, w.backlog_label_ids
FROM workspace_list_filter w` + everyoneWithAccess},
	{"header_menu_split", `INSERT INTO user_header_menus(user_id, project_id, payload)
SELECT u.id, p.id, w.payload FROM workspace_header_menu w` + everyoneWithAccess},
}

// InitializeUserViewSettings creates the settings each user keeps per project. It must run after
// InitializeListFilter, InitializeHeaderMenu and InitializeProjectMembers.
func (r MySQLRepository) InitializeUserViewSettings(ctx context.Context) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("user view settings connection: %w", err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, userViewSettingsMigrateLock, migrateLockWaitSeconds)
	if err != nil {
		return fmt.Errorf("user view settings migrate lock: %w", err)
	}
	defer release()
	for _, ddl := range []string{userListFiltersDDL, userHeaderMenusDDL} {
		if _, err := r.DB.ExecContext(ctx, ddl); err != nil {
			return fmt.Errorf("create user view settings: %w", err)
		}
	}
	for _, s := range sharedViewSettings {
		if err := r.runOnce(ctx, s.marker, s.handOut); err != nil {
			return fmt.Errorf("%s: %w", s.marker, err)
		}
	}
	return nil
}

// In board_settings_migrate.go; seedProjectMembers uses it too.
func (r MySQLRepository) runOnce(ctx context.Context, marker, query string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Writing the mark first makes a second instance wait here, and then find it.
	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO board_settings(setting_key, setting_value) VALUES(?, '1')`, marker)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, query); err != nil {
		return err
	}
	return tx.Commit()
}
```

- [ ] **Step 4: 通ることを確かめる**: `bash $S/c400/gotest.sh mysql` のうち `TestInitializeUserViewSettings` と `cmd/server`

### Task 2: 読み書きをプロジェクトと利用者で分ける

**Files:**
- Create: `user_view_settings.go`（2 つの設定が共に使う `viewSettingsProject` と `errViewSettingsUser`）
- Modify: `model.go:369-372`、`list_filter.go`、`list_filter_handler.go`、`header_menu.go`、`header_menu_handler.go`、`label_repo.go`（`knownLabelIDs`）、`handler_test.go`（偽のリポジトリ）、`route_access_test.go`
- Test: `list_filter_handler_test.go`、`list_filter_integration_test.go`、`header_menu_handler_test.go`、`header_menu_integration_test.go`

**Interfaces:**
- Consumes: Task 1 の表
- Produces:

```go
// The settings of the user of ctx for one project. Without a user, or for project 0 (none
// usable), the reads give the defaults.
GetListFilter(ctx context.Context, projectID int64) (WorkspaceListFilters, error)
PutListFilter(ctx context.Context, projectID int64, in WorkspaceListFilters) (WorkspaceListFilters, error)
GetHeaderMenu(ctx context.Context, projectID int64) (WorkspaceHeaderMenu, error)
PutHeaderMenu(ctx context.Context, projectID int64, in WorkspaceHeaderMenu) (WorkspaceHeaderMenu, error)
```

- [ ] **Step 1: 失敗するテストを書く**
  - ハンドラー（絞り込みとメニューの両方）: 利用者 A と B、プロジェクト 1 と 2 の 4 通りに違う値を保存し、それぞれ自分の値だけが返る。`projectId` を省くと使用中のプロジェクトの値。
  - 参加していないプロジェクトと無いプロジェクトは、`GET` と `PUT` の両方で同じ 400 と同じ本文。`projectId=0`、`abc` は 400。
  - 使えるプロジェクトが無い利用者は、`GET` が既定の値で列なし、`PUT` が 400。
  - 利用者のいない `PUT` は 401。`GET` は既定の値。
  - 実 MySQL: 2 人と 2 プロジェクト（id は重ならない値）の 4 通りに、絞り込みは 6 つの値がすべて違うものを 2 回ずつ保存し、表を直接引いて、最後の値だけが正しい組に入っていること。メニューも同じ。
  - 実 MySQL: ほかのプロジェクトのラベルの id と、表示対象に入っていない列の id は、読みでも書きでも落ちる。壊れた JSON の行は既定の値になり、行はそのまま。共有の古い行を変えても、読み出しは変わらない。
  - 利用者かプロジェクトを消すと、行も消える。
  - 今ある `workspace_list_filter` の移行のテストは、移行の後に共有の値を配り直し（`handOutSharedSettings`）、`GetListFilter` で読む形に直す。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**

`list_filter.go` は、`listFilterKnownSets(ctx, projectID)` が `visibleColumns(cols, projectID)` と、そのプロジェクトのラベルだけを返す形にする。`knownLabelIDs(ctx, q, projectID)` は `SELECT id FROM labels WHERE project_id=?`。`columnsWithKnownIDs` は消し、残る利用箇所の古い移行（`lookupTodoColumnID`）は `r.Columns` を使う。

```go
func (r MySQLRepository) GetListFilter(ctx context.Context, projectID int64) (WorkspaceListFilters, error) {
	if projectID == 0 {
		return emptyWorkspaceListFilters(), nil
	}
	knownCols, cols, knownLabels, err := r.listFilterKnownSets(ctx, projectID)
	if err != nil {
		return WorkspaceListFilters{}, err
	}
	defaults := defaultWorkspaceListFilters(cols)
	user, ok := CurrentUser(ctx)
	if !ok {
		return defaults, nil
	}
	// The rest is unchanged except for the table:
	// FROM user_list_filters WHERE user_id=? AND project_id=?
}
```

`PutListFilter` と `PutHeaderMenu` は、`CurrentUser` が無ければ `errViewSettingsUser` を返し（ハンドラーが先に 401 を返すので、起きない）、主キーで `ON DUPLICATE KEY UPDATE` する。

ハンドラーは次の形。`putHeaderMenu` も同じ。プロジェクトを決めて 400 を返す部分は、`viewSettingsProject` にまとめる。

```go
func (h handler) putListFilter(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireUser(w, r); !ok {
		return
	}
	f, ok := decodeWorkspaceListFilters(w, r)
	if !ok {
		return
	}
	projectID, err := h.resolveQueryProjectID(r)
	if err == nil && projectID == 0 {
		err = ErrProject
	}
	if err != nil {
		fail(w, err)
		return
	}
	out, err := h.repo.PutListFilter(r.Context(), projectID, f)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, ensureWorkspaceFilters(out))
}
```

`route_access_test.go` は 4 つの経路を `routeShared` から `routeProject` へ移す。偽のリポジトリは `map[[2]int64]WorkspaceListFilters`（利用者、プロジェクト）で持ち、列は `visibleColumns`、ラベルは `ProjectID` で絞る。

- [ ] **Step 4: 通ることを確かめる**: `bash $S/c400/gotest.sh mysql`、`go vet ./...`

### Task 3: 画面の同期の部品をプロジェクトごとに持つ

**Files:**
- Create: `frontend/src/app/project-setting-sync.ts`、`frontend/src/app/project-setting-sync.spec.ts`、`frontend/src/app/id-list.ts`（2 つの session が使う `withId`）
- Modify: `workspace-setting-sync.ts`、`api-workspace.ts`、`list-filter-session.ts`、`header-menu-session.ts`、`header-menu.component.html`、`project-session.ts`、`auth-session.ts`
- Test: `list-filter-session.spec.ts`、`header-menu-session.spec.ts`、`workspace-setting-sync.spec.ts`、`list-filter-bar.spec.ts`、`header-menu.component.spec.ts`、`labels-session.spec.ts`、`label-manager-dialog.spec.ts`、`api.spec.ts`、`api-requests.spec.ts`、`auth-session.spec.ts`

**Interfaces:**
- Produces: `api.listFilter(projectId: number)`、`putListFilter(projectId: number, filter)`、`headerMenu(projectId: number)`、`putHeaderMenu(projectId: number, menu)`、`ProjectSession.subjectCleared$: Observable<void>`、`HeaderMenuSession.editable: Signal<boolean>`

- [ ] **Step 1: 失敗するテストを書く**（`project-setting-sync.spec.ts`。要求ごとに別の Subject を持たせ、応答の順を入れ替える）
  - 1 を表示して読み込み、2 に切り替えると 2 を読む。応答の前は空の値で、1 の値は出ない。
  - 1 を編集して 300 ミリ秒の前に 2 へ切り替えると、時間が来たら 1 に 1 の値を送る。応答は 2 の値を変えない。
  - 1 の保存が、2 へ切り替えた後に失敗しても、2 の値とエラーは変わらない。1 に戻るとエラーが出て、待っても消えない。
  - 1 を編集 → 2 → 1 と切り替えても、保存が終わるまで 1 を読み直さない。
  - 読み込みの前の編集は、読み込んだ値に同じ操作を当てる。同じ画面のほかの条件も、もう一方の画面の条件も残る。読み込みに失敗したら保存しない。
  - プロジェクトが決まる前の編集は、決まったプロジェクトの分として同じように扱う。
  - 利用者が替わると（`subjectCleared$`）、待ち中の保存を送らず、送信中の応答も反映しない。プロジェクトが決まる前の編集も捨てる。プロジェクトの番号の signal が変わらなくても読み直す。
  - 使えるプロジェクトが無い（`null`）ときは、読まず、編集しても値が変わらない。
  - `load()` を一度も呼んでいない間は、プロジェクトが決まっても読まない。
  - ラベルを消すと、表示中でないプロジェクトの値からも外れる。
  - `auth-session.spec.ts`: ログアウトと、`ensureMe` が違う利用者を返したときの両方で、2 つの session の値が捨てられ、後者はプロジェクトを読み直す。同じ利用者なら何も捨てない。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**

`WorkspaceSettingSync` は次を変える。

- `destroyRef` を受け取らず、`onDestroy` に渡していた処理を `dispose()` にする。
- `edited()` を `edit(change)` に替える。読み込みの前なら `change` をためておき、読み込めたら、画面ごとに丸ごと残す代わりに、読み込んだ値へ順に当てる。
- `unsettled(): boolean` を足す。保存が終わっていないか、保存の失敗を表示しているとき true。

```ts
export class ProjectSettingSync<K extends string, P, T extends Record<K, P>, R> {
  private readonly copies = signal<ReadonlyMap<number, Copy<K, P, T, R>>>(new Map());
  /** Holds what is edited before the project is known, and becomes the copy of that project. */
  private readonly early: WritableSignal<Copy<K, P, T, R>>;
  /** Counts reset(), so that the same project loads again for the next user. */
  private readonly epoch = signal(0);
  /** Set by the first load(): a screen that only prunes labels must not send requests. */
  private readonly wanted = signal(false);
  private followed: number | null = null;

  constructor(private readonly deps: ProjectSettingSyncDeps<K, P, T, R>) {
    this.early = signal(this.create());
    effect(() => {
      this.epoch();
      const id = this.deps.projectId();
      if (!this.wanted()) return;
      untracked(() => this.follow(id));
    });
    deps.destroyRef.onDestroy(() => this.disposeAll());
  }

  private follow(id: number | null | undefined): void {
    if (id === this.followed) return;
    this.followed = id ?? null;
    if (id == null) return;
    const { sync } = this.ensureCopy(id);
    // Reading again would drop the message of a failed save, or race with one on its way.
    if (!sync.unsettled()) sync.load();
  }
}
```

`load()` は `wanted` を立て、プロジェクトが決まっていれば `ensureCopy(id)` を読む。決まっていなければ effect に任せる。だから `app.ts`、`login.ts`、`board.ts`、`backlog.ts` の呼び出しは変えない。

`edit(change)` は、`null` なら何もしない。番号なら `ensureCopy(id)`、まだ決まっていなければ `early` に当てる。`ensureCopy(id)` は、まだ 1 つも無ければ `early` を引き継ぎ、新しい `early` を作る。`null` になったら `early` を作り直す。

`ProjectSession.clearSubjectState()` で `subjectCleared$` を流し、2 つの session が受けて `reset()` する。`AuthSession` に 2 つの session を注入しない（使う画面のすべてが読み込みを始めてしまうため）。`AuthSession.ensureMe()` は、前の利用者がいて違う id が返ったら、`clearSubject()` をしてから新しい利用者を入れ、`projectSession.load()` を呼ぶ。別のタブで利用者が替わったとき、前の人の検索語を見せたり、次の人の設定に保存したりしないため。

`ListFilterSession` と `HeaderMenuSession` は、公開している関数の名前と引数を変えない。`filters` と `prefs` は読み取り専用になる。`HeaderMenuSession.editable` は表示中のプロジェクトが決まっているとき true で、メニュー設定のチェックボックスは false の間は無効にする（保存できないため）。

- [ ] **Step 4: 通ることを確かめる**: `bash $S/c400/s4/fe.sh`、`npx tsc --noEmit -p tsconfig.app.json`

### Task 4: 文書

**Files:** `docs/openapi.yaml`（4 つの操作に省略できる `projectId` と 400、メニューの `GET` に 401）、`docs/api.md`、`SECURITY.md`、`README.md`（ファイルの一覧）

- [ ] `docs/api.md` に、2 つの設定が利用者とプロジェクトごとであること、省いたときの動き、使えない id が落ちることを書く。
- [ ] `SECURITY.md` の、絞り込みが全員で共有されるという記述があれば直す。
- [ ] `python3 scripts/check-openapi-routes.py`

### Task 5: 確かめる

- [ ] Go の全部のテスト（MySQL つき）、`go test ./cmd/...`、フロントエンドの全部のテスト、型の検査、ビルド。
- [ ] 条件を 1 つずつ外してテストが落ちることを確かめる: 写す相手の条件（管理者、参加者）、印の確認、`user_id` と `project_id` の条件、ラベルと列の絞り込み、保存の宛先の id、`reset()` の破棄、`epoch`、`wanted`、`early` の引き継ぎ、`unsettled()`、ためた編集の当て直し。
- [ ] 使い捨ての MySQL で前の版を起動して絞り込みを保存し、新しい版で起動する。ブラウザで、2 つのプロジェクトの切り替え、保存、再読み込み、別の利用者でのログインを確かめる。

## コミットの分け方

1. `feat(api): 絞り込みとヘッダーメニューを利用者とプロジェクトごとに保存する`（Task 1 と 2。表だけでは使われないため）
2. `feat(frontend): 絞り込みとヘッダーメニューをプロジェクトごとに読み書きする`（Task 3）
3. `docs: …`（Task 4）
4. `docs: …`（設計とプラン）

1 の時点の画面は `projectId` を送らず、使用中のプロジェクトの値を読み書きする。壊れない。
