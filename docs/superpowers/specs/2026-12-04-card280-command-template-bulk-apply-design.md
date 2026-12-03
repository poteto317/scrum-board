# #280 コマンドテンプレ一括適用を全文走査＋逐次 Replace から外す

## 問題
handler `applyCommandTemplatesToAllItems` が `ListLivingItems`（全文）→ ACL 付与 → `CanEdit` ごと `ReplaceItemCommandTemplates`（アイテムごと TX）を回す。管理操作1回で O(N) 全文ロードと N TX になる。

repo には未配線の `ApplyCommandTemplatesToAllItems` があり、living id の `FOR UPDATE`＋**単一 TX 内** per-card `replaceCardCommandTemplatesTx` まで済んでいる。今回は (1) handler をその API に接続し (2) MySQL 側を集合 DELETE/INSERT へ上げる。

## 方針
- エンドポイントは admin 専用のまま（`requireAdmin`）。有効 ACL の通常 admin は living 全件を CanEdit できるため、handler の living 全文＋ACL ループをやめる。
- 同値性の範囲: 不正な view/edit access で `CanEdit` が false になる行は、現状スキップ・移行後は一括更新対象になりうる（稀な不良データ。スコープ外の特別扱いにしない）。
- handler は `ApplyCommandTemplatesToAllItems(templateIds)` を1回呼ぶ。
- MySQL: living id を `FOR UPDATE` でロックしたうえで `item_command_templates` を **集合 DELETE + `INSERT…SELECT`** で置き換える（per-card ループ廃止）。
- 未知 templateId は repo の `ErrUnknownCommandTemplateIDs` → HTTP 400（`fail` の既存マッピング）。handler 内の `ListCommandTemplates` 手動照合は削除する。本文は「コマンドテンプレートを確認してください。」から fail 固定文言（「存在しないコマンドテンプレートが含まれています。」）へ変わる（400 であることのみ契約。文言一致は非ゴール）。
- 空配列 `[]` は全 living のリンクをクリア（現状維持）。`templateIds` 欠落 / null は 400（クリアしない）。
- memory stub も living 全件へ一括セット（ACL 個別判定なし）。

## 非ゴール
非同期ジョブ化、進捗 UI、member 向け部分適用、OpenAPI 形状変更、不良 ACL 行のスキップ互換、未知 ID の 400 本文の文言一致。

## 完了条件
handler が `ListLivingItems` / 逐次 `ReplaceItemCommandTemplates` に依存しない。MySQL が一括 SQL。既存 apply HTTP テストが緑。MySQL 集合 DELETE/INSERT は統合または repo テストで固定（DSN 無ければ Skip）。
