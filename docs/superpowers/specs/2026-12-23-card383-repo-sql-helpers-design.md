# リポジトリ層の SQL の組み立てと NULL の変換の重複をまとめる 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/383?project=1

## 目的

`backend/internal/kanban` のリポジトリ層には、既存のヘルパー（`placeholders` / `int64Args`、`nullInt64Ptr` など）と同じ処理を手書きした箇所がある。これをヘルパーの呼び出しに置き換える。あわせて、`perf_records` の 1 行の読み取り（一覧と 1 件取得で 2 回書かれている）を 1 つの関数にまとめる。振る舞いは変えない。

## 変えないこと

- 発行する SQL の文字列（`IN (?,?,…)` の区切りは `,` で空白なし）と、引数の順序・型。
- 返す値。NULL の列は nil ポインタ、値がある列は行ごとに別の変数を指すポインタになる。
- エラーの返し方。`GetPerfRecord` は行が無いと `ErrNotFound`、一覧は Scan のエラーをそのまま返す。
- Scan の列と宛先の順序。
- 公開している名前。

## 変わること（決めたこと）

振る舞いとして変わる点は無い。カードの記述から範囲と細部が次のように変わる。

1. **カードに無い同じ形の手書きも置き換える。** `IN` は `pr_link.go` の `attachPRURLs`。`IN` の引数だけの手書きは `card_command_template_repo.go`、`card_order.go` の `lockCardsInColumns`、`case_update_sql.go` の `buildIntCaseColumnUpdateSQL`（`?` は既に `placeholders` を使っている）。NULL の変換は `item_acl_store.go`（3 か所）、`backlog.go`、`trash.go`、`repository.go`（`scanCard` の `created_by_user_id`）、`project.go`（`GetProjectDrawMyMapEmbedURL`）、`roadmap_repo.go`（`parent_id`）、`ai_project_chat_image_repo.go`（2 か所）。どれも手書きとヘルパーが同じ結果になる。
2. **`item_acl_store.go` の `IN` は 2 か所。** 3 つ目の `strings.Join`（`ListRelatedPeersForView`）は `(?,?)` の組を並べるもので、`placeholders` では作れない。
3. **`int64Args` を使うのは、引数が id の列だけの箇所に限る。** `label_repo.go` の `attachLabels`、`related_item_read.go`、`pr_link.go` は、同じループで id から添字への対応表も作っている。ループは残し、`?` の組み立てだけを `placeholders(len(...))` にする。`pr_title_access.go` は引数が文字列なので `inList` の 1 行だけを替える。

### 手書きとヘルパーが同じになる根拠

- **区切り。** 手書きは `strings.Join(x, ",")`、`joinPlaceholders`（`,` で連結）、`[]byte` への `','` の追記の 3 通りで、すべて `placeholders(n)` と同じ `?,?,?` になる。`", "` を使う箇所は無い。
- **空の入力。** `placeholders(0)` は `""` で、空のスライスの連結と同じ。`int64Args(nil)` は長さ 0 の非 nil スライスで、手書きの `make([]any, 0)` と同じ。
- **前に固定の引数がある箇所。** `ai_project_chat_image_repo.go` の 3 か所は `projectID, userID` の後に id が並ぶ。`append([]any{projectID, userID}, int64Args(ids)...)` で同じ順になる。
- **ポインタ。** 手書きは列の値をローカル変数に写してそのアドレスを持つ。ヘルパーも同じで、呼ぶたびに別の変数になる。
- **`Valid` でないとき。** 手書きは宛先に触らず、ヘルパーは nil を代入する。置き換える全箇所で、宛先の構造体は直前に（ループなら繰り返しごとに）ゼロ値で宣言されていて、そのフィールドには他の代入が無い。`scanSprintItem` の `lead` の宛先にも `CreatedByUserID` は含まれない。結果はどちらも nil。

## 新しい関数・ファイル

### `backend/internal/kanban/sql_null.go`

`ai_project_proposal_repo.go` から 3 つを移す。中身は変えない。

```go
func nullInt64Ptr(v sql.NullInt64) *int64
func nullStringPtr(v sql.NullString) *string
func nullBoolPtr(v sql.NullBool) *bool
```

`placeholders` / `int64Args` は `case_update_sql.go` に置いたままにする。

### `perf_repo.go` の `scanPerfRecord`

```go
// scanPerfRecord reads one row of the perf record columns, with its samples and their summary.
// Errors are returned unwrapped.
func scanPerfRecord(s scanner) (PerfRecord, error)
```

- `scanner` は `repository.go` の既存のインターフェース（`*sql.Row` と `*sql.Rows` の両方が満たす）。
- 中の順序は今と同じ。Scan → `note` / `source` を `nullStringPtr` で変換 → `decodePerfSamplesJSON` → `applyPerfSampleSummary`。失敗したら `PerfRecord{}` とエラーを返す。
- 一覧はエラーをそのまま返し、成功したら要約の後で `rec.Samples = []PerfSample{}` を上書きする（コメントも残す）。
- 1 件取得は `return PerfRecord{}, dbError(err)` とする。今は `samples_json` の復元エラーが `dbError` を通らないが、`dbError` は `sql.ErrNoRows` と `*mysql.MySQLError` 以外をそのまま返すので、復元エラー（`encoding/json` のエラー）は今と同じ値になる。
- 2 つの `SELECT` の文字列は、列の並びが同じでも共通化しない（SQL の文字列を変えないため、また今回の対象は読み取りの側だから）。

## 置き換える場所

### `IN (?,?,…)`（13 か所）

| ファイル | 関数 | 置き換え後 |
| --- | --- | --- |
| `roadmap_repo.go` | `clearRoadmapVerifiedForItemIDsTx` | `placeholders` と `int64Args` |
| `roadmap_repo.go` | `deleteRoadmapLinksForItemIDsTx` | 同上 |
| `roadmap_repo.go` | `readRoadmapItemLinkChunk` | 同上 |
| `ai_project_chat_image_repo.go` | `AssertProjectAIChatImagesPending` | `placeholders` と `append([]any{projectID, userID}, int64Args(ids)...)` |
| `ai_project_chat_image_repo.go` | `ListProjectAIChatImagesByMessageIDs` | 同上 |
| `ai_project_chat_image_repo.go` | `attachProjectAIChatImages` | 同上 |
| `label_repo.go` | `attachLabels` | `placeholders(len(items))`（ループは残す） |
| `label_repo.go` | `verifyLabelsExistForShareTx` | `placeholders` と `int64Args` |
| `pr_title_access.go` | `prURLLinkedItemIDs` | `inList := placeholders(len(urls))`（引数のループは残す） |
| `item_acl_store.go` | `ListACLEntriesForItems` | `placeholders` と `int64Args` |
| `item_acl_store.go` | `ListItemACLByIDs` | 同上 |
| `related_item_read.go` | `attachRelatedItems` | `placeholders(len(cards))`（ループは残す） |
| `pr_link.go` | `attachPRURLs` | 同上 |

このほかに、`?` は既に `placeholders` を使っていて、id を引数に詰めるループだけを手書きしている 3 か所を直す。

- `card_command_template_repo.go`: `args := int64Args(cardIDs)`（後で `append([]any{templateID, pos}, args...)` に使う点は変えない）。
- `card_order.go` の `lockCardsInColumns`: `args := append([]any{projectID}, int64Args(columnIDs)...)`。
- `case_update_sql.go` の `buildIntCaseColumnUpdateSQL`: 最後のループを `args = append(args, int64Args(ids)...)` にする。

- 手書きのローカル変数 `placeholders` は、同じ名前の関数を隠すので削除する。
- `joinPlaceholders` は呼び出しが無くなるので削除する（テストからの参照も無い）。
- `strings` の import が不要になるのは `roadmap_repo.go`、`ai_project_chat_image_repo.go`、`label_repo.go`。`item_acl_store.go` と `pr_title_access.go` には他の使用が残る。

### NULL の変換

| ファイル | 関数 | フィールド | ヘルパー |
| --- | --- | --- | --- |
| `ai_chat.go` | `GetAIUsage` | `LimitTokens` | `nullInt64Ptr` |
| `comment.go` | `scanComment` | `CreatedByUserID` | 同上 |
| `attachment.go` | `getAttachment` | `CommentID` | 同上 |
| `attachment.go` | `ListAttachments` | `CommentID` | 同上 |
| `weekly_report_repo.go` | `ListWeeklyReportSuggestions` | `CreatedByUserID` | 同上 |
| `sprint.go` | `scanSprintItem` | `CreatedByUserID` | 同上 |
| `sprint.go` | `loadSprintItemACLStubsBySprint` | `CreatedByUserID` | 同上 |
| `item_acl_store.go` | `GetItemACLByNumber` | `CreatedByUserID` | 同上 |
| `item_acl_store.go` | `ListItemACLByIDs` | `CreatedByUserID` | 同上 |
| `item_acl_store.go` | `ListRelatedPeersForView` | `CreatedByUserID` | 同上 |
| `backlog.go` | `BacklogOrder` | `CreatedByUserID` | 同上 |
| `trash.go` | `scanTrashEntries` | `ACL.CreatedByUserID` | 同上 |
| `repository.go` | `scanCard` | `CreatedByUserID` | 同上 |
| `roadmap_repo.go` | `scanRoadmapNodeRecord` | `ParentID` | 同上 |
| `ai_project_chat_image_repo.go` | `GetProjectAIChatImage` | `MessageID` | 同上 |
| `ai_project_chat_image_repo.go` | `GetProjectAIChatImageMeta` | `MessageID` | 同上 |
| `perf_repo.go` | `scanPerfRecord`（新規） | `Note` / `Source` | `nullStringPtr` |
| `project.go` | `GetProjectDrawMyMapEmbedURL` | 戻り値 | 同上 |

### 行の読み取り

`perf_repo.go` の `ListPerfRecords` と `GetPerfRecord` が `scanPerfRecord` を呼ぶ。`database/sql` の import は残る。

## 触らない場所と理由

- `ai_chat.go` の `scanAIMessage`、`ai_project_chat.go` の `scanProjectAIMessages`（`tokenCountPtr`）、`sprint.go` の `scanSprint` の `Velocity`: `int64` から `int` への変換があり、今のヘルパーの型と違う。
- `sql.NullTime` の変換（`repository.go`、`roadmap_repo.go` の `verified_at`、`api_key.go`、`recurring.go`、`sprint.go` の `EndDate`）: 対応するヘルパーが無く、UTC 化・分への切り捨て・書式化など箇所ごとに違う加工がある。カードの範囲外。
- `recurring.go` の `IntervalStart`: 値を日付の長さに切り詰めてから持つ。
- `coverage_repo.go`、`project.go` の `GetProjectDrawMyMapEmbedURL` 以外の `sql.NullString`、`card_position.go` と `related_item.go` の `MAX`、`trash.go` の `doneAt`、ロックの結果（`GET_LOCK` / `RELEASE_LOCK`）: ポインタへの変換ではない。
- `roadmap_repo.go` の更新で `*int64` から `sql.NullInt64` を作る処理、`sprint.go` の `nullInt`、`perf_repo.go` の `nullablePerfText`: 逆向きの変換。
- `item_acl_store.go` の `ListRelatedPeersForView` の `(?,?)`、`sprint.go` の `(?,?,?)` の一括 INSERT: 組を並べる形で、`placeholders` の役割と違う。
- `todo_count.go` などの固定個数の `?`: SQL に直接書いてあるほうが読みやすい。
- `archive.go` の `archiveDoneCandidate` の `doneAt`: `sql.NullTime` で、対応するヘルパーが無い。

## テスト

### 今のテストが通る範囲

全 1264 件を 1 件ずつカバレッジ（`-covermode=count`）つきで実行して調べた（DSN なしの全件と、DSN なしで skip した 270 件を専用の MySQL コンテナで実行）。失敗は、権限が無くて元から失敗する `TestReplaceAndAppendProjectAITurnRollsBackOnInsertFailureMySQL` だけ。

- **対象の行はすべて、実 MySQL のテストだけが通る。** メモリ版のテストは 1 か所も通らない。`KANBAN_TEST_DSN` なしの実行は、今回の変更の検証にならない。
- **一度も実行されない箇所:**
  - `AssertProjectAIChatImagesPending` の `IN`
  - `prURLLinkedItemIDs` の `IN`
  - `ListAttachments` の `CommentID`（値あり・NULL の両方）
  - `GetItemACLByNumber` の `CreatedByUserID`（両方）
  - `GetPerfRecord` の Scan 以降（両方）
- **NULL の側しか通らない箇所:** `GetAIUsage`、`getAttachment`、`ListWeeklyReportSuggestions`、`ListItemACLByIDs`、`ListRelatedPeersForView`、`BacklogOrder`、`scanRoadmapNodeRecord`、`GetProjectAIChatImage`、`GetProjectAIChatImageMeta`、`ListPerfRecords` の `Note` / `Source`。
- **値ありの側しか通らない箇所:** `scanComment`。
- **両方通る箇所:** `scanSprintItem`、`loadSprintItemACLStubsBySprint`、`scanTrashEntries`、`scanCard`。
- `IN` の残り 11 か所は 1 件以上のテストが実行する。

行が実行されることと、値や SQL の文字列を assert していることは別なので、既存のテストを「確認済み」とは数えない。

### 置き換える前に書くテスト `repo_sql_helpers_integration_test.go`

実 MySQL（`mysqlTestDB` / `recordingMySQLDB`）を使う。**置き換える前のコードで通ることを確かめてから**置き換え、置き換え後も同じテストを通す。

1. **`IN` の 13 か所と、引数だけを直す 3 か所。**（`buildIntCaseColumnUpdateSQL` は SQL を発行しない関数で、既存のテストが SQL と引数を確かめていればそれで足りる。） 関数（公開していない関数は直接。トランザクションが要るものは開いて渡す）を 2 件以上の入力で呼び、次の 2 つを確かめる。
   - 記録した SQL に、その箇所の列名と `?` の並びを含む部分文字列がそのまま現れる（`deleteRoadmapLinksForItemIDsTx` は、先に呼ぶ関数の `SELECT` にも `item_id IN (?,?)` があるので、`DELETE FROM roadmap_node_items WHERE item_id IN (?,?)` まで含めて確かめる。ほかの例: `item_id IN (?,?)`、`id IN (?,?,?)`。`prURLLinkedItemIDs` は `l.pr_url IN (?,?,?)` と `h.evidence_url IN (?,?,?)`）。
   - 結果が入力した id の分だけになり、対象外の行が混ざらない・消えない。`ai_project_chat_image_repo.go` の 3 か所は、`projectID`・`userID`・id の値を互いに違う値にして、引数の順の取り違えで結果が変わるようにする。
   - `ListItemACLByIDs` は 201 件で呼び、記録した 2 本の SQL の `?` が 200 個と 1 個であることを、閉じ括弧まで含めて確かめる（分割した `chunk` の代わりに `ids` 全体を渡す取り違えは、結果にも文の本数にも現れない）。`attachProjectAIChatImages` は、入力に assistant のメッセージを混ぜる（`len(messages)` との取り違えを検出する）。
2. **NULL の変換の全箇所。** 各関数で、値がある行と NULL の行の両方を読み、値と nil を確かめる。複数行を返す関数では、値のある行を 2 つ置いて、それぞれが自分の値を持つことを確かめる（ポインタの使い回しを検出する）。2 つの行には互いに違う値（別の利用者・別のコメント・別のメッセージ・別の親）を入れる。`Note` と `Source` も違う文字列にする。値は、公開のリポジトリのメソッドで作れないものだけ SQL で直接入れる。
3. **`perf_records`。** `ListPerfRecords` と `GetPerfRecord` の全フィールド（`Note` / `Source` の有無、一覧の `Samples` が空で `SampleCount` と `MedianMsAvg` は元の値、1 件取得の `Samples`）を確かめる。`GetPerfRecord` は存在しない id と別のプロジェクトの id で `ErrNotFound`。壊れた `samples_json`（JSON としては正しい `{}` を入れる）では、一覧と 1 件取得の両方が `ErrNotFound` でないエラーを返す。

`recordingConn.ExecContext`（`ai_project_chat_image_sql_recorder_test.go`）は今は SQL を記録しない。テストの接続は `InterpolateParams=true` なので、`deleteRoadmapLinksForItemIDsTx` の `DELETE` が記録に残らない。`ExecContext` でも記録するように、テスト補助を直す（L-7906）。記録を使う既存のテストは、読み取りの SQL だけを見ているので影響しない。

足したテストは、実装を壊して落ちることを確かめる（少なくとも、区切りを `", "` にする、前置きの引数の順を入れ替える、NULL の変換を 1 か所 nil にする、の 3 つ）。

### 全体の確認

- `gotest.sh`（build・vet・全件）と `gotest.sh mysql`。
- `TestListChatImagesSQLSkipsVideoBytes` は `ai_project_chat_image_repo.go` のソースを読んで `CASE WHEN … END` の文字列を確かめる。その行は変えない。
- 置き換え後に、`_test.go` を除いて `grep` で次を確かめる。`strings.Join(holders` と `joinPlaceholders` は 0 件。`strings.Join(placeholders` は `item_acl_store.go` の `ListRelatedPeersForView`（`(?,?)` の組）の 1 件だけ。`Valid {` の残りは、`sql_null.go` のヘルパー本体と、「触らない場所と理由」に挙げたものだけ。

## 気をつける知見

- L-296（リファクタリングで検証が抜ける）: 対象ごとに、置き換える前に通るテストを書く。
- L-7906（`driver.Conn` を包んだ記録が、通らない経路のせいで空になる）: `ExecContext` の記録。
- L-7890（テストの名前だけで固定の範囲を広く書く）: 通る範囲はカバレッジで調べ、assert の有無は数に入れていない。
- L-309（共通化しない判断は根拠ごと記録する）、L-7600（変更理由の違う経路を 1 つのヘルパーに載せない）: 「触らない場所と理由」に書いた。

## 範囲外

- `sql.NullTime` や `int` への変換のヘルパーを足すこと。
- `perf_records` の `SELECT` の列の並びの共通化。
- メモリ版のリポジトリ。
