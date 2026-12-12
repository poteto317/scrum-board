# カード #318 実装プラン: ロードマップ書き出しの N+1 をまとめ読みにする

設計書: docs/superpowers/specs/2026-12-12-card318-roadmap-export-batch-read-design.md

実 MySQL のテストは、使い捨ての MySQL 8.4（127.0.0.1:3399）に `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'` を付けて実行する。付けないとスキップされる。開発用の DB は使わない。

## Task 1: 判定の純粋な関数（特性テスト。リファクタの前後で緑）

- [ ] `roadmap_enrich_test.go`（新規）に表のテスト `TestBuildRoadmapNode`: 紐づき・閲覧に要る 3 列（`map[int64]Item`）・許可リスト（`map[int64]ItemACL`）・閲覧者から、`Status` と `Items` を作る。ケース: 見える／`view_access` 限定で見えない／許可リストで見える／削除済み（3 列の map に無い）／アーカイブ済み／紐づきなし。閲覧者は、未ログイン・無効化されたユーザー・admin・作成者・許可リストのユーザー・それ以外。許可リストは view のみ・edit のみ・無し。見えない項目の題名が `Items` に出ないことを確かめる。期待値は今の `enrichRoadmapNode` の結果と同じにする。
- [ ] `roadmap_enrich.go` に `buildRoadmapNode(rec, links, itemsByID, aclByID, user)` を切り出す。リポジトリを呼ばない純粋な関数で、`itemsByID` に無いアイテムは `canView=false`。暫定の `enrichRoadmapNode` は、`GetItem` で `itemsByID` を作ってから `buildRoadmapNode` を呼ぶ。表のテストは、リファクタの前後で緑になる。
- [ ] 赤の確認は Task 6 の変異③で行う。

## Task 2: 土台（インターフェースと空の実装。ビルドを通す）

- [ ] `model.go` の `Repository` に `ListRoadmapItemLinksForNodes(ctx, []int64) (map[int64][]RoadmapItemLink, error)` と `ListItemACLByIDs(ctx, []int64) (map[int64]Item, error)` を足す。
- [ ] `item_acl_store.go` の `listItemACLByIDs` を `ListItemACLByIDs` に改名し、`pr_title_access.go` の呼び出しを直す。
- [ ] `MySQLRepository.ListRoadmapItemLinksForNodes` と、`memoryRepo`（`roadmap_memory_test.go`、`users_memory_test.go`）の 2 メソッドは、まず空の map を返すだけの実装にして、ビルドを通す。ほかの `Repository` の実装（コンパイルエラーで分かる）も同様。

## Task 3: 失敗するテスト（呼び出し回数と引数）

- [ ] `roadmap_export_batch_test.go`（新規）に、`memoryRepo`（または既存の埋め込み型）を埋め込み、既存にない 3 メソッド（`ListRoadmapItemLinks`・`ListRoadmapItemLinksForNodes`・`ListItemACLByIDs`）の呼び出し回数・引数・エラー注入（`failLinks`・`failItemACL`）だけを持つ包み `countingRoadmapRepo` を作る。`GetItem` と `ListACLEntriesForItems` の回数とエラー注入は、`memoryRepo` の既存の仕組み（`getItemCalls`、`aclListCalls`、`aclListFail`）を使い、二重にしない。`ListACLEntriesForItems` に渡された ID の引数だけは、包みで記録する（上書きして `memoryRepo` に委譲する）。テスト名の接頭辞は `TestRoadmapExportBatch` にそろえる。
- [ ] テスト（実装前は、`GetItem` が呼ばれて赤になる。理由が「ビルドエラー」でないことを出力で確かめる）:
  - (a) ノード 2 件と 20 件（各ノードに紐づき 1 件以上、アイテム ID は 200 件以内）で書き出し、`ListRoadmapItemLinks` と `GetItem` が 0 回、`ListRoadmapItemLinksForNodes`・`ListItemACLByIDs`・`ListACLEntriesForItems` がそれぞれ 1 回。
  - (b) 空のとき: ノード 0 件で紐づきを読まない。紐づき 0 件でアイテムの 3 列と許可リストを読まない。
  - (c) 同じアイテムが複数のノードに紐づいても、渡された ID が重複なし・昇順（引数を assert する）。
  - (d) 3 つのまとめ読みそれぞれにエラーを注入すると、書き出しが 500 で、部分的な結果（ノードの JSON）を返さない。
  - (e) アイテム 201 件以上（`relatedPeerBatchSize` は const なので、実データで作る）の書き出しで、`ListACLEntriesForItems` が 2 回呼ばれ、渡された各引数は 200 件以下で、全体の和集合が全アイテム ID に一致する。

## Task 4: 実装

- [ ] `MySQLRepository.ListRoadmapItemLinksForNodes`（ノード ID の重複を除き 200 件ごとに分け、`ListRoadmapItemLinks` と同じ結合・並びで、SELECT に `rni.node_id` を足す。結果は `map[nodeID][]RoadmapItemLink`。紐づきの無いノードはキーを持たない）。
- [ ] `memoryRepo` の 2 メソッドを本実装にする。`ListItemACLByIDs` は削除済みを除き、アーカイブ済みは含む。`ListRoadmapItemLinksForNodes` は `item_number` の昇順。
- [ ] `enrichRoadmapNodes` を、全ノードの紐づきを `ListRoadmapItemLinksForNodes` で読み、全アイテム ID（重複なし、昇順）を `ListItemACLByIDs` と、200 件ごとの `ListACLEntriesForItems` で読み、`buildRoadmapNode` でノードごとに組み立てる形にする。ノードが 0 件、紐づきが 0 件のときは、後続の読み込みをしない。許可リストのキーが無いアイテムは `ACL=nil`。`enrichRoadmapNode`（1 ノード版）は消す。
- [ ] チャンクごとに、行を読み切って閉じてから次へ進む。ループの中に `defer rows.Close()` を置かない（`ListItemACLByIDs` と同じ形）。接続を 1 本に絞った Task 5 の SQL 本数テストが、この担保になる。
- [ ] まとめ読みのエラーは、そのまま返す（握りつぶさない）。

## Task 5: 実 MySQL のテスト

比較の補助: 旧メソッドは 0 件で `nil`、新メソッドはキーなしなので、「長さ 0 は同じ」とみなすヘルパーで比べる。

- [ ] `roadmap_batch_integration_test.go`（新規。テスト名の接頭辞は `TestMySQLRoadmapBatch`）。既存のヘルパーを再利用する: `mustInit`（`numbering_integration_test.go`）、`statements`（`sprint_batch_integration_test.go` の `Questions` の前後差）、`sessionCounter`（`history_startup_integration_test.go`）。同名を作り直さない。接続を 1 本に絞る操作は、`sprint_batch_integration_test.go` と同じく、データを作った後に `db.SetMaxOpenConns(1)` で絞り、終わったら戻す:
  - `ListRoadmapItemLinksForNodes` が、ノードごとの `ListRoadmapItemLinks` と同じ結果（ノード 3 件、紐づき数がちがう、ゴミ箱とアーカイブを含む）。
  - 分割: ノード 201 件・アイテム 201 件で、結果が旧メソッドと一致し、`Questions` の差が、200 件のときより 1 本増える（接続を 1 本に絞り、`SHOW SESSION STATUS LIKE 'Questions'` の差で比べる）。`ListItemACLByIDs` も同じ（旧メソッドは無いので、`GetItem` の ACL 3 列か、直書きの期待値と比べる）。
  - `ListItemACLByIDs` は削除済みを返さず、アーカイブ済みを返し、`view_access` が空文字の行を `open` で返す。
  - 許可リストを持つアイテムが、昇順にした ID の 200 番目と 201 番目に来るよう、アイテムを明示して作り（ID が連番でなくても、順番で選ぶ）、書き出しで、許可されたユーザーに両方が見える。
  - SQL の本数: 接続を 1 本に絞った `sql.DB` で `NewHandler(MySQLRepository)` を作る。ノード 2 件と 20 件（どちらも各ノードに紐づき 1 件以上、ID は 200 件以内、ACL を持つアイテムを両方に含める）。測定は `statements` の差で行い（n2 と n20 の両方に同じ定数の読み取りが入るだけなので、引き算は要らない）、`n2 == n20` を assert する。

## Task 6: 検証

- [ ] `gofmt -l <変更したファイル>`、`go vet ./...`。
- [ ] 実 MySQL を付けて `go test ./internal/kanban -run 'Roadmap|ListItemACL' -count=1 -v`。新しいテスト（`TestRoadmapExportBatch*`、`TestMySQLRoadmapBatch*`、`TestBuildRoadmapNode`）が実行され、SKIP になっていないことを `-v` の出力で確かめる。
- [ ] 変異の確認（それぞれ、赤になることを確かめて戻す）:
  - ① `enrichRoadmapNodes` が 1 ノードごとに `GetItem` を呼ぶ形 → Task 3 (a) が赤。
  - ② `ListItemACLByIDs` の `deleted_at IS NULL` を外す → Task 5 が赤。
  - ③ `buildRoadmapNode` の `CountsForDone`／閲覧の判定を常に true にする → Task 1 の表が赤（漏洩の検出）。
  - ④ `ListItemACLByIDs` のエラーを無視する → Task 3 (d) が赤。
  - ⑤ アイテム ID の重複除去を外す → Task 3 (c) が赤。
  - ⑥ `enrichRoadmapNodes` が `ListACLEntriesForItems` のチャンク結果を、最後の 1 つだけ使う（マージしない）→ Task 5 の境界のテストが赤。`enrichRoadmapNodes` が ID を 1 回の呼び出しにまとめる（分割しない）→ Task 3 (e) が赤。`ListItemACLByIDs` の内側でチャンクを外す → Task 5 の分割のテスト（`Questions` の差）が赤。
- [ ] `go test ./... -count=1 -p 1`（実 MySQL を付ける）。変更前の main と同じ 33 件が失敗する（既存の問題）ことを、失敗の一覧の比較で確かめる。
- [ ] `scripts/check-openapi-routes.py`（ルートは変えないが、念のため）。

## Task 7: 文書

- [ ] `docs/` を roadmap の書き出しで grep し、SQL の数や読み方を書いた記述があれば実装に合わせる（無ければ変更しない）。
