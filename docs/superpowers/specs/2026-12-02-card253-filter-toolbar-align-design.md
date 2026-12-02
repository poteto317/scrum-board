# カード #253 絞り込みツールバーの縦中央揃え 設計

## 背景

#242（`2026-12-01-card242-filter-bar-align-design.md`）で、バー内のコントロールの高さ（`min-height`）と `inline-flex` + `align-items: center` を揃えた。その後も縦中央がずれて見える原因が残っていた、というのが本カードで、#242 では `label` の高さしか見ておらず、グローバル規則由来のマージンが見落とされていた。

一覧の絞り込みツールバー（`app-list-filter-bar`）で、「ラベル管理」「クリア」ボタンが検索欄・状態チェックボックスより上寄りに見える。

実測（本番ボード、幅 1470px）:

- `.list-filter-query`（`<label>`）: 上マージン 23px・下 10px。入力欄の中心は y=249。
- `.list-filter-status`（`<label>`）が並ぶ `.list-filter-statuses`: 高さ 52px（各ラベルのマージン 23px + 10px を含む）。
- ボタン群の中心は y=242.5 で、検索欄・チェックボックスの中心（249）より約 6.5px 上。

原因はグローバルの `styles.css` の `label { margin: 23px 0 10px; }`（フォーム項目用）が、ツールバーの `<label>` にも掛かっていること。flex の `align-items: center` は各項目のマージンボックスを中央に揃えるため、マージンの非対称がそのままずれになる。

## 要件

1. 検索欄・状態チェックボックス・ラベル管理・クリアの縦方向の中心が一直線上に並ぶ。
2. 画面幅を狭くして折り返しても崩れない。折り返し後は「同じ行の要素どうし」の縦中心が揃えばよい（行間は既存の `gap: 10px 14px` のまま。折り返した別の行とは揃えない）。
3. 他画面の `label` のマージンは変えない（グローバル CSS は触らない）。

## 決めたこと

- `list-filter-bar.css` の `.list-filter-query` と `.list-filter-status` に `margin: 0` を指定してグローバル規則を打ち消す。ボタン側に `margin-top` を足してずらす方法は、原因（ラベル側のマージン）を残し、折り返し行ごとにずれが再発するため採らない。ボタンの位置を下へずらす方法（`margin-top` の追加など）は、折り返し時に崩れるため採らない。
- CSS 変更は jsdom で検証できないため、既存の契約チェック `frontend/scripts/check-dialog-modal-open-css.mjs`（`npm test` に含まれる）に、上記ルールの四辺の margin が最終的に 0 であることを確認する検査を足して固定する。検査の判定は純粋関数 `marginIsResetByRule`（`frontend/scripts/css-contract.mjs`、単体テスト `css-contract.test.mjs`、`npm test` に含む）に分け、`margin` の 1〜4 値、`margin-*` の個別指定、`!important`、単位付きの 0、セレクタの空白差を扱う。
- 状態: 実装済み（`list-filter-bar.css` の `.list-filter-query, .list-filter-status { margin: 0; }` と契約チェックの追加）。
- 実ページでの確認（本番ページで、実装と同じ指定を `.list-filter-query` と `.list-filter-status` に一時適用して計測）:
  - 幅 1470px（1 行）: 検索欄の入力・状態チェックボックス（`.list-filter-status` と `.list-filter-statuses`）・「ラベル管理」・「クリア」の縦中心が、修正前は 242.5 と 249 に割れていたのが、すべて 226.8 に一致。
  - バックログ画面（同じ `app-list-filter-bar` を使う）幅 1470px: 修正前は検索欄・チェックボックスが 319.9、ボタンが 313.4 で割れていたのが、チェックボックス本体（`input[type=checkbox]`）を含めすべて 297.6 に一致。
  - ボード画面でツールバー幅を 360px に制限（3 行に折り返し）: 各行とも中心が揃う（検索欄 226、状態 262.5、ラベル管理 299.8 / クリア 299.7）。

## テスト

- 契約チェックはコメント（`/* … */`）を取り除いたソースに対して検査する（コメントアウトされた宣言で緑にならない）。
- 契約チェックに `.list-filter-query, .list-filter-status` ルールの検査を追加する。このルールを消す、四辺のどれかが 0 以外で終わる、後ろの宣言で別の値に戻す、セレクタをずらす、コメントアウトする、のいずれでも失敗する。テキスト検査なので別ファイルの後勝ちのカスケードは保証せず、実測で補う（修正前の CSS で赤→修正後に緑を確認済み）。
- 既存の `list-filter-bar.spec.ts` などユニットテストは変更しない（振る舞いは変わらない）。

## 範囲の確認

- バーを使う画面はボードとバックログのみで、`list-filter-bar.css` はコンポーネント内に閉じている。`styles.css`・`board.css`・`backlog.css` に他の `label` マージン規則は無く、グローバル CSS は変更しない。
- 状態チェックボックスに掛かるグローバルの `input { width: 100%; padding: 12px; … }` は、上記の実測（チェックボックス本体の中心も一致）で影響が無いことを確認しており、打ち消さない。

- 検査スクリプト `check-dialog-modal-open-css.mjs` は名前が dialog 起点のまま（#225 から複数の CSS 契約を持つ既存の構成）で、今回も改名せず検査を足すだけにした。改名は参照（`npm test`・`test:css-contract`）を巻き込むため別カードとする。
