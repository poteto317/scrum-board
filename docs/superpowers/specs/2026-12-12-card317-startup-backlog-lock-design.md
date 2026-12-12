# カード #317: 起動のたびに items の全行を FOR UPDATE でロックしない

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/317?project=1

## 問題

`cmd/server/main.go` は起動のたびに `InitializeBacklogPositions` を呼ぶ。その中の `backfillIdenticalBacklogPositions`（`internal/kanban/backlog_migration.go`）は、トランザクションを開いて `lockAllCards`（`SELECT id FROM items ORDER BY id FOR UPDATE`）で、ゴミ箱とアーカイブを含む全行をロックし、`COUNT(*), COUNT(DISTINCT backlog_position)` を読んでから、補正が要らなければそのまま commit する。補正が要るのは「2 件以上あり、全行の `backlog_position` が同じ値」のときだけ（`ALTER TABLE ... DEFAULT 0` の直後）で、普段の起動では毎回、何もしないのに全行を排他ロックしている。

Cloud Run は `max-instances=2` で、起動が重なりうる。その間は全行のロックで書き込みが止まり、ロックの時間は件数に比例して増える。

## 決めたこと

- **ロック無しの下見で判定し、補正が要るときだけロックする。** `backfillIdenticalBacklogPositions` の先頭で、トランザクションの外の通常の読み取りとして `SELECT COUNT(*), COUNT(DISTINCT backlog_position) FROM items` を実行する。`n < 2` または `distinct != 1` なら、何もせずに return する（FOR UPDATE は発行されない）。補正が要りそうなときだけ、これまでどおりトランザクションを開き、全行をロックしたうえで、同じ判定をもう一度行ってから補正する。再判定は、`lockAllCards`（FOR UPDATE）の**後**に、そのトランザクション内で最初に実行する通常の SELECT にする（REPEATABLE READ では最初の通常の SELECT がスナップショットを作るので、ロックを待った後の最新のコミットを読むために、この順序を守る）。下見の値は再判定に持ち越さない。
  - 通常の SELECT は InnoDB の一貫性読み取りで、行ロックを取らず、書き込みを止めない。
  - 下見は「要りそうか」の絞り込みで、最終判断はロックの後の再判定が行う。下見と再判定の間に別プロセスが順序を変えても、再判定が補正をやめる。
  - 全行が同じ値になりうるのは、`ALTER TABLE ... DEFAULT 0` の直後と、プロジェクトごとの採番（`nextBacklogPosition`）によって、別々のプロジェクトのカードが 0 同士になったとき（例: 2 つのプロジェクトに 1 件ずつ）。後者は既存の仕様で、今回は変えない。下見が「要らない」と判定したあとに別プロセスが全行を同じ値にしても、次の起動の下見で「要る」と判定されて補正されるので、実害は無い。ALTER を実行したプロセスは、同じ `InitializeBacklogPositions` の中で続けて補正する。この「実害は無い」は、全行を同じ値にする方向の競合に限った話。逆方向（ALTER の直後から補正までの間に、別インスタンスが新規カードを作って `distinct != 1` になり、既存の全 0 のカードの順序が重複したまま残る）は、既存の挙動で、今回は変えない（範囲外に書く）。
- **同じ形の先例に合わせる。** `card_position.go` の `backfillIdenticalColumnPositions` は、すでに「ロック無しの GROUP BY で列を選び、必要な列だけ `backfillColumnByCreatedAt` でロックして再判定する」形になっている。バックログも同じ二段にそろえる。
- **一度きりのマーカーの表は作らない。** 下見の SELECT（全件の COUNT）は 1 回の走査で済み、ロックを取らないので、起動を妨げない。マーカーはスキーマの追加と管理の手間が増えるので、今回は採らない。
- **補正の中身は変えない。** 全行が同じ値のときの採番（`created_at, id` の順に `backlog_position` を振る。`updated_at` は保つ）は、そのままにする。
- **`lockAllCards` は残す。** 補正の経路で使い続ける。

## 受け入れ条件

1. 「重複の無い起動」とは、`n < 2` または `distinct != 1` の状態の起動のこと。このとき FOR UPDATE が発行されない（実 MySQL のテストで固定する）。テストの前提: 先に `InitializeBacklogPositions` を 1 回実行して、列とインデックスを作っておく（インデックスの ALTER がメタデータロックで待たされるのを避ける）。別のトランザクションが `items` の 1 行を `FOR UPDATE` で保持している間に、短い `context.WithTimeout`（数秒）を付けて `InitializeBacklogPositions` を呼び、成功することを確かめる。期限切れは失敗とみなす。データは 2 ケースの表にする: 「`n >= 2` かつ `distinct > 1`」（実運用の主な状態）と「`n == 1`」。修正前のコードでは、このテストはロック待ちで失敗する。
1b. 対のテスト: 全行が同じ値のとき、別トランザクションが 1 行を保持している間は、`InitializeBacklogPositions` が短い `context.WithTimeout` で `context.DeadlineExceeded` になり（ロック待ち）、保持側を戻したあともデータが変わっていない。補正が要るときはロックを取ることを固定する。
2. 全行が同じ `backlog_position` の起動では、これまでどおり補正される（既存の `TestMySQLBacklogBackfillAllZeroPreservesUpdatedAt`）。
3. 0 件・1 件の起動でも、何も変わらずに成功する。
4. 複数回の起動で順序が変わらない（既存の再実行のテスト）。
5. 補正が要りそうなときは、ロックの後に判定し直す（要る → 補正、要らない → 何もしない）。下見が「要る」でロック後が「要らない」の食い違いでは、ロック後の判定が優先される。この食い違いは、実 MySQL の並行テスト `TestMySQLBacklogInitRechecksAfterWaitingForLocks` で固定する（別トランザクションが 1 行を保持している間に起動し、既存の `waitForRowLockWaits`（`SHOW GLOBAL STATUS`）で起動側がロック待ちになったのを確かめてから、保持側が位置を書き換えて commit する。起動側は上書きしない）。固定の sleep は使わない。判定関数は表のテストで固定する。

## 範囲外

- ALTER の直後から補正までの間に、別インスタンスが新規カードを作ると、補正がすり抜けて既存カードの順序が重複したまま残る既存の窓。今回は変えない。

- `InitializeItemPositions` ほかの、列ごとの位置の補正。すでに下見の後、必要な列だけをロックする形になっている。
- 起動時の他の `Initialize*` の実行時間の短縮（#122）。
