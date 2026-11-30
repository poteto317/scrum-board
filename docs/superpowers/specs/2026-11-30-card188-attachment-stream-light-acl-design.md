# 設計: 添付 1 件配信の軽量 ACL とストリーム（カード #188）

## 背景

添付の本文 GET（`…/attachments/{id}/content`）は、304 判定の前に毎回次を行う。

1. `resolveByNumberProjectID` — `projectId` があるとき **全プロジェクト一覧**（`ListProjects`）
2. `GetItemByNumber` — **説明・解決策の全文**と PR / related / labels まで載せる親アイテム読込
3. `GetAttachment` — 添付メタ（ETag 用）

本文は `io.Copy` だが、外側の `http.TimeoutHandler`（添付 GET も 60s）が応答全体をバッファするため、最大約 5 MiB × 同時配信数がメモリに載る。`Content-Length` / `Range` も無い。

画像 N 枚の詳細表示では、親全文の読込が約数回×N、かつバッファでメモリが膨らむ。PDF の途中再開もできない。

## 完了条件

- 添付 1 件の取得で、権限判定用の SQL が親の全文読込より軽くなる
- 応答に保存サイズ由来の `Content-Length` が付く
- 本文を TimeoutHandler のバッファにためず送る

## 決めたこと（推奨案を採用）

| 事項 | 決定 |
| --- | --- |
| 軽量親取得 | **GET content 専用**に Repository メソッド **`GetItemACLByNumber(ctx, number, projectID)`** を追加する。返す列は `ListRelatedPeersForView` と同系: id / number / project_id / view_access / edit_access / created_by_user_id。説明・solution・PR・related・labels は読まない。`memoryRepo` も同じ契約 |
| 適用範囲 | **`getAttachmentContent` のみ**。コメント CRUD や添付 POST/DELETE/list は従来の `commentParentItem`（全文 `GetItemByNumber`）のまま |
| `projectId` 検証 | 添付 content 経路専用ヘルパ（例: `resolveProjectIDForAttachmentContent`）を使う。`projectId` クエリの有無・件数・非数・不存在は現行 `resolveByNumberProjectID` と同じく **`ErrProject`**。存在確認は **`ProjectExists(ctx, id) (bool, error)`（1 行 `SELECT 1 … LIMIT 1`）** に一本化（`ListProjects` は使わない）。クエリ無しは ActiveProjectID（現行）。他 by-number 経路は今回触らない |
| Content-Length | `Attachment.ByteSize` をそのまま付ける（blob を先読みしない）。304 には付けない |
| Range | **今回スコープ外**（完了条件に無い。別カード可） |
| TimeoutHandler | **パスが `/attachments/` を含み、かつ `/content` で終わり、かつ Method=GET** のときだけ外側の `TimeoutHandler` を外す（例: `…/attachments/{id}/content`）。**list（`…/attachments` で終わる GET）・POST・DELETE は現行どおり 60s `TimeoutHandler`** |
| 期限の代替 | content GET ではハンドラ冒頭で **`http.NewResponseController(w)` の Read/Write deadline を必須で 60s** に設定する（`TimeoutHandler` 代替）。失敗時は 500 相当で止める。`r.Context()` の cancel は現行どおり尊重 |
| スロット | #185 の `withAttachmentSlot` / 304 はスロット不要は維持 |

## 振る舞い

| 段階 | 変更後 |
| --- | --- |
| projectId 解決（content） | クエリあり → 1 プロジェクト存在確認。なし → ActiveProjectID（現行） |
| 親 ACL | 軽量 SELECT → `requireView`（allowlist 読込は現行どおり restricted 時のみ） |
| 添付行 | `GetAttachment`（現行）。ETag / 304 判定は現行どおり権限・存在の後 |
| 200 ヘッダ | Content-Type / Disposition / ETag / Cache-Control / Vary + **Content-Length: ByteSize** |
| 本文 | `io.Copy`（現行）。外側 TimeoutHandler 無し → ストリームのままクライアントへ |

## やること

1. Repository / `memoryRepo`: **`GetItemACLByNumber`** と **`ProjectExists`** を追加し `model.Repository` に載せる
2. `getAttachmentContent`: 専用 project 解決 → `GetItemACLByNumber` → `requireView` → 既存の添付/ETag 流れ。200 に Content-Length。**ResponseController 60s を必須設定**
3. `withRouteTimeouts`: **GET かつ path が `/content` で終わる添付 content** は inner を直呼び（TimeoutHandler なし）。list GET・POST・DELETE は 60s のまま。判定ヘルパをテストで固定
4. テスト:
   - content が `GetItemByNumber`（全文）を呼ばず `GetItemACLByNumber` を使うこと
   - 200 に `Content-Length` == ByteSize
   - wiring: content GET は Context に TimeoutHandler 由来 deadline が**無い**こと；POST 添付は 60s のまま；ハンドラ単体または結合で ResponseController 期限設定後も配信できること
   - **L-1492**: TimeoutHandler 外し後も `withAttachmentSlot` の同時上限（4）は維持し、本文はバッファせずストリームであること（既存スロット試験の回帰で足りるなら明示コメント）
   - **L-1009**: wiring 分岐変更後も添付 POST（multipart）経路が TimeoutHandler 配下のままであること（一時ファイル掃除前提を壊さない）
   - 既存 ETag/304・ACL 回帰
5. OpenAPI: content 200 に `Content-Length` を追記（`update-api-doc`）

## やらないこと

- `Range` / `Accept-Ranges` / 部分読込
- `commentParentItem` 全体の軽量化（list/POST/DELETE/コメント）
- 全 by-number API の `ListProjects` 廃止
- フロント変更・縮小画像・スロット枠の再設計

## 知見

- L-1492: 添付の同時実行・バッファ（TimeoutHandler 外しは同時セマフォと両立）
- L-1009: TimeoutHandler と Request コピー（今回は外す側。multipart 掃除は POST 側の既存対策を崩さない）
- L-1121: 304 前の権限・存在確認は維持

## 触るファイル（見込み）

- `backend/internal/kanban/attachment_handler.go`
- `backend/internal/kanban/model.go` / `repository.go` / `item_acl_store.go`（または attachment 近傍の repo）
- `backend/internal/kanban/handler.go`（content 用 project 解決の切り出しがある場合）
- `backend/cmd/server/wiring.go` / `wiring_test.go`
- `backend/internal/kanban/attachment_*_test.go` / handler テスト
- `docs/openapi.yaml`
