# カード 342 実装プラン: 添付画像の 304 で BLOB を読まない

実装後のテストファイル（`backend/internal/kanban`）: `ai_project_chat_image_meta_test.go`（メタの契約）、`ai_project_chat_image_etag_premise_test.go`（ETag の前提をソースで固定）、`ai_project_chat_image_content_http_test.go`（HTTP 契約・呼び出し回数・MySQL の HTTP）、`ai_project_chat_image_sql_recorder_test.go`（SQL 記録コネクタ）、`ai_project_chat_image_sql_test.go`（304 で `bytes` を選ばない MySQL のテスト）、既存の `ai_project_chat_image_cache_test.go`（ETag の形・ヘッダー）。

設計書: `docs/superpowers/specs/2026-12-18-card342-ai-chat-image-etag-design.md`。気をつける知見: 所有の確認（project × user）を 304 より先にする、ETag は内容が変わらない限り同じ値（不変の画像）、`Vary` と `Cache-Control` を 304 でも付ける、リポジトリの実装（MySQL とメモリ）を両方直す、テストは「呼ばれないこと」を記録で確かめて、記録が効いていること（200 では `bytes` が出る）も確かめる。

検証: `cd backend && go vet ./... && go test ./...`（MySQL のテストは `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` と `-p 1`）、`cd frontend && npm test -- --watch=false` と `npm run build`。

## Task 0: ベースライン

- [ ] MySQL を用意する（`docker ps` に `scrum-queue-mysql`（MySQL 8.4、127.0.0.1:3399）がある。無ければ `docker run` で disposable な MySQL を起動し、`scrumboard_numbering_test` を作る）。`export KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'`。
- [ ] 変更前に `cd backend && go test ./... -p 1 2>&1 | grep -- '--- FAIL' | sort > <scratchpad>/c342-base.txt` を保存し、以降の比較の基準にする（件数は取得した結果を使う）。フロントのベースラインは `cd frontend && npm test -- --watch=false`（2277 テスト通過）。

## Task 1: メタだけを読むリポジトリメソッド

- [ ] 先にテストを書いて赤を確認する。`GetProjectAIChatImageMeta` の契約テスト（MySQL とメモリで同じ表形式。スコープ: 他人・他プロジェクト・無い行は `ErrNotFound`、`MessageID`・`CreatedAt`・`ContentType` が返る）。（SQL に `bytes` 列が出ないことの確認は、記録ラッパーを作る Task 2b で行う。）赤は「メソッドが無いコンパイルエラー」→ 実装して緑の順で確かめる。`bytes` を更新する SQL が無いことを、ソースを読むテストで固定する: パッケージ内の非テストの `*.go`（`filepath.Glob("*.go")` から `_test.go` を除く。cwd はパッケージのディレクトリ）を読み、`project_ai_chat_images` を対象にした文だけを取り出す（`UPDATE project_ai_chat_images` から次の `WHERE` か `` ` `` まで、`INSERT INTO project_ai_chat_images`・`REPLACE INTO project_ai_chat_images` から次の `;` か `` ` `` まで。別テーブルの `ON DUPLICATE KEY UPDATE`（`ai_chat.go` など）は対象に含めない）。`UPDATE` の SET 句に `bytes` が無いこと（今は `message_id=?` のみ）、`REPLACE INTO project_ai_chat_images` が無いこと、`INSERT INTO project_ai_chat_images` に `ON DUPLICATE KEY UPDATE` が続かないことを確かめる。
- [ ] `model.go` に型 `ProjectAIChatImageMeta`（`ByteSize` なし）と `Repository` のメソッドを足し（コメントに「`bytes` は作成後に不変であることが ETag の前提」）、`ai_project_chat_image_repo.go`（MySQL）と `ai_project_chat_image_memory_test.go`（メモリ）に実装する。`Repository` を満たす型は grep で `MySQLRepository` と `memoryRepo`（`_test.go`）だけ。`backend/cmd/server/wiring_test.go` の `smallRepo` は `kanban.Repository` を埋め込むのでコンパイルは通り、画像の経路で新メソッドを呼ばない限り nil 埋め込みの panic は出ない（このカードでは変更不要。`cd backend && go vet ./... && go test ./cmd/server/...` で確かめる）。

## Task 2: 配信ハンドラーとメモリのテスト

- [ ] 既存のテストのヘルパーを直す: `getProjectAIChatImageContent(h, id, ifNoneMatch, sessionID)` に `projectID` を足す（既存の呼び出しはすべて 1 を渡す）、`uploadProjectAIChatImagePNG` もプロジェクト ID とセッションを引数にしてレスポンス JSON の `id` を返す。別ユーザー・別プロジェクトは `ai_project_chat_handler_test.go` の `member-session`（`repo.putSession`）と `newToolFixture` の `f.other` を使う。
- [ ] 先にテストを書く（メモリのリポジトリ。HTTP 契約は設計書の (a)〜(f) をサブテスト名の接頭辞にし、(d) だけは別の関数でコメントに記号を書く）: 304 のとき本文メソッドが呼ばれない（テストの型 `type countingImageRepo struct { *memoryRepo; metaCalls, bodyCalls int; bodyErr error }` が `GetProjectAIChatImageMeta` と `GetProjectAIChatImage` だけを上書きし、`bodyErr` が非 nil ならそれを返す。`NewHandler(repo Repository, ...)` に渡せ、`*memoryRepo` を埋め込むので型アサーションで見る他のインターフェースも昇格する。別ユーザー・別プロジェクトは `newToolFixture` の `member-session` と `f.other` を使う。`uploadProjectAIChatImagePNG` は id=1 固定なので、2 枚目以降が要るならレスポンス JSON の `id` を読むように直す）、ETag の形 `"<id>-<created_at の UnixMicro>"`、旧形式の ETag では 200、404 が 304 より先（所有者の正しい ETag を別ユーザー・別プロジェクトの URL に付けて 404、`ETag`・`Cache-Control` なし）、所有者の 304 に `Vary`・`ETag`・`Cache-Control` があり本文が空、200 のヘッダーと本文、メタの後に本文が `ErrNotFound`（フック付きラッパー）なら 404 でキャッシュ用ヘッダーなし。既存の `ai_project_chat_image_cache_test.go` の ETag の形の期待を直す。赤を確認する。
- [ ] `getProjectAIChatImageContent` を、メタ → 404 → ETag 照合（一致なら 304）→ 本文を読んで配信、に直す。`projectAIChatImageETag(meta ProjectAIChatImageMeta)` で作り、200 でも 304 の判定に使った同じ文字列を付ける。ヘッダーは 304 または本文の取得に成功した後にだけ付ける。

## Task 2b: MySQL の SQL 記録のテスト

- [ ] 記録用の `*sql.DB` の作り方: `mysql.ParseDSN(os.Getenv("KANBAN_TEST_DSN"))` で cfg を作り（`DBName` は `scrumboard_numbering_test` のまま、`mysqlTestDB(t, "")` と同じ DB）、`mysqlconfig.ApplyStandardDriverFlags(cfg)`、`mysql.NewConnector(cfg)` を自作ラッパーで包み、`sql.OpenDB` して `t.Cleanup` で Close する（`history_integration_test.go` の `TestMySQLImportHistoryWithStandardDriverFlags` を参考にする）。スキーマと所有者のセッション（`HandlerTestSessionID`）は `mysqlTestDB` が seed 済み。別ユーザー・別プロジェクトは `MySQLRepository.CreateUser` / `CreateSession` / `CreateProject` で作る。
- [ ] ラッパーの骨子（`go-sql-driver` の `mysqlConn` は非公開型で、`driver.Conn` を埋め込んでも `Prepare/Close/Begin` しか昇格しないため、型アサーションで転送する）: `recordingConnector{inner driver.Connector; rec *sqlRecorder}`（`Connect` で内側の conn を包んで返し、`Driver()` は内側のものを返す）、`recordingConn{inner driver.Conn; rec *sqlRecorder}`。`recordingConn` は次を、内側が実装していれば転送する（内側が `driver.ErrSkip` を返したらそのまま返す）: `driver.QueryerContext`（記録して転送）、`driver.ConnPrepareContext`（記録して転送）、`driver.ExecerContext`、`driver.ConnBeginTx`、`driver.SessionResetter`、`driver.Validator`、`driver.Pinger`、`driver.NamedValueChecker`。`sqlRecorder` は `sync.Mutex` で守った `[]string` と、リクエスト直前に消す `Reset()`・直後に読む `Snapshot()` を持つ。
- [ ] MySQL のテスト: 200 → 304 の間、304 では `bytes` 列（`\bbytes\b`）を選ぶ SQL が 0 回、200 では 1 回以上（記録が効いていること）。`GetProjectAIChatImageMeta` が実行する SQL に `bytes` 列が出ないこと（Task 1 の契約テストをここで補う）。MySQL でもヘッダーと認可の (a)(b)(c)(e)(f) を確かめる（(d) はメモリだけ）。

## Task 3: フロント

- [ ] 先にテスト（`project-ai-chat` のスペックに、履歴のサムネイルの `loading="lazy"` と `decoding="async"`）を書いて赤を確認し、`project-ai-chat.html` を直す。下書きのサムネイルは変えない。

## Task 4: 文書と検証

- [ ] `docs/verification.md` に確認項目（304 で `bytes` を読まない、ETag の形が変わるためデプロイ直後は 200 が出ても異常ではない（ローリング中は複数回）、200 のときの転送量は同じ、縮小サムネイルと `byte_size` 列は別カード、実画像のサイズ分布と本番の効果は未計測）を、既存の #341 の節の形に倣って足す。`docs/openapi.yaml`（3583 行付近）の当該エンドポイントの記述を直す: description の「304 時も所有者確認のため画像行を読む。…」を「メタだけを読み、304 では `bytes` を読まない」に、ETag の説明 `"<画像ID>-<バイト数>"` を `"<画像ID>-<created_at の UnixMicro>"` に。`docs/api.md` には画像の配信エンドポイントの記述が無い（grep 済み）ので変更しない。
- [ ] 変異で、新しいテストが落ちることを確かめる（確かめたら戻す。実行した変異と件数を `docs/verification.md` に残す）:
  - 304 のときも本文を読む → メモリの呼び出し回数のテストと MySQL の SQL 記録のテスト
  - 404 の判定を 304 の後ろにする → (a)
  - ETag を `id` だけにする、`UnixMilli` や秒に落とす → ETag の形のテスト
  - メタが `bytes` を読む → MySQL の契約テストと SQL 記録のテスト
  - 304 のヘッダー（`Vary`・`ETag`・`Cache-Control`）を外す、`Vary` の `Authorization` を外す → (b)
  - メタの所有の絞り込みを外す → (a) と契約テスト
  - キャッシュ用ヘッダーを本文の取得前に付ける → (d)
  - 旧形式の ETag を受け入れる → (e)
  - SQL の記録を無効にする → 200 で `bytes` を選ぶ SQL が 1 回以上のテスト
  - `UPDATE` の SET に `bytes=` を足す → ソースを読むテスト
  - `loading="lazy"` / `decoding="async"` を外す → フロントのスペック
- [ ] `go vet`、全テスト（ベースラインと比べて新しい失敗が無い）、フロントのテストとビルド、`git status` で自分のファイルだけであること。
