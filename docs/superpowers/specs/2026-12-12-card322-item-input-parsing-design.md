# アイテム更新の入力解析を純粋関数に分ける（カード #322）

## 目的

`handler.go` の `updateItem` は、フィールドごとの「null の判定 → 解析 → 正規化 → 文言」を手で繰り返し、同じ文言が `createItem` と `assignee_handler.go` に重複する。by-number の status と assignee は同じ手順を複製している。解析を HTTP から分け、重複をなくす。**HTTP の応答（ステータス、文言、判定の順）は変えない。**

## 守る順（今の `updateItem`）

0. パスの id が不正なら 400
1. 本文の decode の失敗
2. アクセス設定のキーがあれば 400
3. アイテムの取得の失敗、編集の権限、アーカイブ済み（409）
4. `relatedItems` の解析の失敗（400） → 関連先の編集の権限（403 など）
5. `assignee` → `closeReason` → `favorite` → `dueAt` → `labelIds` の解析の失敗
6. 変更するプロパティが無い
7. `prUrls` → `title` → `description` → `solution` → `columnId` → `projectId` の検査の失敗

## 決めたこと

1. **`item_patch_parse.go` に `parseItemPatch(body itemPatchBody) (ItemPatch, string)` を置く。** 純粋関数で、4 の解析（権限の判定を除く）と 5〜7 を、この順に検査し、最初の失敗の文言を返す。`relatedItems` は最初に解析し、成功したら空の配列でも `p.RelatedItems` に非 nil で設定する。body の型 `itemPatchBody` もここに移す。
2. **失敗のときも、そこまでに解析できた `ItemPatch` を返す。** 関連先の編集の権限の判定は HTTP と保存先が要るので解析の中では行わない。ハンドラは、`p.RelatedItems` があれば先に権限を判定し、そのあとで文言を返す。これで今の順（関連の解析の失敗 → 権限 → 後続のフィールドの失敗）が保たれる。
3. **「null に意味がある」判定は `optionalJSONField[T]` の 1 つにする。** 「キーが無い・null・値・型が違う」の 4 状態を返す。null の扱いはフィールドごとに呼び出し側が決める（`relatedItems`・`assignee`・`favorite` は失敗、`closeReason` は無いのと同じ、`dueAt` は期限を消す）。`labelIds` は今の `parseItemLabelIDs` のまま。
4. **「変更するプロパティが無い」は `p == (ItemPatch{})` にする。** `ItemPatch` の全フィールドはポインタか bool で比較できる。フィールドを足したときの直し漏れが無くなる。解析は ACL のフィールドを設定しないので結果は同じ。
5. **フィールドの文言は `item_input_messages.go` の定数にする。** `createItem`・`updateItem`・`changeAssigneeByNumber` が使う。保存先のエラー `ErrRelatedItem` の応答（`http_transport.go` の `fail`）も、解析の失敗と同じ文言なので同じ定数を使う。`createItem` の「タイトルは…説明は…ステータスを選んでください」は別の文言なので、そのまま定数にする。ほかのハンドラ（定期実行、AI のツール）の似た文言は、対象外。
6. **by-number の共通の手順は `mutateItemByNumber(w, r, number, patch)` にする。** プロジェクトの解決 → 番号で取得 → 編集の検査（`requireActiveEdit`。アーカイブ済みは 409）→ `patch()` → `UpdateItem` → enrich → 200。`patch` は `func() (ItemPatch, error)` で、status は中で列名を解決する（権限の検査のあと。今と同じ順）。本文の decode と検査は呼び出し側に残す。
7. **スプリントのメンバー追加がアーカイブを見ないことは、意図どおり**（カードの「注意」が、仕様の確認とコメントを求めている）。 追加しようとするアーカイブ済みのアイテムは保存先の `checkSprintMemberEligible` が 409 にし、既にメンバーのアーカイブ済みは残す。ハンドラの `requireEdit` の呼び出しにコメントで残す。

## テストの方針

- **先に、今のコードで通る HTTP の特性テストを足す。** `memoryRepo` を使い、`PATCH /api/items/{id}` の各フィールドの失敗（null・型違い・範囲外）と成功、複数のフィールドが不正なときにどの文言が返るか、関連先の権限が無いことと後続の不正が重なるときの 403、`closeReason: null` だけの「変更するプロパティが必要」、`dueAt: null`。`POST /api/items` の各文言。by-number の status と assignee の失敗の順（本文の不正は、存在しない番号より先）と、アーカイブ済みの 409。パスの id の不正は本文の不正より先。権限の無い利用者とアーカイブ済みのアイテムには、不正な本文や無い列名を送っても 403・409 が返る。
- `parseItemPatch` と `optionalJSONField` は、HTTP を通さない表のテスト。
- 既存のテストが通る。

## 受け入れ条件

1. 解析の表のテストがあり、同じ入力の HTTP の応答が変更の前後で同じ。
2. 応答の形・ステータス・文言が変わらない。
3. `createItem`・`updateItem`・担当者の変更の文言が、定数の 1 か所にある。
4. status と assignee の by-number が、共通の手順を使う。

## 対象外

- `createItem` の解析の純粋関数化。カードの「直し方」は更新の解析を指し、create は文言の重複だけを解く。
- ほかのハンドラの文言。
