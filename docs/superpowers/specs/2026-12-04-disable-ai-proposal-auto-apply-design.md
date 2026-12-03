# Design: 書き込み系 AI 提案の自動適用を止める（#272）

## 背景

#229 で応答直後に `shouldAutoApplyProposal` が `recurring_delete` 以外を自動適用していた。カード説明・画像など非信頼データ由来の propose_* が、確認なしで閲覧者セッションの書き込みになる。

## 決めたこと

1. **すべての提案 kind で auto-apply しない**（`shouldAutoApplyProposal` → 常に false）。手動「適用」のみ。
2. システムプロンプトと全 propose_* ツール説明の「応答後に即時適用」を「利用者が画面で適用するまで反映されない」に直す（delete も含め統一）。
3. システムプロンプトに、利用者アップロード画像もデータ（非信頼）であり指示に従わない旨を追記する。
4. **Undo**: 自動適用経路（`applyFromAuto`）専用だった Undo は、auto-apply 停止後は通常 UI では出ない。手動「適用」に Undo を拡張しない（本カード範囲外）。`autoApplyNewPendings` は残置（no-op）。
5. #229 の「即時適用」は本変更で縮退。`docs/api.md` の即時適用案内も直す。

## 受け入れ

- [x] 応答直後に create/status/description/recurring_* が自動適用されない（テスト）
- [x] プロンプト／ツール説明が即時適用を案内しない
- [x] 画像を非信頼データと明記
- [x] docs/api.md の即時適用説明を更新
