# カード #257 ルール編集画面の「有効」チェックボックスのレイアウト 設計

## 背景

繰り返し画面（`/recurring`）の編集フォーム（「ルールを追加」「編集」で開くダイアログ）で、「有効」のチェックボックスと文言のレイアウトが崩れている。

- チェックボックスが中央寄りに置かれ、「有効」の文言が右端に離れている
- 「有効」が「有」「効」の 2 行に折り返している
- 行の左端が、上の「起票先の列」の入力欄の左端と揃っていない

## 原因

`recurring.html` の「有効」は `<label class="checkbox-row"><input type="checkbox" …> 有効</label>` で、`recurring.css` の `.checkbox-row` が `display: flex; align-items: center; gap: 0.4rem` を持つ。ところが `styles.css` のグローバルな `input { width: 100%; padding: 12px; … }` が、チェックボックスにもそのまま当たる。flex の中でチェックボックスが幅を取り、文言が押し出されて潰れる。#254（`.layout-toggle`）と同じ原因。

本番（Cloud Run のデプロイ済みビルド）を Chrome 158、表示幅 1470px で測定した値（`getBoundingClientRect`、2026-12-02、ダイアログ幅 432px）:

- チェックボックス: 幅 336.1px（`width: 100%` が flex 内で縮んだ値）、`flex: 0 1 auto`、`margin: 3px 3px 3px 4px`（ブラウザ既定）
- 「有効」の文言: 左端 897.5px、2 行（`textLines: 2`）。行の高さ 41px
- 左端: 「起票先の列」の入力欄 548px、行 548px、チェックボックス 552px（4px ずれ）。ラベル「起票先の列」も 548px
- 縦中心: チェックボックス 1000.2px、文言の 1 行目 990.2px（10px ずれ）
- ダイアログ幅を 240px に絞ると（`.modal` の幅を一時的に変更して測定）、チェックボックス 146.7px、文言は 2 行のまま

文言のクリックでチェックが切り替わる関連付けは、`<label>` が `<input>` を内包する暗黙の関連付けで、すでに成立している（確認のみ。コードは変えない）。

## 決めたこと

`recurring.css` に、`.checkbox-row` の中のチェックボックスだけを対象にした規則を足す。グローバルの `input` は変えない（他の画面のテキスト入力に影響するため）。

- `.checkbox-row input { flex: none; width: auto; margin: 0; }`: チェックボックスを自然な大きさ（13px）にし、flex で縮ませず、ブラウザ既定の余白（左 4px）をなくして行の左端に揃える。`.layout-toggle input`（#254）と同じ書き方。
- `.checkbox-row { white-space: nowrap; }`: 文言を折り返させない。
- 間隔: カードの「チェックボックスと文言の間隔」は、`.checkbox-row` の `gap: 0.4rem`（6.4px）を指す。これはフォームの `fieldset` の `gap: 0.4rem`（項目どうしの基本の間隔）と同じ値で、変えない。ブラウザ既定の右余白 3px が加わっていた実際の間隔 9.4px は、`margin: 0` で 6.4px になり、この値に揃う。縦中心は `align-items: center` で揃う。
- 行の上の余白は変えない。`.checkbox-row` は `margin-top: 0.35rem` でグローバルの `label` の上余白（23px）を 5.6px に詰めている。直前の「起票先の列」の入力欄の下端から行の上端までは 12px（実測: 入力欄の下端 967.7px、行の上端 979.7px）で、他のラベルの上の 23px より狭い。これは「有効」が直前の入力欄に付く切り替えとして近くに置かれている既存の意図的な設計で、カードの要件（チェックボックスと文言の間隔）の対象ではないので変えない。
- 修正後の測定: デプロイ前なので本番では測れない。代わりに、ビルド済みのグローバル CSS（`dist` の `styles-*.css`、変更なし）と、実際の `recurring.css`（修正前）・`recurring.css` に下の規則を足したもの（修正後。実装する内容と同一）を読み込む検証ページ（編集フォームの `.modal`・`fieldset`・「起票先の列」・`label.checkbox-row` のマークアップ）を、ローカルで配信して `getBoundingClientRect` で測った（Chrome 158、2026-12-02）。まず、検証ページの「修正前」が本番の実測と一致することを確かめた（チェックボックス 336.1px、間隔 9.4px、行 41px、文言 2 行、入力欄の下端から行の上端まで 12px）。コンポーネントのスタイルの属性（`_ngcontent`）は付かないが、付くと詳細度は上がるだけなので、勝ち負けは変わらない。
  - ダイアログ幅 432px（通常）: チェックボックス 336.1px → 13px、文言 2 行 → 1 行、行の高さ 41px → 20.5px、縦中心の差 10px → -0.2px、チェックボックス・行・入力欄の左端がすべて 548px で一致、チェックボックスと文言の間隔 9.4px → 6.4px
  - ダイアログ幅 312px（360px のビューポートで、`.modal-backdrop` の左右の余白 24px を引いた幅）: チェックボックス 217.3px → 13px、文言 2 行 → 1 行、左端が一致、`scrollWidth` と `clientWidth` が一致（310px。はみ出しなし）
  - ダイアログ幅 240px: チェックボックス 146.7px → 13px、文言 2 行 → 1 行、左端が一致、`scrollWidth` と `clientWidth` が一致（238px）
  - 実装後の実ファイル（`recurring.css` そのもの）での再測定: 432px・312px・240px のいずれも、チェックボックス 13px、文言 1 行、チェックボックス・行・入力欄の左端が一致、間隔 6.4px、縦中心の差 -0.2px、`scrollWidth` と `clientWidth` が一致（430・310・238px）、入力欄の下端から行の上端まで 12px。上の値と同じ
  - 行の下の余白は 10px のまま（グローバルの `label` の下余白。他のラベルと同じ）。上は 12px のまま（上の説明のとおり、変えない）
  - チェックボックスの `padding` と `border` は、グローバルの `input` に `padding: 12px` などがあっても、ブラウザの既定でチェックボックスには効かず、computed は `0px`・`0px`（高さ 13px のまま）。打ち消す必要は無い
- 残るグローバルの `input` の宣言（`padding: 12px`、`border`、`background`、`border-radius`、`font-size`）は、ネイティブのチェックボックスの描画には効かない（実測で、幅だけ自然な大きさにすると 13px × 13px になる）。フォーカス時の `box-shadow`（`input:focus`）は、他の入力欄と同じ見た目のフォーカスの輪として従来どおり出る。
- 文言クリックでの切り替えは、テストで固定する（`label` をクリックして、フォームの `enabled` が切り替わる）。

## 範囲外（別カード候補）

- 同じ原因（グローバルの `input` の `width: 100%` がチェックボックスに当たる）は、他の画面のチェックボックスにもありうる。`git grep -n 'type="checkbox"' -- frontend/src`（テストを除く）で、繰り返し画面以外に次がある。カードの対象は繰り返し画面なので、ここでは測定も変更もしない。別カードの候補とする（各画面で、親の flex・個別の CSS の有無を測ってから判断する）。
  - `board.html:31`、`list-filter-bar.html:21`（#253 で `list-filter-bar.css` のラベルの余白を直した一覧のフィルタ部）、`header-menu.component.html:66`、`item-detail.html`（390・720・738・977 行の 4 件）、`project-ai-chat.html:231`、`settings.html:265`、`sprint-detail.html:159`、`description-rich-text.ts:153`（説明のチェックリストの描画）
- 「有効」のチェックボックスの色（`accent-color`）や、他のフォーム項目の余白は変えない。

## テスト

- `recurring.spec.ts`: 編集フォームを開き、「有効」の `label` をクリックすると `form.controls.enabled.value` が切り替わり、`label.checkbox-row` が `input[type=checkbox]` を内包している（1 件）。jsdom ではレイアウトが計算されないため、見た目は契約チェックで固定する。
- `scripts/check-dialog-modal-open-css.mjs`: `recurring.css` の `.checkbox-row input` が `flex: none`・`width: auto`・`margin: 0`、`.checkbox-row` が `white-space: nowrap` と `margin-top: 0.35rem`（変えないと決めた行の上の余白。削除すると上余白がグローバルの 23px に戻る）であることを、`ruleDeclares`（完全一致のセレクタ、後勝ち）で固定する（#254 と同じ形）。`recurring.css` には既に `@media (min-width: 720px)` があり、`ruleDeclares` は `@media` の内側の規則も拾うため、規則が `@media` の中へ移っても緑になる（偽の緑）。これを防ぐため、`css-contract.mjs` に `withoutAtRuleBlocks`（トップレベルの `@media` などのブロックを丸ごと除き、`@import …;` のような文の at-rule と最上位の規則を残す純粋関数。文の先頭の `@` だけを at-rule とみなし、文字列の中の `{`・`}`・`;`・`@` と、`@import url(…)` のような at-rule の先頭部分の `url()` の中は読み飛ばす。閉じていないブロックはそれ以降を捨てる。単体テストを 7 件足す）を足し、`recurring.css` の契約にだけ使う（既存の契約の挙動は変えない）。契約チェックは CSS のテキスト検査で、別のセレクタ（例: `.recurring-form input { width: 100% }`）による後勝ちの上書きは保証しない。その場合は、実装後の実ファイルでの測定（検証ページ）が唯一の検出手段で、実装時に必須のゲートとして行い、結果を「修正後の測定」に記録する。
- 赤の確認: 契約は、実装前に追加すると赤になる（`recurring.css` に規則が無い）。実装後は、各宣言の削除・書き換え、同じセレクタでの後ろの上書き、規則の削除、コメントアウトの変異で赤になる。`recurring.spec.ts` のテストは、`input` を `label` の外へ出す、`label` の `class` を外す、の変異で赤になる。

## 影響範囲

- 繰り返し画面の編集フォームの「有効」の行のみ（`.checkbox-row` は、`git grep -n checkbox-row -- frontend/src` で確認したとおり、`recurring.html` と `recurring.css` だけに出てくる）。API・ほかの画面は変えない。
