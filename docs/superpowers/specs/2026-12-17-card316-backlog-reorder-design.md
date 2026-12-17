# #316 バックログの並べ替えの読みとロックを減らす（設計書）

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/316?project=1

## 背景

`PUT /api/backlog/order` は、ドラッグ 1 回ごとに次を行う。

1. `handler.reorderBacklog` → `expandBacklogWithHidden`: `repo.Backlog` でバックログの全カードを一覧の形（説明、PR、関連、ラベルを含む）で読み、全カードの ACL を読む。
2. `requireEditOnItemIDs`: 送られた ID ごとに `repo.GetItem`（1 件ずつ、送られた数だけ）。
3. `MySQLRepository.ReorderBacklog`: 全列の行ロック（`lockColumnRows`）、`lockProjectCards`（プロジェクトの全カードを `FOR UPDATE`）、`lockBacklogPositions`（同じ全カードをもう一度 `FOR UPDATE` で位置つきで読む）、位置が変わった行だけの `UPDATE`、`listBacklogCards`（全カードを一覧の形で読む）。
4. ハンドラが全カードの ACL を絞り込んで、全カードを応答に返す。

カードの記述（`handler.go:362-392` など）は古い。現状は上のとおり、読みは 3 回（`Backlog`、`GetItem` × N、`listBacklogCards`）、全カードの行ロックは 2 回（同じ範囲）。

## 決めたこと

1. **応答は変更分だけにする。** `PUT /api/backlog/order` の応答は `{"items": [...]}` のまま、中身を「このリクエストで `backlog_position` が変わった、見えるカード」だけにする（`GET /api/backlog` と同じ一覧の形、新しい順序の位置の昇順）。位置が 1 つも変わらなければ `{"items": []}`。非表示のカードは今までどおり応答に含めない。順序そのものは、リクエストの `itemIds` と同じなので返さない（成功した時点で、見えるカードの順序は送った順になる。食い違うときは 409）。
2. **フロントは、手元の並びに変更分をマージする。** `backlog.ts` の `reorderBacklog` の成功時は、`res.items` で全体を置き換えず、手元の `next`（ドラッグ直後に並べ替え済み）の中の同じ ID のカードを `res.items` のものに差し替える。並びは変えない。
3. **ロックの範囲。** 全列の行ロック（`lockColumnRows`）は残す。全カードの行ロック（`lockProjectCards` と `lockBacklogPositions` の `FOR UPDATE`）はやめる。位置の読みは `FOR UPDATE` なしの通常の `SELECT`（`id, backlog_position`）にし、カード行のロックは、位置が変わる行を更新する `UPDATE` が取るものだけにする。
   - 根拠: カードの作成・更新・削除・並べ替え・アーカイブ・ゴミ箱は、カードに触る前に必ず全列の行ロックを取る（`lockColumnRows` の呼び出し元を確認済み。`ReorderBacklog` のコメントのとおり、ロックの順序を揃えるため）。全列の行ロックを持っている間は、それらの書き込みは始まらないので、カード行を全件ロックしても守れるものが増えない。位置が変わるのは、これらの書き込みだけ。
   - 全列の行ロックを取らない書き込み（1 枚のカードの項目更新に当たらないもの、コメント、添付など）が触るのは 1 枚のカードの行で、並べ替えが更新する行（位置が変わった行）と重なったときだけ待つ。全件ロックしていたときのように、無関係な書き込みを待たせない。
   - 通常の `SELECT` は、全列の行ロックを取ったあとの最初の一貫読み取りなので、そのロックを待った書き込みの結果を含む（REPEATABLE READ のスナップショットはこの時点で作られる）。
4. **事前の読みは、軽くして残す。** ACL の判定（非表示のカードを送られた順序に戻す、編集権限を確かめる）には、カードごとの ACL の状態が要る。リポジトリに ACL の判定を持ち込まないため、ハンドラでの判定は残し、その元になる読みだけを軽くする。
   - 新しいリポジトリのメソッド `BacklogOrder(ctx) ([]Item, error)`: アクティブなプロジェクトのバックログ（削除・アーカイブを除く）を `backlog_position, id` の順に、`id, view_access, edit_access, created_by_user_id` の列だけで返す（説明・PR・関連・ラベルは読まない）。`Backlog` と同じ範囲の絞り込み。
   - 制限つきのカード（`itemAccessRestricted`）がある場合だけ、そのカードの ACL エントリを `ListACLEntriesForItems` で読む（今の `filterBoardItems` と同じ）。
   - 送られた ID の編集権限は、読んだ行から判定する（`requireEditOnLoadedItems` を使う。`GetItem` は呼ばない）。行に無い ID は、今までどおり読み飛ばし、`ReorderBacklog` の集合の確認で 409 にする。
5. **`ReorderBacklog` の戻り値は、変更分のカード。** 位置が変わった行が 0 件なら、変更分の読みも `UPDATE` も行わず、空の配列を返す。変更があれば、その ID だけを `listBacklogCards` と同じ列・同じ付け足し（PR、関連、ラベル）で読んで、位置の昇順で返す。`listBacklogCards` は、ID の絞り込みを引数に取る形にする（全件の読みは `BacklogForProject` などの別の経路が使うので、全件版は残す）。
6. **範囲外:** `GET /api/backlog`、`PUT /api/items/order`（ボードの並べ替え）、`CreateItem` の位置の割り当て（`nextBacklogPosition` の `lockProjectCards`）、アクティブなプロジェクト以外の並べ替え、位置の再割り当ての方式（今の位置の振り直しのまま）、`docs/openapi.yaml` の応答スキーマの具体化（説明文のみ直す）。

## 完了条件

- 並べ替えの応答が、全件ではなく変更分になる（ハンドラのテストで、位置が変わったカードだけが返ること、変わらなければ空であることを固定する）。
- 事前の読みで `repo.Backlog` と `repo.GetItem` を呼ばない（呼び出しを数えるテストで固定する）。
- `ReorderBacklog` が、位置の変わらないカードの行ロックを取らない（MySQL のテスト: 別のトランザクションが位置の変わらないカードの行を `FOR UPDATE` で持っていても、並べ替えが待たずに終わる。`FOR UPDATE` を戻す変異で、このテストが失敗する）。
- 並べ替えの並行・デッドロックの既存のテストと、SQL 数が件数にほぼ比例しないテスト（`TestReorderBacklogQueryCountNearConstantMySQL`）が通る（期待値は、読みを 1 本減らしたぶん合わせて直す）。
- フロントは、変更分のマージで、並びと表示が今までと同じ（`backlog` のテストで固定する）。
- `docs/openapi.yaml` の `/api/backlog/order` の説明と `docs/api.md`・`docs/verification.md` の記述が、変更分の応答に合っている。
- ロックの範囲についての上の判断と、実装・コードのコメントが一致する。

## 気をつける知見

L-7863（変異で固定）、L-974（OpenAPI の整合）、L-310（コメントと名前を移し終える）、L-060（配線）。
