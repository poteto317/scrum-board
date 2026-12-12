# カード #322: アイテム更新の入力解析を純粋関数に分ける 実装プラン

設計書: `docs/superpowers/specs/2026-12-12-card322-item-input-parsing-design.md`

方針: HTTP の応答を変えない。先に今のコードで通る特性テストをコミットし、そのあと置き換える。すべて `backend/internal/kanban`。検証は `backend/` で行う。

## Task 0: 基準線

- [ ] 本番コードを変える前に、`KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'`（使い捨てのテスト DB） を指定して `go test ./... -count=1 -p 1` を流し、`^--- FAIL` の行のテスト名を並べ替えて保存する。

## Task 1: 特性テスト

- [x] `item_input_response_test.go`（作成済み）が変更前のコードで PASS することを確かめてコミットする: `test(kanban): アイテムの作成・更新の応答と判定の順を特性テストで固定する`。

## Task 2: 文言の定数

- [ ] 置き換える前に、`fail(w, ErrRelatedItem)` が 400 と関連の文言を返すテストを特性テストに足し、今のコードで通ることを確かめる（この経路はどのテストも文言を見ていない）。
- [ ] `item_input_messages.go`（新規）: `msgInvalidRelated`・`msgInvalidAssignee`・`msgInvalidCloseReason`・`msgInvalidFavorite`・`msgInvalidDueAt`・`msgNoChange`・`msgInvalidPRURL`・`msgInvalidTitle`・`msgInvalidDescription`・`msgInvalidSolution`・`msgInvalidColumn`・`msgInvalidProject`・`msgInvalidNewItem`。値は今の文言をそのまま写す。
- [ ] `createItem`・`updateItem`・`changeAssigneeByNumber`・`fail` の `ErrRelatedItem` が使う。
- [ ] コミット: `refactor(kanban): アイテムの入力の文言を定数にまとめる`。

## Task 3: 解析の分離（TDD）

- [ ] `item_patch_parse_test.go`（新規）を先に書く。
  - `optionalJSONField[string]` の表: nil → `jsonAbsent`、`null` → `jsonNull`、`"a"` → `jsonValue` と `a`、`1` → `jsonInvalid`。
  - `parseItemPatch` の表: フィールドごとの値・null・型違い、`closeReason: null` は無いのと同じ（`msgNoChange`）、`dueAt: null` は `ClearDueAt`、`relatedItems: []` は非 nil、失敗のときも解析済みの `RelatedItems` が返る（`relatedItems` が正しく `assignee` が null）、`title` の前後の空白の除去。
- [ ] 骨組みを置いて失敗を確かめる。
- [ ] `item_patch_parse.go`（新規）:
  - `type itemPatchBody struct`（`updateItem` の無名構造体をそのまま）。
  - `type jsonFieldState int`（`jsonAbsent`・`jsonNull`・`jsonValue`・`jsonInvalid`）と `optionalJSONField[T any](raw json.RawMessage) (T, jsonFieldState)`。
  - `parseItemPatch(body itemPatchBody) (ItemPatch, string)`。順は設計書の 4〜7。
- [ ] `updateItem`: decode → ACL のキー → 取得 → `requireActiveEdit` → `p, msg := parseItemPatch(body)` → `p.RelatedItems != nil` なら `requireEditOnRelatedPeerDiff` → `msg != ""` なら `invalid` → `UpdateItem`。
- [ ] コミット: `refactor(kanban): アイテム更新の入力解析を純粋関数に分ける`。

## Task 4: by-number の共通手順

- [ ] `item_by_number_mutation.go`（新規）: `func (h handler) mutateItemByNumber(w, r, number int64, patch func() (ItemPatch, error))`。`resolveByNumberProjectID` → `GetItemByNumber` → `requireActiveEdit` → `patch()` → `UpdateItem` → `enrichItemForReply` → 200。
- [ ] `changeAssigneeByNumber`・`changeStatusByNumber` が使う。status の `patch` は `GetColumnByName` を呼ぶ。
- [ ] コミット: `refactor(kanban): by-number の変更の手順を 1 つにまとめる`。
- [ ] コミット: `refactor(kanban): by-number の変更の手順を 1 つにまとめる`。

## Task 5: スプリントのコメント

- [ ] `sprint_handler_helpers.go` の `requireEdit` の呼び出しに、アーカイブを見ない理由（新しく足すアーカイブ済みは保存先の `checkSprintMemberEligible` が 409 にし、既にメンバーのものは残す）をコメントで残す。Task 4 のコミットと分ける: `docs(kanban): スプリントのメンバー追加がアーカイブを見ない理由をコメントに残す`。

## Task 6: 検証

- [ ] `gofmt -l <変えたファイル>`、`go vet ./...`、`KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'`（使い捨てのテスト DB） を指定した `go test ./... -count=1 -p 1`（基準線と名前で比べて新規 0）。実 MySQL のテストが skip されていないことを、`go test ./internal/kanban -run MySQL -v` の出力に `KANBAN_TEST_DSN is not set` が無いことで確かめる。
- [ ] 変異（コミットの後、1 件ずつ、戻して `git status` が空になることを確かめる）: ① `parseItemPatch` の `closeReason` の null を失敗にする ② `relatedItems` の権限の判定を `msg` の後に移す ③ `parseItemPatch` を `requireActiveEdit` の前に呼んで文言を返す ④ `mutateItemByNumber` で `patch()` を `requireActiveEdit` の前に呼ぶ ⑤ `favorite` の検査を `assignee` より前に移す ⑥ `p == (ItemPatch{})` の判定を外す。いずれもテストが赤になること。
