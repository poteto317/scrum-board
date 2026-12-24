# #401 ラベルをプロジェクトごとに分ける 第 2 段階 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** ラベルを 1 つのプロジェクトに属させ、一覧、作成、改名、削除、アイテムへの付与、AI の検索を、プロジェクトの中だけに効かせる。

**Architecture:** `labels.project_id` を足し、起動時の移行 `InitializeLabelProjects` が、今あるラベルとアイテムの組を名前と色を保ったまま分ける。確認はリポジトリの中で行い、参加していないプロジェクトのラベルは存在しないラベルと同じ応答にする。アイテムを移すときは、同じトランザクションでラベルを移動先のものに替える。

**Tech Stack:** Go / MySQL 8.4、Angular 22 / Vitest

**設計:** `docs/superpowers/specs/2026-12-24-card401-project-labels-design.md`（「出す順」の 2）。第 1 段階（#413）はマージ済みで、画面は `projectId` を送っている。

## Global Constraints

- 上限 200 件はプロジェクトごと。1 アイテム 20 件、名前 40 文字は変えない。
- 移すときの上限の文言: 「移動先のラベルが上限の200件を超えるため、移動できません。移動先のラベルを減らすか、このアイテムのラベルを外してから移してください。」（409）
- ロックの順: 列 → アイテム → `labels` → `item_labels`。ラベルを書く処理は、すべて `lockColumnRows` から始める。
- ラベルの JSON は `id`、`name`、`color` のまま変えない。
- 参加していないプロジェクトは、存在しないプロジェクトと、本文まで同じ応答にする。
- 絞り込み（`knownLabelIDs`）は変えない（#402）。

## 変えるファイル

- `label_migrate.go`、新規 `label_project_migrate.go`、`001_schema.sql`、`cmd/server/migrations.go`: 表の形と移行
- `label.go`、`model.go`: `Label.ProjectID`（`json:"-"`）、エラー、リポジトリの関数の形
- `label_repo.go`、`repository.go`: 読み書き、付与の確認、移動
- `label_handler.go`、`sprint_handler.go`、`http_transport.go`: 経路と文言
- `ai_project_search.go`、`ai_project_tool_search_items.go`、`ai_project_chat_context.go`、`ai_project_chat_post.go`: AI
- `frontend/src/app/label-manager-dialog.*`、`item-detail.html`: 説明の文言
- テストの偽のリポジトリ（`label_memory_test.go`、`handler_test.go`、`ai_project_chat_memory_test.go`、`cmd/server/wiring_test.go`）
- 文書: `docs/openapi.yaml`、`docs/api.md`、`SECURITY.md`、`README.md`

---

### Task 1: `projectId` のクエリの決め方を共用する名前にする

**Files:** `sprint_handler.go`（`resolveSprintProjectID` → `resolveQueryProjectID`）、`handler.go`（移す先）

- [ ] 名前を変えて `handler.go` へ移す。動きは変えない。説明は「projectId のクエリ。省いたときは使用中のプロジェクト。使えないものは ErrProject」。

### Task 2: 表と移行

**Files:** `label_migrate.go`、`001_schema.sql`、`migrations.go`、`migrations_test.go`、`mysql_test.go`、`project_integration_test.go`、新規 `label_project_migrate_test.go`

**Produces:** `func (r MySQLRepository) InitializeLabelProjects(ctx context.Context) error`

- [ ] **Step 1: 失敗するテストを書く**（実 MySQL）
  - 移行した表と `001_schema.sql` の表が同じ形（`tableShape`）。始まりの状態は、移行の前、列だけ足した、索引だけ替えた、移行済みの 4 つと、無くなったプロジェクトを指すラベルがある（外部キーの前で止まった）、`projects.created_by_user_id` がまだ無い（#400 より前の DB）の 2 つ。`InitializeProjectMembers` のテストと同じ書き方。
  - 移行の前の表に、次のラベルとアイテムを直接入れる。1 つのプロジェクトだけで使う、2 つで使う、使われていない、ゴミ箱とアーカイブのアイテムだけで使う。**アイテムごとの（名前、色）の一覧が前後で同じ**。id は、使っているうち最も小さい id のプロジェクトが引き継ぐ。使われていないものは、並び順で先頭のプロジェクトに入る（id が最小のプロジェクトと違う並びにして確かめる）。
  - 移行の後に、もう一度走らせても、`labels` と `item_labels` の全行（`updated_at` を含む）が同じ。
  - 同居の間の状態: 違うプロジェクトのラベルが付いている、同じ名前の正しいラベルも付いている、`project_id` が NULL の同じ名前のラベルが 2 つある（色は id の小さい方が残る）、移行先が 200 件ある。どれも、アイテムと違うプロジェクトのラベルが残らない。
  - 確認は `item_labels` と `labels` を直接引く。アイテムとラベルのプロジェクトが違う行が 0 件であることも見る（`attachLabels` は違うプロジェクトの行を隠すので、応答だけでは分からない）。
  - 4 つ同時に起動しても失敗しない。名前付きロックを別の接続で握ると待つ（`TestInitializeProjectAIChatWaitsForTheMigrationLockMySQL` と同じ書き方）。列のロックを別のトランザクションで握ると待つ。
  - `project_integration_test.go` は `projects` を落とすので、その前に `item_labels` と `labels` を落とす（外部キーで落とせなくなるため）。
- [ ] **Step 2: 落ちることを確かめる**（`InitializeLabelProjects` が無くコンパイルできない）
- [ ] **Step 3: 実装**

`labels` の DDL（`001_schema.sql` と `labelsDDL` の両方）は、`id` の次に `project_id BIGINT NOT NULL,` を置き、`UNIQUE KEY uq_labels_project_name_key (project_id, name_key)` と `CONSTRAINT fk_labels_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE` にする。`001_schema.sql` で `projects` より後にあることを確かめる。

```go
func (r MySQLRepository) InitializeLabelProjects(ctx context.Context) error {
	// conn とロックは InitializeProjectMembers と同じ形（labelProjectsMigrateLock）
	if _, err := r.addColumnIfMissing(ctx, "labels", "project_id",
		`ALTER TABLE labels ADD COLUMN project_id BIGINT NULL AFTER id`); err != nil {
		return err
	}
	if err := r.addIndexIfMissing(ctx, "labels", "uq_labels_project_name_key",
		`ALTER TABLE labels ADD UNIQUE KEY uq_labels_project_name_key (project_id, name_key)`); err != nil {
		return err
	}
	// uq_labels_name_key があれば外す
	if err := r.splitLabelsByProject(ctx); err != nil {
		return err
	}
	// 外部キーが無ければ、1 つの ALTER TABLE で MODIFY project_id BIGINT NOT NULL と ADD CONSTRAINT を行う
}
```

`splitLabelsByProject` は 1 つのトランザクションで、`lockColumnRows` の後に次の文を順に実行する。0 は外部キーが付く前だけ意味がある。外部キーの無い間に、前の版がラベルの入ったプロジェクトを削除すると、無いプロジェクトを指すラベルが残り、外部キーを足せず、起動できなくなるため。外部キーが無いときだけ実行する。

```sql
-- 0. 無くなったプロジェクトのラベルを、入れる先が決まっていないものに戻す
UPDATE labels l LEFT JOIN projects p ON p.id=l.project_id SET l.project_id=NULL
WHERE l.project_id IS NOT NULL AND p.id IS NULL;

-- 1. 入れる先が決まっていないラベルを、使っている最小のプロジェクト（無ければ先頭 = ?）に入れる
UPDATE labels l
JOIN (SELECT MIN(w.id) AS id, w.project_id, w.name_key
      FROM (SELECT n.id, n.name_key, COALESCE(MIN(c.project_id), ?) AS project_id
            FROM labels n
            LEFT JOIN item_labels il ON il.label_id=n.id
            LEFT JOIN items c ON c.id=il.item_id
            WHERE n.project_id IS NULL
            GROUP BY n.id, n.name_key) w
      GROUP BY w.project_id, w.name_key) d ON d.id=l.id
LEFT JOIN labels have ON have.project_id=d.project_id AND have.name_key=d.name_key
SET l.project_id=d.project_id
WHERE have.id IS NULL;

-- 2. 違うプロジェクトのラベルが付いているアイテムのために、足りないラベルを作る
INSERT INTO labels(project_id, name, name_key, color)
SELECT s.project_id, l.name, l.name_key, l.color
FROM (SELECT c.project_id, x.name_key, MIN(x.id) AS id
      FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels x ON x.id=il.label_id
      WHERE NOT (x.project_id <=> c.project_id)
      GROUP BY c.project_id, x.name_key) s
JOIN labels l ON l.id=s.id
LEFT JOIN labels have ON have.project_id=s.project_id AND have.name_key=s.name_key
WHERE have.id IS NULL
ORDER BY s.id, s.project_id;

-- 3. 同じ名前のラベルを付ける
INSERT IGNORE INTO item_labels(item_id, label_id)
SELECT il.item_id, own.id
FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels l ON l.id=il.label_id
JOIN labels own ON own.project_id=c.project_id AND own.name_key=l.name_key
WHERE NOT (l.project_id <=> c.project_id);

-- 4. 違うプロジェクトのラベルを外す
DELETE il FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels l ON l.id=il.label_id
WHERE NOT (l.project_id <=> c.project_id);

-- 5. 残った NULL のラベルを消す
DELETE FROM labels WHERE project_id IS NULL;
```

先頭のプロジェクトは `SELECT id FROM projects ORDER BY position, id LIMIT 1` で引く。`listAllProjects` は使わない。後の `InitializeProjectMembers` が足す `created_by_user_id` を読むので、#400 より前の DB から上げると起動できなくなる。プロジェクトが 0 件なら `?` に NULL（`sql.NullInt64`）を渡し、ラベルは 5 で消える（`InitializeProjects` が 1 件を作るので、普通は起きない）。

`migrationSteps` では `InitializeLabels` の直後に置く。前提: `InitializeProjects` と `InitializeColumnScopes`（`lockColumnRows` が `project_ids` を読む）は前にある。`items.project_id` も `InitializeProjects` が足す。

- [ ] **Step 4: 移行のテストが通ることを確かめる**（ほかのラベルのテストは、`CreateLabel` が `project_id` を入れる Task 3 の後に通る）

### Task 3: 一覧、作成、改名、削除

**Files:** `label.go`、`label_repo.go`、`label_handler.go`、`model.go`、`repository.go`（`dbError`）、`route_access_test.go`、`project_outsider_routes_test.go`、`label_handler_test.go`、`label_memory_test.go`、`label_test.go`、`card_lock_integration_test.go`、新規 `label_project_integration_test.go`。関数の形が変わるので直すだけのもの: `ai_project_chat_post.go`、`list_filter_handler_test.go`、`list_filter_integration_test.go`、`repo_sql_helpers_integration_test.go`、`doubled_text_page_integration_test.go`、`label_ai_test.go`、`cmd/server/wiring_test.go`

**Produces:**

```go
ListLabels(ctx context.Context, projectID int64) ([]Label, error)       // 使えなければ空
ListUsableLabels(ctx context.Context) ([]Label, error)                  // 使える全プロジェクトのもの。AI のまたがる検索用
CreateLabel(ctx context.Context, projectID int64, in LabelInput) (Label, error) // 使えなければ ErrProject
UpdateLabel(ctx context.Context, id int64, p LabelPatch) (Label, error) // 使えなければ ErrNotFound
DeleteLabel(ctx context.Context, id int64) error                        // 同上
```

`Label` に `ProjectID int64` を `json:"-"` で足す。`MaxWorkspaceLabels` は `MaxProjectLabels` に名前を変える。

- [ ] **Step 1: 失敗するテスト**
  - 経路（メモリ）: 両方の参加者が、同じ名前を 2 つのプロジェクトに作れる。同じプロジェクトでは 409（ラベルの重複の文言）。A で改名、削除しても B のラベルとアイテムは変わらない。上限はプロジェクトごと。`projectId` を省くと使用中のプロジェクト。使えるプロジェクトが無い人は `GET` が空、`POST` が 400。不正な `projectId` は 400。
  - `outsiderCases` に 4 経路を足し（`GET` と `POST` は `?projectId={P}`、`PATCH` と `DELETE` は `/api/labels/{X}`。`POST` と `PATCH` は、管理者なら成功する本文を付ける）、`outsiderFixture` にプロジェクト 2 のラベル（id 11、アイテムにも付ける）を足す。分類の表で 4 経路を `routeProject` に移す。
  - 実 MySQL: 上の一覧、重複、上限、参加していない人の改名と削除（行が変わらない）。参加していない人は `withProjectAccess(ctx, someProjects(...))` で作る（何も入れない `ctx` は全プロジェクトを使える）。
  - `card_lock_integration_test.go` の `writers` に `CreateLabel` を足す。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**
  - `CreateLabel` は、列のロックの後に `listProjects` で使えるかを確かめ、件数はそのプロジェクトだけを `FOR UPDATE` で数える。
  - `UpdateLabel` と `DeleteLabel` は、行を `FOR UPDATE` で読んでから `projectAccessFrom(ctx).allows(l.ProjectID)` を確かめる。
  - `dbError` は 判定する名前を `uq_labels_project_name_key` に替える（移行の後に古い索引は無い）。
  - `GET` で省いて、使えるプロジェクトが無いとき（id が 0）は空の一覧。
- [ ] **Step 4: 通ることを確かめる**

### Task 4: AI

**Files:** `ai_project_search.go`、`ai_project_tool_search_items.go`、`ai_project_chat_context.go`、`ai_project_chat_post.go`、`label_ai_test.go`、`ai_project_chat_repo_test.go`、`ai_project_chat_memory_test.go`

- [ ] **Step 1: 失敗するテスト**
  - プロジェクト 1 と 2 に同じ名前（大文字と小文字だけ違う）のラベルがある。またがる検索で両方のアイテムに当たる。プロジェクトの中の検索では、そのプロジェクトのアイテムだけ。
  - 知らない名前の候補: またがる検索では使える全プロジェクトの名前（重複なし）、使えないプロジェクトの名前は出ない。プロジェクトの中の検索では、そのプロジェクトの名前だけ。ほかのプロジェクトにしか無い名前は「知らない名前」になる。
  - プロンプトのラベルは、またがる会話でも会話のプロジェクトのものだけ。
  - 実 MySQL: `LabelKeys` の検索が、またがる検索で両方のプロジェクトのアイテムに当たり、違うプロジェクトのラベルの行には当たらない。
  - `label_ai_test.go` は、プロジェクト 2 のアイテムにプロジェクト 1 のラベルを付けているので、プロジェクトごとに作るように直す。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**
  - `ItemSearch.LabelIDs []int64` を `LabelKeys []string` に替える。

```sql
 AND EXISTS (SELECT 1 FROM item_labels il JOIN labels l ON l.id=il.label_id
  WHERE il.item_id=c.id AND l.project_id=c.project_id AND l.name_key=?)
```

  - `parseSearchLabels` は、知っている名前のキーの集合で確かめ、重複を除いたキーを返す。
  - `projectChatInput.labels` を `searchLabels` にする。プロンプトには `ListLabels(project.ID)`、検索には、またがるときだけ `ListUsableLabels`、そうでなければプロンプトと同じものを渡す。
  - またがる会話では、プロンプトのラベルの見出しに「このプロジェクトのもの。ほかのプロジェクトのラベルの名前も指定できる」と書く（`ai_project_chat_context.go`）。
  - `unknownLabelResult` の候補は、名前のキーで重複を除く。
- [ ] **Step 4: 通ることを確かめる**

### Task 5: アイテムへの付与と、移動

**Files:** `label_repo.go`、`repository.go`、`label.go`、`http_transport.go`、`handler_test.go`（偽のリポジトリ）、`card_lock_integration_test.go`、`label_project_integration_test.go`、`label_handler_test.go`

- [ ] **Step 1: 失敗するテスト**
  - 両方の参加者が、A のアイテムに B のラベルを付ける。`POST`、`PATCH`、`projectId` と移動元の `labelIds` を同時に送る `PATCH` の 3 つとも 400 で、行が変わらない。`projectId` と移動先の `labelIds` を同時に送ると、そのラベルになる。
  - 移動（実 MySQL）: 同じ名前がある（移動先の色と id）、無い（名前と色を写して作る）、大文字と小文字だけ違う、ラベルなし。違うプロジェクトのラベルの行が残っているアイテムを移しても、その名前が移動先に写る。移動元のラベルは残る。どの場合も `item_labels` を直接引き、そのアイテムの行が移動先のラベルの id と一致する（移動元の行が残っていない）ことを見る。履歴にラベルの変更が残らない。大文字と小文字が違うときは残る。
  - 上限（実 MySQL）: 移動先が 200 件で、作るラベルが 1 件あると `ErrLabelMoveLimit` になり、アイテムのプロジェクトも番号もラベルも変わらない。199 件で 2 件作ると断り、199 件で 1 件作ると通る。作るラベルが無ければ、201 件あっても移せる。経路では 409 と、決めた文言。
  - 読み出し: 違うプロジェクトのラベルの行を直接入れ、ボード、バックログ、アーカイブ、詳細に出ない。
  - 同時実行: 移動と、移動先のラベルの作成、改名、削除を並行させ、デッドロックと重複が無い。`card_lock_integration_test.go` の並びに、プロジェクトを変える更新を足す。
- [ ] **Step 2: 落ちることを確かめる**
- [ ] **Step 3: 実装**

`insertItemLabelsTx`、`replaceItemLabelsTx`、`verifyLabelsForShareTx`（`verifyLabelsExistForShareTx` から改名）に `projectID` を足し、`WHERE project_id=? AND id IN (...)` で確かめる。`attachLabels` は `JOIN items c ON c.id=il.item_id JOIN labels l ON l.id=il.label_id AND l.project_id=c.project_id` にする。

移動の規則は、DB を使わない `planLabelMove(attached, there []Label) (ids []int64, missing []LabelInput, err error)`（`label.go`）に置く。同じ名前のラベルの id と、作るラベルを返し、作ると上限を超えるなら `ErrLabelMoveLimit` にする。`moveItemLabelsTx(ctx, tx, itemID, projectID)` は、付いているラベルと移動先のラベルを読み、足りないものを作って、付け替える。

`UpdateItem` では、`UPDATE items` の後に、`labelIds` があれば `replaceItemLabelsTx`、無くてプロジェクトが変わるなら `moveItemLabelsTx` を呼ぶ。付いているラベルは、プロジェクトの条件を付けずに読む。`before.Labels` は、前の版が移したアイテムに残る、違うプロジェクトのラベルを隠しているので使わない。使うと、付け替えの削除でそのラベルが失われる。

`CreateLabel` も `insertLabelTx` を使う。`replaceItemLabelsTx` などのロックの順の説明を、移動でラベルを作ることに合わせて直す。

- [ ] **Step 4: 通ることを確かめる**

### Task 6: 画面の文言

**Files:** `label-manager-dialog.html`、`label-manager-dialog.ts`、`label-manager-dialog.spec.ts`、`item-detail.html`、`item-detail-move.spec.ts`、`projects.ts`、`projects.spec.ts`

- [ ] ラベル管理の見出しの下に「「〇〇」のラベルです。ほかのプロジェクトには影響しません。」。名前は `ProjectSession.projects()` から、`LabelsSession.projectId()` の id で引く。見つからなければ出さない。
- [ ] 詳細のプロジェクトの欄の説明に「ラベルは、移動先の同じ名前のラベルに替わります（色は移動先のものになります）。無ければ、移動先に同じ名前と色で作ります。」を足す。
- [ ] プロジェクトの削除の確認の文に「このプロジェクトのラベルも消えます。」を足す（`projects.ts`）。
- [ ] 移動が 409 で断られたとき、サーバの文言が欄の下に出て、アイテムもラベルも変わらないことを確かめる。

### Task 7: 文書

- [ ] `docs/openapi.yaml`: `GET` と `POST /api/labels` の `projectId`、400、プロジェクトごとの説明と上限。`PATCH` と `DELETE` の 404 の説明。アイテムの `labelIds` は、そのアイテムのプロジェクトのラベルだけ。`PATCH /api/items/{id}` の、移すときの付け替えと 409。AI チャットの説明のラベルの範囲。`python3 scripts/check-openapi-routes.py` を通す。
- [ ] `docs/api.md`: ラベルの節を足す。
- [ ] `SECURITY.md` 29 行目: 共有のものからラベルを外す。移したアイテムの履歴とラベルの名前が、移動先の参加者に見えることも書く。絞り込みの保存で、使えないプロジェクトのラベルの id があるかどうかが分かることを書く（#402 で直す）。
- [ ] `README.md`: 公開のときの注意（最初の起動でラベルを分けること、新しいプロジェクトは 0 件から始まること、使われていないラベルは先頭のプロジェクトだけに残ること、前の版へ戻さないこと、公開の直前にデータベースのバックアップを取ること、公開が終わるまでと失敗したときは、ラベルの変更と削除、プロジェクトの削除をしないこと、起動に失敗したら原因を直して公開し直すこと、プロジェクトを削除するとラベルも消えること）。

### Task 8: 全体の確認

- [ ] Go の全テスト（実 MySQL、メモリ）、`npm test`、`tsc`、`ng build`、prettier、gofmt（触ったファイル）を並行して走らせる。
- [ ] 確認の条件（使えるかの確認、`project_id` の条件、上限、列のロック、移行の各文）を 1 つずつ外し、テストが落ちることを確かめる。
- [ ] 手元の MySQL と新しいサーバをブラウザーで開き、2 つのプロジェクトで、作成、改名、移動、上限の文言、AI 以外の画面を確かめる。

## コミットの分け方

1. `refactor(api)`: projectId のクエリの決め方を共用する名前にする（Task 1）
2. `feat(api)`: ラベルをプロジェクトごとに分ける（Task 2、3。表を変えると作成も変えないと動かないため、分けない）
3. `feat(api)`: AI の検索でラベルを名前で絞る（Task 4。付与の確認を先に入れると、2 つのプロジェクトのラベルを使う AI のテストが書けないため、移動より先にする）
4. `feat(api)`: アイテムを移すと、移動先の同じ名前のラベルに替える（Task 5）
5. `feat(frontend)`: ラベルがプロジェクトごとであることを画面に書く（Task 6）
6. `docs`: API の仕様、運用の注意（Task 7）
7. `docs`: 第 2 段階のプラン

2 から 4 の途中の状態では、移したアイテムに移動元のラベルが付いたままになる。`attachLabels` の条件を 4 で足すので、表示からは消えない。
