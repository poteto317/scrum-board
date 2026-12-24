# styles.css と同じ宣言のコピーを画面の CSS から削除する 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/385?project=1

## 目的

パンくず・ページの見出し・`sr-only` は `frontend/src/styles.css` に定義がある。画面の CSS にある同じ宣言のコピーを消し、定義を 1 か所にする。

## 変えないこと

- 画面の見た目（要素の位置と大きさ、描かれる色・文字・余白。ホバーとフォーカスの表示を含む）。
- `styles.css` の宣言、テンプレートの構造と文言、`aria` の属性、テストが見ている class・id。
- `@media` の中の規則と、値が違う宣言。

## 変わること（決めたこと）

1. **`.visually-hidden` は消し、HTML を `sr-only` にする。** 宣言は 9 個すべて同じ。この class 名はテンプレート 4 か所と CSS 3 ファイルだけにあり、スペック・スクリプトは参照していない。当たる要素は `th` の中の `span` で、これに当たる他の規則は無い。
2. **`sr-only` のファイル入力は、フォーカス中の計算値の `border-*-color` だけが変わる。見た目は変わらないので、打ち消しの行は足さない。** 対象は `backlog.html`（追加パネルの添付）と `project-ai-chat.html`（画像の添付）の 2 つ。今は画面の CSS の `.sr-only[_ngcontent]`（詳細度 0,2,0）の `border: 0` が `input:focus`（0,1,1）に勝つが、消すと `styles.css` の `.sr-only`（0,1,0）は負け、`border-color: #7e9b72` になる。枠は `border-style: none`・幅 0 のままなので描かれない。`box-shadow` は今も当たっていて、`clip` で見えない。`add-item-panel.html` の同じ入力は、今も `styles.css` の定義だけで表示している。
3. **カードに無いコピーも消す。** `projects.css`・`users.css`・`recurring.css` の `.page-heading` は、`display: flex`・`justify-content: space-between`・`align-items: flex-start` の 3 行が同じ。3 行を消し、`gap` と `margin-bottom` を残す。
4. **`perf.css` の見出しは、`.page-heading` と `.heading-dot` も消す（カードと違う）。** `.page-heading` の `margin: 37px 0 28px` は共通の定義と同じ値。`.heading-dot` は `var(--accent, #2f6fed)` と予備の値が付くだけで、`--accent` は `:root` に常にあるので計算値は同じ。値が違うのは `.eyebrow` だけなので、それは残す。

## 宣言の比較

`styles.css` と画面の CSS を、同じセレクタどうしで宣言ごとに比べた。「同」は全宣言が同じ。

| セレクタ（`styles.css` の宣言） | ファイル | 比較 | 扱い |
| --- | --- | --- | --- |
| `.breadcrumb`（`color` `font-size` `display` `gap`） | archive, code-lines, coverage, perf, roadmap, sprint-detail, sprints | 同 | 消す |
| 同上 | backlog, board | `color` `font-size` は同じ。`display` `gap` は画面の側に無い | 消す |
| `.breadcrumb a` / `a:hover` | 上の 9 ファイルのうち board 以外 | 同 | 消す（board には元から無い） |
| `.breadcrumb strong` / `span` | 上の 9 ファイル | 同 | 消す |
| `.page-heading`（`display` `align-items` `justify-content` `gap: 20px` `margin: 37px 0 28px`） | archive, backlog, code-lines, coverage | 同 | 消す |
| 同上 | perf | `margin` は同じ。他は画面の側に無い | 消す |
| 同上 | roadmap, sprint-detail, sprints | `margin` だけ違う（`1.5rem 0 1.25rem`） | `margin` の 1 行だけ残す |
| 同上 | projects, users, recurring | `display` `align-items` `justify-content` は同じ。`gap` と `margin-bottom` は値が違う（`margin-bottom` は共通が `28px`、画面が `1rem`） | 同じ 3 行を消す |
| `.eyebrow`（5 宣言） | archive, backlog, roadmap, sprint-detail, sprints | 同 | 消す |
| 同上 | perf | 値が違う | 残す |
| `h1`（5 宣言） | archive, backlog | 同 | 消す |
| 同上（画面の側は `.page-heading h1`） | roadmap, sprint-detail, sprints | 同 | 消す |
| `.heading-dot`（`color`） | archive, backlog, perf, roadmap, sprint-detail, sprints | 同（perf は予備の値だけ違う） | 消す |
| `.page-heading p`（3 宣言） | archive, backlog, roadmap, sprint-detail, sprints | 同 | 消す |
| `.sr-only`（9 宣言） | backlog, project-ai-chat | 同 | 消す |
| `.sr-only`（画面の側は `.visually-hidden`） | code-lines, coverage, perf | 同 | 消して HTML を直す |

インラインの `styles`（`active-project-context.ts` などの `.ts`）に同じコピーは無い。

## 消したあとのカスケード

画面の CSS は属性セレクタが付いて詳細度が高く、`styles.css` より後に入る。消すと同じ要素に当たる `styles.css` の規則が効くので、要素ごとに確かめた。`styles.css` の `@media` は `:root` の変数と動きの抑制だけで、ダークテーマの定義はアプリのどの CSS にも無い。

| 要素 | 消したあとに当たる `styles.css` の規則 | 結果 |
| --- | --- | --- |
| `.breadcrumb`（backlog, board は `.page-topbar > ` の直下） | `.breadcrumb`、`.page-topbar > .breadcrumb` | backlog と board は今も `display: block` などが効き、`gap: 12px` も今すでに効いている。変わらない。他の画面は `.page-topbar` が無い |
| `.breadcrumb` の `a` `strong` `span` | `.breadcrumb a` `a:hover` `strong` `span`、`a`、`a:focus-visible` | `a { color: inherit }` はクラスを含む規則に負ける。`a:focus-visible` は `outline` だけで重ならない。変わらない |
| `div.page-heading` | `.page-heading` | 他に当たる規則は無い。roadmap などは残す `margin` が勝つ |
| `p.eyebrow`（`.page-heading` の中） | `.eyebrow`、`.page-heading p` | 今は画面の `.page-heading p`（0,3,1）が `.eyebrow` に勝ち、`font-size: 14px`・`--muted`・`margin: 12px 0 0` になっている。消したあとも共通の `.page-heading p`（0,1,1）が `.eyebrow`（0,1,0）に勝つので同じ。**2 つは必ず一緒に消す**（画面の `.eyebrow`（0,2,0）だけを残すと、そちらが勝って変わる） |
| `p.eyebrow`（perf） | `.page-heading p` | 残す画面の `.eyebrow`（0,2,0）が勝つ。変わらない |
| `h1` / `.heading-dot` / 説明の `p` | `h1` / `.heading-dot` / `.page-heading p` | 他に当たる規則は無い。`.sprint-status` は `p` の中の `span` で関係しない |
| `.sr-only` の `div` `p` `span` `legend` `label` | `.sr-only`、`label` | `label` の `margin` などは今と同じく `.sr-only` が勝つ。`label` の `display: flex` は今も効いている |
| `.sr-only` の `input[type=file]` | `.sr-only`、`input`、`input:focus` | 「変わること」の 2 以外は同じ（`width` `padding` は `.sr-only` が `input` に勝つ） |

画面の CSS の残りの規則への影響は無い。

- `backlog.css` の `@media (max-width: 780px)` の `.page-heading`（0,2,0）と `h1`（0,1,1）は、共通の `.page-heading`（0,1,0）と `h1`（0,0,1）に勝つので、狭い画面の値は変わらない。
- パンくずと見出しの中の要素を狙う別の規則は画面の CSS に無いので、消した規則の順序や詳細度に頼っていた上書きは無い。

## 新しい関数・ファイル

無し。`frontend/scripts/check-dialog-modal-open-css.mjs` に契約を足す（下の「テスト」）。

## 置き換える場所（`frontend/src/app`）

| ファイル | 削除するもの | 残すもの・HTML |
| --- | --- | --- |
| `archive.css` | `.breadcrumb` 系 5 規則、`.page-heading`、`.eyebrow`、`h1`、`.heading-dot`、`.page-heading p` | 無し |
| `backlog.css` | 上と同じ 10 規則、`.sr-only` | `.backlog-list-filter`、`@media` の中 |
| `board.css` | `.breadcrumb`、`.breadcrumb strong`、`.breadcrumb span` | 無し |
| `code-lines.css` | `.breadcrumb` 系、`.page-heading`、`.visually-hidden` | `code-lines.html` の `visually-hidden` 1 か所を `sr-only` に |
| `coverage.css` | 同上 | `coverage.html` の 1 か所 |
| `perf.css` | `.breadcrumb` 系、`.page-heading`、`.heading-dot`、`.visually-hidden` | `.eyebrow`。`perf.html` の 2 か所 |
| `roadmap.css` `sprint-detail.css` `sprints.css` | `.breadcrumb` 系、`.eyebrow`、`.page-heading h1`、`.heading-dot`、`.page-heading p`、`.page-heading` の 4 行 | `.page-heading { margin: 1.5rem 0 1.25rem; }` |
| `project-ai-chat.css` | `.sr-only` | 無し |
| `projects.css` `users.css` `recurring.css` | `.page-heading` の 3 行 | `gap` と `margin-bottom` |

## 触らない場所と理由

同じセレクタで一部の値がたまたま一致するが、画面ごとに別の見た目を作っている規則は対象にしない（L-309）。

- `.state-panel`（archive, backlog, perf, item-solution）、`.reorder-alert` 系（backlog）、`.spinner`（item-solution）、`.form-error`（item-comments）、`.form-actions`（weekly-report）、`input`（item-search）。
- `item-detail.css`・`item-solution.css` の `.eyebrow` と `h1`（詳細画面の独自の見出し）。
- `settings.css` の `.page-heading`（`margin-bottom` だけで、値が違う）。

## テスト

L-296: これらの宣言の結果を確かめるテストは無い（jsdom は画面をまたぐカスケードを確かめられない）。次の 2 つを、**CSS を変える前に用意して通す。**

### 1. CSS の契約

コピーを消すと、画面は `styles.css` の定義だけに頼る。`check-dialog-modal-open-css.mjs` に、`withoutAtRuleBlocks` を通した `styles.css` を `ruleDeclares` で調べる表を足し、「宣言の比較」の 1 列目の宣言を固定する。1 つを一時的に壊して失敗することを確かめる。今の契約（`.eyebrow`、`.page-topbar > .breadcrumb` など）は `styles.css` の側を読むので影響しない。画面の CSS を読む契約（recurring、project-ai-chat）は、消す規則を見ていない。`board.spec.ts` の `board.css` の確認も影響しない。

### 2. 変更の前後の計算値の比較

道具は手元にあるものだけを使う（追加もダウンロードもしない）。スクリプトと出力は `/private/tmp/claude-501/s/584194714422/scratchpad/c385/` に置き、リポジトリに入れない。

- ビルド: 変更の前と後で `npm run build -- --output-path <c385>/before`（`after`）。
- 配信: Node の `http` で静的ファイルと固定の `/api` の応答を返す小さなサーバー（前後で同じ応答。動いているコンテナは使わない）。表の行、追加パネル、AI チャットの入力欄など、対象の要素が描かれるデータを入れる。
- ブラウザ: `~/Library/Caches/ms-playwright/chromium_headless_shell-1255` の `chrome-headless-shell` を起動し、Node 24 の `WebSocket` で DevTools Protocol を話す。起動したプロセスだけを終了する。
- 画面: `/`、`/backlog`（追加パネルを開いた状態も）、`/archive`、`/code-lines`、`/coverage`、`/perf`、`/roadmap`、`/sprints`、`/sprints/1`、`/projects`、`/users`、`/recurring`、`/ai-chat`。
- 条件: 幅 1280px と 375px（`prefers-color-scheme` を見る CSS は無いので、ダークでは比べない）。`transition` と `animation` は切る（L-1628）。
- 比べるもの: ページの全要素の `getComputedStyle` の全プロパティと `getBoundingClientRect`。要素は DOM の位置で対応させる（class 名は比べない）。パンくずのリンクと 2 つのファイル入力は、`CSS.forcePseudoState` で `:hover`・`:focus`・`:focus-visible` にして同じように比べる。空振りを防ぐため、画面ごとに、対象の要素（パンくずの各部分、見出しの各部分、`sr-only` / `visually-hidden`）の期待する個数を決めて、変更の前後とも一致することを確かめる（`perf.html` の `visually-hidden` 2 か所は記録の一覧の表にある。比較の欄も描くため、応答の記録は 2 件にする）。
- 合格: 差は「変わること」の 2 の `border-*-color` だけ。
- 比較が働くことの確認: 同じ版どうしで差が 0、`perf.css` の `.eyebrow` を一時的に消した版で差が出る。

### 3. 全体

変更のあと、`rg visually-hidden frontend/src` が 0 件であることを確かめる。

`cd frontend && npm test -- --watch=false` と `npm run build`。

## 気をつける知見

- L-296（リファクタリングで検証が抜ける）: 上の順序で防ぐ。
- L-795（jsdom の `getComputedStyle` ではコンポーネントの CSS の確認が常に通る）: 実ブラウザで比べる。
- L-1628（`transition` の途中の値を読む）: 切ってから読む。
- L-1618（テキストの契約が `@media` の中を数える）: `withoutAtRuleBlocks` を通す。
- L-309（触らない判断は根拠ごと記録する）: 「触らない場所と理由」に書いた。

## 範囲外

- 値の違う見出しや状態の枠を、共通の定義や修飾クラスにまとめること。
- パンくず・見出しのコンポーネント化。
