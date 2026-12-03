# カード #265 プロジェクト横断で完了アイテム数を調べると失敗する 設計

## 背景

カード #265 は「プロジェクト横断で、完了したアイテムの数を調べようとすると失敗する」と報告している。再現手順・エラー内容は未記入（報告時点）。

## 現状と原因の調査

- 「プロジェクト横断」は、プロジェクトの AI チャットの横断検索（`crossProjectSearch`）。有効なとき、モデルは `search_items`（閲覧できる全プロジェクトのアイテムを検索）を使う。
- 列（Todo・Doing・Done など）は、プロジェクトごとではなく全体で共通（`Column` に `projectID` が無い。`Repository.Columns` は全体の並んだ列）。このため `status: "Done"` の絞り込みは、横断でも正しく働く（調べて確認した）。
- `search_items` の結果は `{total, truncated, items}`。`total` は「取得した窓の件数」であり、「全件の数」ではない。DB から読む行数は `searchItemsFetchLimit(offset, limit) = min(201, offset + limit + 1)` で、`limit` の既定は 10・最大は 20、`offset` の上限は 199。つまり既定の呼び出しでは `total` は最大 11、`limit` を最大にしても 21 で止まり、201 になるのは `offset` を大きく取ったときだけ（`maxItemSearchMatches` = 200）。`truncated` が `true`（窓がいっぱい）のとき、モデルは全件を見ていない。
- 既存のプロンプトは「`truncated` が `true`、または `total` が `items` より多いときは、`offset` で続きを調べるか、全件は見ていないことを答えに書く」と指示している（`ai_project_chat_context.go`）。
- 完了（Done）のアイテムは、少数のプロジェクトでも 11 件を超えるのが普通で、すると既定の呼び出しでも `truncated` が `true` になる。モデルは数を数える手段が無く（ページを送っても、`offset` の上限 199 で 200 件より先は見えない）、正しい件数を答えられない。これが「完了アイテム数を調べると失敗する」の原因だと考える（報告に再現の詳細が無いので、コードからの推定。実機のモデル応答では未確認）。

## カードを閉じる条件

1. 横断検索（と、プロジェクト内検索）の `search_items` の結果に、条件に合う全件の数（`matchCount`）が入る。取得窓（`limit`・`offset` で決まる読み取り行数。最大 201）を超えても正確な数になる。
2. `matchCount` は、閲覧できるアイテムだけの数（今の検索と同じ閲覧の判定。ゴミ箱は除く、アーカイブは含む）。閲覧できないアイテムの数は、`matchCount` にも `total` にも出ない。`COUNT` は SQL の閲覧の判定（`itemSearchViewSQL`）だけを使う。取得後に `e.viewable`（`viewableProjectItems`）が行う再判定は、SQL 側と同じ結果になる前提で、数えない（`itemSearchViewSQL` は `CanView` と同じ意味で、MySQL のテストが突き合わせている）。
3. `search_items` の説明とプロンプトで、「件数を答えるときは `matchCount` を使う。`total` は取得できた件数」とモデルに伝える。
4. `status` が列に無い場合など、検索しない結果（`unknownStatusResult`・`unknownLabelResult`）には `matchCount` を付けない（今のまま）。
5. 検索の絞り込み・並び・結果の件数・切り詰めの動作（`items`・`total`・`truncated`・`offset`）は変えない。他のツールと画面は変えない。

## 決めたこと

- **件数を数える処理を `Repository` に 1 つ足す。** `CountItemSearch(ctx, projectID int64, search ItemSearch) (int, error)`（`projectID` が 0 なら全プロジェクト。0 のときは、一覧と同じく、条件を組み立てる `itemSearchFromWhere` の中で `OmitCommentMatch = true` にする。一覧と件数の両方がそこを通るので、呼び出し側に任せず、食い違わない）。`SearchProjectItems` / `SearchViewableItems` と同じ絞り込み（閲覧の判定を含む）を使い、`COUNT(*)` を返す。
- **SQL の条件を 1 か所にまとめる。** `projectItemSearchSQL` の `FROM`（`numberedCards` の JOIN。語に数字があると `n.item_number` を使う）と `WHERE` と引数を組み立てる部分を `itemSearchFromWhere(projectID, search)` に切り出し、一覧（`SELECT … ORDER BY … LIMIT`）と件数（`SELECT COUNT(*)`）の両方から使う（条件を 2 か所に書いて、片方だけ直す事故を防ぐ。L-1495 と同じ原因）。`ORDER BY` と `LIMIT` は件数には付けない。
- **結果の形。** `searchItemsOut` に `MatchCount *int`（JSON は `matchCount`、`omitempty`）を足す。件数が 0 でも出すため、整数ではなくポインターにする。`searchItemsPage` は件数を受け取って詰める。結果の文字数の制限（`fitSearchItems`）で、`matchCount` は削らない（`items` の末尾から削る今の動作のまま）。
- **件数を数えるのは、取得窓がいっぱいのときだけ。** 検索は先頭から `fetch` 行を読む（SQL の `OFFSET` 無し）。読んだ行数が `fetch` に満たない（`more` が `false`）なら、条件に合う全件を読み切っているので、`matchCount` は閲覧できる件数（`total` と同じ基準）で確定し、`COUNT` は撃たない。窓がいっぱい（`more` が `true`）のときだけ `COUNT(*)` を撃つ。こうして、通常の検索（10 件程度）には負荷を足さない。`COUNT` は全件を走査するので、横断で語（`LIKE`）が付いたときの負荷は、窓がいっぱいの検索にだけ掛かる。窓がいっぱいの検索は、もともと一覧が全件を見られないので、数が欲しい場面である。プロジェクト内検索も同じ共通の結果の形（`searchItemsOut`）を使うので、同じ規則にする（コメント本文の一致を `COUNT` 側だけ外すことはしない。一覧と条件が割れるため）。
- **整合の約束。** 件数の取得は、検索の後に行う。`matchCount` は、`searchItemsPage` で、`items` が 1 件以上あるときだけ `max(数えた件数, offset + 返した items の件数)` に補正する（検索と件数の間にデータが変わっても、`items` より少ない件数をモデルに渡さない。`items` が空のとき、たとえば 3 件に `offset` 5 のときは、補正せず数えた件数 3 のまま）。`offset` が `matchCount` 以上なら `items` は空で、`matchCount` はそのまま。
- **検索と件数の間にデータが変わる** 可能性は許容する（2 つの読み取りは別の問い合わせ。数と一覧が 1 件ずれることがありうる。会話の応答の中の話なので、トランザクションにはしない）。
- **件数の問い合わせが失敗したとき。** 検索の失敗と同じく、ツールのエラー（`e.failed`）にする。検索が成功していても一覧を捨てる。`matchCount` を黙って省いて続けると、モデルが「窓の件数が全件」と読み、誤った件数を答えるため、失敗を伝えるほうが安全だから。
- **プロンプトとツールの説明は、用途で分ける。** 「件数を答えるときは `matchCount`。一覧を読むときは `total` と `truncated` に従う」と書く。プロンプトの既存の `total` の文は残し、その次に 1 行足す（置き換えない）。ツールの説明（`ai_project_tools.go` の `search_items`。プロジェクト内と横断の両方）にも同じ趣旨を足す。
- **上限は変えない。** `maxItemSearchMatches`（200）・`offset` の上限・`limit` の上限は変えない（カードの要求は「数を調べられる」こと。200 件を超える一覧を返すことではない）。

## 範囲外（別カード候補）

- 一覧を 200 件より先まで読めるようにすること。
- 件数の集計（状態ごとの内訳）を専用のツールにすること。
- 実機のモデル応答（実際の AI チャットで「完了は何件？」と聞く）での確認。AI の呼び出しにクレジットを使うので、この作業では行わず、テストで固定する。

## テスト

- `ai_project_search`（MySQL。既存の MySQL テストの流儀）: `CountItemSearch` が、窓（`FetchLimit`）を超える件数でも正確な数を返す。条件（列・ラベル・語・担当・期限）の絞り込みが、一覧と同じ件数になる。閲覧できないアイテムを数えない。ゴミ箱を数えない。アーカイブを数える。横断（`projectID` 0）と、プロジェクト内で数が変わる。
- 件数と一覧の突き合わせは、個別の SQL 文字列ではなく不変条件で書く: 条件の組（列・ラベル・語・数字の語（`#12` など。`n.item_number` を通る）・担当・期限・横断とプロジェクト内）ごとに、`Count` が `len(Search(FetchLimit=201))` と一致する（データが 201 件以内のとき）。閲覧の判定（restricted の作成者・view や edit の付与・他人・admin）でも一致する。`itemSearchViewSQL` と `CanView` を突き合わせる既存の MySQL テストは、`COUNT` も同じ述語の関数を通るので、そのまま効く（`COUNT` 側で別の閲覧の条件を書かない）。
- 窓がいっぱいでないときは `COUNT` を撃たない（呼び出し回数をテストで確かめる）。窓がいっぱいのときは撃つ。
- 単体（メモリの実装 `memoryRepo` と `search_items` のツール）: 結果に `matchCount` が入る。`items` が `limit` で切られても `matchCount` は全件。既定の呼び出し（`limit` 10）で、条件に合うアイテムが 11 件を超えるとき、`total` は 11 で止まり `matchCount` は全件。`limit` 20・`offset` 199 の呼び出しで、201 件を超えるデータのとき `total` は 201、`matchCount` は正確。`offset` が `matchCount` 以上のとき `items` は空で `matchCount` はそのまま。状態が未知の列のとき `matchCount` が出ない。件数の取得が失敗したらツールのエラー（`failingToolRepo` に `countErr` と `CountItemSearch` の上書きを足して確かめる）。結果の文字数の制限で `items` が削られても `matchCount` は残る。
- ツールの説明とプロンプトに `matchCount` が含まれる。
- 変異テスト: `COUNT` の絞り込みの条件を 1 つずつ外す、閲覧の判定を外す、`matchCount` を `total` に替える、`omitempty` を外す、件数の失敗を握りつぶす、をそれぞれ入れて、テストが赤になることを確かめる。

## 影響範囲

AI チャットの `search_items` の結果に項目が 1 つ増える（互換。既存の項目は変えない）。`Repository` にメソッドが増える（実装は MySQL とテスト用のメモリの実装。`Repository` を満たすための追加は、`failingToolRepo`（`memoryRepo` を埋め込む）には不要で、失敗の注入用の上書きだけ足す。`cmd/server` の `smallRepo` はインターフェースを埋め込むので影響なし、`toolChatRepo` は検索が空を返すので `CountItemSearch` に届かない。実装の前に `grep -rn "func (.*) SearchProjectItems(" backend` で、実装の型が `MySQLRepository` と `memoryRepo` だけであることを確かめる）。画面・API・データは変えない。
