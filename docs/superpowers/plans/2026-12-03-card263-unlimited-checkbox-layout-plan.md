# カード #263 「上限なし」のチェックボックスと文言のレイアウト 実装プラン

設計書: `docs/superpowers/specs/2026-12-03-card263-unlimited-checkbox-layout-design.md`

**Goal:** 設定画面の「上限なし」のチェックボックスと文言を 1 行に並べ、縦中心・左端をそろえ、折り返さないようにする（`settings.css` の 2 規則の追加）。

**気をつける知見:** L-1623（`scrollWidth` と `Range` で測る）、L-1624（テストは不変条件で、構造の変更に強く）、L-1625（検証用ページは実際の殻の幅で）、L-1626（足した宣言を 1 つずつ外して測る）、L-203（設計書・プラン・コメントの食い違い）、#254・#257・#262 の同種の修正。

## 実施状況

- Task 1〜5 実施済み。テストは実装前から緑（追加時は 1 件のテストで 36 件。SRP レビューで 3 件に分割して 38 件）、契約は実装前に 3 件が赤、CSS 追加後に緑。
- Task 4: 変異 11 件（ローカルレビューで `class` を外す変異を追加）（契約: nowrap 削除・width 削除・width 100%・margin 削除・margin 3px・`@media` へ移動が赤、`margin: 0px` とセレクタ・リストは緑のまま。HTML: `label`→`div` で `clicking the text checks the box and sets the unlimited draft`・`clicking the text again unchecks…`・`the unlimited checkbox starts unchecked and has exactly one label…` が赤、文言を `span` で包むと緑のまま）。すべて元に戻し `cmp` で確認。
- Task 5: 実ファイルで再測定（枠 600〜60px の 7 通り）。設計書の値と一致。追加行の prettier 確認は 3 ファイルとも重なる差分 0。

## Task 1: 文言クリックのテスト（既存の挙動を固定）

**Files:** `frontend/src/app/settings.spec.ts`（既存の `it('shows edit UI for admin and disables limit when unlimited'…)` の後に追加）

- [x] 次を追加する。HTML は変えないので、実装前も緑（既存の挙動を固定するテスト）。`label` を `div` に替える変異で赤になることを Task 4 で確かめる。

```ts
  describe('unlimited checkbox label', () => {
    const unlimitedCheckbox = (f: ReturnType<typeof setup>['f']) =>
      f.nativeElement.querySelector('.unlimited-label input[type="checkbox"]') as HTMLInputElement;

    const setupAdmin = () =>
      setup({
        isAdmin: true,
        getAICredits: vi.fn(() => of(credits({ limitTokens: 1000, remainingTokens: 900 }))),
      });

    it('the unlimited checkbox starts unchecked and has exactly one label with its text', () => {
      const { f } = setupAdmin();
      const checkbox = unlimitedCheckbox(f);
      // The CSS fix is bound to the .unlimited-label class, so the checkbox must be found through it.
      expect(checkbox).toBeTruthy();
      expect(checkbox.checked).toBe(false);
      expect(checkbox.labels?.length).toBe(1);
      expect(checkbox.labels![0].textContent?.trim()).toBe('上限なし');
    });

    it('clicking the text checks the box and sets the unlimited draft', () => {
      const { f } = setupAdmin();
      unlimitedCheckbox(f).labels![0].click();
      f.detectChanges();
      expect(unlimitedCheckbox(f).checked).toBe(true);
      expect(f.componentInstance.draftUnlimited()).toBe(true);
    });

    it('clicking the text again unchecks the box and clears the unlimited draft', () => {
      const { f } = setupAdmin();
      unlimitedCheckbox(f).labels![0].click();
      f.detectChanges();
      unlimitedCheckbox(f).labels![0].click();
      f.detectChanges();
      expect(unlimitedCheckbox(f).checked).toBe(false);
      expect(f.componentInstance.draftUnlimited()).toBe(false);
    });
  });
```

- [x] `cd frontend && node scripts/run-ng-test.mjs --no-watch --include src/app/settings.spec.ts` で緑を確認する。
- [x] 追加行だけの整形確認（Task 2・3 も同じ方法）: リポジトリは prettier 整形済みではない（既存の行に差分が出る）ので、追加ブロックの行範囲（`grep -n` で求める。`describe('unlimited checkbox label'` から閉じまで）と、`diff <(npx prettier <ファイル>) <ファイル>` のハンクの行範囲が重ならないことを確かめる（`|| true` を付け、重なる行が 0 件であることを合格条件にする）。重なれば、その行を prettier の出力に合わせる。

## Task 2: CSS の契約チェックを先に足す（赤を確認）

**Files:** `frontend/scripts/check-dialog-modal-open-css.mjs`

- [x] ファイル先頭のコメントに `settings.css .unlimited-label white-space/.unlimited-label input width/margin (#263)` を足す。#262 のループの後に、次を足す（`settingsCss` は #262 で定義済み）。

```js
// The checkbox's default margin must stay cancelled on the "上限なし" row: all four sides end at 0 (#263).
if (!marginIsResetByRule(settingsCss, '.unlimited-label input')) {
  console.error('settings.css missing contract: .unlimited-label input cancels the margin (#263)');
  failed = true;
}
// Pin the "上限なし" row: no wrap, and the checkbox keeps its natural width (#263).
for (const [selector, prop, value, card] of [
  ['.unlimited-label', 'white-space', 'nowrap', '#263'],
  ['.unlimited-label input', 'width', 'auto', '#263'],
]) {
  if (!ruleDeclares(settingsCss, selector, prop, value)) {
    console.error(`settings.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
```

- [x] 追加行だけの整形確認（Task 1 と同じ方法。2 本目の `console.error` が 100 桁を超えないことを含む）。
- [x] `node scripts/check-dialog-modal-open-css.mjs` を実行し、`settings.css missing contract:` が 3 件（`margin` 1 件、`white-space`・`width` の 2 件）出て赤になることを確認する。

## Task 3: CSS を直す（緑を確認）

**Files:** `frontend/src/app/settings.css`（HTML は変えない）

- [x] 既存の `.unlimited-label, .limit-label` の規則の後に、設計書の「決めたこと」の 2 規則を足す（単独のセレクタ。`flex: none` は付けない）:
  - `.unlimited-label` に `white-space: nowrap`（コメントは「列が狭くなったときの保証」だけ。効果が見えない詳しい理由は設計書に書く）
  - `.unlimited-label input` に `width: auto`・`margin: 0`（理由のコメント付き）
- [x] 追加行だけの整形確認（Task 1 と同じ方法。`settings.css` の追加行）と、`node scripts/check-dialog-modal-open-css.mjs` が緑になることを確認する。

## Task 4: 変異テスト

- [x] 変異の前に `frontend/src/app/settings.css`・`settings.html` を、スクラッチパッドの `bak263/` へ `cp` する。1 変異ごとに、「変異を入れる → 実行（CSS は `node scripts/check-dialog-modal-open-css.mjs`、HTML は Task 1 のテストのコマンド）→ バックアップから `cp` で戻す → `cmp` で一致を確認 → 契約を再実行して緑」を繰り返す。全部の後に `git status` と `git diff` で、Task 6 のコミット対象以外に差分が無いことを確かめる。

| 対象 | 変異 | 期待 |
| --- | --- | --- |
| CSS | `.unlimited-label` の `white-space: nowrap` を削除 | 契約が赤 |
| CSS | `.unlimited-label input` の `width: auto` を削除 | 契約が赤 |
| CSS | `.unlimited-label input` の `width: auto` を `width: 100%` に書き換え | 契約が赤 |
| CSS | `.unlimited-label input` の `margin: 0` を削除 | 契約が赤 |
| CSS | `.unlimited-label input` の `margin: 0` を `margin: 3px` に書き換え | 契約が赤 |
| CSS（緑のまま） | `margin: 0` を `margin: 0px` に | 契約は緑（`marginIsResetByRule`） |
| CSS | 2 つの規則を `@media (max-width: 375px)` の中へ移す | 契約が赤 |
| CSS（測定のみ） | `.limit-label input` の `min-width` を 0 にして、`white-space: nowrap` の有無を比べる | Task 5 で実施（契約ではなく測定で確かめる） |
| CSS（限界） | セレクタ・リスト（`.unlimited-label input, .foo { width: 100% }`）を後ろに足す | 契約は緑のまま（設計書の限界） |
| HTML | 「上限なし」の `label` を `div` に替える（チェックボックスに `label` が無くなる） | `clicking the text checks the box and sets the unlimited draft`・`clicking the text again unchecks…`・`the unlimited checkbox starts unchecked and has exactly one label…` が赤 |
| HTML | 「上限なし」の `label` から `class="unlimited-label"` を外す（CSS の修正が効かなくなる） | 3 件のテストが赤（チェックボックスを `.unlimited-label` から取るため） |
| HTML（緑のまま） | 文言を別の要素（`<span>`）で包む | テストは緑（要件を満たす構造の変更） |

## Task 5: 検証と手動検証

- [x] `cd frontend && npm test` と `npm run build` を通す。
- [x] 検証用ページ（スクラッチパッドの `harness263/`。リポジトリには入れない）で、ビルド済み `styles.css` と実際の `settings.css`（実装後のファイルそのもの）を読み込み、枠 600px・360px・320px・240px・140px・100px・60px を測る（`getBoundingClientRect`・`Range.getClientRects`・`scrollWidth` / `clientWidth`）。結果を設計書の「検証結果」（枠 600px・360px・320px・240px・140px・100px・60px の 7 通り）と照らし、食い違えば設計書の値を実測に直す。
- [x] 宣言を 1 つずつ外した測定（L-1626）: `.unlimited-label input` の `width: auto` と `margin: 0` を 1 つずつ外した CSS で同じ枠を測り、設計書の値（`width: auto` なし: チェックボックスの幅が 560px・320px・200px・160px に広がる、`margin: 0` なし: 左端が 24px）と照合する。`white-space: nowrap` は、`.limit-label input` の `min-width` を 0 にした条件で、ありは枠 30px まで 1 行、なしは枠 100px 以下で 2 行になることを測る。

## Task 6: コミット計画

1. `fix: 「上限なし」のチェックボックスと文言を 1 行に並べ、左端と縦中心を揃える（#263）` — `settings.css`、`settings.spec.ts`
2. `test: 「上限なし」の余白・幅・折り返しを CSS の契約で固定する（#263）` — `check-dialog-modal-open-css.mjs`（先頭の説明に #263 を足す際、#262 の古くなっていた説明も実態に合わせて直した。検査内容は変えていない。コミット本文に書く）
3. `docs: 「上限なし」のチェックボックスの設計書と実装プランを追加する（#263）` — 設計書、プラン

各コミットの末尾に `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>` を付ける。
