# カード #334 プロジェクト選択に Todo 数を表示する（プラン）

設計: `docs/superpowers/specs/2026-12-17-card334-project-todo-counts-design.md`

設計とプランのレビュー（各 2 周）は `.claude/dev-flow/review-log.md` に記録する。この一覧には含めない。

## Task 1: 純粋関数（テスト先行）

- [ ] `frontend/src/app/project-status-dots.spec.ts` に `projectTodoCount` のケースを足す: `Todo` 列が無ければ 0、`Todo` 列のアイテムだけを数える（Doing・Review・Done は数えない）、アイテムが 0 件なら 0。
- [ ] 同 spec に `projectStatusAriaLabel` の件数付きケースを足す: ドットなし + 件数 → `名前, Todo N 件`、`['todo']` + 件数 → `名前, Todo N 件`（重複しない）、`['doing']` + 件数 → `名前, Doing, Todo N 件`（`['doing']` + 0 件 → `名前, Doing, Todo 0 件` を個別に）、`['review']` + 件数 → `名前, Review, Todo N 件`、`['doing','review']` + 件数 → `名前, Doing と Review, Todo N 件`、0 件も同様、件数なしは従来どおり。
- [ ] `npm test -- --watch=false` で、実装前に新しいケースだけが失敗することを確認する（赤の確認）。
- [ ] `project-status-dots.ts` に `projectTodoCount(columns, items): number` を足す（`projectStatusDots` の列名の解決を共有する。null は返さない）。
- [ ] `projectStatusAriaLabel` に省略可能な第 3 引数 `todoCount?: number` を足す。件数の有無は `todoCount !== undefined` で判定する（0 は件数あり。`if (todoCount)` は不可）。早期 return（ドットなしなら `name`）は、件数が無いときだけ通す。`['todo']` + 件数は `名前, Todo N 件`。`['todo']` + 0 件は `projectStatusDots` からは出ないが、関数としては `名前, Todo 0 件` を返す。2 引数の呼び出しの結果は変えない。

## Task 2: プロジェクト選択への配線（テスト先行）

- [ ] `project-switcher.spec.ts` の既存の aria-label の期待値（`'次, Doing と Review'`、`'次, Doing'`、`'次, Review'`、`'次, Todo'`）を、次のとおり件数付きに更新する（スナップショットがあるプロジェクトには件数が付くため）: `'次, Doing と Review, Todo 0 件'`（434 行付近）、`'次, Doing, Todo 0 件'`（449・462 行付近）、`'次, Review, Todo 0 件'`（472 行付近）、`'次, Todo 1 件'`（498 行付近、列 1 のアイテム 1 件）。スナップショットが無い `メイン`（438 行付近）は変わらない。
- [ ] 同 spec に次を足す（既存の `putBoard(id, items, columns)` と `cacheItem` の書き方に合わせる）: キャッシュ済みのプロジェクトに `.project-todo-count` が出て件数が textContent に入る、0 件は `0`、`Todo` 列が無い（`Doing` だけの）スナップショットも `0` で aria-label が `Todo 0 件`、スナップショットが無い（アクティブでボード未訪問を含む）プロジェクトにはバッジが無い、メニューを開いたまま `putBoard` するとバッジが出る・値が変わる、バッジは `aria-hidden="true"`。
- [ ] 実装前に `npm test -- --watch=false` で新しいケースが失敗することを確認する（赤の確認）。
- [ ] `project-switcher.ts` に `todoCountById`（`projectBoardCache.revision()` に依存する computed。スナップショットのあるプロジェクトだけを入れた `Map<number, number>`）と `optionTodoCount(project): number | undefined` を足す。`optionAriaLabel` に件数を渡す。
- [ ] `project-switcher.html` のプロジェクト名の右に、map に値があるときだけ `<span class="project-todo-count" aria-hidden="true">` を足し、`project-switcher.css` でバッジの見た目を足す。`min-width`・`font-variant-numeric: tabular-nums`。色は `color: var(--ink)` と、`1px solid #c3cabb` の枠（`--line` はハイライト背景と同化するため直書き）・背景なしとする。`.is-highlighted` と hover の背景（`#eef1ea` の直書き）の上で読める。`.is-active` に背景は無いので、確認対象は `.is-highlighted` と hover。

## Task 3: 検証

- [ ] `npm test -- --watch=false` と `npm run build` が通る。
- [ ] 実ブラウザで確かめる（`npm start` のフロントエンドと、使い捨ての API。API が立てられなければ、その旨を記録して、単体テストと build だけを根拠にする）: (a) 0・1 桁・3 桁の件数の見え方（3 桁は、使い捨て API に 100 件超の Todo を作って確かめる。できなければ、スナップショットを差し替えて確認）、(b) ハイライト・選択中の文字のコントラスト（目視）、(c) `/backlog` へ直リンクで開くと、アクティブなプロジェクトだけバッジが出ない。
- [ ] `docs/verification.md` に `### プロジェクト選択の Todo 数` の節を足す: バッジ、0 件、スナップショット無しはバッジなし、アクティブなプロジェクトはボードを一度開くまでバッジなし（再現手順つき）、読み上げの文言。末尾のテスト件数（`npm test -- --watch=false` の件数）を実測値に直す。
- [ ] `projectTodoCount` の変異（`Todo` 以外も数える、`Todo` 列が無いときに 0 以外を返す）、`projectStatusAriaLabel` の変異（件数を付けない、`if (todoCount)` にして 0 を落とす、`['todo']` で重複させる）、テンプレートと computed の変異（`@if` の条件を外してバッジを常に出す、`aria-hidden` を外す、`todoCountById` から `revision()` の読み取りを外す）で、追加したテストが落ちることを確かめる。
