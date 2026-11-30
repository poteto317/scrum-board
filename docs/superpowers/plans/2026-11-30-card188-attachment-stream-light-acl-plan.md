# 実装プラン: 添付 content の軽量 ACL とストリーム（#188）

設計: `docs/superpowers/specs/2026-11-30-card188-attachment-stream-light-acl-design.md`

知見: L-1492, L-1009, L-1121

## タスク

1. [x] `Repository` に `GetItemACLByNumber(ctx, number, projectID) (Item, error)` と `ProjectExists(ctx, id) (bool, error)` を追加。MySQL: ACL 列のみ / `SELECT 1 FROM projects WHERE id=? LIMIT 1`。`memoryRepo` とモック埋め込み型も更新。
2. [x] content 専用 `resolveProjectIDForAttachmentContent(r)`: `projectId` クエリ契約は `resolveByNumberProjectID` と同じ（件数・非数・不存在 → `ErrProject`）。存在は `ProjectExists`。クエリ無しは ActiveProjectID。
3. [x] `getAttachmentContent`: 上記 project 解決 → `GetItemACLByNumber` → `requireView` → 既存 GetAttachment / ETag / 304 / slot / serve。冒頭で **ResponseController Read+Write deadline = 60s（必須）**。設定失敗は **500 相当**で止める。
4. [x] `serveAttachmentContent`: 200 前に `Content-Length: strconv.FormatInt(ByteSize, 10)`（引数で size を渡すか attachment から）。**304 経路には Content-Length を付けない**。
5. [x] `withRouteTimeouts`: **Method=GET かつ path に `/attachments/` を含みかつ `/content` で終わる**ときだけ TimeoutHandler 無しで inner 直呼び。list GET・POST・DELETE は 60s 維持。ヘルパを切り出し `wiring_test` で固定。
6. [x] テスト:
   - content が全文 `GetItemByNumber` を呼ばない（カウント / 軽い stub）
   - 200 の `Content-Length` == ByteSize；**304 に Content-Length 無し**
   - wiring: content GET に TimeoutHandler 由来 deadline 無し、POST 添付は ~60s（L-1009: POST が TimeoutHandler 配下のまま）
   - ResponseController 期限設定後も 200 で本文配信できること（httptest では RC が制限される場合は設定成功パス＋`io.Copy` 維持をコメントで明示）
   - ResponseController 設定失敗 → 500 相当（可能なら）
   - 既存 ETag/304・ACL・スロット試験の回帰（**L-1492**: 同時上限 4 維持・本文はバッファせずストリーム。回帰で足りる旨を試験コメントに書く）
   - **L-1121**: 304 前の権限・存在確認維持。ACL 拒否 + If-None-Match でも 304 にせず 403/401（既存 `attachment_cache_test` 参照）
   - **L-1009**: POST が TimeoutHandler 配下のままであることに加え、既存 multipart 一時ファイル掃除（RemoveAll）試験があれば維持する旨をコメント
7. [x] `docs/openapi.yaml` の添付 content 200 に Content-Length を追記（`update-api-doc`）。
8. [x] `go test` 該当パッケージを通す。

## 受け入れ

- 添付 1 件 GET で親の description 全文 SELECT が走らない
- 200 に Content-Length（304 には付けない）
- content GET が TimeoutHandler バッファを経由しない（配線試験で deadline 無し + Copy 経路維持）
- ResponseController 期限設定失敗時は 500 相当
- POST multipart は TimeoutHandler 60s のまま

## やらない

- Range
- commentParentItem 全体の軽量化
- 他 by-number の ListProjects 廃止
