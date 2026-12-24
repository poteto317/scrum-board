# AI に聞くのチェックボックスを縦並びにする（#371）

## 要件

入力欄の下の「プロジェクト横断で検索」と「Todoアイテムの作成」を縦に並べる。上が「プロジェクト横断で検索」、下が「Todoアイテムの作成」（利用者が現在の順を選択）。

## 現状

`project-ai-chat.html` の `.ai-chat-compose-actions`（横並び・`flex-wrap: wrap`）に、2 つの `label.ai-chat-cross-project` と「画像・動画」「キャンセル」「送信」が直接並ぶ。`.ai-chat-cross-project` は `margin-right: auto` を持つため、2 つが離れて置かれる。

## 変更

- 2 つの label を `div.ai-chat-options` で包む。
- `.ai-chat-options` は `display: flex; flex-direction: column; align-items: flex-start; gap: 0.35rem; margin-right: auto;`。
- `.ai-chat-cross-project` から `margin-right: auto` を除く。`white-space: nowrap`（#290）は残す。
- `styles.css` の全体指定（`label { margin: 23px 0 10px }`、`input { width: 100%; padding: 12px }`）が漏れないように、`.ai-chat-cross-project` に `margin: 0`、その `input` に `flex: none; width: auto; margin: 0; padding: 0` を指定する（L-1614）。
- `frontend/scripts/check-dialog-modal-open-css.mjs` に縦並びと余白の打ち消しの検査を足す。`flex-shrink: 0`（横並びの行で縮ませないための指定）は、縦並びでは役目が無いので除く。
- ボタン類は右側に横並びのまま（縦中央）。
- このコンポーネントは FAB のパネルと `/ai-chat` ページで共用するため、両方に反映される。

## 変えないもの

チェックボックスの動作、無効化の条件、貼り付けの扱い、保存する設定。

## テスト

`project-ai-chat.spec.ts` で、2 つのチェックボックスが `.ai-chat-options` の中にこの順で並ぶことを確かめる。jsdom はレイアウトを計算しないため、見た目は自動テストの対象外。
