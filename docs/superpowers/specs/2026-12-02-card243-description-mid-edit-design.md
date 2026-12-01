# 説明欄の途中から編集できない問題を直す（アイテム #243）

## 背景

カード要件:

- アイテムの説明欄で、途中の文言から編集ができない。
- 説明欄の全体を自由に編集できるようにする。
- 発見: #242 を開いているときに、説明欄の途中から編集できないことを確認。
- 受け入れ: 任意の位置にカーソルを置いて編集できる。先頭・途中・末尾のどこからでも編集できることを確認する。

現状実装:

- `DescriptionBlocksEditor` が説明・ソリューションを `\n` 区切りの複数 `textarea.block-input` で編集する。
- 各 textarea は `[value]="blocks()[gapIndex]"` の一方向バインド。入力は `onInput` → `blocks` → `emitText`（`pendingEcho`）→ 親の `form.setValue` → `[value]` 入力 → `value()` effect。
- `pendingEcho` は「自分が出した文字列がそのまま戻ってきたとき」だけ `blocks.set` をスキップする。attachments / linkTitles の非同期更新や、同一文言の再バインドではスキップされない。
- ブラウザは `textarea.value = …` の代入で選択範囲を破棄する。Angular の `[value]` 再適用は、フォーカス中のキャレットを飛ばす。

## 決めたこと

| 事項 | 採用 |
|------|------|
| 原因の扱い | **A** フォーカス中の textarea を DOM 主導にし、同一本文の再同期でキャレットを消さない |
| 同一本文 | **B** `value()` が現在の serialize と等しいときは `blocks.set` も DOM 書きもしない |
| 対象コンポーネント | **C** `DescriptionBlocksEditor` 一箇所。検証・受け入れの正本は**説明欄**。ソリューションは同一コンポーネントの副次恩恵（別受け入れ・別テスト必須にしない） |
| 外部で本文が本当に変わったとき | **D** 既存どおり内容を差し替える。キャレットは focusedIndex と selection を新しい長さへ clamp（新 UX ではなく、再バインド副作用の防御） |
| リッチプレビュー / linkTitles 抑制 / attachments 世代 | **E** 本カード対象外 |

残論点なし（A–E を採用済み）。

## 目的と受け入れ条件

1. 説明の任意の文字位置をクリック／矢印キーでキャレットを置ける。
2. 途中にキャレットがある状態で文字を挿入・削除できる（キャレットが先頭／末尾へ飛ばない）。同一本文の親 `value` エコーや、フォーカス中のノイズ CD（attachments 等）でも selection が維持される。
3. 先頭・末尾からの編集も従来どおり動く。
4. Enter 分割・先頭 Backspace 結合・IME composition（ローカル入力の signal 非反映）・リンク挿入・画像 busy の `readOnly`・10000 コードポイント上限は壊さない。
5. バックエンド・OpenAPI・永続フォーマットは変更しない。

## 技術方針

### フォーカス中は DOM 主導

- フォーカス中のブロックについて、signal 上の文字列が `el.value` と等しいときは DOM へ value 書き込みをしない。
- テンプレートの常時 `[value]` をやめ、初期表示と「非フォーカス or 内容不一致」のときだけ `el.value` を更新する同期ヘルパにする。`pendingEcho` は維持する。

### `value()` effect の分岐

1. `pendingEcho !== null` かつ `next === pendingEcho` → echo 消費して return。
2. `next === serializeDescriptionBlocks(this.blocks())` → return（同一本文）。
3. それ以外 → 外部の本文差。`composing === true` のときは **blocks / DOM を触らない**（L-038）。文字列を `deferredExternalValue` に溜める。`onComposition(false)` でローカル DOM→blocks 確定の**あと**、溜めていた全文を `parseDescriptionBlocks` で適用してクリアする（親の再 emit 待ちにしない）。
4. composing でない分岐 3: 選択を控え → `blocks.set(parseDescriptionBlocks(next))` → focusedIndex を `length-1` に clamp → selection を新長さに clamp して復元。

### ノイズ CD

- 主眼は DOM 主導 + 同一 serialize スキップ。`linkTitles.set({})` 抑制や attachments の stale 破棄は**やらない**（非目標）。

## 非目標

- リッチプレビュー上での WYSIWYG 編集・プレビュークリックでのフォーカス移動。
- ブロック内余白クリックでの分割（Enter のみ）。
- コメント欄の変更。
- オートセーブ／live refresh の競合戦略の見直し（いつ外部本文を採用するかは現行のまま。本修正は採用後のキャレット破壊だけ防ぐ）。
- `refreshLinkPreviews` の空 set 抑制、`reloadAttachments` の世代トークン新設。
- ソリューション欄専用の受け入れテスト追加。

## 知見

- L-038: IME 中はローカル入力を signal に途中反映しない。外部全文の適用も composition 中は延期する。
- L-037 / L-040: 本カードでは linkPreview / attachments の世代強化はしない。キャレットは DOM 主導と同一 serialize スキップで守る。

## テスト観点

1. 途中に `setSelectionRange` したあと、同一文言の親 `value` 更新を経ても `selectionStart` が維持される。
2. 既存の split / merge / link / paste / IME 系スペックが通る。
3. （任意）外部で違う本文が来たときは内容が差し替わる（キャレット clamp）。必須 AC ではないが回帰防止に 1 本あるとよい。
