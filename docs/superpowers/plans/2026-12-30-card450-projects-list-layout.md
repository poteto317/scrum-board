# プロジェクト一覧のレイアウト崩れ修正 実装プラン（#450）

- 設計書: `docs/superpowers/specs/2026-12-30-card450-projects-list-layout-design.md`
- 対象チケット: https://scrum-board-ajs5phscdq-an.a.run.app/items/450?project=1
- 反映する知見: `L-792`, `L-1248`, `L-8109`

## タスク一覧

### Task 1: `frontend/src/app/projects.css` を 2 列 CSS Grid に変更
- `.project-row` を `display: grid; grid-template-columns: 1.5rem minmax(0, 1fr); column-gap: 0.75rem; row-gap: 0.5rem; align-items: start; padding: 0.75rem 0; border-bottom: 1px solid var(--line);` に変更する。
- `.drag-handle` に `grid-column: 1; grid-row: 1;` を追加する（既存のプロパティは維持）。
- `.project-main` に `grid-column: 2;` を追加し、`flex: 1 1 8rem;` を削除する（`min-width: 0`、`overflow-wrap: anywhere`、`display: flex`、`flex-wrap: wrap`、`gap: 0.5rem`、`align-items: baseline` は維持）。
- `.project-platform-labels` に `grid-column: 2;` を追加し、`flex: 1 1 100%;` を削除し、`padding: 0 0 0 calc(1.5rem + 0.75rem);` を `padding: 0;` に変更する（他のプロパティは維持）。
- `.project-actions` に `grid-column: 2; min-width: 0;` を追加する（他のプロパティは維持）。
- `.project-row > app-project-members` に `grid-column: 2; min-width: 0;` を追加する。
- グローバル CSS（`styles.css`）および共通ボタンクラス（`.secondary` 等）は変更しない（`L-792`, `L-1248`）。

### Task 2: `frontend/src/app/project-members.ts` の親レイアウト依存を削除
- `ProjectMembers` コンポーネントの `styles` 内の `:host` から `flex: 1 1 100%;` と `padding-left: calc(1.5rem + 0.75rem);`（およびそのコメント）を削除する（`L-8109`）。
- `display: grid; gap: 0.5rem; font-size: 0.85rem;` は維持する。

### Task 3: `frontend/src/app/projects.spec.ts` に CSS 契約テストを追加
- `setup({ listProjectMembers: vi.fn(() => of({ members: [] })) })` で `app-project-members` を開けるようにし、`platforms` 付きプロジェクトを設定してテストする（デフォルトの `setup()` には `listProjectMembers` モックがないため）。
- `componentCss` を使い、以下のテストを追加する:
  - `.project-row` の `display` が `'grid'`、`grid-template-columns` が `'1.5rem minmax(0, 1fr)'`、`align-items` が `'start'` であること
  - `.drag-handle` の `grid-column` が `'1'`、`grid-row` が `'1'` であること
  - `.project-main` / `.project-platform-labels` / `.project-actions` / `.project-row > app-project-members` の `grid-column` が `'2'` であること
  - `.project-platform-labels` の `padding` および `padding-left` に `'calc('` を含まないこと
- `app-project-members` を開いた状態で、`app-project-members` 要素の `_nghost-*` 属性を取得し、`document.querySelectorAll('style')` の該当 `:host` ルールを取得したうえで、まず対象ルールが見つかり `display` が `'grid'` であることを確認し、その上で `padding-left` と `flex`（および `flex-basis` / `flex-grow` / `flex-shrink`）が空であることを検証する（セレクタ不一致による偽陽性を防ぐ）。

### Task 4: 検証
- `frontend/` で `npm test` と `npm run build` の両方を実行し、すべて成功することを確認する。
- `git diff` を確認し、設計書と対象外事項から逸脱していないことを確認する。
