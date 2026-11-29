# カード179: 添付キャッシュの再検証必須化

## 背景

#129 で添付配信に `Cache-Control: private, max-age=3600` と ETag を付けた。コメントは「毎回権限を確認する」と書いてあるが、`max-age` の間ブラウザはサーバーに問い合わせない。そのため権限を外した直後やログアウト後も、URL が分かれば最大 1 時間キャッシュから添付を表示できる。

## 完了条件

オンラインで同一オリジンの添付 URL を**新たに取得し直す**とき（画像の再読み込み・別タブでの再オープン・条件付き GET）、サーバーの権限確認を通らずに 200/304 で本文やキャッシュヒット相当を返さない。  
既に DOM に描画済みの同一タブ表示や、オフライン時の private キャッシュからの stale 表示は対象外（Clear-Site-Data は #216）。

## 決めたこと

| 事項 | 決定 |
| --- | --- |
| Cache-Control | **`private, no-cache`**（推奨採用）。既存の ETag / 304 / `Vary: Cookie, Authorization` は維持 |
| 権限確認の位置 | 現状どおり 304 判定より前にアイテム権限・添付存在を確認（L-1121） |
| ログアウト時 Clear-Site-Data | **スコープ外** → [Todo #216](https://scrum-board-ajs5phscdq-an.a.run.app/items/216?project=1) |
| #129 との関係 | #129 の「開き直しで全量再 DL しない」（ETag/304）は維持。#129 設計にあった「権限失効後も最大 1 時間キャッシュ表示を許容」は**本カードで無効化**する（セキュリティ優先） |

## やること

1. `attachmentCacheControl` を `private, no-cache` に変更し、ハンドラコメントを実態に合わせる。
2. `attachment_cache_test.go` の期待値・テスト名・**ファイル先頭コメント**を再検証必須に更新する。
3. 挙動の回帰: 一致 ETag → 304（本文なし・blob 不要）、削除/別アイテム/未ログインは ETag 一致でも 4xx。エラー応答には `setAttachmentCacheHeaders`（ETag / `attachmentCacheControl`）を付けず、ルート既定の `Cache-Control: no-store` のままにする（L-1121）。
4. `docs/openapi.yaml` の添付 content 200/304 の `Cache-Control` 記述を `private, no-cache` に同期する（`update-api-doc`）。

## やらないこと

- ログアウト応答への `Clear-Site-Data: "cache"`（#216）
- フロントの画像 lazy-load や縮小版（#129 の画面側・他カード）
- `max-age=0, must-revalidate` への変更（`no-cache` で足りる）
- #129 設計書の全文改訂（本設計の関係表で無効化を宣言すれば足りる）

## 知見

- L-1121: 認可付き静的配信の ETag / Vary / 304 前の権限確認（今回は max-age 側の穴を塞ぐ）
- L-1232: 秘密・認可付き GET のキャッシュ方針（添付は private キャッシュ＋再検証で足り、`no-store` までは必須にしない）

## 触るファイル

- `backend/internal/kanban/attachment_handler.go`
- `backend/internal/kanban/attachment_cache_test.go`
- `docs/openapi.yaml`
