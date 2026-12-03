# カード #265 search_items の全件数（matchCount） 実装プラン

設計書: `docs/superpowers/specs/2026-12-03-card265-cross-project-done-count-design.md`

**Goal:** AI チャットの `search_items` の結果に、条件に合う全件の数 `matchCount` を足す（窓がいっぱいのときだけ `COUNT(*)`）。

**気をつける知見:** L-1495（同じ条件の二重実装 → FROM/WHERE を 1 か所に）、L-203（プランのコードと実際のファイルを合わせる）。L-1624〜L-1627 は CSS・DOM のテストの知見だが、趣旨を借りる: テストは実装の詳細（SQL 文字列の全体など）ではなく契約・不変条件を見る（L-1624 の趣旨）、効くと信じた宣言・変異を外して確かめる（L-1626 の趣旨）、変異の結果を「実施状況」に残す。

**検証コマンド（`backend/` で）:** `go test ./internal/kanban/ -run 'Search|Count|Tool|Prompt' -count=1`、`go test ./... -count=1`、`go vet ./...`、`gofmt -l internal`。既存の `TestProjectItemSearchSQLEscapesAndBinds`（`ai_project_chat_repo_test.go`）は引数の並びの位置（`args[6]` など）を固定しているので、条件の順序を変えない。MySQL のテストは `KANBAN_TEST_DSN` が無いと skip（ローカルに MySQL が無いので、実行できない。テストは書き、SQL の文字列の構造は単体テストで固定する）。

## ファイル構成

- 変更: `backend/internal/kanban/ai_project_search.go`（`itemSearchFromWhere` の切り出し、`itemSearchCountSQL`、`CountItemSearch`）
- 変更: `backend/internal/kanban/model.go`（`Repository` に `CountItemSearch`）
- 変更: `backend/internal/kanban/ai_project_tool_search_items.go`（`MatchCount`、`searchItemsPage` の引数と補正）
- 変更: `backend/internal/kanban/ai_project_tool_executor.go`（窓がいっぱいのときだけ `CountItemSearch`）
- 変更: `backend/internal/kanban/ai_project_chat_context.go`・`ai_project_tools.go`（プロンプトとツールの説明）
- 変更（テスト）: `ai_project_chat_memory_test.go`（`memoryRepo.CountItemSearch`）、`ai_project_tools_test.go`（`failingToolRepo`、結果・呼び出し回数・失敗のテスト）、`ai_project_chat_repo_test.go`（SQL の構造のテストを `TestProjectItemSearchSQLEscapesAndBinds` の隣に足す。DB 不要で skip されない。MySQL の突き合わせは `mysqlTestDB` で skip されうる）、`ai_project_chat_context_test.go`（プロンプト）、ツール説明のテストは `ai_project_tools_test.go`。`ai_project_chat_repo_test.go` の import に `reflect`・`strings`・`time` が無ければ足す
- 新規（このカードの docs）: 設計書とこのプラン

## Task 1: 失敗するテストを先に書く（赤）

- [x] SQL の構造（`ai_project_chat_repo_test.go`。DB 不要）: 条件の組（空・列・語＋数字の語 `#12`・担当・期限・ラベル・プロジェクト内・横断）ごとに、`projectItemSearchSQL(p, s)` と `itemSearchCountSQL(p, s)` が、`FROM` 以降（`ORDER BY` / `LIMIT` の前）まで一致し、引数も同じであること。件数の SQL は `SELECT COUNT(*)` で始まり、`ORDER BY`・`LIMIT` を含まないこと。さらに、共有関数が条件を落とす変異を捕まえるため、条件ごとの断片（`c.column_id=?`・`LOWER(c.assignee)`・`c.due_at>=?`・`c.due_at<?`・`item_labels`・`c.title LIKE`・`n.item_number=?`・`c.view_access`・`c.project_id=?`）が、件数の SQL に直接含まれることも確かめる。横断（`projectID` 0）のとき、`itemSearchFromWhere` 内の強制 を通した件数の SQL に `item_comments` が出ないこと（プロジェクト内では語があれば出る）も確かめる。

```go
func TestItemSearchCountSQLSharesFromWhereWithTheList(t *testing.T) {
	col := int64(2)
	from := time.Date(2026, 11, 25, 15, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		project   int64
		search    ItemSearch
		fragments []string
	}{
		"empty":       {1, ItemSearch{}, []string{"c.deleted_at IS NULL", "c.project_id=?", "c.view_access"}},
		"column":      {1, ItemSearch{ColumnID: &col}, []string{"c.column_id=?"}},
		"terms":       {0, ItemSearch{Terms: []string{"abc"}}, []string{"c.title LIKE"}},
		"number term": {1, ItemSearch{Terms: []string{"12"}}, []string{"n.item_number=?"}},
		"assignee":    {0, ItemSearch{Assignee: "a"}, []string{"LOWER(c.assignee)"}},
		"due":         {0, ItemSearch{DueFrom: &from, DueTo: &from}, []string{"c.due_at>=?", "c.due_at<?"}},
		"labels":      {1, ItemSearch{LabelIDs: []int64{3, 4}}, []string{"item_labels"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			list, listArgs := projectItemSearchSQL(tc.project, tc.search)
			count, countArgs := itemSearchCountSQL(tc.project, tc.search)
			const head = "SELECT COUNT(*)"
			if !strings.HasPrefix(count, head) || strings.Contains(count, "ORDER BY") || strings.Contains(count, "LIMIT") {
				t.Fatalf("count sql: %s", count)
			}
			if !strings.Contains(list, strings.TrimPrefix(count, head)) || !reflect.DeepEqual(listArgs, countArgs) {
				t.Fatalf("list and count differ:\nlist=%s\ncount=%s\nlistArgs=%v countArgs=%v", list, count, listArgs, countArgs)
			}
			for _, frag := range tc.fragments {
				if !strings.Contains(count, frag) {
					t.Fatalf("count sql lacks %q: %s", frag, count)
				}
			}
		})
	}
}

func TestItemSearchCountAcrossProjectsSkipsCommentBodies(t *testing.T) {
	s := ItemSearch{Terms: []string{"abc"}}
	across, _ := itemSearchCountSQL(0, s)
	inProject, _ := itemSearchCountSQL(1, s)
	if strings.Contains(across, "item_comments") || !strings.Contains(inProject, "item_comments") {
		t.Fatalf("across=%s\ninProject=%s", across, inProject)
	}
}
```

- [x] MySQL の突き合わせ（`ai_project_chat_repo_test.go`。`TestProjectToolsRespectACLOnMySQL` の隣。`mysqlTestDB` を使うので `KANBAN_TEST_DSN` が無いと skip）: 条件の組ごとに `CountItemSearch` が `len(Search(FetchLimit=201))` と一致する（閲覧の条件・ゴミ箱・アーカイブ・横断を含む）。ローカルでは実行できないので、実施状況に「未実行」と書く。
- [x] （`memoryRepo` どうしの件数と一覧の突き合わせは、同じ `matchingCards` を使うので「偽物が偽物と一致する」だけで価値が無く、SRP の周回で削除した。SQL との一致は、SQL の構造テストと MySQL の突き合わせで見る）
- [x] `search_items` のツール（`ai_project_tools_test.go`）: (a) 既定の呼び出し（`limit` 10）で、合うアイテムが 12 件のとき、`total` は 11、`truncated` は `true`、`matchCount` は 12。(b) 合うアイテムが 3 件のとき `matchCount` は 3 で、`CountItemSearch` は呼ばれない（`failingToolRepo` に呼び出し回数 `countCalls` を足して確かめる）。(c) 窓がいっぱい（`limit` 20・`offset` 199 で 201 件を超えるデータ）のとき `total` は 201、`matchCount` は正確。(d) `offset` が `matchCount` を超えるとき（3 件で `offset` 5）、`items` は空で `matchCount` は 3 のまま（補正で 5 にならない）。`offset` が `matchCount` ちょうどでも同じ。(e) 状態が未知のとき `matchCount` は JSON に出ない。(f) 結果の文字数の制限で `items` が削られても `matchCount` は残る。(g) 件数の取得が失敗（`countErr`）したら、ツールのエラーになる。既存の表（`{"query":"x"}` と少ないデータ）では窓がいっぱいにならず件数の取得に届かないので、別のテストにする: `memoryRepo` に 2 件のアイテムを入れ、`limit` 1 の検索（`fetch` 2 で窓がいっぱい）を実行し、`failingToolRepo` の `CountItemSearch` が `countErr` を返すとき、`errors.Is(err, boom)`・`out == ""`・以降のツールも実行しないことを確かめる。`failingToolRepo` には `countErr error` と `countCalls int` を足し、`CountItemSearch` を上書きする（`countCalls++` の後に `countErr` を返し、なければ `memoryRepo` に任せる）。(h) 横断とプロジェクト内で、`matchCount` が違う。(i) 補正: `failingToolRepo` に `countOverride *int` を足し、`CountItemSearch` がそれを返せるようにする。窓がいっぱい（12 件、既定の呼び出し）の状態で件数を 5 に差し替えたとき、`matchCount` は `offset + len(items)`（`offset` 5 なら 10 以上）以上になる（補正を外す変異を捕まえる）。
- [x] プロンプトとツールの説明: `buildProjectChatSystem`（横断あり・なし）と `projectChatTools`（横断あり・なし）の文面に `matchCount` が含まれ、既存の `total` の文も残る。
- [x] 実行して赤を確認する（コンパイルエラーも赤）。

## Task 2: 実装（緑）

`ai_project_search.go`:

```go
// itemSearchFromWhere builds the FROM (items joined to item_numbers, which a number term needs),
// the WHERE and its arguments. The list query and the count query both use it, so they cannot
// disagree about what matches. projectID > 0 limits to that project; 0 means every project.
func itemSearchFromWhere(projectID int64, s ItemSearch) (string, []any) {
	var b strings.Builder
	b.WriteString(numberedCards + " WHERE c.deleted_at IS NULL")
	args := []any{}
	// 既存の projectItemSearchSQL の L110〜L152（project, view, column, assignee, due, labels, terms）を、
	// SELECT の接頭辞と ORDER BY / LIMIT を除いて、条件の順序を変えずにそのまま移す（引数の並びを固定する既存のテストがある）。
	return b.String(), args
}

func projectItemSearchSQL(projectID int64, s ItemSearch) (string, []any) {
	fromWhere, args := itemSearchFromWhere(projectID, s)
	var b strings.Builder
	b.WriteString("SELECT " + cardListFields + fromWhere)
	if s.SortByDue {
		b.WriteString(" ORDER BY c.due_at IS NULL, c.due_at ASC, c.id ASC")
	} else {
		b.WriteString(" ORDER BY c.updated_at DESC, c.id DESC")
	}
	fmt.Fprintf(&b, " LIMIT %d", itemSearchFetchLimit(s))
	return b.String(), args
}

// itemSearchCountSQL counts what projectItemSearchSQL would match without the LIMIT.
func itemSearchCountSQL(projectID int64, s ItemSearch) (string, []any) {
	fromWhere, args := itemSearchFromWhere(projectID, s)
	return "SELECT COUNT(*)" + fromWhere, args
}

// CountItemSearch is how many items SearchProjectItems (projectID > 0) or SearchViewableItems
// (projectID 0) would match, whatever the fetch limit.
func (r MySQLRepository) CountItemSearch(ctx context.Context, projectID int64, s ItemSearch) (int, error) {
	query, args := itemSearchCountSQL(projectID, s)
	var n int
	if err := r.DB.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count project items: %w", err)
	}
	return n, nil
}
```

`model.go` の `Repository`: `CountItemSearch(ctx context.Context, projectID int64, search ItemSearch) (int, error)`（コメント: SearchProjectItems / SearchViewableItems と同じ条件の件数。`FetchLimit` は無視）。

`memoryRepo`（テスト用）: `searchItems` の絞り込みと並べ替えを `matchingCards(projectID, s) []Item`（`FetchLimit` を使わない）に切り出し、`searchItems` は `matchingCards` の結果を `itemSearchFetchLimit` で切って `shapeItemSearchList` を掛ける。`matchingCards` の中で `projectID == 0` のとき `OmitCommentMatch = true` にする（`SearchViewableItems` も `CountItemSearch` も同じ 1 か所を通る）。`CountItemSearch` は `len(matchingCards)`。

`ai_project_tool_search_items.go`: `searchItemsOut` に `MatchCount *int \`json:"matchCount,omitempty"\`` を足す。`searchItemsPage(viewable, more, plan, columns, projectNames, counted int)` は、`items` を詰めた後に `counted = raiseMatchCount(counted, plan.Offset, len(out.Items))`、`out.MatchCount = &counted` とする。`raiseMatchCount` は純粋関数で、`shown == 0` のときは補正せず、それ以外は `max(counted, offset+shown)`。

`ai_project_tool_executor.go` の `searchItems`: `matches, more := searchFetchWindow(...)` の直後に、

```go
	visible, err := e.viewable(ctx, matches)
	if err != nil {
		return "", err
	}
	counted, err := e.matchCount(ctx, plan.Search, len(visible), more)
	if err != nil {
		return "", err
	}
```

を置く（`matchCount` は、窓がいっぱいでなければ閲覧できる件数 `len(visible)`（`total` と同じ基準）を返し、いっぱいのときだけ `e.repo.CountItemSearch(ctx, e.searchScope(), search)`。`searchScope()` は横断なら 0、そうでなければ `e.projectID`）。続けて `searchItemsPage(visible, more, plan, e.columns, e.projectNames, counted)` へ渡す。

プロンプトとツールの説明: `ai_project_chat_context.go` の既存の `total` の文の次に「件数を答えるときは、search_items の matchCount（条件に合う全件の数）を使う。一覧を読むときは total と truncated に従う。」を 1 行足す。`ai_project_tools.go` の `searchDesc`（横断あり・なしの両方の代入）に「結果は {matchCount, total, truncated, items}。件数を答えるときは matchCount（条件に合う全件の数）を使う。」を反映する。

- [x] 実装して Task 1 のテストを緑にし、`go vet ./...`・`gofmt -l internal`・`go test ./... -count=1` を通す。

## Task 3: 変異テスト

次を 1 つずつ入れ、指定のテストが赤になることを確かめて、元に戻す。変異の前に対象ファイルをスクラッチ（`/private/tmp/…/scratchpad/bak265/`。リポジトリ内には作らない）へコピーし、1 変異ごとにコピーから戻して `cmp` で一致を確かめる。結果は「実施状況」に表で残す。

| 変異 | 赤になるテスト |
| --- | --- |
| 件数の SQL に `ORDER BY`/`LIMIT` を付ける | SQL の構造 |
| 件数の SQL の `FROM` を `items c` だけにする | SQL の構造 |
| `itemSearchFromWhere` から列・担当・期限（From・To）・ラベル・語・番号の語・閲覧・プロジェクトの条件を 1 つずつ外す | SQL の構造（条件ごとの断片が件数の SQL に含まれること） |
| `itemSearchFromWhere` の `projectID == 0` の `OmitCommentMatch` の強制を外す | SQL の構造（横断で `item_comments` が出ない） |
| `matchCount` を `total`（`len(visible)`）に替える | 12 件の既定の呼び出し |
| `more` に関係なく常に `CountItemSearch` を撃つ | 呼び出し回数 |
| `more` のときも `CountItemSearch` を撃たない | 窓がいっぱいのテスト |
| `max(counted, offset+len)` の補正を外す | (i)（件数を差し替える補正のテスト） |
| 補正を `items` が空のときにも掛ける | (d)（3 件に `offset` 5 で `matchCount` が 3 のまま） |
| `omitempty` を外す（ポインターの nil で `null`） | 未知の状態 |
| 件数の失敗を握りつぶす（エラーを無視して `len(matches)`） | 失敗のテスト |
| プロンプトの `matchCount` を消す | プロンプトのテスト |

- [x] 結果を「実施状況」に残す。

## Task 4: 検証

- [x] `go test ./... -count=1`、`go vet ./...`、`gofmt -l internal`（出力なし）、`go build ./...`。
- [x] `git status --short` と `git diff --stat` で、変更が上のファイルと docs だけであること。
- [x] `Repository` を満たす他の型が無いこと（`grep -rn "func (.*) SearchProjectItems(" backend` で、実装の型が `MySQLRepository` と `memoryRepo` だけであること）。`cmd/server` の `smallRepo` はインターフェースを埋め込むので影響なし、`toolChatRepo` は検索が空を返すので `CountItemSearch` に届かない。
- [x] 設計書の事実（total の上限 `min(201, offset+limit+1)`、列が共通）が、実装後も正しいことを再確認する。
- [x] MySQL のテストは skip のままなので、実行していないことを実施状況に書く。

## Task 5: コミット（`/commit-ja`）

1. `fix: search_items の結果に条件に合う全件の数（matchCount）を足し、完了数などを数えられるようにする（#265）`（`ai_project_search.go`・`model.go`・`ai_project_tool_search_items.go`・`ai_project_tool_executor.go`・プロンプトとツールの説明・それらのテスト）
2. `docs: search_items の全件数の設計書と実装プランを追加する（#265）`

## 実施状況

- Task 1（赤）: SQL の構造・メモリの件数の突き合わせ・`search_items` の 9 本（窓を超える・小さい結果で COUNT 不要・offset 超過・201 件超・補正・未知の状態・文字数制限・横断/プロジェクト内・件数失敗）・プロンプトとツール説明のテストを先に書き、コンパイルエラーで赤を確認した。MySQL の突き合わせ（`TestCountItemSearchMatchesSearchMySQL`）も書いた。
- Task 2（緑）: `itemSearchFromWhere` の切り出し（既存の条件を順序を変えずに移し、既存の `TestProjectItemSearchSQLEscapesAndBinds` は緑のまま）、`itemSearchCountSQL`・`itemSearchFromWhere` 内の強制・`CountItemSearch`、`Repository` への追加、`memoryRepo`（`matchingCards` の切り出し）、`searchItemsPage` の補正、実行側（窓がいっぱいのときだけ COUNT）、プロンプトとツール説明を実装し、`go test ./internal/kanban/`・`go vet ./...`・`go build ./...` が成功。
- Task 3（変異テストの結果）: 次のとおり、すべて元に戻して `cmp` で一致を確認した。
  - 件数の SQL に `ORDER BY` を付ける / `FROM` を JOIN なしにする → 赤（SQL の構造）
  - `itemSearchFromWhere` から、project・view・column・assignee・dueFrom・dueTo・labels・title の語・番号の語を 1 つずつ `1=1` に替える（9 回）→ すべて赤（SQL の構造。dueTo・labels は既存のテストでは赤にならず、追加した断片の検査で赤）
  - `itemSearchFromWhere` の `OmitCommentMatch` の強制を外す → 赤（横断の件数で `item_comments` が出る）
  - 件数を読んだ行数のままにする → 赤（窓を超える・横断・補正）／常に COUNT → 赤（小さい結果）／COUNT を撃たない → 赤（窓を超える・失敗）
  - 補正を外す → 赤（補正のテスト）／空の `items` にも補正を掛ける → 赤（offset 超過）
  - `omitempty` を外す → 赤（未知の状態）／件数の失敗を握りつぶす → 赤（失敗）
  - プロンプトの `matchCount` の文を消す → 赤／ツール説明の文を消す（2 か所とも）→ 赤（最初は `{matchCount, …}` の記述が残って緑になったため、テストを文の一致に直した）
- Task 4（検証・未確認。MySQL のテストは未実行）: `go test ./internal/kanban/`・`./internal/aichat/`・`./internal/aiformat/`・`./internal/mysqlconfig/` 成功、`go vet ./...`・`go build ./...` 成功。`go test ./cmd/server/` の `TestWithAKeyTheProjectChatUsesToolsThroughTheRealChatter` は、変更を退避した main の状態でも同じ nil ポインターの panic（`cmd/server/wiring.go:88`）で失敗する既存の失敗（本カードの外）。`Repository` の実装の型は `MySQLRepository` と `memoryRepo`（と `failingToolRepo` の埋め込み）だけで、`cmd/server` の `toolChatRepo` は検索が空を返すので `CountItemSearch` に届かない。MySQL のテストは `KANBAN_TEST_DSN` が無く skip（ローカルに MySQL が無い）。実機（実際の AI チャット）で「完了は何件？」と聞いた確認は未実施。
- Task 5（コミット）: `/commit-ja` で 2 コミット（修正 → docs）。
