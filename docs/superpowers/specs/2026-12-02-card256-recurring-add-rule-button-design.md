# カード #256 繰り返し画面「ルールを追加」ボタンのスタイル 設計

## 背景

繰り返し画面（`/recurring`）の見出し右の「ルールを追加」ボタンが、ほかの画面の追加ボタン（バックログの「アイテムを追加」など）と違い、スタイルが当たっていない見た目になっている。

## 原因

`frontend/src/app/recurring.html` の「ルールを追加」ボタンに `class` が無い。アプリのボタンの見た目は、`styles.css` の `.primary`・`.secondary`・`.danger-button` というクラスが与えるもので、`button` 要素への素のセレクタには見た目（背景・枠・角丸・余白）が無い。そのため、このボタンだけがブラウザ既定のボタンになる。

本番（Cloud Run のデプロイ済みビルド）を Chrome 158、表示幅 1470px で測定した値（`getComputedStyle`、2026-12-02）:

- 「ルールを追加」: 背景 `rgb(239, 239, 239)`、枠 `2px outset rgb(0, 0, 0)`、角丸 0、余白 `1px 6px`、高さ 27px
- 同じ画面の「編集」（`class="secondary"`）: 背景 `rgb(255, 254, 250)`、枠 `1px solid rgb(227, 231, 220)`、角丸 7px、余白 `10px 14px`、高さ 42px

ホバーは、`.primary:hover`（`styles.css`）が未クラスのボタンには当たらないため、他のボタンと揃わない。無効（`button:disabled`）とフォーカス（`button:focus-visible`）は素の `button` セレクタで既に当たっているので、差は出ない。

## 決めたこと

- `recurring.html` の「ルールを追加」ボタンに `class="primary"` を付ける。バックログの「アイテムを追加」ボタン（`backlog.html`）と同じ付け方。新しい CSS は足さない。
- 同じ画面で、同じフロー（「ルールを追加」を押すと開く編集フォーム）の「保存」ボタン（`type="submit"`）も、同じ原因でクラスが無い。「他のボタンと同じデザインに揃える」というカードの趣旨を、このフローの主要ボタンで満たすため、「保存」にも `class="primary"` を付ける（同じ 1 属性。バックログ・ボードの保存ボタンと同じ付け方）。
- 状態ごとの見た目は、共有のセレクタが当たる。ホバーは `.primary:hover`、無効は `button:disabled`（`opacity: 0.55`、`cursor: wait`）、フォーカスは `button:focus-visible`（アウトライン）。「ルールを追加」には `[disabled]` のバインディングがあり、処理中・編集フォームを開いている間・削除確認中・一覧の読み込み前は無効になる。
- 実測（本番ページの該当ボタンに `primary` を付けた状態を、付けない状態と比べた。Chrome 158、2026-12-02）:
  - 幅 1470px: 高さ 27px → 42px、幅 99px → 114px。上端は見出し行の上端（0）のままで、見出し行の高さ（112px）も変わらない。縦位置は変わらない（`recurring.css` の `.page-heading` は上揃え）。
  - 幅 360px（見出し行の親を 360px に絞って測定）: 付ける前は、ボタンが 49px × 69px に潰れて文字が折り返していた。付けたあとは、`white-space: nowrap` により 114px × 42px の 1 行になり、右端は見出し行の右端（0）に揃う。説明文が代わりに折り返す（63px → 84px の高さ）。ボタンは崩れない。
  - 無効にしたとき: `opacity: 0.55`、`cursor: wait`（どのボタンとも同じ）。
- 他の画面・ボタンへの影響は無い（`recurring.html` の 2 要素の `class` だけを変える）。
- テストは、クラスの付き方に加えて、`.primary` の規則そのもの（アクセント色の背景）と、狭幅の 1 行化が依存する共有グループの `white-space: nowrap` を契約チェックで固定する（下のテスト節）。

## 範囲外（別カード候補）

- 見出し行の余白・配置（`recurring.css`）は変えない（上の実測で、ずれが無いことを確認済み）。
- class の無い `<button` は、他の画面にも残っている（`item-templates.html`、`item-comments.html`、`item-detail.html` の一部、`settings.html`、`users.html`、`weekly-report.html`、`header-menu.component.html` のメニュー項目、`board.html`・`backlog.html` のコマンドのメニュー項目など。`frontend/src/app/*.html` で `class=` の無い `<button` を列挙して確認した。2026-12-02 時点で 27 件、うち繰り返し画面の 2 件（今回の対象）を除く 25 件が 10 ファイルにある）。同じ原因だが、カードの対象は繰り返し画面なので変えない。画面ごとの見た目の判断（メニュー項目は意図的に素のままの可能性がある）が要るため、別カードの候補とする。
- 削除確認の「削除する」ボタンなど、すでに `danger-button` や `secondary` が付いているボタンは変えない。

## テスト

- `recurring.spec.ts`: 一覧にルールがある状態で、ページ内の `button.primary` の文言が、ちょうど「ルールを追加」と「保存」の 2 つになる（1 件）。一覧のボタン（編集・有効化／無効化・削除）と編集フォームのキャンセルに誤って `primary` が付く波及も、同じテストで捕まえる。削除確認の「削除する」と、読み込み失敗時の「再読み込み」は、そのときだけ描画される別の状態で、このテストでは描画しない（誤付与は検出対象外。すでに `danger-button`・`secondary` が付いており、触らない）。
- `scripts/check-dialog-modal-open-css.mjs`: `#254` と同じく、`ruleDeclares`（完全一致のセレクタ、後勝ち）を使う関数検査として、`styles.css` の `.primary` の `background` が `var(--accent)` であること、共有グループ `.primary, .secondary, .danger-button` の `white-space` が `nowrap` であること（360px の 1 行化がこの規則に依存する）を固定する。正規表現を `styleChecks` に足す形はとらない（後ろの上書きを見逃すため）。
- 赤の確認: 2 つの `class="primary"` を外すとクラスのテストが赤になる。契約チェックは、`.primary` の背景の書き換え、後ろに `.primary { background: #000; }` を足す、`.primary` の規則を削除、規則をコメントアウト、共有グループの `nowrap` の削除、の各変異で赤になる。
- 見た目そのものの実測は、上の本番ページでの前後比較で済ませた。デプロイ後は `getComputedStyle` で背景が `var(--accent)`（`rgb(72, 107, 69)`）になることを確認できる。

## 影響範囲

- `/recurring` の「ルールを追加」ボタンと編集フォームの「保存」ボタンの見た目のみ。API・ほかの画面は変えない。
