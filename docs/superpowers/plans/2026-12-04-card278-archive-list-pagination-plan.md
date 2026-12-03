# #278 実装プラン

Design: docs/superpowers/specs/2026-12-04-card278-archive-list-pagination-design.md

## Goal
アーカイブ API が limit/before でページ単位に返り、無制限全件をやめる。FE・OpenAPI（必要なら docs/api.md）同期。

## Steps
1. `ArchiveRepository.ListArchivedItems(ctx, projectID, limit, before) (items []Item, nextBefore int64, err error)` に変更。
   - keyset: `ORDER BY archived_at DESC, id DESC`。before>0 ならその行の `(archived_at,id)` より古い側。
   - `LIMIT limit+1` → 余剰があれば DB ページ末尾 id を nextBefore、無ければ 0。
   - MySQL + memory。呼び出し側（integration / handler / trim テスト）を更新。
2. handler:
   - limit 省略=50、1..200 以外・非数・重複 query は 400。before 省略=先頭、`<=0`/非数/重複は 400。before 行が同 project のアーカイブでなければ 400。
   - ACL filter 後も **repo の nextBefore をそのまま**返す（可視 0 でも nextBefore≠0 ありうる）。
   - JSON `{ items, nextBefore }`（nextBefore 常時。0 可）。
3. OpenAPI（+ docs/api.md があれば並記）
4. FE: `listArchivedItems(projectId?, opts?: {limit?, before?})`。初回 before 省略。items 累積。「続きを読み込む」は nextBefore≠0。プロジェクト切替・load で nextBefore/蓄積をリセット（reloadForProjectSwitch 同型）。
5. テスト: query 400、ページ境界、ACL 空頁+nextBefore≠0、既存統合は大きな limit。

## 検証
`go test` archive 系、`node scripts/run-ng-test.mjs --include=src/app/archive.spec.ts`
