# カード #315 revision による 304 実装プラン

設計書: `docs/superpowers/specs/2026-12-12-card315-board-revision-304-design.md`（以下「設計書」）。受け入れ条件の番号は、設計書の番号。

**ゴール:** 変更がないとき、ボード・バックログ・アイテム詳細の再取得が、本体を読む SQL を発行せず、revision の 1 本だけの読みで 304 を返す。

**構成:** DB の 1 行カウンタ `board_revision`、HTTP の外側のラッパーによる一括の上げ、閲覧者別のメモ（`etagMemo`）。フロントは変えない。

**検証コマンド:**
- 速い確認: `cd backend && gofmt -l <変更したファイル> && go vet ./internal/kanban ./cmd/... && go test ./internal/kanban -run '<対象>' -count=1`
- 全体: `cd backend && go test ./... -count=1`（`internal/kanban` は約 60〜70 秒）
- 実 MySQL（Task 1 と Task 7）: 使い捨ての `mysql:8.4` コンテナを自分で起動し、`KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:<port>)/scrumboard_numbering_test?parseTime=true' go test ./internal/kanban -run 'BoardRevision|Integration' -count=1`。コンテナは、起動した自分が ID で止めて消す。
- `gofmt -l` はディレクトリ全体には使わない（既存の未整形ファイルが多い）。

**注意する知見:** L-1121（権限の確認と 304 の順。設計書で例外にし、権限変更後のテストで補う）、L-1080（閲覧者別の ETag）、L-575（確定後の後始末の失敗。`WithoutCancel`）、L-7580（時刻の比較は挟む）、L-7581（テストの偽物は、埋め込まず、名前付きのフィールドで）。

---

## Task 1: revision の保存（表・リポジトリのメソッド・メモリ実装）

**ファイル:**
- 新規 `backend/internal/kanban/board_revision.go`
- 新規 `backend/internal/kanban/board_revision_test.go`（メモリ実装の単体）
- 新規 `backend/internal/kanban/board_revision_integration_test.go`（実 MySQL）
- 変更 `backend/internal/kanban/handler_test.go`（`memoryRepo` にフィールドとメソッド）
- 変更 `backend/internal/kanban/mysql_test.go`（DROP リストに `board_revision`、`Initialize` の連鎖に追加）
- 変更 `backend/cmd/server/main.go`（連鎖に追加）
- 変更 `database/init/001_schema.sql`（同じ DDL）

- [ ] **Step 1: 失敗するテストを書く（メモリ実装）**
  - `board_revision_test.go`: `memoryRepo` の `BoardRevision` が 0 から始まり、`BumpBoardRevision` のたびに 1 ずつ増える。`memoryRepo` が `BoardRevisioner` を満たす（`var _ BoardRevisioner = (*memoryRepo)(nil)`）。
  - `handler_test.go` の `memoryRepo` に、次を足す（既存のカウンタ `boardCalls`、`getItemCalls`、`activeIDCalls`、`columnsCalls`、`aclListCalls` に並べ、`atomic.Int64` を使う）。既存の `boardCalls` が増えるのは `Board(ctx)` だけで、`BoardForProject`、`BoardMeta`、`Backlog` / `BacklogForProject`、`GetItemByNumber` を数えるカウンタは無いので、新しく足す。
    - `boardForProjectCalls`、`boardMetaCalls`、`backlogCalls`（`Backlog` と `BacklogForProject` の合計）、`getItemByNumberCalls`
    - `revisionReads`、`revisionBumps`
    - 失敗を差し込む `revisionReadFail`、`revisionBumpFail`（`atomic.Bool`）
    - `BumpBoardRevision(ctx)` は、`ctx.Err() != nil` ならエラーを返す（取り消し済み context で呼ばれたことを検出するため）。
  - 実行して、`BoardRevisioner` が未定義というコンパイルエラーで落ちることを確かめてから、Step 2 へ。
- [ ] **Step 2: インターフェースと MySQL 実装を書く**
  ```go
  // BoardRevisioner is implemented by repositories that keep a shared change counter
  // (ArchiveRepository style: handlers use it through a type assertion).
  type BoardRevisioner interface {
      BoardRevision(ctx context.Context) (int64, error)
      BumpBoardRevision(ctx context.Context) error
  }
  ```
  - **受け手は値レシーバー**（`func (r MySQLRepository) ...`）。`cmd/server/main.go` は `kanban.MySQLRepository{DB: db}`（値）を `NewHandler` に渡し、既存の `ArchiveRepository` も `var _ ArchiveRepository = MySQLRepository{}` で値を前提にしている。ポインタレシーバーにすると、`h.repo.(BoardRevisioner)` が黙って false になり、本番だけメモも上げも効かない（`memoryRepo` のテストでは気づけない）。`var _ BoardRevisioner = MySQLRepository{}` を置いて、コンパイル時に確かめる。
  - `MySQLRepository.BoardRevision`: `SELECT revision FROM board_revision WHERE id = 1`。行が無ければエラー。
  - `MySQLRepository.BumpBoardRevision`: `UPDATE board_revision SET revision = revision + 1 WHERE id = 1`。影響した行が 0 ならエラー。
  - `MySQLRepository.InitializeBoardRevision(ctx)`: `CREATE TABLE IF NOT EXISTS board_revision (id TINYINT UNSIGNED NOT NULL PRIMARY KEY, revision BIGINT UNSIGNED NOT NULL) ENGINE=InnoDB ...`（`001_schema.sql` の他の表と同じエンジン・文字コードの書き方に合わせる）と、`INSERT IGNORE INTO board_revision (id, revision) VALUES (1, 0)`。複数インスタンスの同時起動でも冪等（`IF NOT EXISTS` と `INSERT IGNORE`）なので、`GET_LOCK` は使わない。
- [ ] **Step 3: 連鎖に足す。** `cmd/server/main.go` の `Initialize*` の連鎖の最後（既存の最後の `Initialize` の後、API を公開する前）に `InitializeBoardRevision`。`mysql_test.go` の準備にも同じ順で足し、DROP リスト（34〜79 行付近）に `board_revision` を足す。`001_schema.sql` に同じ DDL と、`INSERT` の初期行を書く。
- [ ] **Step 4: 実 MySQL の統合テストを書く（`mysqlTestDB(t, "")`）。**
  - `InitializeBoardRevision` を 2 回呼んでもエラーにならず、行は 1 つで、値は壊れない。
  - 上げの前後で、`BoardRevision` が +1 を返す。
  - 100 並行で `BumpBoardRevision` を呼ぶと、値がちょうど 100 増える（受け入れ条件 9）。
  - `001_schema.sql` の `board_revision` の DDL と、`InitializeBoardRevision` の DDL が一致する。既存の `ai_project_conversation_migrate_test.go` の `tableShape`（`SHOW CREATE TABLE`）を使い、`mysqlTestDB`（`001_schema.sql` を流した後に `Initialize*` を呼ぶ）で作った形と、`board_revision` だけを `DROP` して `InitializeBoardRevision` だけで作り直した形を比べる。
- [ ] **Step 5: 検証して、コミットしない（コミットは `/commit-ja` でまとめて責務ごとに行う）。**

## Task 2: メモ（`etagMemo`）

**ファイル:** 新規 `backend/internal/kanban/etag_memo.go`、新規 `backend/internal/kanban/etag_memo_test.go`。

- [ ] **Step 1: 失敗する単体テストを書く（受け入れ条件 6）。** 時計は、`etagMemo` のフィールド `now func() time.Time` で差し替える。
  - 保存と照合: 同じキー・同じ revision・期限内なら当たる。revision が違うと当たらない。キーが違うと当たらない（閲覧者違い、パス違い、クエリ違い）。
  - 期限: 保存から 60 秒を過ぎると当たらない。当たっても期限は延びない（59 秒で当たり、さらに 2 秒後は当たらない）。
  - 既存のエントリの revision が、保存しようとする revision より大きいときは、`put` しない（並行する 2 つの GET で、古い revision の応答が、新しい revision のエントリを上書きしないため）。
  - 上限: 1024 件を超えると、保存時刻が最も古い 1 件だけが落ちる（全消去しない）。
  - 並行: `-race` で、同時の保存と照合が安全。
  - 実行して、`etagMemo` が未定義というコンパイルエラーで落ちることを確かめてから、Step 2 へ。
- [ ] **Step 2: 実装する。**
  ```go
  type memoKey struct {
      viewerID int64
      path     string
      rawQuery string
  }
  type memoEntry struct {
      revision int64
      etag     string
      storedAt time.Time
  }
  type etagMemo struct {
      mu      sync.Mutex
      entries map[memoKey]memoEntry
      now     func() time.Time // set to time.Now by newETagMemo
  }
  func newETagMemo() *etagMemo
  // matches reports whether the entry for key was stored at revision rev, is still fresh, and its etag satisfies ifNoneMatch.
  func (m *etagMemo) matches(k memoKey, rev int64, ifNoneMatch string) (etag string, ok bool)
  // put stores etag for key at revision rev (keeping a newer entry that is already there), dropping the entry stored longest ago when the memo is full.
  func (m *etagMemo) put(k memoKey, rev int64, etag string)
  ```
  - `matches` の比較は、既存の `ifNoneMatchSatisfied(header, etag)` を使う。
  - 定数: `etagMemoTTL = 60 * time.Second`、`etagMemoMaxEntries = 1024`。
  - 最も古い 1 件を探す走査は、`put` で満杯のときだけ行う（1024 件の走査）。

## Task 3: revision を上げるラッパー

**ファイル:** 新規 `backend/internal/kanban/revision_bump.go`、新規 `backend/internal/kanban/revision_bump_test.go`、変更 `backend/internal/kanban/handler.go`（`NewHandler` の最も外側のラッパー）。

- [ ] **Step 0: ルーター構築とラッパーを、テストできる形に切り出す（挙動は変えない）。**
  - `NewHandler` の中のローカル変数 `mux` の構築を、`func routes(h handler) *http.ServeMux` に切り出す。`NewHandler` と、登録パターンを確かめるテストの両方が、これを使う。
  - ラッパーは `func (h handler) withRevisionBump(next http.Handler) http.Handler` とする。`NewHandler` は `h.withRevisionBump(h.withOriginGuard(h.withSessionAuth(routes(h))))` を、`no-store` などのヘッダーを付ける外側の関数で呼ぶ。テストは、`next` に、任意のステータスを直接返すテスト用ハンドラーを渡す（401・403・429・415・400・500 のケースは、`next` がそのステータスを返せば足りる）。
  - 切り出しだけの変更で、既存のテストが通ることを確かめる。
- [ ] **Step 1: 失敗するテストを書く（受け入れ条件 3, 4, 7, 8）。** `memoryRepo` の `revisionBumps` を見る。
  - GET / HEAD / OPTIONS は上げない。
  - POST / PATCH / PUT / DELETE で 200 を返すハンドラーは、応答の前に 1 回、ハンドラーの後に 1 回（計 2 回）上げる。応答のヘッダーが書かれる時点（`WriteHeader` の中）で `revisionBumps >= 1` になっていること（応答前に上がる）を、テスト用のハンドラーの中で確かめる。
  - 401・403・429・415 は上げない。400・404・409・500 は上げる。
  - 除外リストの各ルートは上げない。除外した各パターンが、本物のルーター（`routes(h)`）にも登録されている（`routes(h).Handler(r)` が、そのパターンと同じ文字列を返す）。
  - 隣のルートを巻き込まない: `POST /api/projects/{id}/ai-chat` は上げず、`/api/projects/{id}/ai-proposals/...` の書き込みは上げる（実在するパターンをテストの前に `grep` で確かめて書く）。
  - `r.Context()` を取り消した後でも、上げが成功する（`memoryRepo` の `BumpBoardRevision` が、渡された context が取り消し済みなら失敗するようにして確かめる）。
  - 上げが失敗しても、応答のステータスと本文は変わらない。
  - `http.Flusher` を、ラッパーを通した `ResponseWriter` から使える（`httptest.NewRecorder` は `Flusher` を実装する）。`Unwrap` が下の `ResponseWriter` を返す。
  - 既存の SSE のテスト（`TestPostProjectAIChatSSE…`）が通る。
  - `WriteHeader` を 2 回呼ぶ（200 の後に 500）と、最初の 200 だけが採用される。ヘッダーより先に `Flush()` が呼ばれても、応答の前に上がる。`WriteHeader(103)` の後に 200 を返しても、1 回だけ（200 の分）上がる。何も書かずに戻ると、戻った後の 1 回が上がる。
  - `http.NewResponseController(w).Flush()` と `SetWriteDeadline(...)` が、`Unwrap` 経由で下の `ResponseWriter` に届く。
  - ハンドラーが panic しても（`panic("x")` と `panic(http.ErrAbortHandler)` の 2 ケース）、`revisionBumps >= 1` で、panic はそのまま再 panic される（握りつぶさない）。
  - `BoardRevisioner` を実装しないリポジトリでは、何もしない（エラーにならない）。
  - 実行して、`withRevisionBump` が（最初は、素通しの空実装にして）期待どおりの件数で失敗することを確かめてから、Step 2 へ。
- [ ] **Step 2: 実装する。**
  ```go
  // revisionBumpExclusions lists the routes that never change what the board endpoints return.
  var revisionBumpExclusions = []string{
      "POST /api/pr-titles", "POST /api/link-previews",
      "POST /api/auth/login", "POST /api/auth/firebase", "POST /api/auth/logout",
      "POST /api/auth/logout-all", "POST /api/auth/change-password", "POST /api/sessions/purge",
      "POST /api/projects/{id}/ai-chat", "DELETE /api/projects/{id}/ai-chat",
      "POST /api/projects/{id}/ai-chat-images",
      "POST /api/items/by-number/{number}/ai-chat", "DELETE /api/items/by-number/{number}/ai-chat",
      "POST /api/ai-chat-images/purge",
  }
  ```
  - 専用の `http.ServeMux`（`revisionBumpExcluded`）に、上の各パターンを登録し（ハンドラーは空）、`_, pattern := mux.Handler(r)` が空でなければ除外。
  - `bumpingWriter`: `http.ResponseWriter` を包む。仕様:
    - a. 最初に確定したステータスを記録する。`WriteHeader` が複数回呼ばれても、最初の 1 回（1xx を除く）だけを採用する。何も書かれずに戻ったら 200 とみなす。戻った後の上げの判定は、この記録を使う。
    - b. `WriteHeader(code)` と、最初の `Write`（暗黙の 200）で、`bumpOnce` を 1 回だけ呼ぶ。`Flush()` が、ヘッダーより先に呼ばれたときは、下の `ResponseWriter` が暗黙の 200 を送る前に、`bumpOnce(200)` を呼ぶ。
    - c. 1xx（`WriteHeader(103)` など）は最終ステータスではないので、`bumpOnce` の対象にせず、記録もしない。
    - d. `Unwrap()` を実装する。`ReadFrom`・`Push`・`Hijack` は実装しない（包むのは非 GET だけで、既存の `io.Copy`・`ServeContent`・`NewResponseController` を使う箇所は GET。`http.NewResponseController` は `Unwrap` 経由で下の `Flush` と `SetWriteDeadline` に届く）。
  - 上げる処理は、`kanban` パッケージの公開関数 `BumpBoardRevisionBestEffort(ctx context.Context, repo any)` 1 つに集める（Task 5 の CLI もこれを呼ぶ）。`repo` が `BoardRevisioner` を実装していれば、`context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)` で `BumpBoardRevision` を呼び、失敗は `slog.Error` に出すだけで、エラーを返さない。実装しないリポジトリでは何もしない。ここのテスト: 実装するリポジトリで `revisionBumps` が増える、実装しないリポジトリで何も起きない、失敗しても panic せず戻る、取り消し済みの context でも上がる。
  - `bumpOnce(code)`: `code` が 401・403・429・415 なら何もしない（1xx は対象外。下の `bumpingWriter` の仕様）。そうでなければ `BumpBoardRevisionBestEffort(r.Context(), h.repo)`。
  - ラッパー本体: メソッドが GET / HEAD / OPTIONS、または除外のルートなら、そのまま通す。そうでなければ `bumpingWriter` で包んで `secured.ServeHTTP`。戻った後に、ステータスが 401・403・429・415 以外なら、もう 1 回上げる（ハンドラーが何も書かなかった場合は、この 1 回だけ）。この「戻った後」の上げは `defer` で行い、ハンドラーが panic したときも走らせる（panic のときはステータスが不明なので、上げる側に倒す。`recover` はせず、`http.ErrAbortHandler` も含め、そのまま再 panic する。本番の `http.TimeoutHandler` は内側の panic を外へ再 panic する）。
  - ログは `slog.Error("board revision bump failed", "err", err)`（既存の `ai_chat_handler.go` と同じ `log/slog`）。
- [ ] **Step 2.5: 本番の組み立てを通すテストを 1 本足す。** 本番の `NewHandler` は、`cmd/server/wiring.go` の `withRouteTimeouts`（`http.TimeoutHandler`）の内側にあり、内側に渡る `ResponseWriter` は `Flusher` も `Unwrap` も持たない。`cmd/server/wiring_test.go` に、`buildHandler` を通して、(1) 書き込みの応答を受けた直後の GET（古い ETag 付き）が 200 で新しい内容になること、(2) タイムアウトで `r.Context()` が取り消された後も、内側のハンドラーが戻った後に上がること、を確かめるテストを足す（既存のテストの流儀に合わせる）。`Flusher` のテストは「包んでも壊れない」程度の位置づけ。
- [ ] **Step 3: `NewHandler` に組み込む。** Step 0 のとおり、`withOriginGuard` と `withSessionAuth` の外側で、`secured` を包む（`Origin` の拒否は 403 で、上げない）。テストを実行し、Step 1 のテストが通ることと、既存のテスト全体が通ることを確かめる。

## Task 4: 読む側（メモの適用）

コミットの境目の目安: 4a（Step 2〜3: 札・ヘルパー・`replyJSONWithETag` の変種）、4b（board、boardMeta、backlog への適用とテスト）、4c（getItem、getItemByNumber への適用と、権限変更後のテスト）。各段階の終わりで、`go test ./internal/kanban -count=1` が通る状態にする。4a は、ヘルパーを定義するだけで、ハンドラーはまだ使わない。4c の落とし穴は、`requireView` の前に置くので、権限の変更後に 304 が続かないことのテスト（Step 1 の「権限の変更後」）を、必ずこの段階で通す。

**ファイル:** 新規 `backend/internal/kanban/etag_revision_reply.go`、変更 `backend/internal/kanban/etag_reply.go`、変更 `backend/internal/kanban/handler.go`（5 つのハンドラー、`handler` 構造体に `etagMemo *etagMemo`、`NewHandler` で `newETagMemo()`）、新規 `backend/internal/kanban/etag_revision_reply_test.go`。

- [ ] **Step 1: 失敗するテストを書く（受け入れ条件 1, 2, 4, 5, 6, 7）。** 既存の `etag_reply_test.go` の流儀（`fresh()`、`NewHandler(repo)`、`requestWithETag`）に合わせる。`memoryRepo` の呼び出し回数のカウンタ（`boardCalls`、`getItemCalls` など）と、`revisionReads` を見る。
  - 変更なし: `board`（`projectId` なしは `boardCalls`、ありは `boardForProjectCalls`）、`boardMeta`（`boardMetaCalls`）、`backlog`（`backlogCalls`）、`getItem`（by-id。`getItemCalls`）、`getItemByNumber`（`getItemByNumberCalls`、`activeIDCalls`）のそれぞれで、1 回目の GET の ETag を付けた 2 回目が、304 で、対応する本体のカウンタが増えず、`revisionReads` が 1 増える（Task 1 で足したカウンタを使う）。
  - 変更後: テーブル駆動で、各ケースが「board を取得（ETag を保存）→ 非 GET の成功 → 同じ ETag で GET → 200 で新しい内容」を確かめる。非 GET は、アイテムの更新、設定の更新、ラベルの変更、ACL の変更、ユーザーの変更の 5 種類。使うエンドポイントは、`handler.go` のルート登録と、`memoryRepo` が実装している書き込みを `grep` で確かめて選ぶ。
  - 書いた直後: 書き込みの応答を受けた直後の GET（古い ETag 付き）が、必ず 200 で新しい内容になる。
  - 閲覧者の分離: 閲覧者 A の ETag を、閲覧者 B が付けて GET しても、メモで 304 にならず、B の権限で本体が作られる。未ログインの要求（`sessionOptional` のルート）は、メモを使わず、今までと同じ応答になる（`revisionReads` が増えない）。
  - 権限の変更後: 権限を持つ閲覧者が ETag を取得した後に、ACL の取り消し、アイテムの削除、ユーザーの無効化、ロールの降格のそれぞれを行うと、同じ ETag の GET が 403 / 404 / 401 になり、304 にならない（アイテム詳細の by-id と by-number、board、backlog）。
  - 期限: `etagMemo.now` を進めて 60 秒を過ぎると、本体を読む。当たっても期限は延びない。
  - 読みの失敗: `memoryRepo` の `BoardRevision` が失敗すると、メモを使わず、今までの経路で正しく応答する。メモも保存しない。
  - 既存の `etag_reply_test.go` の全テストと `TestBoardETagNotSharedAcrossACLViews` などが、変更なしで通る。
- [ ] **Step 1.5: 赤の確認。** `tryRevisionNotModified` を、まず常に `(nil, false)` を返すスタブにし、Step 1 のテスト（特に「本体を読むカウンタが増えない」）が、アサーションで失敗することを確かめる。
- [ ] **Step 2: ヘルパーを実装する。**
  ```go
  // revisionTicket carries what a handler needs to remember its answer in the memo after replying.
  type revisionTicket struct {
      memo *etagMemo
      key  memoKey
      rev  int64
  }
  // tryRevisionNotModified answers 304 when the memo already holds the client's ETag at the current
  // revision (no body query is issued). Otherwise it returns a ticket to pass to replyJSONWithETagTicket.
  func (h handler) tryRevisionNotModified(w http.ResponseWriter, r *http.Request) (t *revisionTicket, done bool)
  ```
  - 閲覧者がいない（`requestUserPtr(r) == nil`）、リポジトリが `BoardRevisioner` を実装しない、`BoardRevision` が失敗、のいずれも、`(nil, false)` を返し、今までの経路になる。
  - revision は、**本体を読む前に**読む（札の `rev`）。
  - 一致したら、`ETag` ヘッダーを付けて 304 を書く（`Content-Type` は付けない。`replyJSONWithETag` の 304 と同じ）。
- [ ] **Step 3: `replyJSONWithETag` に札を渡す変種を作る。** 既存の関数は残し、中身を、ETag を作って書く共通の内部関数に寄せる。札があれば、200 または 304 を書いた直後に `memo.put(key, rev, etag)`。`fail`（`json.Marshal` の失敗）では保存しない。
- [ ] **Step 4: 5 つのハンドラーに適用する。** 各ハンドラーの先頭（`board`、`boardMeta`、`backlog` は最初、`getItem` は `id(w, r)` の直後で `GetItem` の前、`getItemByNumber` は `taskNumber` の直後で、DB を読む `resolveByNumberProjectID`（`ListProjects` か `ActiveProjectID` を読む）と `requireView` の前。ここより後ろに置くと、304 でも SQL が走る）で `tryRevisionNotModified` を呼び、`done` なら戻る。本体を作った後の `replyJSONWithETag` を、札付きの変種に替える。既存の挙動（`requireView` の 403 / 404 は ETag を付けない）を変えない。
- [ ] **Step 5: 検証する。** `go test ./internal/kanban -count=1` 全体が通る。

## Task 5: 外から DB を書く経路（CLI と起動時）

**ファイル:** 変更 `backend/cmd/server/main.go`、`backend/cmd/import-history/main.go`、`backend/cmd/rewrite-origins/main.go`（と、あれば各 `main_test.go`）。

- [ ] **Step 1: 失敗するテストを書く（受け入れ条件 10）。** 3 つの `run` は DB に直結していて、単体ではテストできない（`cmd/server/main.go` の `run()` は MySQL に接続し、`import-history` は DSN の環境変数と `os.Open`、`rewrite-origins` の `run(getenv, args)` は DB に接続する）。そこで、次を切り出して、そこをテストする（挙動は変えない）。
  - 各 `cmd` は、`run` の最後の成功の分岐で、Task 3 で作った `BumpBoardRevisionBestEffort` を呼ぶ 1 行を足す（関数は Task 3 で作成・テスト済み）。呼ぶ位置を決める小さな関数（`cmd/rewrite-origins` の `finishRewrite(ctx, repo, dryRun bool, updated int)` など）に切り出し、次を単体でテストする。
    - `rewrite-origins`: `--dry-run` では上げない。更新が 0 件でも、実行が成功したら上げる（上げ損ねるより、余分に上げる方を選ぶ）。
    - `import-history`: インポートが成功したら上げる。失敗したら上げない。
    - `server`: 連鎖が全部成功した後に 1 回上げる（起動を止めない）。切り出した関数のテストは `kanban` 側の関数のテストで足りる。
  - 実行して、関数が未定義というコンパイルエラーで落ちることを確かめてから、Step 2 へ。
- [ ] **Step 2: 実装する。** 上の関数と、各 `cmd` の 1 行。失敗は、起動も終了コードも変えない。

## Task 6: 文書

**ファイル:** 変更 `docs/openapi.yaml`、変更 `README.md` または運用の文書（`docs/ai-ops-limits.md` は対象外。ETag・304 の運用が書かれている文書を `grep -rn "ETag" docs README.md` で探す）。

- [ ] **Step 1:** `docs/openapi.yaml` の ETag・304 の説明に、「変更がないときは、サーバーが revision で本体を読まずに 304 を返す」「書き込み（非 GET）のたびに revision が上がる」「メモの有効期限は 60 秒」を、周りの書き方（1〜2 文ごとの改行）に合わせて足す。304 の `security` は変えない。YAML が読めることを確かめる。`scripts/check-openapi-routes.py` が通る。
- [ ] **Step 2:** 運用の文書（あれば）に、`board_revision` の表、除外リスト、CLI の後の revision、DB を直接変更したときの最大 60 秒の古さを書く。無ければ、README の該当節に書く。

## Task 7: 計測と最終確認

- [ ] **Step 1: 変更前の数値を測る。** 使い捨ての MySQL に、アイテムを 200 件ほど入れ（`mysqlTestDB` の準備か、`INSERT` のスクリプトを `.claude/dev-flow/script-candidates/` に保存）、変更前のコード（`git stash` ではなく、`main` のワークツリーを一時的に作る。作ったワークツリーは自分で消す）で、ボードの GET に `If-None-Match` を付けて 20 回呼び、ハンドラー 1 回あたりの SQL の本数（MySQL の `Com_select` などのステータスの差、または `measured_sql_assert_test.go` の流儀）と所要時間の中央値を記録する。
- [ ] **Step 2: 変更後の数値を、同じ条件で測る。** SQL の本数は、既存の `sessionCounter(t, r, "Questions")`（`sprint_batch_integration_test.go`）で、ハンドラーを呼ぶ前後の差を取る。ハンドラーを通る全 SQL（認証を含む）が数えられるので、認証分を次のように分ける。
  - 基準: 認証だけを通る既存の軽い GET（実在するエンドポイントを `grep` で選ぶ）の差分を、認証分 A とする。
  - 変更後の、変更なしの 2 回目（`If-None-Match` 付き）の差分が `A + 1`（revision の読み 1 本）になることを、実 MySQL の統合テストとして固定する（受け入れ条件 9）。1 回目の差分と 2 回目の差分の違いが、本体を読む SQL の本数になる。
  - 所要時間は、同じ条件で 20 回の中央値を記録する。
  - 変更前（Step 1）は、同じ方法で、1 回目と 2 回目がどちらも `A + 本体の本数` になることを記録する。
- [ ] **Step 3: 全体の検証。** `cd backend && gofmt -l <変更したファイル> && go vet ./... && go test ./... -count=1`。実 MySQL の統合テストも通す。フロントは変えていないので、`frontend` のテストは対象外。
- [ ] **Step 4: 後片付け。** 起動した MySQL コンテナを、自分が起動した ID で止めて消す。一時ワークツリーを消す。数値は、PR の本文と、カードのコメント（かんばん）に書く。
