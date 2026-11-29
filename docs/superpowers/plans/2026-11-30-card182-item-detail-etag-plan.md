# カード 182: アイテム詳細 GET に ETag / 304

設計: `docs/superpowers/specs/2026-11-30-card182-item-detail-etag-design.md`

## 順序

A+B を同じコミット（または A の直後に B で RED→GREEN）。C → D → E。F は末尾可。

## タスク

- [x] A+B. `getItem` / `getItemByNumber` を enrich・PR タイトル・関連フィルタの**後**で `replyJSONWithETag`。失敗は ETag 無し。id / by-number の 304・更新後 200 テストを同コミット（`etag_reply_test` と同型）。フロント poll は by-number のみ；id は BE 契約対称のみ
  - 検証: `cd backend && go test ./internal/kanban/ -count=1 -run 'ETag|NotModified|ItemGet'`
- [x] C. `api.itemByNumberConditional` + `api.spec.ts`。ETag ストア／キー `(number, projectId)`／ルート・project 変更で破棄するヘルパは **`frontend/src/app/conditional-get.ts`（または同階層の小モジュール）** に置き、detail/solution から import（detail に置かない）
  - 検証: `cd frontend && npx vitest run src/app/api.spec.ts`
- [x] D. `item-detail` live refresh: card だけ conditional。`forkJoin` 直差し替えはしない。card `notModified` は `card: null` 哨兵にし、**apply はスキップしない**（meta 200 で columns 更新・card 200 なら差し替え）。solution 単独 poll の `EMPTY` とは要件が違う。`loadCardForRoute` / `load()` / AI proposal は無条件のまま、その 200 で ETag ストア更新。失敗で item を消さない。受け入れは `item-detail.spec.ts`
  - 検証: `cd frontend && npx vitest run src/app/item-detail.spec.ts`
- [x] E. `item-solution` poll を C と同じ conditional（D の後）。`item-solution.spec.ts`
  - 検証: `cd frontend && npx vitest run src/app/item-solution.spec.ts`
- [x] F. OpenAPI: 両 GET に ETag / If-None-Match / 304。by-number に `projectId`

## フロント受け入れ（D/E）

- 304 → item 差し替えなし。200 → 差し替え。次の poll に ETag
- card 304 + meta 200 → columns だけ更新
- poll 失敗 → 表示 item 維持
- ルート/project 切替 → 古い ETag を送らない

## 全体検証

```sh
cd backend && go test ./internal/kanban/ -count=1 -run 'ETag|NotModified|ItemGet'
cd frontend && npx vitest run src/app/api.spec.ts src/app/item-detail.spec.ts src/app/item-solution.spec.ts
```

## 範囲外

- board/meta conditional（Todo #217）
- 間隔・visibility・履歴/コメント poll
- poll 以外の conditional 化
- フロントから `GET /api/items/{id}` を conditional で呼ぶこと

## 気をつける知見

- L-001 / L-002: 失敗を空成功や 304 と混ぜない
- L-1121: 権限・存在は 304 より先
- L-1496: OpenAPI に書いた経路だけ「揃える」と書く
