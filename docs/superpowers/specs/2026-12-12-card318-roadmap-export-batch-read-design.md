# カード #318: ロードマップの書き出しで、ノードごとにアイテムを 1 件ずつ読まない

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/318?project=1

## 問題

ロードマップの書き出し（`exportRoadmapDrawMyMap`）は `enrichRoadmapNodes` を呼ぶ。この中の `enrichRoadmapNode` は、ノードごとに次を発行する。

1. `ListRoadmapItemLinks`（そのノードに紐づくアイテムの題名・列・削除/アーカイブの有無）
2. `ListACLEntriesForItems`（そのノードの紐づきの許可リスト）
3. 紐づきごとに `GetItem`（説明とソリューションの全文を含む 1 件の読み込み）。閲覧可否（`CanView`）に必要なのは `view_access`・`edit_access`・`created_by_user_id` の 3 列だけ。

ノードが M 件、紐づきが K 件のとき、約 `2M + M×K` 本以上の SQL を順に発行する。`GetItem` は 1 回の呼び出しで、本体の SELECT に加えて PR の URL・関連アイテム・ラベルの読み込みも行うので、`M×K` の係数は 1 より大きい。書き出しを押したときだけ起きる（ホットパスではない）。見積もりで、計測はしていない。

## 決めたこと

- **ノードをまたいでまとめて読む。** `enrichRoadmapNodes` は、全ノードの ID で紐づきを 1 回（件数が多ければ分割して数回）読み、紐づく全アイテムの ID で、閲覧に要る 3 列と許可リストをまとめて読む。ノードごとのクエリは無くす。
  - 紐づき: 新しいリポジトリのメソッド `ListRoadmapItemLinksForNodes(ctx, nodeIDs []int64) (map[int64][]RoadmapItemLink, error)`。SQL は `ListRoadmapItemLinks` と同じ結合・同じ並び（`item_number ASC`）で、`WHERE rni.node_id IN (...)` にする。ノード ID は重複を除き、`relatedPeerBatchSize`（200）ごとに分けて読む（1 文のプレースホルダーは 65535 個までで、それを超えないため。dev-flow-kit の知見 L-1118）。`RoadmapItemLink` には `NodeID` が無いので、SELECT に `rni.node_id` を足して、戻り値のマップのキーにする。紐づきの無いノードはキーを持たない（呼び出し側は、キーが無いことを空として扱う。旧メソッドは 0 件で `nil` を返すので、テストの比較は「長さ 0 は同じ」とみなす）。
  - 閲覧の 3 列: 既存の `listItemACLByIDs`（`items` の `deleted_at IS NULL` の行の `view_access`・`edit_access`・`created_by_user_id` だけを読み、200 件ごとに分ける）を、`ListItemACLByIDs` として公開し、`Repository` のインターフェースに加える。`GetItem` と同じく、削除済みのアイテムは返らず、アーカイブ済みは返る。`view_access`・`edit_access` が空文字なら `open` として読む（`scanCard` と同じ）。
  - 許可リスト: 既存の `ListACLEntriesForItems` を、アイテム ID を 200 件ごとに分けて呼ぶ（`pr_title_access.go` と同じ形）。このメソッドは許可リストのあるアイテムしかマップに入れない。キーが無いアイテムは ACL なし（`ACL=nil`）として評価する（今の `if acl, ok := aclByID[...]` と同じ）。
  - **アイテム ID は、全ノード分を集めて重複を除き、昇順にしてから** `ListItemACLByIDs` と `ListACLEntriesForItems` に渡す（同じアイテムが複数のノードに紐づくことがあるので、重複したままだと 200 件の境界をまたいで呼び出しが増える）。
  - **空のときは呼ばない。** ノードが 0 件なら紐づきの読み込みもしない。紐づきが 0 件ならアイテムの 3 列と許可リストの読み込みもしない。
- **存在しない・削除済みは「見えない」を保ち、DB のエラーは握りつぶさず返す（後者は挙動の変更）。** 今は `GetItem` のあらゆるエラー（削除済み・存在しないだけでなく、DB の障害も）が `canView=false` になり、書き出しは 200 で返る。新しい形では、`ListItemACLByIDs` の結果に無いアイテム（削除済み・存在しない）を `canView=false` にする点は同じ。一方、まとめ読みの呼び出しが DB のエラーを返したときは、書き出し全体を失敗（`fail`）にする。理由: DB の障害で一部のアイテムを「見えない」として黙って落とすと、書き出しが静かに欠けるため。
- **テスト用の `memoryRepo` にも 2 つのメソッドを足し、本番と同じ契約を守る。** `ListItemACLByIDs` は削除済みを返さず（アーカイブ済みは返し）、`ListRoadmapItemLinksForNodes` は `ListRoadmapItemLinks` と同じ並び（`item_number` の昇順）で返す。呼び出しを数える包みは、`Repository` を埋め込み、必要なメソッドだけ上書きする形にする。
- **判定は純粋な関数に切り出す。** 紐づき・3 列・許可リスト・閲覧者から、ノードの `RoadmapNode`（ステータスと見える項目）を作る部分は、リポジトリを呼ばない関数にして、表のテストで固定する。
- **正常系の書き出しの結果は変えない。** ノードの並び、`Items` の並び（`item_number` の昇順）、ステータス、`verifiedAt` の扱いは今と同じ。
- **`enrichRoadmapNodes` の呼び出し元は書き出しだけ。** 変更は書き出しの経路に限る。

## 受け入れ条件

1. 書き出しの SQL の数が、ノードの数に比例しない（テストで固定）。2 段で固定する。(a) ハンドラーのテスト: リポジトリの呼び出しを数える包みを使い、ノードが 2 件と 20 件（どちらも、各ノードに紐づきが 1 件以上。アイテム ID は 200 件以内）のとき、`ListRoadmapItemLinks` と `GetItem` が 0 回、`ListRoadmapItemLinksForNodes`・`ListItemACLByIDs`・`ListACLEntriesForItems` がそれぞれ 1 回であることを確かめる。(b) 実 MySQL のテスト: 接続を 1 本に絞り、`SHOW SESSION STATUS` の `Questions` の差で、ノード 2 件と 20 件の書き出しの SQL の本数が同じであることを確かめる。
1b. 空のとき: ノードが 0 件なら紐づきの読み込みをしない。紐づきが 0 件なら、アイテムの 3 列と許可リストの読み込みをしない（呼び出し回数のテスト）。同じアイテムが複数のノードに紐づいても、ID は重複を除いて 1 回で読む。
1c. まとめ読みのどれかが DB のエラーを返したら、書き出しは 500 になる（今は握りつぶして 200）。
2. 書き出しの結果が今と同じ。ノードごとの `Status`・`Items` を、見える項目と見えない項目（`view_access` が限定、許可リストあり、削除済み、アーカイブ済み）の組み合わせで確かめる（既存の書き出しのテストが通ることと、新しい表のテスト）。閲覧者の種類（未ログイン `user == nil`、無効化されたユーザー、admin、作成者、許可リストに入ったユーザー、入っていないユーザー）と、許可リストの種類（view のみ、edit のみ、無し）も表に入れる。見えない項目は、ノードの `Items` に題名が出ないこと（情報が漏れないこと）を、表で明示する。
3. `ListRoadmapItemLinksForNodes` が、ノードごとの `ListRoadmapItemLinks` と同じ結果を返す（実 MySQL のテスト。ノードが 200 件を超えて分割されるときも）。
4. `ListItemACLByIDs` が、削除済みを返さず、アーカイブ済みを返す。`view_access` が空文字の行は `open` として返る（実 MySQL のテスト）。
5. `ListItemACLByIDs`・`ListRoadmapItemLinksForNodes` は 200 件ごとに分けて読む（実 MySQL のテストで、201 件以上でも成功する）。許可リストを持つアイテムが、チャンクの境界（200 件目と 201 件目）にあるときも、許可されたユーザーに見える（書き出しの結果で確かめる）。

## 範囲外

- ロードマップの一覧・取得の API（書き出し以外）。ここは `enrichRoadmapNodes` を使っていない。
- `ListRoadmapItemLinks`（1 ノード版）の削除。本番コードの呼び出し元は、今回の変更で無くなる。`memoryRepo` の内部と、受け入れ条件 3 の「同じ結果」の基準として使うので、残す。
