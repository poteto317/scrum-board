# カード #334 プロジェクト選択に Todo 数を表示する（プラン）

設計: `docs/superpowers/specs/2026-12-17-card334-project-todo-counts-design.md`

## Task 0: 設計とプランのレビュー

- [ ] 設計 2 周、プラン 2 周

## Task 1: 純粋関数（テスト先行）

- [ ] `frontend/src/app/project-status-dots.spec.ts` に `projectTodoCount` のケースを足す: `Todo` 列が無ければ 0、`Todo` 列のアイテムだけを数える（Doing・Review・Done は数えない）、アイテムが 0 件なら 0。
- [ ] `project-status-dots.ts` に `projectTodoCount(columns, items): number` を足す（`projectStatusDots` の列名の解決を共有する。null は返さない）。
- [ ] `projectStatusAriaLabel` に省略可能な第 3 引数 `todoCount?: number` を足し、渡されたときだけ（0 も）`, Todo N 件` を足す。既存の 2 引数の呼び出しとテストは変えない。

## Task 2: プロジェクト選択への配線（テスト先行）

- [ ] `project-switcher.spec.ts` に、キャッシュ済みのプロジェクトにバッジが出る（件数）、未取得にはバッジが無い、0 件は `0` が出る、`aria-label` に件数が入る、を足す。
- [ ] `project-switcher.ts` に `todoCountById`（`projectBoardCache.revision()` に依存する computed。スナップショットのあるプロジェクトだけを入れた `Map<number, number>`）と `optionTodoCount(project): number | undefined` を足す。`optionAriaLabel` に件数を渡す。
- [ ] `project-switcher.html` のプロジェクト名の右に、map に値があるときだけ `<span class="project-todo-count" aria-hidden="true">` を足し、`project-switcher.css` でバッジの見た目を足す（既存の変数を使う）。

## Task 3: 検証

- [ ] `npm test -- --watch=false`、`npm run build`。
- [ ] 実ブラウザ（0・1 桁・3 桁の件数、ハイライト時のコントラスト、ボードを開く前のアクティブ項目のバッジなしも）（`ng serve` と使い捨て API）で、リストを開くとバッジが出ることを確かめる（可能な範囲で。できなければ記録）。
- [ ] `docs/verification.md` に、プロジェクト選択の Todo 数の項目を足す。
- [ ] `projectTodoCount` の変異（`Todo` 以外も数える、`Todo` 列が無いときに 0 以外を返す）でテストが落ちることを確かめる。
