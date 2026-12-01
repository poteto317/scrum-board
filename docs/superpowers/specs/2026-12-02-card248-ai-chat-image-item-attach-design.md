# AIチャット画像を作成アイテムへ添付（アイテム #248）

## 背景

チャット画像は `project_ai_chat_images`（DB blob）にだけ入り、`item_create` 適用は `POST /api/items` で title/description のみ。アイテム添付は `item_attachments` + オブジェクトストレージで別系統。コピー経路は無い。

カード要件:

1. チャットに貼った画像を、アイテム作成時に新規アイテムの添付へ引き継ぐ。
2. 複数ならすべて。
3. 画像が無ければ従来どおりアイテムのみ。

## 決めたこと（推奨案を採用）

| 事項 | 採用 |
|------|------|
| 対象操作 | **A** `item_create` 提案の適用（手動・自動）成功後に添付。`item_update` や手動ボード作成は対象外 |
| どの画像か | **B** 提案作成時点の **同一 turn のユーザー発話**にリンク済みの chat image ID。`project_ai_proposals.message_id` は assistant 行なので、turn 解決は「assistant の直前 user メッセージ」から画像を取る（または提案作成 TX 内で user 側 ID をメタへ写す） |
| 持ち方 | **C** `project_ai_proposals` に `source_image_ids` JSON（number[]）を追加。作成時に保存。GET 会話／提案応答に含め FE 型・OpenAPI を更新 |
| コピー主体 | **D** **フロント**が適用で `createItem` 成功後、`sourceImageIds` を順に GET（chat image content）→ `uploadAttachment`。既存 multipart を再利用。サーバ一括コピー API は本カードでは作らない |
| 複数 item_create | **E** 同一 turn で複数 `item_create` がある場合、**各提案が同じ `source_image_ids` を持ち、各新規アイテムへ同じ画像セットを添付する**（意図。非目標にしない） |
| 失敗時 | **F** アイテム作成は成功のまま残す。添付は逐次。一部失敗→残り続行＋エラー表示。**全添付失敗**でもアイテムは成功扱いだが、適用 UI は「作成成功・添付失敗」を明示（L-001: 作成確定と添付結果を分けて見せる） |
| 権限 | **G** chat image 取得・添付は既存 API の権限に従う（項目編集可・同一プロジェクト） |
| 自動適用 | **H** `applyFromAuto` も同じ FE 経路 |

残論点なし。

## 受け入れ

1. 画像 1 枚付き turn の `item_create` 適用で、新規アイテムに同内容 1 添付。
2. 2 枚以上ならすべて添付。
3. 画像なしは `uploadAttachment` を呼ばない。
4. チャット側の画像表示は残る。
5. 同一 turn の複数 `item_create` は各アイテムに同じ画像セットが付く。
6. 添付がすべて失敗してもアイテムは残るが、UI は添付失敗を示す（作成成功と分離）。
7. `source_image_ids` が提案 GET に含まれ、マイグレーションは既存行を空配列相当のまま（L-456）。

## 非目標

- サーバ一括コピー API、GCS への chat 画像移行、item_update への画像マージ、失敗時のアイテム削除ロールバック。

## 知見

- L-001: 作成成功と添付結果を分けて表示
- L-456: 提案表への列追加は既存行を壊さない
- L-044 / 添付上限: 既存 uploadAttachment の上限に従い、超過は個別失敗として F に含める
