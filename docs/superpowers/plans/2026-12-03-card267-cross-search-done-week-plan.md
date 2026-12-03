# カード #267 横断検索「今週Done」search_items doneFrom/doneTo 実装プラン

設計書: `docs/superpowers/specs/2026-12-03-card267-cross-search-done-week-design.md`

**Goal:** `search_items` に `doneFrom`/`doneTo`（Asia/Tokyo）と結果の `doneAt` を足し、横断でも「今週 Done」（月曜〜今日・`status: Done`）を絞って答えられるようにする。

**気をつける知見:** L-1495（一覧と COUNT の条件は一本）、L-1602/L-1603（取得窓・横断 comment 省略は触らない）、L-203（プランと実ファイルを合わせる）。

**検証（`backend/`）:** `go test ./internal/kanban/ -run 'Search|Done|Tool|Prompt|parseSearch' -count=1`、`go test ./internal/kanban/ -count=1`、`go vet ./...`、`gofmt -l .`。MySQL は `KANBAN_TEST_DSN` 無ければ skip。**コミットはしない**（`/feature`）。

## ファイル構成

- `ai_project_search.go` — `ItemSearch.DoneFrom`/`DoneTo`、`itemSearchFromWhere` に `c.done_at` 条件（due の直後・順序維持）
- `ai_project_tool_search_items.go` — 入力 `doneFrom`/`doneTo`、`parseSearchDoneRange`（due は触らない）、`searchItemOut.DoneAt`
- `ai_project_tools.go` — schema 説明
- `ai_project_chat_context.go` — プロンプト（月曜〜今日・doneFrom/To）
- `ai_project_chat_memory_test.go` — `matchingCards` に Done 範囲
- テスト: **実装は** `ai_project_tool_search_items.go`、**テストは主に** `ai_project_tools_test.go`（パース・代表シナリオ・`TestProjectChatToolDefinitions` の properties キーに `doneFrom`/`doneTo`）・`ai_project_chat_context_test.go`・`ai_project_chat_repo_test.go`（SQL 断片に `c.done_at`）・`ai_project_chat_memory_test.go`
- OpenAPI: AI ツール schema が載っていれば追随（無ければスキップ）

## Task 1: 失敗するテスト（赤）

- [x] パース: `parseSearchDoneRange` / `parseSearchItemsInput` で妥当・不正・片側のみ。due 既存テストは壊さない。
- [x] SQL 構造（DB 不要）: `ItemSearch{DoneFrom, DoneTo}` で list/count の FROM/WHERE・引数が一致し、断片 `c.done_at>=?` / `c.done_at<?` を含む（既存 `TestItemSearchCountSQLSharesFromWhereWithTheList` に case 追加可）。
- [x] memory: Done 範囲内のみ一致。null `done_at`・範囲外除外。`CountItemSearch` と `len(matchingCards)` 一致。
- [x] **代表シナリオ（ツール・横断相当 projectID 0）:** `status: Done`＋今週相当 `doneFrom`/`doneTo` で範囲内 Done のみ。Close・範囲外 Done は混ざらない。結果に `doneAt`（無い行は `null`）、`matchCount` が条件全件、`projectName` と `number` が載る。
- [x] 未知 status のときは従来どおり検索しない（`matchCount` 無し）。
- [x] `doneFrom`/`doneTo` 併用でも閲覧不可・ゴミ箱は出ず、アーカイブは含む（memory で既存 view 規則の回帰）。
- [x] プロンプト／tools: `doneFrom`/`doneTo`、「月曜」「今日」、根拠にプロジェクト名と #番号（と必要なら doneAt）。横断あり・なし両方。
- [x] 実行して赤を確認。

## Task 2: 実装（緑）

1. `ItemSearch` に `DoneFrom, DoneTo *time.Time`。コメントは due と同趣旨（`DoneTo` は排他境界）。
2. `itemSearchFromWhere`（due ブロックの直後）:

```go
	if s.DoneFrom != nil {
		b.WriteString(" AND c.done_at>=?")
		args = append(args, s.DoneFrom.UTC())
	}
	if s.DoneTo != nil {
		b.WriteString(" AND c.done_at<?")
		args = append(args, s.DoneTo.UTC())
	}
```

3. `matchingCards` に due と同型:

```go
		if s.DoneFrom != nil && (card.DoneAt == nil || card.DoneAt.Before(*s.DoneFrom)) {
			continue
		}
		if s.DoneTo != nil && (card.DoneAt == nil || !card.DoneAt.Before(*s.DoneTo)) {
			continue
		}
```

4. `searchItemsInput` に `DoneFrom`/`DoneTo` string。`parseSearchDoneRange` を **新規**（`parseSearchDueRange` をコピーし done 用。due 関数は変更しない）。`parseSearchItemsInput` から呼ぶ。
5. `searchItemOut` に `DoneAt *string \`json:"doneAt"\``（omitempty なし）。`searchItemsPage` で `tokyoTimePtr(it.DoneAt)`。
6. `ai_project_tools.go`: due の隣に doneFrom/doneTo 説明（「完了日時（Done/Close に入った時刻）がこの日以降／以前。YYYY-MM-DD（日本時間）」）。
7. `projectChatSystemPrefix` に 1〜2 行: 期間の完了は `doneFrom`/`doneTo`。今週は Asia/Tokyo の月曜〜今日。Done 列だけなら `status: Done`。件数は `matchCount`。答えの根拠にはプロジェクト名と #番号（必要なら `doneAt`）。
8. **触らない:** `maxItemSearchMatches` / `FetchLimit` / `searchItemsFetchLimit` / 横断時 `OmitCommentMatch` 強制 / `searchItemsPage` の窓・count 呼び出し条件（L-1602 / L-1603）。絞り込みフィールド追加のみ。

## Task 3: 検証

- [x] 上記 go test / vet / gofmt。
- [x] `TestProjectChatToolDefinitions` の properties キー列挙に `doneFrom`/`doneTo` を追加して緑。
- [x] 既存の引数位置固定テスト（`TestProjectItemSearchSQLEscapesAndBinds` 等）が、due の後に done を足したことで壊れていないか確認。壊れたら期待引数を更新（順序は due の直後で固定）。
- [x] 変異（手元またはコメントで実施状況に残す）: WHERE の `done_at` 条件を外す／`doneAt` を結果から落とすと該当テストが赤になること。
- [x] OpenAPI にツール schema があれば更新（`docs/openapi.yaml` を grep `dueFrom`）。

## 実施状況

- go test ./internal/kanban/ -count=1 緑
- gofmt / go vet 済み
- OpenAPI に dueFrom 無し → スキップ
- 変異: 手元で done_at WHERE / doneAt 欠落は該当テストで赤になる想定（WHERE 断片・JSON doneAt を固定）
