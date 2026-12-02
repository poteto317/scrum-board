# カード #252 対応チップの再タップで解除する 設計

## 背景

アイテム詳細の「対応」欄のプリセットチップ（kanban / Cursor / Claude など）は、一度選ぶと外す手段が「クリア」ボタンしかない。
選択済みのチップを再タップしても、自由テキストの下書きを消すだけで何も起きない（`ItemAssignee.togglePreset`）。
カード本文は「もう一度タップしたら解除されるようにしてほしい（トグル）」。

## 対象の解釈

- 本ボード（プロジェクト 1）にはラベルのデータが 0 件（詳細画面に「ラベルはまだありません。」と表示される）で、実際に押せるチップは対応チップだけ。`app-label-picker` 自体は item-detail.html に描画されている。ラベル選択 UI は既にトグル実装済み（`LabelPicker.toggle`）で、バックエンドも `labelIds: []` を受け付ける。
- よって「ラベル」は対応チップを指すと解釈し、ラベル側は変更しない。

## 要件

1. 選択済みのプリセットチップを再タップすると、対応者を未設定（`''`）にして保存する（`PATCH {assignee: ''}`）。
2. 解除に成功したら自由テキストの下書きも空にする（従来は再タップ時に即座に下書きを消していたが、解除の保存成功後に消す形へ変える）。
3. 保存中（`saving()`）は何もしない。失敗時はエラー表示し、選択状態を保つ（既存の `save` の挙動）。
4. `chip.disabled`（無効ユーザー）のチップは従来どおり button が無効で、再タップ解除の対象外。その場合は「クリア」ボタンで解除する。
5. 未選択のチップのタップ、自由テキストの適用、「クリア」ボタンは変更しない。

## 決めたこと

- 実装は `ItemAssignee.togglePreset` の `card.assignee === name` 分岐を、下書きの即時リセット（現 43 行）を削除して `this.clear()` への委譲に置き換える。`clear()` は `this.save('', <成功時に下書きを空にする>)` を呼ぶので、PATCH 前に下書きを消さず、失敗時は下書きも選択も残す。API は変更しない。テンプレートは (click) の呼び出し先を 旧名 `selectPreset` から `togglePreset` に改名するだけ（関数名が解除も行うため）。
- `aria-pressed` は既存のまま。
- ボードやバックログの追加ダイアログに対応チップは無いため対象外。

## テスト

- 既存「clears the free-text draft when the selected preset is clicked again」（item-detail.spec.ts）は旧仕様（PATCH なし・即時消去）を固定しているため書き換える: 再タップで `updateItem(18, { assignee: '' })`、成功後に `assignee` が `''`・チップの `selected` が外れ・下書きが空。
- 追加: 解除 PATCH 失敗時に選択と下書きが残りエラーが出る。
- 追加: saving 中の再タップで PATCH が増えない。
- 追加: `chip.disabled` のチップは再タップしても PATCH されない。
- 回帰: 未選択チップのタップ、自由テキストの適用、クリアボタンは既存テスト（「sets a preset assignee with immediate PATCH」「applies free-text assignee and clears it」）で担保し、変更しない。
