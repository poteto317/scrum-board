# #291 Todo 起票時に適用確認を出さない

## 問題

AI チャットの `item_create`（Todo 列への新規起票）提案について、#272 で全 kind の応答直後 auto-apply を止めた結果、利用者が「適用」を押すまでカードが作られない。カード説明どおり、以前は確認なしで起票できていたが、現状は手動適用が必須で「確認が出る／出ない」が期待とずれる。

受け入れ条件:

- Todo アイテムの起票時に、適用の確認は常に表示されない（応答直後に起票される）
- 問題が起きた場合は Undo で戻せるため、確認を挟まなくてよい

## 方針

1. **`shouldAutoApplyProposal` を kind 許可リストにする**（L-1598）: `item_create` のみ `true`。`status_change` / `description_edit` / `recurring_*` は #272 どおり `false`（手動「適用」）。
2. 既存の `autoApplyNewPendings` → `applyFromAuto` 経路をそのまま使う。`item_create` 成功時は既存どおり Undo スロットに create スナップを載せ、親の Undo UI を出す。
3. **プロンプト／ツール説明**: システムプロンプトと `propose_item_create` の説明を、「応答直後に Todo へ起票され、Undo できる。それ以外の提案（status / description / 繰り返しの propose_*）は画面で適用するまで反映されない」に更新する。status / description / recurring のツール説明の「手動まで反映されない」文言は維持。
4. **`docs/api.md`**: 「サーバは直接書き換えない」は維持しつつ、フロントの `item_create` のみ応答直後に適用される旨を短く追記する（他 kind は手動）。

## 決めたこと（推奨採用）

| 事項 | 推奨 | 理由 |
|------|------|------|
| 対象 | `item_create` のみ auto-apply | AC は Todo 起票。サーバも create は Todo 固定。既存アイテムの書き換え・繰り返し破壊は #272 のまま手動 |
| 確認 UI | `window.confirm` は足さない／戻さない | AC は確認なし。Undo が安全網 |
| #272 との関係 | create のみ部分再有効化 | 誘導リスクは残るが Undo で削除可能。破壊的 kind は引き続き手動（L-1598） |
| 手動「適用」ボタン | pending 表示時は残す | auto-apply 失敗・履歴から開いた pending・混在時の再試行用。応答直後の成功経路では押さなくてよい |
| テンプレ選択 | auto 経路は従来どおり `proposalFieldsOnly: true` | 応答直後は提案フィールドで create。テンプレ panel は手動適用時のみ |

## 非ゴール

- status / description / recurring 提案の auto-apply 復活
- 手動「適用」への Undo 拡張（#272 非ゴールのまま。Undo は `applyFromAuto` のみ）
- ボード／バックログの手動新規作成ダイアログの変更
- `window.confirm` による説明・コメント適用（FAB 本文適用）の変更

## 知見

- L-1598: auto-apply は許可リスト。破壊的 kind は手動
- #272: 非信頼データ由来の書き込み抑止 → 本カードは create + Undo に限定して緩和
- L-408: 本変更で新規確認ダイアログは出さない（該当薄い）

## テスト方針

- `shouldAutoApplyProposal('item_create') === true`、他 kind は `false`（unit）
- 送信応答後、`item_create` pending は `createItem` が呼ばれる（確認ダイアログなし）。混在で status / recurring_delete 等は呼ばれない
- Undo で作成アイテムが削除される既存経路の退行なし
- 履歴 GET だけの pending は auto-apply しない（既存）
- バックエンド: システムプロンプト／`propose_item_create` 説明が「応答直後に起票／Undo」を含み、他 propose は手動適用のままであることをテストで固定
- `cd frontend && node scripts/run-ng-test.mjs --include='**/project-ai-proposal-rules.spec.ts' --include='**/project-ai-chat.spec.ts'` および関連 Go テストが緑

## 完了条件

受け入れ 2 件を満たし、上記検証が通る。
