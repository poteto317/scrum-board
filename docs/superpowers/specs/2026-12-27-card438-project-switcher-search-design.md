# カード #438 設計書: プロジェクト選択で検索できるようにする

## 背景・課題
- プロジェクト数が増えると、グローバルヘッダー中央のプロジェクト選択ドロップダウン（`app-project-switcher`）から目的のプロジェクトを目視で探す手間がかかる。
- `#438` の要件: ドロップダウン内で検索でき、**1 文字入力するたびに候補が絞り込まれる**ようにする。

## 決めたこと
1. **絞り込みロジック**（`frontend/src/app/project-select-display.ts`）
   - 純粋関数 `filterProjectsByQuery(projects: readonly Project[], query: string): Project[]` を追加する。
   - 前後の空白をトリムし、大文字・小文字を区別しない部分一致（`p.name.toLowerCase().includes(q)`）で絞り込む。
   - 空文字または空白のみのときは、元の配列のコピーをそのまま返す（並び順は呼び出し元が与えた `displayProjects()` を維持）。
2. **コンポーネント状態とハイライト制御**（`frontend/src/app/project-switcher.ts`）
   - `readonly searchQuery = signal('');` を追加する。
   - `readonly filteredProjects = computed(() => filterProjectsByQuery(this.displayProjects(), this.searchQuery()));` とする（非表示プロジェクト除外・アクティブ先頭・position 順は `displayProjects()` に委ねる）。
   - `onSearchInput(value: string)` では `this.searchQuery.set(value)` の直後に同期的にハイライトを更新する:
     - `filtered = this.filteredProjects()` が空なら `highlightedProjectId.set(null)`。
     - `filtered` が非空で、現在のハイライトが `filtered` に含まれなければ先頭（`filtered[0].id`）に設定する（0 件一致から `''` に戻した場合も `displayProjects()` 先頭＝アクティブプロジェクトになる）。
   - constructor のハイライト同期 `effect`:
     - `displayProjects()` が空、または `activeId == null` のときは従来どおりメニューを閉じる。
     - それ以外は `onSearchInput` と同じ単一ヘルパー `resolveFilteredHighlightId(filtered, current)` を使う（0 件なら `null` でメニューは開いたまま、非空で現ハイライト不在なら先頭）。
   - `openProjectMenu()` で `this.searchQuery.set('')` とし、`fitDropdown()` と同じタイミング（`afterNextRender`）で `if (this.projectMenuOpen()) this.projectSearchInputRef()?.nativeElement.focus();` を行う。
   - `closeProjectMenu()` と `openVisibilityPanel()` で `this.searchQuery.set('')` にリセットする。
   - `onProjectSelectWarmup()` / `softPrefetchOtherBacklogs()` は従来どおり `displayProjects()` を対象とする。
3. **キーボード操作**
   - 検索入力欄（`onSearchKeydown`）:
     - `ArrowDown` / `ArrowUp`: `filteredProjects()` 上でハイライト移動・`scrollIntoView`（`preventDefault()`）。
     - `Enter`: `!event.isComposing && !event.repeat` のとき、`highlightedProjectId()` が現在の `filteredProjects()` に含まれていることを確認してから選択する（IME 変換確定や古いハイライト ID では選択しない）。
     - `Space`: 入力欄では通常のスペース入力として扱う（メニューを閉じない）。
     - `Escape`: 既存の `document:keydown.escape` でメニューを閉じてトリガーへフォーカス復帰。
   - トリガー側（`onProjectListKeydown`）: 従来どおり Space で閉じるが、矢印キー移動の対象を `filteredProjects()` に揃え、`Enter` でも `filteredProjects()` に含まれる ID のみ選択する。
4. **マークアップ・スタイル**（`frontend/src/app/project-switcher.html`、`project-switcher.css`）
   - `.project-dropdown` 内の `ul.project-select-list` の直前に `.project-search-box`（`flex: none` で固定、リストのみスクロール）と `<input #projectSearchInput type="search" class="project-search-input" aria-label="プロジェクトを検索" placeholder="プロジェクトを検索…" autocomplete="off" [value]="searchQuery()" (input)="onSearchInput($any($event.target).value)" (keydown)="onSearchKeydown($event)" />` を追加する。
   - `ul.project-select-list` は `@for (project of filteredProjects(); track project.id)` に変更し、`@empty` で `<li class="project-option-empty" role="status">該当するプロジェクトがありません</li>` を表示する（`role="option"` は付けない）。
   - `onFocusOut` は `#selection` 配下に `.project-dropdown` が含まれているため、検索入力欄へフォーカスが移ってもメニューは閉じない。

## 変更対象ファイル
- `frontend/src/app/project-select-display.ts`
- `frontend/src/app/project-switcher.ts`
- `frontend/src/app/project-switcher.html`
- `frontend/src/app/project-switcher.css`
- `frontend/src/app/project-select-display.spec.ts`
- `frontend/src/app/project-switcher.spec.ts`

## 境界条件
- 検索語が空または空白のみ: `displayProjects()` の全件をそのまま表示。
- 1 文字入力するたびに `input` イベントで即座に絞り込まれる。
- 0 件一致: メニューは開いたまま、`highlightedProjectId` は `null`、空状態メッセージを表示。Enter を押しても切り替わらない。
- 絞り込み後に現在のハイライト候補が消えた場合: 先頭候補へハイライト移動。
- IME 変換中の Enter（`isComposing: true`）: 選択を実行しない。
- 閉じて再オープン / 表示パネル切替: 検索語が `''` にリセットされる。

## 反映するレビュー知見
- **L-035**: 一覧変化（絞り込み）後にハイライト ID を有効な候補または `null` に再解決する。
- **L-040**: メニュー開閉・パネル切替時に `searchQuery` をリセットし、閉じている状態へ遅延フォーカスしない。
- **L-8460**: UI 変更に合わせてキーボード操作・空状態・既存テストを同時に整合させる。

## 検証方法
- `cd frontend && npm run test:css-contract && npm run test:css-contract-unit && npm run test:run-ng-test-options && npx ng test --watch=false && npm run build` がすべて成功すること。
