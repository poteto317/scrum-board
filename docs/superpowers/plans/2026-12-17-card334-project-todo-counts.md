# カード #334 プロジェクト選択に Todo 数を表示する（プラン）

設計: `docs/superpowers/specs/2026-12-17-card334-project-todo-counts-design.md`

設計とプランのレビュー（各 2 周）は `.claude/dev-flow/review-log.md` に記録する。この一覧には含めない。

## Task 1: 純粋関数（テスト先行）

- [ ] `frontend/src/app/project-status-dots.spec.ts` に `projectTodoCount` のケースを足す: `Todo` 列が無ければ 0、`Todo` 列のアイテムだけを数える（Doing・Review・Done は数えない）、アイテムが 0 件なら 0。
- [ ] 同 spec に `projectStatusAriaLabel` の件数付きケースを足す: ドットなし + 件数 → `名前, Todo N 件`、`['todo']` + 件数 → `名前, Todo N 件`（重複しない）、`['doing']` + 件数 → `名前, Doing, Todo N 件`、`['review']` + 件数、`['doing','review']` + 件数 → `名前, Doing と Review, Todo N 件`、0 件も同様、件数なしは従来どおり。
- [ ] `npm test -- --watch=false` で、実装前に新しいケースだけが失敗することを確認する（赤の確認）。
- [ ] `project-status-dots.ts` に `projectTodoCount(columns, items): number` を足す（`projectStatusDots` の列名の解決を共有する。null は返さない）。
- [ ] `projectStatusAriaLabel` に省略可能な第 3 引数 `todoCount?: number` を足す。早期 return（ドットなしなら `name`）より前に件数の有無を見て、上の組み合わせで文言を作る。2 引数の呼び出しの結果は変えない。

## Task 2: プロジェクト選択への配線（テスト先行）

- [ ] `project-switcher.spec.ts` の既存の aria-label の期待値（`'次, Doing と Review'`、`'次, Doing'`、`'次, Review'`、`'次, Todo'`）を、件数付きの新形式に更新する（スナップショットがあるプロジェクトには件数が付くため）。
- [ ] 同 spec に次を足す（既存の `putBoard(id, items, columns)` と `cacheItem` の書き方に合わせる）: キャッシュ済みのプロジェクトに `.project-todo-count` が出て件数が textContent に入る、0 件は `0`、`Todo` 列が無い（`Doing` だけの）スナップショットも `0` で aria-label が `Todo 0 件`、スナップショットが無い（アクティブでボード未訪問を含む）プロジェクトにはバッジが無い、メニューを開いたまま `putBoard` するとバッジが出る・値が変わる、バッジは `aria-hidden="true"`。
- [ ] 実装前に `npm test -- --watch=false` で新しいケースが失敗することを確認する（赤の確認）。
- [ ] `project-switcher.ts` に `todoCountById`（`projectBoardCache.revision()` に依存する computed。スナップショットのあるプロジェクトだけを入れた `Map<number, number>`）と `optionTodoCount(project): number | undefined` を足す。`optionAriaLabel` に件数を渡す。
- [ ] `project-switcher.html` のプロジェクト名の右に、map に値があるときだけ `<span class="project-todo-count" aria-hidden="true">` を足し、`project-switcher.css` でバッジの見た目を足す。`min-width`・`font-variant-numeric: tabular-nums`、ハイライト時（`.is-highlighted`、hover）と選択中（`.is-active`）の背景で文字が読める既存の色変数（`project-switcher.css` の同じ規則が使っているもの）を使う。

## Task 3: 検証

- [ ] `npm test -- --watch=false` と `npm run build` が通る。
- [ ] 実ブラウザで確かめる（`npm start` のフロントエンドと、使い捨ての API。API が立てられなければ、その旨を記録して、単体テストと build だけを根拠にする）: (a) 0・1 桁・3 桁の件数の見え方（3 桁は、使い捨て API に 100 件超の Todo を作って確かめる。できなければ、スナップショットを差し替えて確認）、(b) ハイライト・選択中の文字のコントラスト（目視）、(c) `/backlog` へ直リンクで開くと、アクティブなプロジェクトだけバッジが出ない。
- [ ] `docs/verification.md` に `### プロジェクト選択の Todo 数` の節を足す: バッジ、0 件、スナップショット無しはバッジなし、アクティブなプロジェクトはボードを一度開くまでバッジなし（再現手順つき）、読み上げの文言。末尾のテスト件数（`npm test -- --watch=false` の件数）を実測値に直す。
- [ ] `projectTodoCount` の変異（`Todo` 以外も数える、`Todo` 列が無いときに 0 以外を返す）、`projectStatusAriaLabel` の変異（件数を付けない、重複させる）で、追加したテストが落ちることを確かめる。
