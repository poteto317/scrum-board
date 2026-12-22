# 本文のアイテム番号の自動リンク（#370）実装プラン

**Goal:** 説明・ソリューション・コメントの `#123` / `ITEM-123` を、表示時に「ITEM-123 · タイトル」の新しいタブのリンクにする。

設計: `docs/superpowers/specs/2026-12-22-card370-item-number-links-design.md`

## Global Constraints

- 保存する本文は変えない。解決できない番号は入力した文字のまま。存在しないと閲覧不可は区別しない。
- `innerHTML` は使わない。テストを先に書いて失敗を確かめる。コミットは後の手順。

## Task 1: API `GET /api/item-titles`

Files: create `backend/internal/kanban/item_titles.go`, `item_titles_test.go`; modify `handler.go`（ルート登録）, `item_acl_store.go`（`c.title` を SELECT と Scan に追加）, `testdata/routes.golden.txt`, `docs/openapi.yaml`, `docs/api.md`, `users_memory_test.go`（メモリ実装が `Title` を返すようにする）、`mysql_test.go`（`ListRelatedPeersForView` の `Title` を確かめるテストを新規追加）。

Interface: 応答 `{"items":[{"number":int64,"title":string}]}`（番号の昇順、0 件は `[]`）。

- [ ] テスト: 閲覧できる項目だけ返る（restricted は許可ユーザーと作成者に返り、他の利用者には返らない）、存在しない番号と削除済みは含まれない、アーカイブ済みは含む、別プロジェクトの同じ番号は返さない、重複は 1 件、`projectId` 無し・0・文字、`numbers` 無し・空・0・負・文字・101 件は 400、未ログイン 401、プロジェクト限定キー 403。`ListRelatedPeersForView` が `Title` を返すことをメモリと MySQL の実装で確かめる。
- [ ] 失敗を確認。
- [ ] 実装: クエリを検査し、`[]RelatedPeerKey` を作って `h.loadRelatedPeersForView` を呼び、`CanView(aclStateFromItem(peer), requestUserPtr(r))` で絞る。
- [ ] `UPDATE_ROUTES_GOLDEN=1 go test ./internal/kanban/ -run '^TestRoutes$'`、`go vet ./... && go test ./...`、`python3 scripts/check-openapi-routes.py`。MySQL のテストは使い捨てのコンテナを起動し、`KANBAN_TEST_DSN` を `scrumboard_numbering_test` に向けて実行する（未指定だと skip する）。

## Task 2: 番号の認識（純粋関数）

Files: create `frontend/src/app/item-reference.ts`, `item-reference.spec.ts`; modify `description-link.ts`, `description-view.ts`（`taskLabel` の case は `seg.text`）, `description-blocks-editor.ts`（`showRichPreview` に `item-ref`）, 各 spec。

Interface:
- `splitItemReferences(text: string, from = 0, to = text.length): ({ kind: 'text'; text: string } | { kind: 'item-ref'; number: number; text: string })[]`（除外範囲は全文で判定し、戻り値は `from`〜`to` の範囲だけ）
- `DescriptionSegment` に `{ kind: 'item-ref'; number: number; text: string }` を足す。
- `itemReferenceNumbers(blocks: DescriptionViewBlock[]): number[]`（`description-view.ts`。昇順、重複なし）

- [ ] テスト: `#1`、`ITEM-003`→3、`詳細は#12を参照`→認識、`a#1` `#1a` `##1` `/#1` `&#1;` `-#1` `_#1` `#1_` `#1-` `#0` `item-1` `#12345678901` は認識しない、`https://x/a?b=#1` と `http://x/#1` の語の中は認識しない、`[#1](url)` `[x #2](/items/2)` `![#3](u)` の中は認識しない、前後の文字が保たれる、コードブロック内は対象外、プレビューの条件、メディア付きプレビューに `item-ref` が残る。`itemReferenceNumbers` は段落・見出し・箇条書き・番号付き・タスク・引用から集め、昇順で重複が無く、コードブロックを含まない。
- [ ] 失敗を確認して実装する。`splitItemReferences` は、まず除外範囲（`!?\[(?:[^[\]\n]|\[[^[\]\n]*\])*\]\([^)\n]*\)` と `https?://\S+`）を調べ、その外だけで `(?<![A-Za-z0-9_#/&-])(?:#|ITEM-)(\d{1,10})(?![A-Za-z0-9_-])` を当てる。`parseDescriptionLinks` は `pushText` でこの関数の結果を積む。`parseDescriptionLinks` は添付やリンクの前後で text を分けて積むため、除外範囲の判定は元の全文に対して行う（`splitItemReferences(text, from, to)` として全文と範囲を渡す）。
- [ ] テスト成功を確認。

## Task 3: タイトルの取得と表示

Files: create `frontend/src/app/item-title-lookup.ts`, `item-title-lookup.spec.ts`; modify `api-item.ts`, `api.ts`, `api-requests.spec.ts`, `description-rich-text.ts` と spec, `description-blocks-editor.html`, `item-comments.html`。

Interface:
- `Api.itemTitles(projectId: number, numbers: number[]): Observable<{ items: { number: number; title: string }[] }>`
- `ItemTitleLookup.titles(projectId: number, numbers: number[]): Observable<ReadonlyMap<number, string>>`
- `DescriptionRichText.projectId = input<number | undefined>(undefined)`

- [ ] テスト（lookup）: 300ms 後に 1 回だけ呼ぶ、同じプロジェクトの複数の要求は和集合で 1 回、後の要求でタイマーが延びない、解除した購読の番号は含まない、101 件は 2 回、番号が空なら呼ばない、別のプロジェクトの要求は混ぜず別々に呼ぶ、エラーは空の Map。
- [ ] テスト（表示）: 解決した番号は `href="/items/3?project=2"`、`target="_blank"`、文言 `ITEM-003 · タイトル`。未解決は入力のまま。`projectId` 無しと番号の無い本文は API を呼ばない（キーを空にする）。番号の組と `projectId` が同じ本文の変更では呼び直さない。`projectId` が変わったら前の結果を捨てる。コメントとプレビューが `projectId` を渡す。
- [ ] 失敗を確認して実装する。`DescriptionRichText` は `computed` で `"projectId:1,2,3"` のキーを作り、`toObservable` + `switchMap` でキーの変化ごとに取り直す（切り替え時は先に空の Map を流す）。
- [ ] `npm test`、`npm run build`。

## 実装時の差分

- MySQL のテストは `mysql_test.go` ではなく `item_titles_test.go` に置いた。
- タイトルの解決は `DescriptionRichText` から `item-reference-links.ts` に分けた。`item-comments.ts` の `commentProjectId` はテンプレートから使うため公開した。
