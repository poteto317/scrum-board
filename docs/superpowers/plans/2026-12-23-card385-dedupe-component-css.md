# styles.css と同じ宣言のコピーの削除 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** パンくず・ページの見出し・`sr-only` の宣言のコピーを画面の CSS から削除し、定義を `styles.css` の 1 か所にする（見た目は変えない）。

**Architecture:** 先に `styles.css` の定義を CSS の契約で固定し、変更前のビルドの計算値を取ってから削除する。変更後のビルドの計算値と全要素で比べる。

**Tech Stack:** Angular 22 のコンポーネント CSS、Node 24（`http` と `WebSocket`）、手元の `chrome-headless-shell`。依存の追加とダウンロードはしない。

設計書: `docs/superpowers/specs/2026-12-23-card385-dedupe-component-css-design.md`（置き換える場所・触らない場所の一覧はこちらが正）。

## Global Constraints

- `styles.css`、`@media` の中の規則、値が違う宣言は変えない。
- テンプレートの変更は `class="visually-hidden"` から `class="sr-only"` への 4 か所だけ。
- `sr-only` のファイル入力の `border-*-color` を打ち消す行は足さない（設計書「変わること」の 2）。
- 比較のスクリプトと出力は `C=/private/tmp/claude-501/s/584194714422/scratchpad/c385` に置き、リポジトリに入れない。
- コマンドはリポジトリのルートから始まる形で書く。呼び出しごとに、最初に `set -e; C=/private/tmp/claude-501/s/584194714422/scratchpad/c385` を実行し、ビルドの前に出力先（`$C/after`、`$C/neg`）と前の `.json` を消す（失敗したときに古い結果を比べないため）。
- 動いているコンテナは使わない・止めない。終了するのは、自分で起動したプロセスだけ。
- Task 1・3・4 がそれぞれ 1 つのコミットの単位。Task 2 と 5 はリポジトリを変えない。コミットは別の手順で行う。
- 気をつける知見: L-296、L-795、L-1628、L-1618、L-309。

---

### Task 1: `styles.css` の定義を固定する契約を足す

**Files:**
- Modify: `frontend/scripts/check-dialog-modal-open-css.mjs`

**Interfaces:**
- Consumes: 同じファイルで import 済みの `ruleDeclares`・`withoutAtRuleBlocks` と、変数 `styles`・`failed`。
- Produces: 無し（検査だけ）。

- [ ] **Step 1: 検査を足す。** 末尾の `if (failed) process.exit(1);` の直前に次を入れる。

```js
// The pages dropped their own copies of these rules (#385), so these styles.css declarations are now their only source.
const unconditionalStyles = withoutAtRuleBlocks(styles);
for (const [selector, declarations] of [
  ['.breadcrumb', { color: 'var(--muted)', 'font-size': '12px', display: 'flex', gap: '12px' }],
  ['.breadcrumb a', { 'text-decoration': 'none', color: 'var(--muted)' }],
  ['.breadcrumb a:hover', { color: 'var(--ink)' }],
  ['.breadcrumb strong', { 'font-weight': '500', color: 'var(--ink)' }],
  ['.breadcrumb span', { color: '#c3c7c2' }],
  [
    '.page-heading',
    {
      display: 'flex',
      'align-items': 'flex-start',
      'justify-content': 'space-between',
      gap: '20px',
      margin: '37px 0 28px',
    },
  ],
  [
    '.eyebrow',
    {
      color: 'var(--accent)',
      'font-size': '10px',
      'font-weight': '750',
      'letter-spacing': '2.3px',
      'margin-bottom': '12px',
    },
  ],
  [
    'h1',
    {
      'font-size': '36px',
      'letter-spacing': '-1px',
      'line-height': '1.4',
      'font-weight': '650',
      margin: '0',
    },
  ],
  ['.heading-dot', { color: 'var(--accent)' }],
  ['.page-heading p', { 'font-size': '14px', color: 'var(--muted)', margin: '12px 0 0' }],
  [
    '.sr-only',
    {
      position: 'absolute',
      width: '1px',
      height: '1px',
      padding: '0',
      margin: '-1px',
      overflow: 'hidden',
      clip: 'rect(0, 0, 0, 0)',
      'white-space': 'nowrap',
      border: '0',
    },
  ],
]) {
  for (const [prop, value] of Object.entries(declarations)) {
    if (!ruleDeclares(unconditionalStyles, selector, prop, value)) {
      console.error(`styles.css missing contract: ${selector} { ${prop}: ${value} } (#385)`);
      failed = true;
    }
  }
}
```

- [ ] **Step 2: 先頭の説明のコメントに足す。** 末尾の `app.css header lists above the AI chat dock (#372).` を `app.css header lists above the AI chat dock (#372); styles.css breadcrumb, page heading and sr-only rules that the pages rely on (#385).` にする。
- [ ] **Step 3: 変える前の CSS で通ることを確かめる。** `cd frontend && npm run test:css-contract`。期待: `ok:` の 1 行で終了コード 0。
- [ ] **Step 4: 壊すと落ちることを確かめる。** `frontend/src/styles.css` を一時的に変えて同じコマンドを実行し、毎回元に戻す。
  - `.sr-only` の `clip: rect(0, 0, 0, 0);` を `clip: auto;` にする。期待: `styles.css missing contract: .sr-only { clip: rect(0, 0, 0, 0) } (#385)`、終了コード 1。
  - `.page-heading` の `margin: 37px 0 28px;` を `margin: 37px 0 27px;` にする。期待: `.page-heading { margin: 37px 0 28px }` の欠落で終了コード 1。
- [ ] **Step 5:** `git diff --stat` が契約のファイルだけであることを確かめる。

### Task 2: 比較の道具を用意し、「変更前」を取る

**Files:** リポジトリの中は無し。`$C` の `server.mjs`・`capture.mjs`・`diff.mjs`（作成済みで、プランを書く時点で動くことを確かめた）。

**Interfaces:**
- Produces: `$C/before/`（ビルド）と `$C/before.json`（計算値）。

スクリプトの要点（`$C` が消えていたら、この内容で作り直す）:

| ファイル | 内容 |
| --- | --- |
| `server.mjs` | `serve(dist, unknown)`。`dist/browser` を配信し（無いパスは `index.html`）、`/api` は固定の応答を返す。管理者のユーザー、プロジェクト 1 件、列 2 つ、アイテム、スプリント 1 件、各記録 2 件。応答が無い `/api` は 404 にして `unknown` に集める |
| `capture.mjs <dist> <out.json>` | `chrome-headless-shell`（1255）を 1 つ起動し、画面ごとに別のブラウザコンテキストで、同時に 4 つまで取る。14 画面（`backlog` は追加パネルを開いた状態も）× 幅 1280 / 375。DOM が 500ms 変わらなくなるまで待ち、`transition` と `animation` を切る。`body` 以下の全要素の計算値と位置、`.breadcrumb a` と `input[type=file].sr-only` の `:hover` / `:focus` / `:focus-visible` を保存する。画面ごとの対象の個数（`.breadcrumb` と `a` `strong` `span`、`.page-heading` とその中の `.eyebrow` `h1` `.heading-dot` `p`、`.sr-only, .visually-hidden`、ファイル入力）が期待と違えば終了コード 1 |
| `diff.mjs <a.json> <b.json>` | 要素を DOM の位置で対応させて比べる。ファイル入力のフォーカス中の `border-*-color` は「許す差」に数え、それ以外の差（要素の過不足を含む）があれば終了コード 1 |

- [ ] **Step 1: 変更前であることを確かめる。** リポジトリのルートで `git status --short -- frontend/src` が空（`frontend/` の中で実行すると、パスが合わずに常に空になる）。
- [ ] **Step 2: ビルドする。** `cd frontend && npm run build -- --output-path $C/before`。期待: 成功（`board.css`・`item-detail.css` の予算の警告は元からある）。
- [ ] **Step 3: 取得する。** `cd $C && node capture.mjs before before.json`（10 秒ほど）。期待: 28 行の一覧が出て終了コード 0。「未定義の /api」と個数の違いが出ない。
- [ ] **Step 4: 同じ版どうしで差が無いことを確かめる。** `node capture.mjs before before2.json && node diff.mjs before.json before2.json`。期待: `pages=28 許す差=0 それ以外の差=0`。

### Task 3: パンくずと見出しのコピーを削除する

**Files（`frontend/src/app`）:**
- Modify: `archive.css` `backlog.css` `board.css` `code-lines.css` `coverage.css` `perf.css` `roadmap.css` `sprint-detail.css` `sprints.css` `projects.css` `users.css` `recurring.css`

**Interfaces:**
- Consumes: Task 1 の契約、Task 2 の `$C/before.json`。
- Produces: 無し。

下の「規則」は、そのセレクタだけの `{ … }` を丸ごと（直後の空行も）削除する。`backlog.css` の `@media (max-width: 780px)` の中の `.page-heading` と `h1` は残す。「パンくず 5 規則」は `.breadcrumb`、`.breadcrumb a`、`.breadcrumb a:hover`、`.breadcrumb strong`、`.breadcrumb span`。

- [ ] **Step 1: `archive.css` と `backlog.css`。** パンくず 5 規則、`.page-heading`、`.eyebrow`、`h1`、`.heading-dot`、`.page-heading p`。`backlog.css` の `.backlog-list-filter` は残す。
- [ ] **Step 2: `board.css`。** `.breadcrumb`、`.breadcrumb strong`、`.breadcrumb span`。
- [ ] **Step 3: `code-lines.css` と `coverage.css`。** パンくず 5 規則、`.page-heading`。
- [ ] **Step 4: `perf.css`。** パンくず 5 規則、`.page-heading`、`.heading-dot`。`.eyebrow` は残す。
- [ ] **Step 5: `roadmap.css`・`sprint-detail.css`・`sprints.css`。** パンくず 5 規則、`.eyebrow`、`.page-heading h1`、`.heading-dot`、`.page-heading p` を削除し、`.page-heading` は次だけにする。`.eyebrow` と `.page-heading p` は必ず一緒に消す。

```css
.page-heading {
  margin: 1.5rem 0 1.25rem;
}
```

- [ ] **Step 6: `projects.css`・`users.css`・`recurring.css`。** `.page-heading` の `display: flex;`・`justify-content: space-between;`・`align-items: flex-start;` を消し、次にする。

```css
.page-heading {
  gap: 1rem;
  margin-bottom: 1rem;
}
```

- [ ] **Step 7: この時点の差が 0 であることを確かめる。** `cd frontend && npm run build -- --output-path $C/after && cd $C && node capture.mjs after after.json && node diff.mjs before.json after.json`。期待: `pages=28 許す差=0 それ以外の差=0`。差が出たら、出た要素とプロパティに当たる削除を戻して原因を調べる。
- [ ] **Step 8: この時点の差分を残す。** `git diff -- frontend/src/app > $C/task3.patch`。Task 4 が同じファイルを触るので、コミットを分けるときに使う。

### Task 4: `sr-only` と `visually-hidden` のコピーを削除する

**Files（`frontend/src/app`）:**
- Modify: `backlog.css` `project-ai-chat.css` `code-lines.css` `coverage.css` `perf.css` `code-lines.html` `coverage.html` `perf.html`

**Interfaces:**
- Consumes: `styles.css` の `.sr-only`（Task 1 の契約が固定する）。
- Produces: 無し。

- [ ] **Step 1:** `backlog.css` と `project-ai-chat.css` の `.sr-only` の規則を削除する。
- [ ] **Step 2:** `code-lines.css`・`coverage.css`・`perf.css` の `.visually-hidden` の規則を削除する。
- [ ] **Step 3:** HTML の `class="visually-hidden"` を `class="sr-only"` にする（`code-lines.html` 1、`coverage.html` 1、`perf.html` 2 か所）。
- [ ] **Step 4:** `rg visually-hidden frontend/src` を実行する。期待: 0 件（終了コード 1）。

### Task 5: 比較と全体の確認

**Files:** なし（確認だけ）

- [ ] **Step 1: 比較する。** `cd frontend && npm run build -- --output-path $C/after && cd $C && node capture.mjs after after.json && node diff.mjs before.json after.json`。期待: `pages=28 許す差=64 それ以外の差=0`。64 は、`backlog-add` と `ai-chat` のファイル入力 × 幅 2 つ × `:focus` と `:focus:focus-visible` × `border-*-color` の 8 プロパティで、値は `rgb(40, 53, 41) -> rgb(126, 155, 114)`。
- [ ] **Step 2: 比較が差を見つけることを確かめる。** `cp frontend/src/app/perf.css $C/perf.css.bak` で写しを取ってから、`perf.css` の `.eyebrow` の規則を一時的に消し、`cd frontend && npm run build -- --output-path $C/neg && cd $C && node capture.mjs neg neg.json && node diff.mjs after.json neg.json`。期待: `perf@…` の差が出て終了コード 1。写しから戻し（`git checkout` は Task 3・4 の削除も消すので使わない）、`cmp frontend/src/app/perf.css $C/perf.css.bak` が一致することと、`git diff` に `.eyebrow` の削除が無く、パンくずと `.visually-hidden` の削除が残っていることを確かめる。
- [ ] **Step 3: 全体。** `cd frontend && npm test -- --watch=false`（期待: 契約の `ok:`、テストファイル 194 件がすべて成功）と `npm run build`（期待: 成功。警告は元からある 2 件だけ）。
- [ ] **Step 4:** `git status --short` に、設計書・プラン・契約・CSS・HTML 以外が無いことを確かめる。
