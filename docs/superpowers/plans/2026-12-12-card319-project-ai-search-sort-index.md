# カード #319 実装プラン: 検索の更新日順を索引で済ませる

設計書: docs/superpowers/specs/2026-12-12-card319-project-ai-search-sort-index-design.md

実 MySQL のテストは、使い捨ての MySQL 8.4（127.0.0.1:3399）に `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` を付けて実行する。付けないとスキップされる。実 MySQL のテストは同じ DB を使うので、並行して流さない（`-p 1`）。

再利用する既存のもの（同名を作り直さない）: `mysqlTestDB(t, "")`（`001_schema.sql` を読んで DB を作り、`InitializeNumbers` まで済ませる。`mustInit` は不要）、`mustExec`（`origin_rewrite_integration_test.go`）、`MySQLRepository` のメソッド `r.indexExists(ctx, "items", name)`、`r.CreateProject(ctx, name)`、`r.CreateUser(ctx, UserCreateInput{...})`、`ItemSearchViewer{UserID, Admin}`、`projectItemSearchSQL(projectID, ItemSearch)`。

## Task 0: 変更前の失敗の一覧を取る

- [ ] 実装の前に main と同じコードで（`backend/` で、`KANBAN_TEST_DSN` を付けて）`go test ./... -count=1 -p 1` を流し、失敗したテスト名の一覧を `/tmp/base319.txt` に保存する（実装後は件数ではなく名前の差分で比べる）。

## Task 1: 骨組み（ビルドを通す。中身は空）

- [ ] `item_search_index_migrate.go`（新規）に、何もしない `InitializeItemSearchIndexes(ctx) error`（`nil` を返す）、何もしない `addItemSearchIndex(ctx, name, ddl string, lockWaitSeconds int) error`（`nil` を返す）、常に `false` を返す `isDuplicateKeyNameError(err error) bool` を足す。番号（1061）で判定する新しい関数を作る理由: 既存の `mysqlErrDuplicate`（`sprint_migrate.go`、文字列一致）は `already exists` まで拾い、`isDuplicateKey`（`user.go`）は 1062 用で、どちらも索引名の重複（1061）だけを選べない。

## Task 2: 失敗するテスト（赤の理由を確かめる）

- [ ] `item_search_index_migrate_test.go`（新規、MySQL 不要）: `TestIsDuplicateKeyNameError`。表: MySQL のエラー 1061 → true、ラップされた 1061（`fmt.Errorf("%w")`）→ true、別の `*mysql.MySQLError`（例 1062）→ false、`nil` → false、普通のエラー → false。骨組みでは 1061 の行が赤になる。
- [ ] `item_search_index_migrate_integration_test.go`（索引と移行）と `item_search_index_plan_integration_test.go`（実行計画）（新規、テスト名の接頭辞 `TestMySQLItemSearchIndex`）:
  - ヘルパー `itemSearchIndexColumns(t, db) map[string][]string`: `information_schema.STATISTICS`（`TABLE_NAME='items'`、`INDEX_NAME IN (…)`、`SEQ_IN_INDEX` 順）から索引名ごとの列順を返す。
  - `TestMySQLItemSearchIndexSchemaMatchesDesign`: `mysqlTestDB` が作ったままの状態（`001_schema.sql` 由来）で、2 本が設計どおりの列順（`idx_items_project_updated` は `project_id, deleted_at, updated_at, id`、`idx_items_updated` は `deleted_at, updated_at, id`）で存在する。スキーマに足す前は索引が無いので赤。この読み取り結果を `want` として次のテストでも使う。
  - `TestMySQLItemSearchIndexMigrationCreatesAndIsIdempotent`: 索引が既にあるときだけ `DROP INDEX`（`information_schema` を直接読むヘルパーで見る。移行の `indexExists` には頼らない。無いと 1091 で赤の理由がぶれるため）。`InitializeItemSearchIndexes` を 2 回呼び、2 回とも成功すること、索引が 1 本ずつあること、列順がスキーマ由来の `want` と同じであること（受け入れ条件 5）。骨組みでは「索引が作られない」で赤。
  - `TestMySQLItemSearchIndexAddTreatsAnExistingIndexAsDone`（決定的）: 索引が既にある状態で `addItemSearchIndex(ctx, 名前, DDL)` を直接呼ぶと、`ALTER` が 1061 を返しても成功すること（`indexExists` の確認を通らない経路の固定）。骨組みでは何もしないので緑になるため、この赤の確認は「索引が無い状態から呼ぶと索引が作られる」アサーションも足して行う（骨組みでは作られず赤）。
  - `TestMySQLItemSearchIndexAddReportsOtherErrors`: 存在しない表への `ALTER` が（1061 以外のエラーとして）エラーで返ること。
  - `TestMySQLItemSearchIndexAddGivesUpWaitingForTheLock`（PR レビューの指摘で追加）: `items` に開いたトランザクション（共有のメタデータロック）を置いて `addItemSearchIndex` を 1 秒の上限で呼び、1205 で返ること。30 秒の期限は、上限が外れたときにテストがハングしないためのもの。
  - `TestMySQLItemSearchIndexMigrationSurvivesConcurrentCalls`: 索引を同様に落とし、`InitializeItemSearchIndexes` を 4 本の goroutine で同時に呼ぶ（`sync.WaitGroup`、エラーはチャネルに集め、`t.Fatal` は goroutine の外）。全部が成功し、索引が 1 本ずつあること。
  - `TestMySQLItemSearchIndexPlanReadsInUpdatedOrder`:
    - データ: `CreateProject` で 2 つのプロジェクト（対象 A、別 B）を作る。`items` に直接、500 行ずつのまとめ `INSERT`（`column_id=1`、`project_id`、`title`、`description`、`solution=''`、`position`、`view_access`、`created_at`/`updated_at` をばらけた値、`created_by_user_id`）で A に 3000 行、B に 15000 行（対象を全体の小さな割合にする。5 割ずつだと、プロジェクト索引と全体の索引の見積もりがほぼ同じになり、統計のぶれで選ばれる索引が実行ごとに変わる。実際に全体実行で赤になった）。`item_numbers`（`item_id, project_id, item_number`）は `INSERT ... SELECT id, project_id, ROW_NUMBER() OVER (PARTITION BY project_id ORDER BY id) FROM items WHERE project_id IN (A, B)`。再帰 CTE は使わない（`cte_max_recursion_depth` の既定は 1000）。`description` は全行に共通の語（例 `lorem`）を含め、検索語は大半に一致させる。`view_access='restricted'` を 20 行に 1 行混ぜ、非管理者（`CreateUser` で作った member）が作成者の行、`item_acl_entries`（`item_id, user_id, capability='view'`）で許可された行、どちらでもない行を用意する。`ANALYZE TABLE items, item_numbers, item_acl_entries`。
    - 測り方: `projectItemSearchSQL(projectID, ItemSearch{Terms…, Viewer…})` の SQL に `EXPLAIN` を付けて流し、`rows.Columns()` で列名を取り、各列を `sql.NullString` に読む（`Extra` などは NULL になりうる）。複数行（`items`＝`c` と `item_numbers`＝`n`）のうち、`table` が `c` の行の `key` を見る。全行の `Extra` に `filesort` と `Using temporary` が無いこと、`type` が `ALL` でないこと。`FORCE INDEX` は使わない。
    - 期待の表（6 通り）: プロジェクト指定・検索語あり／なし × 管理者／非管理者 → 全部 `idx_items_project_updated`。プロジェクト横断（`projectID=0`）・検索語あり × 管理者／非管理者 → 全部 `idx_items_updated`。
    - テストのコメントに既知の限界を書く: 一致が少ない語では読む行数が減らない（`LIKE '%語%'` は索引に効かず、行ごとに主キーで読む）。このテストが固定するのは並べ替えの `filesort` が無いことまで。
  - 実装前の赤: スキーマに索引が無いので、`PlanReadsInUpdatedOrder` は `Using filesort`（または `Using temporary`）で赤になることを、テストの出力で確かめる（ビルドエラーが赤の理由ではないこと）。

## Task 3: 移行を実装する

- [ ] `InitializeItemSearchIndexes`: 2 本（名前・DDL）を表にして、`r.indexExists` で見て、無いときだけ `addItemSearchIndex` を呼ぶ。`addItemSearchIndex(ctx, 名前, DDL, ロック待ちの秒数)` は、専用の接続で `lock_wait_timeout` をその秒数（60 秒）に絞り、`ALTER TABLE items ADD INDEX <名前> (<列>), ALGORITHM=INPLACE, LOCK=NONE` を流す。`ALTER` が 1061 を返したら、別のインスタンスが先に作ったものとして成功にする。ロック待ちが切れた（1205）ときは成功とみなさずエラーで返す。接続はセッション設定を変えているので、プールに戻さず破棄する（`conn.Raw` で `driver.ErrBadConn`）。
- [ ] `isDuplicateKeyNameError`: `errors.As` で `*mysql.MySQLError` を取り、`Number == 1061` を返す。
- [ ] 移行の関数コメントに、`database/init/001_schema.sql` と同期するよう書く（`Keep in sync with database/init/001_schema.sql (items indexes)`）。

## Task 4: スキーマと呼び出しを足す

- [ ] `database/init/001_schema.sql` の `items` に、同じ 2 本の索引を足す。
- [ ] `cmd/server/main.go` の `InitializeDeletedAt` の後（`InitializeArchive` の前後どちらでもよい）に呼ぶ。`mysql_test.go` には足さない（スキーマ SQL から作る DB で、スキーマと移行の突き合わせを成り立たせるため）。
- [ ] ここで `SchemaMatchesDesign`、`PlanReadsInUpdatedOrder`、移行のテストが緑になる。

## Task 5: 検証

- [ ] `gofmt -l <変更したファイル>`（ディレクトリ全体には使わない）、`go vet ./...`。
- [ ] 実 MySQL を付けて `go test ./internal/kanban -run 'ItemSearchIndex|IsDuplicateKeyName|Search' -count=1 -v`。新しいテストが実行され SKIP でないことを `-v` で確かめる。
- [ ] 変異の確認（赤になることを確かめて戻す）。スキーマ側と移行側を分けて入れる:
  - スキーマ側 ①: `001_schema.sql` の `idx_items_updated` を消す → `SchemaMatchesDesign` と横断のケースが赤（`mysqlTestDB` は移行を呼ばないので隠されない）。
  - スキーマ側 ②: `idx_items_project_updated` の列を `(project_id, updated_at, id)` にして `deleted_at` を外す → `SchemaMatchesDesign` が赤。EXPLAIN のケースが緑のままなら、その事実を設計書に記録する（`deleted_at IS NULL` の定数条件が計画に効く／効かない）。
  - 移行側 ③: `indexExists` の確認だけを外す → 緑のまま（1061 の分岐が冪等を担う。冗長だが無害）。そう記録する。`indexExists` の確認と、`addItemSearchIndex` の 1061 の分岐を両方外す → `MigrationCreatesAndIsIdempotent` の 2 回目が赤。
  - 移行側 ④: `addItemSearchIndex` の 1061 を成功とみなす分岐を外す → `AddTreatsAnExistingIndexAsDone` が赤（決定的）。`isDuplicateKeyNameError` を常に `false` にする → `IsDuplicateKeyNameError` の表のテストが赤。`ConcurrentCalls` は `-count=5` で回し、赤が出ればその旨を、出なければ上の決定的なテストが固定していることを記録する。
  - 移行側 ⑤: 移行の列順を入れ替える → `MigrationCreatesAndIsIdempotent` が赤（スキーマ由来の `want` と比べるため）。
- [ ] `go test ./... -count=1 -p 1`（実 MySQL を付ける）。失敗したテスト名の一覧を `/tmp/base319.txt` と比べ、名前の差分が無いこと。
- [ ] `ai_project_search.go` が `git diff origin/main` に含まれないこと（受け入れ条件 4）。
- [ ] PR 本文に、6 万行で 2 本の `ADD INDEX` が約 140 ミリ秒だったこと、`items_project_deleted_at` が事実上不要になったので別カードの候補であること、一致が少ない語では読む行数が減らない既知の限界を書く。
- [ ] 使い捨ての実験用 DB（`scratch319`）は、自分が作ったものだけを消す。
- [ ] `docs/` を検索の索引・EXPLAIN で grep し、記述があれば合わせる。
