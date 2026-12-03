# #279 実装プラン

Design: docs/superpowers/specs/2026-12-04-card279-comment-list-limit-design.md

## Goal
コメント HTTP 一覧を履歴と同型の 50+before にし、ListComments も直近50。FE 続き読み。

## Steps
1. `CommentPage{Comments, NextBefore}`。`ListCommentsPage(ctx, itemID, before)`（created_at DESC keyset・LIMIT 51）。`ListComments` は直近50 ASC。`model.Repository` + memoryRepo + MySQL。
2. handler: before 検証（history_handler 同型）。応答 `{comments, nextBefore}`。ページ内は ASC で返してもよい（FE 単純化）。
3. OpenAPI: before + nextBefore required。docs あれば並記。
4. FE: `listCommentsPage`。item-comments: nextBefore signal、古い方 prepend、「古いコメントを読み込む」。
5. テスト: handler 400・ページ境界、ListComments 上限、item-comments.spec。既存 of([]) モックは listComments 維持なら変更最小。

## 検証
`go test` comment、`item-comments.spec.ts`
