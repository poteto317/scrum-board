# マイグレーションの「列・索引・テーブルがあるか」の確認を共通ヘルパーにまとめる 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/379?project=1

## 目的

`backend/internal/kanban` のマイグレーションには、`information_schema` を引いて列・索引・テーブルの有無を確かめ、無ければ `ALTER TABLE` する処理が、ファイルごとに手書きされている。既にある `columnExists` / `indexExists` / `foreignKeyExists` / `tableExists` を使う形にそろえ、「無ければ足す」を 2 つのヘルパーにまとめる。振る舞いは変えない。

## 変えないこと

- 実行する DDL（`ALTER TABLE ...` の文字列）と、その順序。
- 「あるなら何もしない」という判定の結果。
- 公開している関数名（`InitializeXxx`）と、呼び出し側（`cmd/server`）。

## 変わること（決めたこと）

1. **存在確認の SQL の書き方。** 手書きの SQL は、テーブル名・列名を文字列に直接書いたものと、プレースホルダーで渡すものが混ざっている。ヘルパーはプレースホルダーで渡す。`information_schema` の同じ表を同じ条件で引くので、結果は同じ。
2. **エラーの文言。** ヘルパーは `check <table>.<column>: %w` / `add <table>.<column>: %w`（列）、`check <index>: %w` / `add <index>: %w`（索引）で包む。大半の箇所は今もこの形。次の 4 つだけ文言が変わる（起動時のログにだけ出る文字列で、テストも他のコードも参照していない）。
   - `check cards.assignee` / `add cards.assignee` → `check items.assignee` / `add items.assignee`
   - `check cards.backlog_position` / `add cards.backlog_position` → `items.backlog_position`
   - `check cards.position` / `add cards.position` → `items.position`
   - `coverage_records packages_json column check` → `check coverage_records.packages_json`
   （テーブルは既に `items` に改名済みで、`cards.` は古い名前が残っていただけ。）
3. **`pr_link_migrate.go` と `list_filter_migrate.go` の存在確認は、今もエラーを包まずに返している。** 置き換え後も包まずに返す（`r.tableExists` / `r.columnExists` をそのまま呼ぶ）。

## 新しいファイル `backend/internal/kanban/migrate_schema.go`

既存の 4 つを移し（中身は変えない）、2 つを足す。

```go
func (r MySQLRepository) tableExists(ctx context.Context, name string) (bool, error)          // table_rename_migrate.go から移す
func (r MySQLRepository) columnExists(ctx context.Context, table, column string) (bool, error) // column_rename_migrate.go から移す
func (r MySQLRepository) indexExists(ctx context.Context, table, index string) (bool, error)   // 同上
func (r MySQLRepository) foreignKeyExists(ctx context.Context, table, name string) (bool, error) // 同上

// addColumnIfMissing は table.column が無いときだけ ddl を実行する。実行したとき added は true。
// エラーは "check <table>.<column>" / "add <table>.<column>" で包む。
func (r MySQLRepository) addColumnIfMissing(ctx context.Context, table, column, ddl string) (added bool, err error)

// addIndexIfMissing は table に index が無いときだけ ddl を実行する。
// エラーは "check <index>" / "add <index>" で包む。
func (r MySQLRepository) addIndexIfMissing(ctx context.Context, table, index, ddl string) error
```

- `ddl` は完全な文（`ALTER TABLE ... ADD COLUMN ...`）を受け取る。`recurring_migrate.go` は今 `"ALTER TABLE recurring_rules ADD COLUMN "+c.ddl` を組んでいるので、呼び出し側で同じ文字列を組んで渡す。
- `added` を返すのは、`users.password_changed_at` が「列を足したときだけ既存行を埋める」ため。
- `columnCharsetIsASCII` は列名の改名のマイグレーション専用なので `column_rename_migrate.go` に残す。

## 置き換える場所

| ファイル | 今 | 置き換え後 |
| --- | --- | --- |
| `assignee_migrate.go` `due_at_migrate.go` `close_reason_migrate.go` `offset_y_migrate.go` `solution_migrate.go` `favorite_migrate.go` | 列の確認 → ALTER | `addColumnIfMissing` |
| `ai_chat_migrate.go`（`ensureAIUsageLimitTokensColumn`）`comment_migrate.go`（`migrateCommentCreatedByUserID`）`coverage_migrate.go`（`migrateCoveragePackagesJSON`） | 同上 | `addColumnIfMissing` |
| `deleted_at_migrate.go` | 列 → 索引 | `addColumnIfMissing` → `addIndexIfMissing` |
| `backlog_migration.go` `card_position.go` | 列 → 埋め直し → 索引 | `addColumnIfMissing` → 埋め直し（そのまま）→ `addIndexIfMissing` |
| `users_migrate.go` | `password_changed_at`（足したら UPDATE）、`firebase_uid`、`uq_users_firebase_uid` | `addColumnIfMissing`（`added` のときだけ UPDATE）、`addColumnIfMissing`、`addIndexIfMissing` |
| `roadmap_migrate.go` `item_acl_migrate.go` `project_migrate.go`（`migrateProjectColumns`）`recurring_migrate.go` `archive_migrate.go` | 列のループ | ループの中身を `addColumnIfMissing` |
| `archive_migrate.go`（索引のループ）`history_migration.go`（`ensureHistoryEvidenceURLIndex`）`pr_link_migrate.go`（`ensurePRURLLookupIndex`）`project_migrate.go`（`items_project_position`） | `indexExists` → ALTER | `addIndexIfMissing` |
| `project_migrate.go`（`migrateItemsProjectID` の `items.project_id`） | `columnExists` → ALTER | `addColumnIfMissing`（続きの処理はそのまま） |
| `sprint_migrate.go`（`migrateSprintsWeeklyRuleID` の `sprints.weekly_rule_id`） | `columnExists` → ALTER → 続けて FK と UNIQUE | `addColumnIfMissing`。今の制御の流れ（列が既にあるときに続きを行うかどうか）は変えない |
| `pr_link_migrate.go` | 関数 `tableExists(ctx, r, name)` と `hasPositionColumn` | 2 つを削除し、`r.tableExists(ctx, name)` と `r.columnExists(ctx, "item_pr_links", "position")` |
| `list_filter_migrate.go` | `listFilterHasColumn` | 削除し、`r.columnExists(ctx, "workspace_list_filter", column)` |

`history_migration.go` の `ensureHistoryEvidenceURLIndex` と `pr_link_migrate.go` の `ensurePRURLLookupIndex` は別々の関数で、互いを呼ばない。それぞれ `return r.addIndexIfMissing(...)` に置き換えるだけで、呼び出しは足さない。

`sprint_migrate.go` の `migrateSprintsWeeklyRuleID` は、今は列が既にあると FK と UNIQUE を行わずに終わる。置き換え後も `added` が false なら何もせずに終わる。

## 触らない場所と理由

- `ai_project_proposal_migrate.go` `ai_project_chat_migrate.go` `ai_project_chat_image_migrate.go`: 名前付きロックと同じ接続（`*sql.Conn`）で存在確認をしている。`r.DB` を使うヘルパーに替えると接続が変わる。
- `column_scope_migrate.go` と `users_migrate.go` の `InitializeUserAPIKeys`: ALTER が失敗したあとで列を確かめ直す（別のインスタンスが先に足した場合を成功にする）。ヘルパーとは失敗時の扱いが違う。
- `item_search_index_migrate.go`: 索引の追加に、待ち時間の上限つきの専用の関数（`addItemSearchIndex`）を使う。
- `item_acl_migrate.go` の `fk_items_created_by` の確認: `CONSTRAINT_TYPE` を見ない SQL で、`foreignKeyExists` とは条件が違う。
- `project_migrate.go` `sprint_migrate.go` の `IS_NULLABLE` の確認、`list_filter_migrate.go` の `listFilterHasNonNullColumn`、`column_rename_migrate.go` の中の他の SQL: 存在の確認ではない、または既にヘルパーを使っている。
- `numbering.go`: 採番の移行の中の手順で、今回は変えない。`item_numbers.project_id` の確認は確認のエラーを包まずに返していて、ヘルパーに替えると文言が増える。`fk_item_number_project` の確認は手書きのまま残す。

## テスト

- 既存のテスト（`go test ./...`）。マイグレーションは実 MySQL のテスト（`KANBAN_TEST_DSN`）で動くので、専用の MySQL コンテナ（手順は実装プランを参照。利用中の `scrumboard` の DB では実行しない）を使って `KANBAN_TEST_DSN` つきでも実行する。
- 新しいヘルパーの実 MySQL テスト `migrate_schema_integration_test.go`（`KANBAN_TEST_DSN` が無ければ skip）:
  - `addColumnIfMissing`: 列が無いとき足して `added=true`、2 回目は何もせず `added=false`。
  - `addIndexIfMissing`: 索引が無いとき足す、2 回目は何もしない。
  - 壊れた DDL を渡すと、`add <table>.<column>` / `add <index>` で始まるエラーになる。
  - テスト専用のテーブル（`migrate_schema_helper_test`）を作って使い、終わったら消す。既存のテーブルは変えない。

### 置き換えで名前を取り違えていないことの確認（置き換える前に書く）

ヘルパーのテストだけでは、呼び出し側が渡すテーブル名・列名・索引名と DDL の対応を確かめられない（名前を取り違えても、新しいスキーマでは何も起きずに通る）。そこで、置き換える対象のうち「列・索引を落として足し直す」既存のテストが無いものについて、実 MySQL のテストを足す。

- 形: 列（または索引）を落とす → `Initialize*` を 2 回実行する → `information_schema` で戻っていることを確かめる。表形式（テーブル名・列名または索引名・実行する `Initialize*`）で並べる。
- 対象（既存のテストに足す経路が無いもの）: `items.assignee`、`items.backlog_position`、item ACL の 3 列、`projects` の 4 列、`roadmap_nodes` の 3 列、`items.done_at` / `archived_at` と archive の 2 索引、`ai_usage.limit_tokens`、`item_comments.created_by_user_id`、`coverage_records.packages_json`、`idx_item_history_evidence_url`、`idx_item_pr_links_pr_url`、索引 `items_backlog_position`、索引 `items_project_position`（既存のテストは落とすだけで戻りを確かめていない）、`users.firebase_uid`、`users.password_changed_at`、`sprints.weekly_rule_id`。実装時に既存のテストをもう一度調べ、既にあるものは足さない。
- `users.password_changed_at` は、足したとき既存の行が `created_at` で埋まることと、2 回目の実行では値を上書きしないことも確かめる。
- `sprints.weekly_rule_id` は、足したとき FK（`fk_sprints_weekly_rule`）と UNIQUE が付くことも確かめる。
- `sprints.weekly_rule_id` の列が既にあるときは、FK と UNIQUE の処理を行わないことも固定する（今の振る舞い）。
- **置き換える前のコードで通ることを確かめてから**、置き換える（置き換えの前後で同じテストが通ることが、振る舞いを変えていない証拠になる）。
- 列を使う複合索引は、列より先に落とす（MySQL は列を落とすと複合索引からその列を外して索引を残すので、先に落とさないと索引の足し直しを確かめられない）。索引は、名前に加えて列数も確かめる。

## 気をつける知見

- L-296（リファクタリングで検証が抜ける）: 上の「置き換える前に書く」テストで防ぐ。
- L-791（起動時マイグレーションの列追加と参照の順序）: 順序を変えない。
- L-7600（変更理由の違う経路を 1 つのヘルパーに載せない）、L-309（共通化しない判断は根拠ごと記録する）: 「触らない場所と理由」に書いた。
- L-1326 / L-1513: `sprints.weekly_rule_id` は、列を足したあとで失敗すると FK と UNIQUE が補われない形だが、今回は振る舞いを変えないので直さない（直すなら別のカード）。

## 範囲外

- 名前付きロックの共通化（カード #380）。
- `*sql.Conn` を使うマイグレーションの共通化。
