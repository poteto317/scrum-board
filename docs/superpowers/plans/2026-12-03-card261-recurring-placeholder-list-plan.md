# カード #261 繰り返し画面の日付プレースホルダの説明を箇条書きにする 実装プラン

設計書: `docs/superpowers/specs/2026-12-03-card261-recurring-placeholder-list-design.md`

**作業ディレクトリ:** コマンドは、書いていなければ `frontend/` で実行する（`node scripts/…`、`npm …`、`npx prettier …`）。`git`・`docs/` は、リポジトリのルートから。

**Goal:** 繰り返し画面の編集ダイアログの、起票タイトルの下の日付プレースホルダの説明を、見出し＋4 項目の箇条書きにする。CSS は `.recurring-date-hint` の中に限る。

**気をつける知見:** L-616（テストのデータが近い誤りで同じ結果になる。項目ごとに文言を確かめ、変異を当てる）、L-199（置換は一致しなければ失敗する書き方にし、置換後に古い文言を grep して 0 件を確かめる）、L-723（prettier は自分が触ったファイルだけ。リポジトリ全体は未整形）。

## 実施状況

Task 1〜5 は実施済み（コミットは Task 6 で未実施）。

- Task 1: テスト 7 件（SRP レビューで 5 件から分割）を先に書き、5 件が赤（`has two .recurring-date-hint elements` と `keeps the description hint text` は緑のまま）であることを確認。
- Task 2: テンプレートを置換（`assert` 付き）。変更範囲は 129〜145 行だけ（`prettier` の形に合わせ、`<li>` は複数行にした）。`recurring.spec.ts` が 31 件緑。
- Task 3: 契約チェック（`margin`・`padding-inline-start`・`overflow-wrap` の 3 つ）を先に足し、CSS が無い状態で赤（終了コード 1）を確認してから `recurring.css` を書き、緑（終了コード 0）。
- Task 4: 変異 14 通り（構造 6、文言 3（「日曜日」、「ルールのタイムゾーン」、起票説明の下の説明の文言）、CSS 5（`margin`・`padding-inline-start` の消す・値を替える、`overflow-wrap` を消す）。うち「起票説明を箇条書きにする」は、最初の変異が `<p>` の中の `<ul>` でテンプレートのコンパイルエラーになり、意図したテストでは赤にならなかったので、`<div>` の中の `<ul>` の形に直して再実行）がすべて表の期待どおりに赤。すべて元に戻し（`cmp` で確認）。SRP レビューでテストを実装の詳細（タグ名・text node の直下）に寄りかからない形（`closest('p')`・`ul` を除いたクローンの本文・説明文の全文）に直したあと、構造と文言の変異を再実行して赤になるテスト名を確かめ、要件を満たす構造の変更（見出しを `<span>` で包む、hint の `<div>` を `<section>` にする）は緑のままであることも確認した。
- Task 5: `npm test`（ng テスト 1935 件）が緑、`npm run build` はエラー 0。検証用ページでの測定とスクリーンショットでの目視は、設計書の「検証結果」に記載。実機の端末は未確認。

## Task 1: テストを先に書く（赤を確認）

**Files:** `frontend/src/app/recurring.spec.ts`

- [ ] 既存の `shows weekStart and date placeholders in create editor hints` の直後に、次の `describe('date placeholder hint (#261)')` を足す。ダイアログを開く手順は既存のテストと同じ（「ルールを追加」をクリックして `detectChanges`）。

```ts
describe('date placeholder hint (#261)', () => {
  const squash = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
  const openCreate = () => {
    const { f } = setup({ listRecurringRules: vi.fn(() => of({ rules: [] })) });
    const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('ルールを追加'),
    ) as HTMLButtonElement;
    addBtn.click();
    f.detectChanges();
    const dialog = f.nativeElement.querySelector('dialog[open]') as HTMLElement | null;
    expect(dialog).not.toBeNull();
    const hints = dialog!.querySelectorAll('.recurring-date-hint');
    return { f, hints: [...hints] as HTMLElement[] };
  };

  it('has two .recurring-date-hint elements in the dialog', () => {
    const { f, hints } = openCreate();
    expect(hints).toHaveLength(2);
    f.destroy();
  });

  it('lists the four items in the title hint', () => {
    const { f, hints } = openCreate();
    expect([...hints[0].querySelectorAll('ul > li')].map((li) => squash(li.textContent))).toEqual(
      [
        '{{weekStart}}：その週の日曜日',
        '{{date}}：起票日',
        '例：週次レビュー {{weekStart}}',
        '未知の {{...}} はそのまま残ります',
      ],
    );
    f.destroy();
  });

  it('keeps the list inside the title hint and not inside a paragraph', () => {
    const { f, hints } = openCreate();
    expect(hints[0].querySelector('ul')).not.toBeNull();
    expect(hints[0].closest('p')).toBeNull();
    f.destroy();
  });

  it('shows the heading outside the list in the title hint', () => {
    const { f, hints } = openCreate();
    const withoutList = hints[0].cloneNode(true) as HTMLElement;
    withoutList.querySelector('ul')?.remove();
    expect(squash(withoutList.textContent)).toBe(
      '日付プレースホルダ（起票時にルールのタイムゾーンで展開）',
    );
    f.destroy();
  });

  it('wraps each placeholder and the example in <code>', () => {
    const { f, hints } = openCreate();
    const codes = [...hints[0].querySelectorAll('li')].map((li) =>
      [...li.querySelectorAll('code')].map((c) => squash(c.textContent)),
    );
    expect(codes).toEqual([
      ['{{weekStart}}'],
      ['{{date}}'],
      ['週次レビュー {{weekStart}}'],
      ['{{...}}'],
    ]);
    f.destroy();
  });

  it('does not keep the old sentence in the title hint', () => {
    const { f, hints } = openCreate();
    const text = squash(hints[0].textContent);
    expect(text).not.toContain('ルール TZ');
    expect(text).not.toContain('（その週の日曜）');
    f.destroy();
  });

  it('keeps the description hint text and has no list', () => {
    const { f, hints } = openCreate();
    const description = hints[1];
    expect(description.querySelector('ul')).toBeNull();
    expect(squash(description.textContent)).toBe(
      '説明でも {{weekStart}}・ {{date}} が使えます（run 時のみ・ルール TZ。未知の {{...}} はそのまま残ります）。',
    );
    f.destroy();
  });
});
```

- [ ] `node scripts/run-ng-test.mjs --no-watch --include src/app/recurring.spec.ts` を実行し、追加した 7 件のうち、`lists the four items`（`li` が無い）・`keeps the list inside the title hint and not inside a paragraph`（`ul` が無い）・`shows the heading outside the list`（見出しの文が違う）・`wraps each placeholder…`（`li` が無いので `code` の一覧が空になる。`<code>` は旧文面にも有る）・`does not keep the old sentence`（「ルール TZ」が残る）の 5 件が赤になり、`has two .recurring-date-hint elements` と `keeps the description hint text and has no list` は今も緑のままであることを確認する。

## Task 2: テンプレートを書き換える

**Files:** `frontend/src/app/recurring.html`

- [ ] 起票タイトルの下の `<p class="field-hint recurring-date-hint">…</p>`（`recurring.html` の 129〜135 行）を、次のものに置き換える。置換は、古い文字列が 1 回だけ一致することを確かめてから行う（一致しなければ失敗させる）。

```html
          <div class="field-hint recurring-date-hint">
            日付プレースホルダ（起票時にルールのタイムゾーンで展開）
            <ul>
              <li>
                <code>{{ '{{weekStart}}' }}</code>：その週の日曜日
              </li>
              <li>
                <code>{{ '{{date}}' }}</code>：起票日
              </li>
              <li>
                例：<code>週次レビュー {{ '{{weekStart}}' }}</code>
              </li>
              <li>
                未知の <code>{{ '{{...}}' }}</code> はそのまま残ります
              </li>
            </ul>
          </div>
```（`prettier` の出力に合わせた形。`<li>` は複数行に割られる）

- [ ] 「起票説明」の下の説明（`<p class="field-hint recurring-date-hint">説明でも …</p>`）は変えない。
- [ ] 置換は `assert s.count(old) == 1` を入れた Python の文字列置換で行い（一致しなければ失敗させる）、置換後に `git diff -U0 frontend/src/app/recurring.html` の変更範囲が、起票タイトルの下の説明の行（129〜145 行）だけであることを確かめる。
- [ ] 置換後、`grep -n "ルール TZ で展開\|（その週の日曜）" frontend/src/app/recurring.html` が 0 件であることを確かめる（「ルール TZ。未知の」は起票説明の下に残るので、検索の語に含めない）。
- [ ] Task 1 のテストを再実行して、すべて緑になることを確認する。

## Task 3: 契約チェックを先に足し（赤を確認）、CSS を書く

**Files:** `frontend/scripts/check-dialog-modal-open-css.mjs`、`frontend/src/app/recurring.css`

- [ ] `check-dialog-modal-open-css.mjs` の #260 のループ（`.recurring-main`）の直後に、次のループを足す。ヘッダのコメントにも #261 を足す。

```js
// Pin the date-placeholder list's spacing, indent and wrapping so the list neither collapses nor overflows on narrow screens (#261).
for (const [selector, prop, value, card] of [
  ['.recurring-date-hint ul', 'margin', '0.25rem 0 0', '#261'],
  ['.recurring-date-hint ul', 'padding-inline-start', '1.25rem', '#261'],
  ['.recurring-date-hint li', 'overflow-wrap', 'anywhere', '#261'],
]) {
  if (!ruleDeclares(recurringCss, selector, prop, value)) {
    console.error(`recurring.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
```

- [ ] CSS を書く前に `node scripts/check-dialog-modal-open-css.mjs` を実行し、3 つの指定が無いので終了コード 1（赤）になることを確認する。
- [ ] `recurring.css` の `.field-hint { … }` の直後に、次を追加する。

```css
.recurring-date-hint ul {
  margin: 0.25rem 0 0;
  padding-inline-start: 1.25rem;
}

.recurring-date-hint li {
  overflow-wrap: anywhere;
}
```

- [ ] もう一度 `node scripts/check-dialog-modal-open-css.mjs` を実行し、終了コード 0（緑）になることを確認する。

## Task 4: 変異テスト（設計書の 3 群）

前提と手順（L-175・L-261）:

- 変異の前に、`recurring.spec.ts` と契約チェックが全緑であることを確かめる（基準）。
- 変異は、`old` が 1 回だけ一致することを `assert` で確かめる Python スクリプトで入れ、実行後に必ず元のファイルへ戻す。戻したことは、変異前に取った退避コピーとの `cmp` で確かめる。
- 各変異について、赤になるテスト名（または契約の行）を下の表の期待と突き合わせる。生き残った変異は、「等価な変異」「テストデータの偏り」「観測手段が無い」「テスト不足」に分類してから扱う（理由を書かずに等価と決めない）。

| 群 | 変異 | 赤になる期待 |
| --- | --- | --- |
| 構造 | `li` の 2 件の本文を入れ替える | `lists the four items in the title hint`（本文の順）と `wraps each placeholder…`（`code` の並び） |
| 構造 | `li` を 1 件削る | `lists the four items in the title hint` と `wraps each placeholder…` |
| 構造 | `<ul>` を `<div>` に替える | `lists the four items in the title hint`（`ul > li` が空）・`keeps the list inside the title hint…`（`ul` が無い）・`shows the heading outside the list…` |
| 構造 | 見出しを `<ul>` の中へ入れる | `shows the heading outside the list in the title hint`（見出しの取得） |
| 構造 | `li` は残し、`<code>` を外す（文字だけ残す） | `wraps each placeholder and the example in <code>` |
| 構造 | 起票説明の下の説明を `<ul>` にする | `keeps the description hint text and has no list` |
| 文言 | 起票説明の下の説明の文言を変える（「説明でも」→「説明では」） | `keeps the description hint text and has no list` |
| 実装詳細（緑のまま） | 見出しを `<span>` で包む、hint の `<div>` を `<section>` にする | なし（要件を満たす構造の変更では壊れないこと） |
| 文言 | 「日曜日」を「日曜」に戻す | `lists the four items in the title hint` |
| 文言 | 「ルールのタイムゾーン」を「ルール TZ」に戻す | `shows the heading outside the list…`（見出し）と `does not keep the old sentence` |
| CSS | `margin: 0.25rem 0 0` の行を消す・値を替える | 契約チェック |
| CSS | `padding-inline-start` の行を消す・値を替える | 契約チェック |
| CSS | `overflow-wrap` の行を消す | 契約チェック |

## Task 5: 検証

- [ ] `npm test`（契約チェック・CSS 契約の単体・ng テスト）と `npm run build` が通る。
- [ ] 触ったファイルだけ整形を確かめる（L-723。リポジトリ全体は未整形なので `--write` はディレクトリ単位で実行しない）: `npx prettier --check src/app/recurring.spec.ts scripts/check-dialog-modal-open-css.mjs src/app/recurring.css`（`recurring.css` が既存の未整形なら、`npx prettier src/app/recurring.css | diff src/app/recurring.css -` の差分に、今回足した `.recurring-date-hint` の行が含まれないことを確かめる）。`recurring.html` は既存の未整形があるので、`npx prettier src/app/recurring.html | diff src/app/recurring.html -` で、差分に今回の 129〜145 行が含まれないことを確かめる。
- [ ] 検証用ページで 432px・240px を測る。手順:
  1. 作成先: リポジトリの外（セッションの scratchpad）に `verify261.html` を作る。リポジトリには入れない。
  2. 読込: `dist/**/styles-*.css`（`npm run build` の出力）と `src/app/recurring.css` を `<link>` で読み込み、`.modal`（`width`・`max-width` を測る幅に固定）> `form.recurring-form` > `fieldset` の中に、`recurring.html` の起票タイトルの下の説明をそのまま貼る。ファイルは `python3 -m http.server`（scratchpad で、`dist` と `src` を相対パスでたどれる位置から）で配り、Chrome で開く。
  3. 測定: 設計書の「テスト」の 4 項目（はみ出し・字下げ・折り返し（`li` の `scrollWidth <= clientWidth` と `Range` の右端）・点の目視）。点はスクリーンショットで確かめる。
  4. 後片付け: サーバーを止め、`verify261.html` を消す。結果を設計書の「検証結果」に追記する。
- [ ] 差分の確認: `git status --short` で、未追跡のファイルが設計書・プラン・テストだけで、検証用ページが残っていないこと、`git diff --stat` で、変更が `recurring.html`・`recurring.css`（`.recurring-date-hint` 配下）・契約チェック・テストだけで、`styles.css` と他の画面の CSS を触っていないことを確かめる。

## Task 6: コミット（`/commit-ja` が責務ごとに行う）

1. `feat: 繰り返し画面の日付プレースホルダの説明を箇条書きにする（#261）` — `recurring.html`・`recurring.css`・`recurring.spec.ts`
2. `test: 繰り返し画面の日付プレースホルダの説明の字下げと折り返しを CSS の契約で固定する（#261）` — `check-dialog-modal-open-css.mjs`
3. `docs: 繰り返し画面の日付プレースホルダの設計書と実装プランを追加する（#261）` — 設計書・プラン

PR の本文と完了報告には、「実機の端末（狭い画面）は確認できていない。検証用ページでの測定と CSS の契約で固定した」と書く（設計書の「範囲外」）。
