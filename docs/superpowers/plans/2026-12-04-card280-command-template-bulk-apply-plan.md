# #280 プラン: コマンドテンプレ一括適用

## Steps
1. `applyCommandTemplatesToAllItems` を `repo.ApplyCommandTemplatesToAllItems` 1 回呼び出しに置換（`ListLivingItems` / ACL / 手動 `ListCommandTemplates` / 逐次 `ReplaceItemCommandTemplates` 削除）。
2. `MySQLRepository.ApplyCommandTemplatesToAllItems` を living id `FOR UPDATE` ロック＋集合 DELETE / `INSERT…SELECT` に書き換える（per-card `replaceCardCommandTemplatesTx` ループ廃止）。
3. memory `ApplyCommandTemplatesToAllItems` は living 一括セットのまま（handler 経路で使われることをテストで確認）。
4. 回帰: apply 成功、unknown id（400）、empty `[]` clear、`templateIds` 欠落/null→400、member 403。unknown 本文は fail 固定文言でよい。
5. MySQL: `ApplyCommandTemplatesToAllItems` の集合置換を統合テストで固定（複数 living・空配列クリア）。DSN 無ければ Skip。

## 検証
`go test ./internal/kanban/ -run 'CommandTemplate|Apply|Defaults'`
