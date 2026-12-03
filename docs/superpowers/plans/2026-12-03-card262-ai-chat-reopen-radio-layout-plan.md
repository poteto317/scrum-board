# カード #262 AI チャットの「再表示時の初期画面」の選択肢のレイアウト 実装プラン

設計書: `docs/superpowers/specs/2026-12-03-card262-ai-chat-reopen-radio-layout-design.md`

目的: 設定画面の「AI チャット」節の「再表示時の初期画面」の 2 つのラジオボタンを、ラジオと文言が 1 行に並び、縦中心が揃い、左端が見出しに揃い、選択肢の間隔が等しい形にする。CSS だけの変更（HTML・文言・保存の仕組みは変えない）。

気をつける知見: L-1614（グローバルの `label`・`input` の打ち消し）、L-1623（レイアウトは要素自身の矩形でなく `scrollWidth` と `Range` で測る。指定を外した状態で測って確かめる）、L-1624（テストは DOM の構造でなく要件の不変条件を確かめる）、L-168（テスト名と検査を合わせる。前提を明示する）、L-203（設計書・プランを最終の実装に合わせる）、L-1618（契約チェックは `@media` の中へ移した規則で偽の緑にならないようにする）。

## 実施状況

Task 1〜5 は実施済み。

- Task 1: テスト 3 件（`clicking the text moves the selection to that option and back`、`clicking the text persists the chosen option`、`shows the text of each option as its label`）を追加（SRP レビューで 2 件から分割）。HTML は変えないので、実装前から緑（既存の挙動の固定）。
- Task 2: 契約（`marginIsResetByRule` の 2 件と、`ruleDeclares` の 10 件。SRP レビューで margin の方式を両方 `marginIsResetByRule` にそろえ、ローカルレビューで縦中心・左端・省略の宣言を足した）を先に足し、実装前は 12 件が赤であることを確認。
- Task 3: CSS を直し、契約が緑。
- Task 4: 変異を、Task 4 の表のとおり実施した。CSS は宣言の削除・値の書き換え・`@media` への移動・同じセレクタの後ろの上書きがすべて契約で赤。セレクタ・リストでの上書きと `margin: 0px`・longhand は緑のまま。HTML は 2 つ目の選択肢の `label` を `div` に替える変異で 3 件のテスト（`clicking the text moves…`・`clicking the text persists…`・`shows the text of each option…`）がすべて赤、文言の書き換えで文言のテストが赤、文言を別の要素で包む変異は緑のまま。最初の「input を label の外へ出す」変異は不備があったので捨て、`label` を `div` に替える形にした。SRP レビューの後と、ローカルレビューの後に、契約・HTML の変異を再実行し、すべて元に戻した（`cmp` で確認）。
- ローカルレビュー（第 1 周）の指摘: 設計書の「本文の幅 280px」は、実際の殻（サイドバー 220px）では成り立たない（320px の画面で本文 60px）。`nowrap` だけでは `fieldset` が 245px まで広がってはみ出すため、カードが認める「省略」に切り替えた（HTML に `<span>`、CSS に `min-width: 0`・省略表示）。縦中心・左端を守る宣言（`display: flex`・`align-items: center`・`.reopen-mode` の `padding: 0`）も契約に足した（契約は 2 + 10 件。第 2 周の指摘で、効果の無い `label` の `min-width: 0` は外した）。実ファイルでの再測定（幅 600〜100px）と、契約の宣言を 1 つずつ削る変異（すべて赤。契約の対象外の既存規則だけが緑）を実施した。
- Task 5: 実ファイルで検証用ページを再測定し、設計書の値と一致。`npm test`・`npm run build` は下の記録のとおり。

## Task 1: 文言クリックのテスト（行動で固定）

**Files:** `frontend/src/app/settings.spec.ts`（既存の `it('persists latest reopen mode when the latest radio is selected'…)` の後に追加）

- [ ] 次のテストを追加する（SRP レビューで、1 件のテストが持つ責務を分けて 3 件にした）。HTML は変えないので、このテストは実装前も緑（既存の挙動を固定するテスト）。2 つ目の選択肢の `label` を `div` に替える変異で赤になることを Task 4 で確かめる。

```ts
describe('reopen option labels', () => {
  const radio = (f: ReturnType<typeof setup>['f'], value: string) =>
    f.nativeElement.querySelector(
      `input[name="ai-chat-reopen-mode"][value="${value}"]`,
    ) as HTMLInputElement;

  it('clicking the text moves the selection to that option and back', () => {
    const { f } = setup();
    // Preconditions: the default option, "new", is selected, and each radio has exactly one label.
    expect(radio(f, 'new').checked).toBe(true);
    expect(radio(f, 'latest').checked).toBe(false);
    expect(radio(f, 'new').labels?.length).toBe(1);
    expect(radio(f, 'latest').labels?.length).toBe(1);

    radio(f, 'latest').labels![0].click();
    f.detectChanges();
    expect(radio(f, 'latest').checked).toBe(true);
    expect(radio(f, 'new').checked).toBe(false);

    radio(f, 'new').labels![0].click();
    f.detectChanges();
    expect(radio(f, 'new').checked).toBe(true);
    expect(radio(f, 'latest').checked).toBe(false);
  });

  it('clicking the text persists the chosen option', () => {
    const { f } = setup();
    radio(f, 'latest').labels![0].click();
    f.detectChanges();
    expect(localStorage.getItem(AI_CHAT_REOPEN_MODE_KEY)).toBe('latest');
    radio(f, 'new').labels![0].click();
    f.detectChanges();
    expect(localStorage.getItem(AI_CHAT_REOPEN_MODE_KEY)).toBe('new');
  });

  it('shows the text of each option as its label', () => {
    const { f } = setup();
    const radios = Array.from(
      f.nativeElement.querySelectorAll(
        'input[name="ai-chat-reopen-mode"]',
      ) as NodeListOf<HTMLInputElement>,
    );
    const texts = radios.map((r) =>
      (r.labels?.[0]?.textContent ?? '').replace(/\s+/g, ' ').trim(),
    );
    expect(texts).toEqual(['新しい会話', '前回の続き（いちばん新しい会話）']);
  });
});
```

- [ ] `cd frontend && node scripts/run-ng-test.mjs --no-watch --include src/app/settings.spec.ts` を実行し、緑を確認する。`npx prettier src/app/settings.spec.ts | diff src/app/settings.spec.ts - | grep -c "radio(\|labels\|reopen option labels\|clicking the text\|shows the text\|texts\|radios"` が 0 であること（追加した行に整形の差分が無い）を確認する。リポジトリは prettier 整形済みではなく、既存の行は差分が出るので、追加した識別子を含む行だけを見る。

## Task 2: CSS の契約チェックを先に足す（赤を確認）

**Files:** `frontend/scripts/check-dialog-modal-open-css.mjs`

- [ ] 先頭のコメントに `settings.css .reopen-mode label margin/nowrap and input flex/width/margin (#262)` を足す。
- [ ] `recurringCss` の近くに `const settingsCss = withoutAtRuleBlocks(readCss('src/app/settings.css'));` を足す。
- [ ] #261 のループの後に、次を足す。

```js
// The global `label { margin: 23px 0 10px }` and the radio's default margin must stay cancelled on the "再表示時の初期画面" options: all four sides end at 0 (#262).
for (const selector of ['.reopen-mode label', '.reopen-mode input']) {
  if (!marginIsResetByRule(settingsCss, selector)) {
    console.error(`settings.css missing contract: ${selector} cancels the margin (#262)`);
    failed = true;
  }
}
// Pin the "再表示時の初期画面" options' layout (#262): settings.css .reopen-mode padding/min-width, .reopen-mode label margin/display/align-items/nowrap, .reopen-mode input flex/width/margin, .reopen-mode-text min-width/overflow/ellipsis (one row, radio centred on the text, global `input { width: 100% }` cancelled, long text cut with an ellipsis instead of widening the row).
for (const [selector, prop, value, card] of [
  ['.reopen-mode label', 'display', 'flex', '#262'],
  ['.reopen-mode label', 'align-items', 'center', '#262'],
  ['.reopen-mode label', 'white-space', 'nowrap', '#262'],
  ['.reopen-mode', 'padding', '0', '#262'],
  ['.reopen-mode', 'min-width', '0', '#262'],
  ['.reopen-mode input', 'flex', 'none', '#262'],
  ['.reopen-mode input', 'width', 'auto', '#262'],
  ['.reopen-mode-text', 'min-width', '0', '#262'],
  ['.reopen-mode-text', 'overflow', 'hidden', '#262'],
  ['.reopen-mode-text', 'text-overflow', 'ellipsis', '#262'],
]) {
  if (!ruleDeclares(settingsCss, selector, prop, value)) {
    console.error(`settings.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
```

- [ ] `node scripts/check-dialog-modal-open-css.mjs` を実行し、`settings.css missing contract:` が出て赤になる（`marginIsResetByRule` の 2 件と宣言 10 件）ことを確認する（実装前）。

## Task 3: HTML と CSS を直す（緑を確認）

**Files:** `frontend/src/app/settings.html`、`frontend/src/app/settings.css`

- [ ] `settings.html` の 2 つの選択肢の文言を `<span class="reopen-mode-text">…</span>` で包む（ローカルレビューで、実際の殻の幅では `nowrap` だけでははみ出すと分かり、省略方式に切り替えた）。
- [ ] `settings.css` に、設計書の「決めたこと」の規則を足す: `.reopen-mode` に `min-width: 0`、`.reopen-mode label` に `margin: 0`・`white-space: nowrap`、`.reopen-mode input`（新規）に `flex: none`・`width: auto`・`margin: 0`、`.reopen-mode-text`（新規）に `min-width: 0`・`overflow: hidden`・`text-overflow: ellipsis`（理由のコメント付き）。
- [ ] `node scripts/check-dialog-modal-open-css.mjs` が緑になることを確認する。

## Task 4: 変異テスト

- [ ] 変異の前に、変異するファイル（`settings.css`・`settings.html`）をスクラッチパッドへ `cp` で退避する。次を 1 つずつ入れて、それぞれ赤になり、退避から戻したら緑になることを確認する（戻したあと `cmp` で一致を確認）。

| 群 | 変異 | 期待 |
| --- | --- | --- |
| CSS | 5 つの契約（label の margin の打ち消し、`white-space`、input の `flex`・`width`・`margin`）の宣言を 1 つずつ削る | 契約が赤 |
| CSS | 値を 1 つずつ書き換える（label の `margin: 1px`、`white-space: normal`、`flex: 1`、`width: 100%`、input の `margin: 3px`） | 契約が赤 |
| CSS（緑のまま） | label の `margin: 0` を `margin: 0px` や longhand 4 つ（`margin-top: 0` など）に替える | 契約は緑（`marginIsResetByRule` は 4 辺の最終値を見る） |
| CSS | `.reopen-mode input` の規則を `@media (max-width: 375px)` の中へ移す | 契約が赤 |
| CSS | 同じ宣言を後ろの別のルール（同じセレクタ）で上書きする | 契約が赤（最後の宣言を見る） |
| CSS（限界） | セレクタ・リストに含めた上書き（`.reopen-mode input, .foo { width: 100% }`）を後ろに足す | 契約は緑のまま（`ruleDeclares` は完全一致のセレクタだけを見る。#261 と同じ限界として設計書に記録。契約の拡張は別カード候補） |
| HTML | 2 つ目の選択肢の `label` を `div` に替える（ラジオに `label` が無くなる） | `clicking the text moves the selection to that option and back`（最初の前提「label が 1 つ」で落ちる）・`clicking the text persists the chosen option`・`shows the text of each option as its label` が赤 |
| HTML | 文言を書き換える（「新しい会話」→「新規」） | `shows the text of each option as its label` が赤 |
| CSS | 省略の宣言（`.reopen-mode-text` の `overflow`・`text-overflow`・`min-width`）、`.reopen-mode` の `min-width`、`display: flex`・`align-items: center`、`.reopen-mode` の `padding: 0` を 1 つずつ削る | 契約が赤（契約の対象外の既存規則（`fieldset` の `margin`・`display`、`legend` の `padding`）の削除だけは緑） |
| HTML（緑のまま） | 文言を包む `<span>` を別の要素にする | テストは緑（要件を満たす構造の変更） |

## Task 5: 検証と手動検証

- [ ] `cd frontend && npm test`（契約チェック・CSS 契約の単体・ng テスト）と `npm run build` を通す。
- [ ] 検証用ページ（リポジトリには入れない一時のページ。スクラッチパッドの `harness262/`）: `npm run build` のビルド済み `dist/frontend/browser/styles-*.css` と、実際の `src/app/settings.css`（実装後のファイルそのもの）を読み込み、設定画面の「AI チャット」節のマークアップ（`.settings-page` > `section.settings-section` > `fieldset.reopen-mode`）を置く。`python3 -m http.server` で配信し、Chrome で、枠の幅 600px・360px・285px・240px・140px・100px について、`getBoundingClientRect`（ラジオ・行・見出しの左端と縦中心、行の間隔）、`Range.getClientRects`（文言の行数・右端）、`scrollWidth` / `clientWidth`（`fieldset` と行）を測る。
- [ ] `.reopen-mode label` の `min-width: 0` を外した CSS でも同じ幅で測り、効果が無いこと（値が同じ）を確かめる（効果の無い宣言は付けない）。
- [ ] 結果を、測定日とともに設計書の「検証結果」に記録する。
- [ ] 完了条件 5（他のラジオボタンや設定画面の他の表示に影響しない）は、次で確かめる: `git grep -n 'class="reopen-mode"\|\.reopen-mode' -- frontend/src` が `settings.html` と `settings.css` だけであること、追加した規則がすべて `.reopen-mode` の中のセレクタで始まること、グローバルの `styles.css` を変えていないこと（`git diff --stat` に `styles.css` が無い）。

## Task 6: コミット計画

各コミットの本文の末尾に `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>` を付ける。

1. `fix: AI チャットの再表示時の初期画面の選択肢を 1 行に並べ、左端と間隔を揃える（#262）` — `settings.html`、`settings.css`、`settings.spec.ts`
2. `test: AI チャットの再表示時の初期画面の選択肢の余白・折り返し・幅を CSS の契約で固定する（#262）` — `check-dialog-modal-open-css.mjs`
3. `docs: AI チャットの再表示時の初期画面の設計書と実装プランを追加する（#262）` — 設計書・プラン
