# カード #438 実装プラン: プロジェクト選択で検索できるようにする

参照設計書: `docs/superpowers/specs/2026-12-27-card438-project-switcher-search-design.md`

## 反映する知見
- **L-035**: 絞り込み変更時にハイライトを同期更新し、`Enter` でも現在の `filteredProjects()` に含まれる ID だけを選択する。
- **L-040**: メニュー開閉・パネル切替時に `searchQuery` をリセットし、`afterNextRender` 内で `projectMenuOpen()` を確認してから検索入力欄にフォーカスする。
- **L-8460**: キーボード操作・空状態・既存テストを同時に整合させる。

## タスク一覧

### タスク 1: `project-select-display.ts` に `filterProjectsByQuery` を追加する
- ファイル: `frontend/src/app/project-select-display.ts`
- `filterProjectsByQuery(projects: readonly Project[], query: string): Project[]` を追加する。
- `const q = query.trim().toLowerCase();` が空なら `[...projects]`、非空なら `projects.filter((p) => p.name.toLowerCase().includes(q))` を返す。

### タスク 2: `project-switcher.ts` に検索状態・同期ハイライト・キーボード操作を追加する
- ファイル: `frontend/src/app/project-switcher.ts`
- `filterProjectsByQuery` を import する。
- `private readonly projectSearchInputRef = viewChild<ElementRef<HTMLInputElement>>('projectSearchInput');` と `readonly searchQuery = signal('');`、`readonly filteredProjects = computed(() => filterProjectsByQuery(this.displayProjects(), this.searchQuery()));` を追加する。
- constructor のハイライト同期 `effect` を更新する:
  - `displayProjects()` が空または `activeId == null` ならメニューを閉じる。
  - `searchQuery().trim() !== ''` のときは `filteredProjects()` が空なら `highlightedProjectId.set(null)`、非空で現ハイライト不在なら `filteredProjects()[0].id` に設定する。
  - `searchQuery().trim() === ''` のときは `resolveHighlightedProjectId(displayProjects(), activeId, current)` を使う。
- `onSearchInput(value: string)` を追加し、`searchQuery.set(value)` の直後に同期的に `filteredProjects()` からハイライトを更新する（空なら `null`、非空で現ハイライト不在なら `filtered[0].id`）。
- `onSearchKeydown(event: KeyboardEvent)` を追加する（`ArrowDown` / `ArrowUp` で `preventDefault()` して `filteredProjects()` 上を移動・`scrollIntoView`、`Enter` は `!event.isComposing && !event.repeat` かつ `filteredProjects()` 包含確認の上で選択、`Space` は通常の入力）。
- `onProjectListKeydown` も `filteredProjects()` を使い、`Enter` で包含確認する。
- `openProjectMenu()` で `searchQuery.set('')` とし、`fitDropdown()` の `afterNextRender` で `if (this.projectMenuOpen()) this.projectSearchInputRef()?.nativeElement.focus();` を行う。
- `closeProjectMenu()` と `openVisibilityPanel()` で `searchQuery.set('')` にリセットする。

### タスク 3: `project-switcher.html` と `project-switcher.css` を更新する
- `frontend/src/app/project-switcher.html`:
  - `.project-dropdown` 内の `ul.project-select-list` の直前に `.project-search-box` と `<input #projectSearchInput type="search" class="project-search-input" aria-label="プロジェクトを検索" placeholder="プロジェクトを検索…" autocomplete="off" [value]="searchQuery()" (input)="onSearchInput($any($event.target).value)" (keydown)="onSearchKeydown($event)" />` を追加する。
  - `@for (project of filteredProjects(); track project.id)` とし、`@empty` で `<li class="project-option-empty" role="status">該当するプロジェクトがありません</li>` を表示する。
- `frontend/src/app/project-switcher.css`:
  - `.project-search-box`（`flex: none` で固定しリストのみスクロール）・`.project-search-input`・`.project-option-empty` を追加する。

### タスク 4: テストを追加する
- `frontend/src/app/project-select-display.spec.ts`:
  - `filterProjectsByQuery` の単体テスト（空・空白のみ・1 文字ごとの部分一致・大文字小文字無視・日本語・0 件一致・元配列非破壊）。
- `frontend/src/app/project-switcher.spec.ts`:
  - メニューを開くと検索入力欄が表示され、1 文字入力するたびに候補が絞り込まれること。
  - 絞り込み中に ArrowDown / Enter で選択できること、IME 変換中の Enter（`isComposing: true`）では選択されないこと、入力欄の Space でメニューが閉じないこと。
  - 絞り込み後に現在のハイライト候補が消えた場合、先頭候補へハイライトが移ること（L-035）。
  - 0 件一致でもメニューが開いたまま空状態メッセージが表示され、Enter を押しても切り替わらないこと。
  - 0 件一致から `''` に戻すと全件表示・先頭候補ハイライトに戻ること。
  - メニューを閉じて再オープンした場合、および表示パネルへ切り替えた場合（`openVisibilityPanel()`）に検索語がリセットされ全件表示に戻ること（L-040）。
  - `openProjectMenu()` 直後に閉じた場合（`projectMenuOpen() === false`）に検索入力欄へ遅延フォーカスしないこと（L-040）。

### タスク 5: 検証
- `cd frontend && npm run test:css-contract && npm run test:css-contract-unit && npm run test:run-ng-test-options && npx ng test --watch=false && npm run build` がすべて成功すること。
