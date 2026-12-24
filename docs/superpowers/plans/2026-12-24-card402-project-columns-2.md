# 列と設定の読み書きに `projectId` を付ける（#402 第 2 段階）実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 列と表示の設定はまだ共有のまま、画面と MCP が「どのプロジェクトの列と設定か」を送り、プロジェクトが変わる場面で前の列と設定を使わないようにする。

**Architecture:** サーバーは 3 つの経路で `projectId` を受け取り、使えるかを確かめる。画面は API の薄い関数に `projectId` の引数を足し、呼ぶ側が表示中のもの（詳細はアイテム、AI は会話のもの）を渡す。詳細の列は、どのプロジェクトの列かを一緒に覚える小さな部品 `ItemColumns` に移す。

**Tech Stack:** Go、MySQL 8.4、Angular 22（signals）、Vitest、TypeScript（MCP）

設計: `docs/superpowers/specs/2026-12-24-card402-project-columns-design.md` の「2. 下準備」

## Global Constraints

- 表、本文、応答の JSON の形は変えない。列と設定の変更は、この段階ではまだ全プロジェクトに効く。
- `projectId` を省いたときの動きは変えない。`GET /api/board/meta` は全部の列を返す。
- 使えないプロジェクトは、無い id と同じ 400（`ErrProject`）。
- `meta` の `settings.activeProjectId` は、`projectId` に関係なく、保存されている使用中のプロジェクト。
- 使用中のプロジェクトの読み書き（`project-session.ts`）、パスワードの期限（`settings.ts`）、管理者の列の表示先の画面（`column-scope-settings.ts`、全部の列が要る）は `projectId` を付けない。
- 表示中のプロジェクトがまだ分からないとき（`activeId()` が `null`）は省く。
- コードのコメントは英語、文書と画面の文言は日本語。

---

### Task 1: サーバーが `projectId` を受け取る

**Files:**
- Modify: `backend/internal/kanban/model.go`（`Repository`）、`repository.go`（`BoardMeta` の後）、`handler.go`（`boardMeta`、`resolveQueryProjectID`、`updateBoardSettings`、`createColumn`）
- Test: `board_meta_handler_test.go`、`board_meta_integration_test.go`、`handler_test.go`（`memoryRepo`）、`route_access_test.go`、`project_outsider_routes_test.go`

**Interfaces:**
- Produces: `BoardMetaForProject(ctx context.Context, projectID int64) (BoardMeta, error)`、`func (h handler) usableQueryProjectID(r *http.Request) (projectID int64, ok bool, err error)`（`ok` は `projectId` があるか）

- [ ] **Step 1: 失敗するテストを書く**
  - `meta?projectId=2` は、共通の列と 2 に絞った列だけを返し、1 に絞った列は返さない。`activeProjectId` は保存された 1 のまま。スマホ用の列は返した列の中から決まる。省くと全部の列（ハンドラーと実 MySQL の両方）。
  - 列を絞る先を変えた後、前の ETag で読み直すと 304 ではなく新しい列が返る。
  - 3 つの経路で、`projectId` が使えない・無い・`0`・`x`・2 個のとき、同じ 400。`POST` は列を作らず、`PATCH` は設定を変えない。使えるものなら、省いたときと同じ結果。
  - `board_meta_handler_test.go` の `TestBoardMetaIgnoresInvalidProjectID`（不正な id でも 200）は、400 を期待する形に置き換える。
  - 参加していない人: `route_access_test.go` の `GET /api/board/meta` と `POST /api/columns` を `routeProject` へ移し、`project_outsider_routes_test.go` に `?projectId={P}` の要求を足す。`PATCH /api/board/settings?projectId={P}` は、本文が `activeProjectId` ではない場合を別のテストで確かめる。
- [ ] **Step 2: 落ちることを確かめる**: `cd backend && go test ./internal/kanban -run 'BoardMeta|CreateColumn|BoardSettings|Outsider|RouteAccess'`
- [ ] **Step 3: 実装**

```go
// repository.go
// BoardMetaForProject is BoardMeta with only the columns usable in projectID. The active project in
// the settings stays the stored one: screens compare it to notice a switch made elsewhere.
func (r MySQLRepository) BoardMetaForProject(ctx context.Context, projectID int64) (BoardMeta, error) {
	if projectID <= 0 {
		return BoardMeta{}, ErrProject
	}
	return r.loadBoardMeta(ctx, projectID)
}

// scopeToProject keeps the columns usable in projectID, and a mobile column that is one of them.
func (h *boardHead) scopeToProject(projectID int64) {
	h.Columns = visibleColumns(h.Columns, projectID)
	h.Settings.MobileBoardColumnID = resolveMobileBoardColumnID(h.Settings.MobileBoardColumnID, h.Columns)
}
```

`BoardMeta` は同じ `loadBoardMeta(ctx, 0)` を呼ぶ。0 より大きいときは、使えるプロジェクトかを確かめてから `scopeToProject` で絞る（トランザクションの中身は今の `BoardMeta` のまま）。

```go
// handler.go
// usableQueryProjectID is the project of ?projectId=; ok is false when it is omitted. A project the
// caller may not use is ErrProject, like one that does not exist.
func (h handler) usableQueryProjectID(r *http.Request) (projectID int64, ok bool, err error) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil || !scoped {
		return 0, false, err
	}
	projects, err := h.repo.ListProjects(r.Context())
	if err != nil {
		return 0, false, err
	}
	if !projectIDExists(projects, pid) {
		return 0, false, ErrProject
	}
	return pid, true, nil
}
```

`resolveQueryProjectID` はこれを使い、`ok` が偽なら `activeProjectForByNumber`。`createColumn` と `updateBoardSettings` は、本文の検証の後、書く前に `if _, _, err := h.usableQueryProjectID(r); err != nil { fail(w, err); return }`。`boardMeta` は `boardForRequest` と同じ形の `boardMetaForRequest` で分ける。
- [ ] **Step 4: 通ることを確かめる**（実 MySQL も）

### Task 2: API の関数と、ボード以外の呼び出し

**Files:**
- Modify: `frontend/src/app/api-board.ts`、`conditional-get.ts`、`backlog.ts`、`recurring.ts`、`project-ai-todo.ts`、`project-ai-proposal-card.ts`、`test/fake-project-server.ts`、`item-detail.ts`（ポーリングの呼び出しを、引数の順に合わせて `(this.api, undefined, etag)` にするだけ。プロジェクトは Task 4 で渡す）
- Test: `api.spec.ts`、`api-requests.spec.ts`、`conditional-get.spec.ts`、`backlog.spec.ts`、`backlog-project-switch.spec.ts`、`backlog-cached-return.spec.ts`、`item-detail.spec.ts`、`recurring.spec.ts`、`project-ai-todo.spec.ts`、`project-ai-proposal-card.spec.ts`、`project-access.interceptor.spec.ts`

**Interfaces:**
- Produces: `boardMeta(projectId?: number)`、`boardMetaConditional(projectId?: number, etag?: string | null)`、`patchBoardSettings(body, projectId?: number)`、`createColumn(name: string, projectId?: number)`、`fetchBoardMeta(api, projectId?)`、`resolveBoardMetaConditional(api, projectId?, etag?)`（引数の順は `boardConditional` と同じ）

- [ ] **Step 1: 失敗するテストを書く**
  - 4 つの関数が、`projectId` があればクエリに付け、無ければ今と同じ URL。`createColumn` と `patchBoardSettings` の本文には入らない。
  - バックログ: 最初の読み込み、ポーリング、切り替えの後で、`meta` と `backlog` の両方に表示中の id が付く。リンクで別のプロジェクトを見ているときは、そのプロジェクトの一覧が出て、そのプロジェクトのキャッシュに入る（今は一覧だけ使用中のものを読むため、空に見える）。
  - バックログの切り替え直後: キャッシュの列があればそれを、無ければボードのキャッシュの列を、どちらも無ければ空にする。前のプロジェクトだけの列が出ない。
  - バックログの読み込み（`load()`）の応答が、別の端末で切り替えた後の使用中のプロジェクトを示すとき、画面にもキャッシュにも入れず、切り替え先を読み直す。
  - バックログのポーリング: 応答待ちの間に切り替えて読み直しまで終わった後、前の応答が届いても捨てる。リンクから使用中へ、使用中からリンクへの 2 方向と、`meta` が 304 で一覧だけ 200 の場合。
  - リンクで見ている間は、バックログを並べ替えられない（サーバーの並べ替えは使用中のプロジェクトだけを受け付け、必ず 409 になる）。
  - 参加から外されて 2 つの要求が 400 になると、一覧を取り直して別のプロジェクトへ移る。
  - 定期: 表示中の id で読み、切り替えの直後は前の列が選べない。
  - AI: `createChatTodo` の `meta` と、列の提案の適用が、画面のプロジェクトではなく会話のプロジェクトを送る。
  - `projectId` 付きの `meta` が 400 のとき `recheckIfRefused` が呼ばれる。クエリの `projectId` を見る `projectAccessInterceptor` がすでに行うので、実装は要らず、初めから通る。
  - 書き直す既存のテスト: `backlog.spec.ts` と `item-detail.spec.ts` の、ETag を 1 番目の引数として見る所（2 番目になる）。`backlog-cached-return.spec.ts` の「リンクで見ている間はキャッシュを出さず、入れもしない」（そのプロジェクトのものを出し、入れる、に変わる）。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**

```ts
boardMeta(projectId?: number) {
  return http.get<BoardMeta>('/api/board/meta', projectQuery(projectId));
},
createColumn(name: string, projectId?: number) {
  return http.post<Column>('/api/columns', { name }, projectQuery(projectId));
},
```

バックログは `projectIdForFetch()`（`this.projectSession.activeId() ?? undefined`）を `meta` と `backlog` の両方へ渡す。両方に付けるので、`showCachedBacklog` と `rememberBacklogCache` の `ephemeralActiveView` の除外は外す。`load()` は適用の前に `belongsToAnotherProject(board)` なら終える。`pollBacklogBoard` は要求の前に `backlogLoadGeneration` を覚え、応答のときに違えば、ETag を覚える前に捨てる。`canReorder` は `ephemeralActiveView()` の間は偽。切り替えでは次のようにする。

```ts
const view = activeId != null ? this.projectBoardCache.getBacklogView(activeId) : undefined;
const cached = activeId != null ? this.projectBoardCache.getBacklog(activeId) : undefined;
if (cached) this.items.set(cached);
// Never the columns of the project just left: a prefetched backlog has none, a prefetched board does.
this.allColumns.set(
  view?.columns ??
    (activeId != null ? this.projectBoardCache.getBoardSnapshot(activeId)?.columns : undefined) ??
    [],
);
```

定期の `reloadForProjectSwitch` は `loadColumns` の前に `allColumns.set([])`。
- [ ] **Step 4: 通ることを確かめる**

### Task 3: ボード

**Files:**
- Modify: `frontend/src/app/board.ts`（`load`、`reloadAfterProjectSwitch`、`onMobileColumnChange`、`addColumn`、`layoutSwitchDeps`）
- Test: `board-project-switch.spec.ts`、`board-split-wiring.spec.ts`、`board-mobile-column.spec.ts`、`board-free-layout.spec.ts`

- [ ] **Step 1: 失敗するテストを書く**
  - 列の追加、スマホの列、配置の切り替え（両方向）が、操作を始めたときのプロジェクトを送る。
  - 列の追加の応答が来る前に別のプロジェクトへ移ると、画面にもそのプロジェクトのキャッシュにも足さない。入力の画面は閉じる。元のプロジェクトへ戻る途中に応答が来たときも、画面とキャッシュに足さない。戻って読み直した後に応答が来ても、列は 2 つにならない。
  - リンクで見ている状態でボードへ戻ると、最初の読み込みもそのプロジェクトを読む（今は使用中のものを読み、違う鍵のキャッシュに入る）。
  - 切り替えの後の読み直しに失敗しても、次のポーリングで列と設定が戻る。
  - 切り替えの直後: キャッシュがあれば、その列、アイテム、配置とスマホの列。無ければ、列は空、配置は上詰め。前のプロジェクトだけの列と、前の自由配置が出ない。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**

```ts
// Columns and settings belong to the project: without a cached board, start from the defaults.
this.data.update((d) =>
  this.scopeBoard({
    items: cached?.items ?? d.items, // cards of the other project are hidden by the project filter
    columns: cached?.columns ?? [],
    settings: {
      ...(cached?.settings ?? { cardLayout: 'pack' }),
      activeProjectId: d.settings.activeProjectId, // the cached one may be stale
    },
  }),
);
```

```ts
const projectId = this.projectSession.activeId();
this.api.createColumn(name, projectId ?? undefined) // …
next: (column) => {
  this.modal.set(null);
  if (this.projectSession.switching() || this.projectSession.activeId() !== projectId) return;
  if (this.data().columns.some((c) => c.id === column.id)) return; // a reload already brought it
  this.data.update((d) => ({ ...d, columns: [...d.columns, column] }));
  this.rememberBoardCache(this.data());
},
```

`load()` は `boardGetConditional(this.deepLinkProjectId())` にし、ETag の鍵も同じ id から作る。`patchBoardSettings` の 2 か所は、`onMobileColumnChange` と `layoutSwitchDeps()` の先頭で取った id を渡す。
- [ ] **Step 4: 通ることを確かめる**

### Task 4: 詳細の、アイテムのプロジェクトが変わる経路

**Files:**
- Create: `frontend/src/app/item-columns.ts`、`frontend/src/app/item-columns.spec.ts`
- Modify: `frontend/src/app/item-detail.ts`、`item-autosave.ts`、`item-close-transition.ts`
- Test: `item-detail-move.spec.ts`、`item-detail.spec.ts`、`item-autosave.spec.ts`、`item-close-transition.spec.ts`（新しく作る）

**Interfaces:**
- Consumes: `resolveBoardMetaConditional(api, projectId?, etag?)`（Task 2）
- Produces: `ItemColumns`: `columns: Signal<Column[]>`、`ready: Signal<boolean>`、`set(projectId: number | undefined, columns: Column[], etag?: string): void`、`poll(projectId: number | undefined): Observable<ConditionalGetResult<BoardMeta>>`、`reset(): void`。`ItemAutosave.applyProjectSave` は `columnId` と `doneAt` も受け取る

- [ ] **Step 1: 失敗するテストを書く**（`item-detail-move.spec.ts` の `fakeServer` は、プロジェクトごとに違う列の id と、移動で同じ名前の列へ替わる `columnId` を返すようにする）
  - 自分の移動、題名の保存の応答、ラベルの保存の応答、アクセス権の保存の応答の 4 つの経路それぞれで、`columnId`、`doneAt`、ステータスの入力の値、選べる列が、移動先のものにそろう。その後に題名を直した保存は `columnId` を送らない。
  - 移動先の列が届くまで、選べる列は空で、ステータスは変えられない。届くと変えられる。読み出しに失敗しても、次のポーリングで届く（未保存の変更や保存中があると、それが済むまでポーリングは止まる。今と同じ）。
  - 移動の前に送った保存の応答が後から来ても、`columnId`、`doneAt`、入力の値は移動先のまま。
  - 人が移動した応答を取り込むとき、保存の間に選んだステータス（前のプロジェクトの列）は捨てる。
  - ポーリングの `meta` はアイテムのプロジェクトで読む（使用中のプロジェクトが違っても）。2 つのプロジェクトの列が同じ中身でも、移動の後に列が空のまま残らない（前の ETag を送らない）。
  - 続けて 2 回移動し、1 回目の列の応答が後から来ても、2 回目の列のまま。
  - Close の確認を開いている間にプロジェクトが変わると、確定しても前の列の id を送らず、選び直しを求める。確定の保存が断られたときに戻す値は、今のアイテムの列。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**

```ts
/** The status choices of the item shown. Columns belong to a project, so they follow the item's. */
@Injectable()
export class ItemColumns {
  private readonly api = inject(Api);
  private readonly item = inject(ItemAutosave).item;
  private readonly loaded = signal<{ projectId?: number; columns: Column[]; etag: string } | null>(null);
  private request?: Subscription;
  private readonly projectId = computed(() => scopedProjectId(this.item()?.projectId));
  /** False from a move until the columns of the new project arrive: the status cannot be changed. */
  readonly ready = computed(() => {
    const loaded = this.loaded();
    return !!loaded && loaded.projectId === this.projectId();
  });
  readonly columns = computed(() =>
    this.ready() ? columnsForProject(this.loaded()!.columns, this.projectId()) : [],
  );

  constructor() {
    effect(() => {
      const projectId = this.projectId();
      const ready = this.ready();
      untracked(() => {
        this.request?.unsubscribe(); // it was for the project before
        if (projectId !== undefined && !ready) this.load(projectId);
      });
    });
    inject(DestroyRef).onDestroy(() => this.request?.unsubscribe());
  }

  set(projectId: number | undefined, columns: Column[], etag = '') {
    this.request?.unsubscribe();
    this.loaded.set({ projectId: scopedProjectId(projectId), columns, etag });
  }

  reset() {
    this.request?.unsubscribe();
    this.loaded.set(null);
  }

  /** The ETag is kept by set(), with its project: an answer that is dropped is asked for again. */
  poll(projectId: number | undefined) {
    const loaded = this.loaded();
    const etag = loaded?.projectId === projectId ? loaded?.etag : '';
    return resolveBoardMetaConditional(this.api, projectId, etag || null);
  }

  private load(projectId: number) {
    // A failure is left to the next poll.
    this.request = this.poll(projectId).subscribe({
      next: (r) => r.status === 'ok' && this.set(projectId, r.body.columns, r.etag),
      error: () => undefined,
    });
  }
}
```

`ItemDetail`:
- `providers` に `ItemColumns` を足す。
- `allColumns` と `boardMetaEtag` を消し、`columns = this.itemColumns.columns`。読み直しの始めに `itemColumns.reset()`。
- 最初の読み込みは `fetchBoardMeta(this.api, scopedId)`（URL に無ければ省く。`itemByNumber` も同じく使用中のものになる）。応答では `itemColumns.set(projectId, meta.columns)` を `autosave.reset` より先に呼ぶ。
- ポーリングは `itemColumns.poll(scopedId)`。`fetch` の結果に `meta` をそのまま持たせ、`apply` は、今ある 2 つの確認を通った後に `status === 'ok'` なら `itemColumns.set(askedProjectId, meta.body.columns, meta.etag)`。`scopedId` は、アイテムのプロジェクトが無いとき使用中のものに落ちるので、`set` には使わない。
- フォームを有効にする `effect` は `if (moving || !this.itemColumns.ready()) columnId.disable({ emitEvent: false })`。
- `moveToProject` は `columnId: updated.columnId ?? card.columnId` と `doneAt: updated.doneAt` を渡す。

`ItemAutosave`:
- 移動で変わる項目（`projectId`、`number`、`labels`、`columnId`、`doneAt`）は `movedFields` にまとめ、`applyProjectSave` と `flush` の応答の両方で使う。
- ステータスを含む保存が終わるまで（`savingColumn`）、プロジェクトを移せない。保存中に元へ戻したステータスが、移動で失われるため。
- 移動の前に送った `columnId` は、失敗しても `retryFields` に入れない。
- `applyProjectSave` は `columnId` と `doneAt` も入れ、入力の値を `setValue(columnId, { emitEvent: false })` でそろえ、`retryFields` から `columnId` を外す。
- `flush` の応答は、先に 2 つを決める。`beforeOwnMove = projectDirty && card.projectId !== local.projectId`、`movedByOther = !beforeOwnMove && otherProject`（`otherProject = card.projectId !== undefined && card.projectId !== local.projectId`）。`columnId` の入力は、`beforeOwnMove` なら触らず、`movedByOther` なら必ず応答の値にして `retryFields` からも外す。`beforeOwnMove` の合成には `columnId` と `doneAt` も手元の値を使う。

`ItemCloseTransition`:
- `confirm()` は、送る前に `isCloseColumn(closeId)` でなければ `cancel()` して「プロジェクトが変わりました。ステータスを選び直してください。」と出す。
- 失敗したときに戻す値は、確定したときの列ではなく `this.item()?.columnId ?? card.columnId`。
- [ ] **Step 4: 通ることを確かめる**

### Task 5: MCP

**Files:**
- Modify: `mcp/src/tools.ts`
- Test: `mcp/src/tools.test.ts`、`mcp/src/stdio-tools.test.ts`

- [ ] **Step 1: 失敗するテストを書く**: `create_item` に `projectId` があれば `GET /api/board/meta?projectId=…`、無ければ今の URL。`get_board` は `GET /api/board?projectId=…`、無ければ `GET /api/board`。`projectId: 1` を渡しながら今の URL を期待している `create_item` のテストは書き直す。`get_board` の `projectId` は正の整数だけ。
- [ ] **Step 2: 落ちることを確かめる**: `cd mcp && npx vitest run`
- [ ] **Step 3: 実装**: 2 か所を `withProjectQuery(…, args.projectId)` にする。`get_board(args: { projectId?: number } = {})`、`inputSchema: { projectId: positiveInt.optional() }`、説明は `for the active project, or for projectId`。
- [ ] **Step 4: 通ることを確かめる**（`npm run build` も）

### Task 6: 文書

**Files:** `docs/api.md`、`docs/openapi.yaml`、`README.md`、`mcp/README.md`

- [ ] `docs/api.md` に「列と表示の設定」の節を足す: 3 つの経路の `projectId`、省いたとき、使えないときの 400、`activeProjectId` の意味、**列と設定の変更はまだ全プロジェクトに効く**こと。
- [ ] `docs/openapi.yaml`: 3 つの経路に `projectId` のクエリと 400。バックログの説明の「/api/board/meta は全列を返す」を直す。
- [ ] `mcp/README.md`: 2 つの道具の引数。`projectId` 付きの `create_item` が正しい列を選ぶには、MCP のビルドのやり直し（`npm run build`）が要ること。列をプロジェクトごとに分ける版を公開する前に行うこと。
- [ ] 「meta は projectId を読まない」と書いた所を、コード、日本語、英語の文書で探して直す。
- [ ] `python3 scripts/check-openapi-routes.py`

### Task 7: 全体の確認

- [ ] Go 全件（実 MySQL も）、`go vet`、画面の全件、`tsc`、`ng build`、MCP の全件
- [ ] 壊して確かめる: `projectId` の確認を外す、列の絞り込みを外す、`activeProjectId` を指定のものに替える、画面の各所の `projectId` を外す、切り替えで前の列や設定を残す、列の追加の確認を外す、`ItemColumns` の ETag をプロジェクトと無関係にする、`columnId`・`doneAt`・入力の値のどれかをそろえない。どれもテストが落ちること。
- [ ] 使い捨ての環境のブラウザーで、切り替え直後のボードとバックログ、詳細の移動、列の追加を見る。

## ブラウザーで見つけて直したこと

どちらも前からある不具合で、この段階が触る経路にあるので、別のコミットで直す。

- 詳細を開くと、プロジェクトの欄が、アイテムのものではなく一覧の先頭を示すことがある。`<select [value]>` は `@for` の選択肢が描かれる前に効くため。`<option [selected]>` に替える。ボードの携帯用の列の欄も同じで、切り替えの直後に列を空にするこの変更で起きやすくなる。
- 使用中でないプロジェクトへ移すと、URL を移動先の番号へ替えるときに「保存中です。移動しますか？」と尋ね、取り消すと URL が古いまま残る。同じアイテムに留まる URL の置き換えでは尋ねない。

## 扱わないこと

- 列と設定を分けること、同じ名前の列への引き継ぎ（第 3 段階）。
- 人が移動したアイテムへ、古い列の id を送って断られた後の復帰。今も読み直しが要る。第 3 段階で、断られる場面が増えるので、そこで決める。
- 人の移動をポーリングで取り込むこと。元の番号では見つからなくなるので、今も取り込めず、保存の応答で初めて分かる（設計の「ポーリング」の経路は、`apply` の部品としてだけそろえる）。第 3 段階で一緒に扱う。
