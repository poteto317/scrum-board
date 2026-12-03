# カード #264 テンプレート管理画面の一覧行とボタン類のレイアウト 実装プラン

> 設計書: `docs/superpowers/specs/2026-12-03-card264-item-templates-row-layout-design.md`。作業はすべて `frontend/` で行う（`export PATH=$HOME/.nvm/versions/node/v24.15.0/bin:$PATH`）。リポジトリは prettier 整形済みではないので、整形の確認は追加した行だけを見る。

**目的:** テンプレート管理画面の「追加」を内容幅にし、行内のボタンの高さ・最小幅を揃え、長い名前を省略表示にし、無効の ↑・↓・編集・削除を見分けやすくする。HTML は `item-templates.html`、CSS は `item-templates.css` だけを変える（グローバルの CSS・他の画面は変えない）。

**気をつける知見:** L-1625（実際の殻の幅で測る）、L-1626（効果の無い宣言は付けない。1 つずつ外して測る。`button` の `transition` で背景色・文字色の読み取りが遅れる）、L-1627（テストは CSS が束縛するクラスから要素を取る）、L-203（設計書・プラン・コメントの食い違い）、L-1624（DOM の構造に頼らない）。

## ファイル構成

- 変更: `src/app/item-templates.html`（クラス・`title`・ボタンのまとまり）
- 変更: `src/app/item-templates.css`（規則の追加）
- 変更: `src/app/item-templates.spec.ts`（クラス束縛のテストを追加）
- 変更: `scripts/check-dialog-modal-open-css.mjs`（`item-templates.css` の契約を追加）
- 新規: 設計書とこのプラン（Task 7 の 3 つ目のコミットで追加。Task 6 で設計書の「検証結果」を、各 Task の完了時にプランの「実施状況」を更新した）

## Task 1: テスト（クラスの束縛と `keydown`。実装前は赤）

- [x] `src/app/item-templates.spec.ts` の末尾（最後の `});` の前）に、次の `describe` を足す。`ItemTemplatesPage` の既存の 2 件と同じ形のスタブを使う。

```ts
describe('item template list layout', () => {
  const templates = [
    { id: 3, projectId: 1, name: 'バグ', titleTemplate: '[バグ] ', descriptionTemplate: '', position: 0 },
    { id: 4, projectId: 1, name: '機能', titleTemplate: '[機能] ', descriptionTemplate: '', position: 1 },
  ];
  const render = async (isAdmin: boolean) => {
    TestBed.configureTestingModule({
      imports: [ItemTemplatesPage],
      providers: [
        provideRouter([]),
        {
          provide: AuthSession,
          useValue: { isAdmin: () => isAdmin, user: signal({ role: isAdmin ? 'admin' : 'member' }) },
        },
        {
          provide: Api,
          useValue: {
            listItemTemplates: vi.fn(() => of({ templates })),
            listProjects: () => of({ projects: [{ id: 1, name: 'P', position: 0 }] }),
            board: () => of({ columns: [], items: [], settings: { activeProjectId: 1 } }),
          },
        },
      ],
    });
    TestBed.inject(ProjectSession).activeId.set(1);
    const f = TestBed.createComponent(ItemTemplatesPage);
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    const root = f.nativeElement as HTMLElement;
    return {
      root,
      rows: Array.from(root.querySelectorAll<HTMLElement>('.item-template-manage-list li')),
    };
  };

  it('the add button uses the shared primary style and the content-width class', async () => {
    const { root } = await render(true);
    const add = root.querySelector('.item-template-add') as HTMLButtonElement;
    expect(add).toBeTruthy();
    expect(add.classList.contains('primary')).toBe(true);
    expect(add.textContent?.trim()).toBe('追加');
  });

  it('each row has a drag handle and four shared secondary buttons in the actions group', async () => {
    const { rows } = await render(true);
    expect(rows.length).toBe(2);
    for (const row of rows) {
      expect(row.querySelector('.drag-handle')).toBeTruthy();
      const buttons = Array.from(row.querySelectorAll<HTMLButtonElement>('.item-template-actions button'));
      expect(buttons.map((b) => b.textContent?.trim()).sort()).toEqual(['↑', '↓', '削除', '編集'].sort());
      expect(buttons.every((b) => b.classList.contains('secondary'))).toBe(true);
    }
  });

  it('the first row cannot move up and the last row cannot move down', async () => {
    const { rows } = await render(true);
    const move = (row: HTMLElement, label: '上へ' | '下へ') =>
      row.querySelector<HTMLButtonElement>(`.item-template-actions button[aria-label="${label}"]`)!;
    expect(move(rows[0], '上へ').disabled).toBe(true);
    expect(move(rows[0], '下へ').disabled).toBe(false);
    expect(move(rows[1], '上へ').disabled).toBe(false);
    expect(move(rows[1], '下へ').disabled).toBe(true);
  });

  it('the name is its own element with the full name as the title', async () => {
    const { rows } = await render(true);
    const names = rows.map((r) => r.querySelector<HTMLElement>('.item-template-name'));
    expect(names.map((n) => n?.textContent?.trim())).toEqual(['バグ', '機能']);
    expect(names.map((n) => n?.title)).toEqual(['バグ', '機能']);
  });

  it('the read-only list for non-admin uses the same name element and title', async () => {
    const { rows } = await render(false);
    const names = rows.map((r) => r.querySelector<HTMLElement>('.item-template-name'));
    expect(names.map((n) => n?.textContent?.trim())).toEqual(['バグ', '機能']);
    expect(names.map((n) => n?.title)).toEqual(['バグ', '機能']);
  });

  it('a held Enter on the move buttons is still prevented (onMoveKeydown stays bound)', async () => {
    const { rows } = await render(true);
    const held = (button: HTMLButtonElement) => {
      const event = new KeyboardEvent('keydown', {
        key: 'Enter',
        repeat: true,
        bubbles: true,
        cancelable: true,
      });
      button.dispatchEvent(event);
      return event.defaultPrevented;
    };
    const up = rows[1].querySelector<HTMLButtonElement>('.item-template-actions button[aria-label="上へ"]')!;
    const down = rows[0].querySelector<HTMLButtonElement>('.item-template-actions button[aria-label="下へ"]')!;
    expect(held(up)).toBe(true);
    expect(held(down)).toBe(true);
  });
});
```

- [x] 追加行だけの整形確認: `describe('item template list layout'` から閉じまでの行範囲と、`diff <(npx prettier src/app/item-templates.spec.ts) src/app/item-templates.spec.ts` のハンクの行範囲が重ならないことを確かめる（重なれば、その行を prettier の出力に合わせる。`|| true` を付け、重なる行が 0 件であることを合格条件にする）。
- [x] `node scripts/run-ng-test.mjs --no-watch --include src/app/item-templates.spec.ts` を実行し、追加した 6 件がすべて赤になることを確認する（クラスや `.item-template-actions` がまだ無いため。既存の 2 件は緑のまま）。

## Task 2: 契約（先に赤にする）

- [x] `scripts/check-dialog-modal-open-css.mjs` の 15 行目付近（`settingsCss` の定義の下）に `const itemTemplatesCss = withoutAtRuleBlocks(readCss('src/app/item-templates.css'));` を足す。
- [x] 「上限なし」の契約ブロック（`#263`）の直後（`const switcherBlock` の前）に次を足す。

```js
// Pin the item-templates page's list layout (#264): the add button keeps its content width, the name is cut with an ellipsis
// instead of widening the row, the row's buttons share one height and minimum width, and a disabled secondary button stays readable.
for (const [selector, prop, value] of [
  ['.item-template-manage-list', 'grid-template-columns', 'minmax(0, 1fr)'],
  ['.item-template-add', 'justify-self', 'start'],
  ['.item-template-name', 'flex', '1 1 8rem'],
  ['.item-template-name', 'overflow', 'hidden'],
  ['.item-template-name', 'text-overflow', 'ellipsis'],
  ['.item-template-name', 'white-space', 'nowrap'],
  ['.item-template-name', 'text-align', 'left'],
  ['.item-template-actions', 'display', 'flex'],
  ['.item-template-actions', 'flex-wrap', 'wrap'],
  ['.item-template-actions button', 'height', '2.25rem'],
  ['.item-template-actions button', 'min-width', '2.25rem'],
  ['.item-template-actions button', 'padding', '0 0.75rem'],
  ['.item-template-actions .secondary:disabled', 'opacity', '1'],
  ['.item-template-actions .secondary:disabled', 'border-color', 'transparent'],
  ['.item-template-actions .secondary:disabled', 'background', '#f1f3ec'],
  ['.item-template-actions .secondary:disabled', 'color', '#7d8774'],
  ['.drag-handle', 'height', '2.25rem'],
  ['.drag-handle', 'min-width', '2.25rem'],
  ['.drag-handle', 'border', '0'],
  ['.drag-handle', 'background', 'transparent'],
]) {
  if (!ruleDeclares(itemTemplatesCss, selector, prop, value)) {
    console.error(`item-templates.css missing contract: ${selector} { ${prop}: ${value} } (#264)`);
    failed = true;
  }
}
```

- [x] 先頭の説明コメント（2 行目）の末尾に `item-templates.css list layout (#264)` を足す（`(#263). */` の前）。
- [x] 追加行だけの整形確認（Task 1 と同じ方法）。
- [x] `node scripts/check-dialog-modal-open-css.mjs` を実行し、`item-templates.css missing contract:` が 20 件出ることを確認する（実装前は赤）。

## Task 3: HTML

- [x] `src/app/item-templates.html` を次のように変える。束縛（`(click)`・`(keydown)`・`[disabled]`）は 1 つも落とさない。
  - 「追加」: `class="primary item-template-add"` を足す。
  - 管理者の行（`@else` の中のドラッグハンドルの後）: `<span>{{ t.name }}</span>` を `<span class="item-template-name" [attr.title]="t.name">{{ t.name }}</span>` にし、↑・↓・編集・削除の 4 つのボタンを `<div class="item-template-actions">…</div>` で包み、それぞれ `class="secondary"` を足す。
  - 管理者でない人の一覧: `<li><span>{{ t.name }}</span></li>` を `<li><span class="item-template-name" [attr.title]="t.name">{{ t.name }}</span></li>` にする。
  - 編集中の行（`session.editingId() === t.id`）は変えない。
- [x] `git diff src/app/item-templates.html` で、`(click)`・`(keydown)`・`[disabled]` の束縛の数が変更前と同じであることを確かめる（`git diff` の `-` と `+` の行で、束縛を含む行を数える）。
- [x] 追加行だけの整形確認（Task 1 と同じ方法）。HTML は `div` で包むとインデントが変わるので、`npx prettier src/app/item-templates.html` の出力との差分のハンクが、追加・変更した行と重ならないことを確かめる（重なれば prettier の出力に合わせる）。
- [x] `node scripts/run-ng-test.mjs --no-watch --include src/app/item-templates.spec.ts` が緑になることを確認する。

## Task 4: CSS

- [x] `src/app/item-templates.css` に次を足す・変える。

```css
.item-template-add {
  /* 内容に合った幅にする。grid の子は既定で全幅に伸びる（#264） */
  justify-self: start;
}

.item-template-manage-list {
  /* 行の最小幅が名前の長さまで広がり、親からはみ出すのを防ぐ（#264） */
  grid-template-columns: minmax(0, 1fr);
}

.item-template-name {
  /* 長い名前は折り返さず、はみ出す分を … にする。基準の幅は 8rem で、狭い枠では縮む（#264） */
  flex: 1 1 8rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  /* 管理者でない人の一覧は .state-panel（中央寄せ）の中にあるので、名前を左寄せにする（#264） */
  text-align: left;
}

.item-template-actions {
  /* 狭いときは、ボタンのまとまりごと名前の下の行へ折り返す（#264） */
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.item-template-actions button {
  /* 行のボタンの高さと最小幅を揃える（#264） */
  height: 2.25rem;
  min-width: 2.25rem;
  padding: 0 0.75rem;
}

.item-template-actions .secondary:disabled {
  /* 押せないことが分かる見た目（文字の対比は設計書の「決めたこと」を参照）。カーソルは変えない（#264） */
  opacity: 1;
  border-color: transparent;
  background: #f1f3ec;
  color: #7d8774;
}

.drag-handle {
  /* ほかのボタンと高さと最小幅を揃え、枠と背景は付けない（#264） */
  height: 2.25rem;
  min-width: 2.25rem;
  border: 0;
  background: transparent;
  color: var(--muted);
}
```

既存の 2 つの規則は、次の統合後の形にする（`.drag-handle` の `cursor: grab` を残し、同じセレクタの規則を重ねて書かない）。`.item-template-manage-list` は既存の `list-style` から `gap` の後に `grid-template-columns: minmax(0, 1fr)` を足す。`.drag-handle` は `cursor: grab` の後に `height`・`min-width`・`border`・`background`・`color` の 5 宣言を足す（契約は `color` を除く 4 つ。`padding` は付けない: 測定で効果が無かった）。上のコードブロックのうち、この 2 つのセレクタは宣言だけを足す。新しい規則（`.item-template-add`・`.item-template-name`・`.item-template-actions`・`.item-template-actions button`・`.item-template-actions .secondary:disabled`）は、既存の `.item-template-manage-list li` の後に、上の順で置く。
- [x] 追加行だけの整形確認（Task 1 と同じ方法）と、`node scripts/check-dialog-modal-open-css.mjs` が緑になることの確認。

## Task 5: 変異テスト（契約とテスト。元に戻して確かめる）

- [x] 変異ごとの結果（赤・緑と、赤の件数）を、「実施状況」に表で残す。
- [x] 変異の前に、`src/app/item-templates.css` と `src/app/item-templates.html` を、スクラッチパッドの `bak264/` へ `cp` する。1 変異ごとに「変異を入れる → 実行（CSS は `node scripts/check-dialog-modal-open-css.mjs`、HTML は Task 1 のテストのコマンド）→ バックアップから `cp` で戻す → `cmp` で一致を確認 → 再実行して緑」を繰り返す。全部の後に `git status` と `git diff` で、Task 7 のコミット対象以外に差分が無いことを確かめる。

| 種類 | 変異 | 期待 |
| --- | --- | --- |
| CSS | 契約の対象の宣言（上の 20 件）を 1 つずつ削除 | 契約が赤（各 1 件） |
| CSS | 契約の対象の宣言（20 件）を 1 つずつ別の値に書き換え（例: `justify-self: center`、`white-space: normal`、`flex: 1 1 0`、`padding: 0 0.5rem`、`border: 1px solid`、`height: 2rem`、`background: #fffefa`、`grid-template-columns: 1fr`） | 契約が赤（各 1 件） |
| CSS | 契約の対象の 7 つの規則（`.item-template-manage-list`・`.item-template-add`・`.item-template-name`・`.item-template-actions`・`.item-template-actions button`・`.item-template-actions .secondary:disabled`・`.drag-handle` の契約の宣言）を、1 つずつ `@media (max-width: 375px) { … }` の中へ移す | 契約が赤（その規則の契約の宣言の件数ぶん） |
| CSS（限界） | セレクタ・リスト（`.item-template-name, .foo { white-space: normal }`）を後ろに足す | 緑のまま（既知の限界） |
| HTML | 「追加」から `primary` を外す、`item-template-add` を外す | テストが赤 |
| HTML | 行の 4 つのボタンから `secondary` を外す（1 つだけでも） | テストが赤 |
| HTML | 名前の `item-template-name` を外す、`[attr.title]` を外す（管理者・管理者でない人のそれぞれ） | テストが赤 |
| HTML | ボタンのまとまり `.item-template-actions` の `div` を外す | テストが赤 |
| HTML | 4 つのボタンを `.item-template-actions` の外（`div` の後ろ）へ出す | テストが赤（`.item-template-actions button` を取るテスト） |
| HTML | ↑ の `(keydown)` の束縛を外す、↓ の `(keydown)` の束縛を外す（それぞれ） | `keydown` のテストが赤 |
| HTML（緑のまま） | 名前の `span` を `div` に替える | 緑のまま（タグ名に頼らない） |

## Task 6: 検証と測定

- [x] `npm test` と `npm run build`（エラー 0 件）。
- [x] `git status --short` と `git diff --stat` の両方で、`styles.css`・他の画面の CSS・HTML に差分が無いことを確かめる（変更は `item-templates.*`・スペック・契約のスクリプト・docs だけ。docs は未追跡なので `git status` で見る）。
- [x] 検証用ページ（スクラッチパッドの `harness264/`。リポジトリには入れない）で、ビルド済み `styles.css` と実際の `item-templates.css`（実装後のファイルそのもの）を読み込む。DOM は実際の `item-templates.html` と同じ入れ子にする: 管理者側は `main.item-templates-page > .item-template-manage > ul.item-template-manage-list`（短い名前の 2 行、端の ↑・↓ が無効、長い名前の行）、読み取り専用側は `main.item-templates-page > .state-panel > ul.item-template-manage-list`（長い名前）。外側は、枠の幅を指定した要素に入れる。枠は 600px・440px・360px・240px・140px・112px・100px の 7 通りで、次を測る。
  - 「追加」の幅と高さ（内容幅 58px・高さ 42px）。
  - 行のボタンの高さ（36px で揃う）と幅（ハンドル 36px、↑・↓ 37px、編集・削除 54px）。縦中心の差（折り返さない枠 440px 以上で 0.5px 以内）。
  - 長い名前の行（管理者・読み取り専用の両方）で、名前の行数（1 行）、`li` の `scrollWidth` と `clientWidth`、各ボタンの右端と `li` の内側の右端（枠 112px 以上で収まる）。枠 100px で「編集」「削除」が最大 12px はみ出すこと（限界）。読み取り専用の行は、枠 600px・140px でも 1 行・`scrollWidth` が `clientWidth` 以下であること。
  - 折り返し: 枠 440px 未満でボタンのまとまりが名前の下の行へ移ること。まとまりの行数が、枠 240px で 2 行、140px で 3 行、112px で 4 行になること（行数は、まとまり内のボタンの上端の種類の数で数える）。読み取り専用の行の名前が左寄せ（名前の左端が行の内側の左端）であること。
  - 無効の ↑ の文字の対比（3.36:1）。端の無効と通信中の無効は同じ CSS（`.item-template-actions .secondary:disabled`）が効くので、通信中は測らない。
  - 宣言ごとの「外したときの変化」の表（`button` の `transition` を切ってから背景色・文字色を読む）。変化の無い宣言があれば削除する。
- [x] 測定結果を設計書の「検証結果」に記録する（上の項目ごとに、枠の幅と測った値、宣言ごとの表、限界）。設計書の値と食い違えば、設計書の値を実測に直す。
- [x] 検証用ページの DOM のクラス構成が、実際の `item-templates.html` と一致していることを確かめる（`.item-template-add`・`.item-template-name`・`.item-template-actions`・`.drag-handle`・`.secondary`・`.primary` の付く場所を、`grep` で `item-templates.html` と検証用ページの両方に対して比べる）。
- [x] 省略表示（`…`）は、見た目だけで測定値に出ないので、スクリーンショットで目視する。
- [x] 実機（スマートフォン）の目視は未確認として、PR と完了報告に書く。

## Task 7: コミット計画（責務ごとに 3 つ）

1. `fix: テンプレート管理の「追加」と一覧の行のボタンを揃え、長い名前を省略表示にする（#264）` — `item-templates.html`・`item-templates.css`・`item-templates.spec.ts`
2. `test: テンプレート管理の一覧のレイアウトを CSS の契約で固定する（#264）` — `scripts/check-dialog-modal-open-css.mjs`
3. `docs: テンプレート管理の一覧のレイアウトの設計書と実装プランを追加する（#264）` — 設計書とプラン

各コミットの末尾に `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`。

## 実施状況

- Task 1〜4（テスト・契約・HTML・CSS）: 完了。Task 1 で追加テスト 6 件が赤、Task 2 で契約が 21 件赤（`drag-handle` の `padding` を測定で不要と判断し、最終的に 20 件）を確認してから、HTML・CSS を実装して緑にした。`npm test`・`npm run build` の結果は Task 6 に記録。追加行は prettier の差分に当たらない（既存の未整形の行は触らない）。
- Task 5（変異テストの結果の表）: 設計書の「変異テストの結果」を正とする。CSS は 20 の宣言 × 削除・書き換えの 40 回すべて赤（各 1 件）、7 つの規則の `@media` への移動 7 回すべて赤、セレクタ・リストの上書きは緑（既知の限界）。HTML は 14 回すべて赤、名前の `span` → `div` は緑。すべて `bak264/` から元に戻して `cmp` で一致を確認した。
- Task 6（測定のまとめ・設計書の「検証結果」への記録・限界）: 設計書の「検証結果」を正とする。枠 600〜112px でボタンが行の内側に収まり、100px で「編集」「削除」が 12px はみ出す（既知の限界）。読み取り専用の名前は左寄せ。
- 未確認（実機の目視）: 実機（スマートフォン）の目視、AI ドックを開いた幅、本番との見た目の比較は未確認。
- Task 7（コミット）: `/commit-ja` で 3 コミット（実装 → 契約 → docs）に分ける。
