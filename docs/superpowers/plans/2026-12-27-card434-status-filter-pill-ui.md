# カード #434 実装プラン: ボードのステータス絞り込みチェックボックスをラベル UI（ピルボタン）にする

参照設計書: `docs/superpowers/specs/2026-12-27-card434-status-filter-pill-ui-design.md`

## 反映する知見
- **L-8460**: UI 変更に合わせて `board.html` の `aria-label`・CSS 契約スクリプト・既存テスト期待値を同時に更新する（ドラッグ&ドロップのガード部分は対象外）。

## タスク一覧

### タスク 1: `list-filter-bar.ts` に状態判定と色種別ヘルパーを追加する
- ファイル: `frontend/src/app/list-filter-bar.ts`
- `isDoneColumnName` を `./column-role` から import する。
- `isStatusShown(columnId: number): boolean`（`this.shownStatusIds().includes(columnId)`）を追加する。
- `onStatusChange(box: HTMLInputElement, columnId: number)` を `toggleStatus(columnId: number): void` に置き換え、`this.session.setStatusShown(this.view(), this.columnIds(), columnId, !this.isStatusShown(columnId))` を呼ぶ。
- `statusKind(name: string): 'doing' | 'review' | 'done' | 'default'` を追加する（`'Doing'` → `'doing'`、`'Review'` → `'review'`、`isDoneColumnName(name)` → `'done'`、それ以外 → `'default'`）。

### タスク 2: `list-filter-bar.html` をピルボタン UI に置き換える
- ファイル: `frontend/src/app/list-filter-bar.html`
- `.list-filter-statuses` 内の `<label class="list-filter-status"><input type="checkbox" ...><span>...</span></label>` を `<button type="button" class="list-filter-status" [class.active]="isStatusShown(column.id)" [attr.data-status]="statusKind(column.name)" [attr.aria-pressed]="isStatusShown(column.id)" (click)="toggleStatus(column.id)">` + `<span class="list-filter-status-dot" aria-hidden="true"></span>` + `<span class="list-filter-status-name">{{ column.name }}</span>` に置き換える。

### タスク 3: `list-filter-bar.css` をピルボタン用スタイルに更新する
- ファイル: `frontend/src/app/list-filter-bar.css`
- グローバル `label` の margin 打ち消しルールを `.list-filter-query { margin: 0; }` のみに整理し、コメントを更新する。
- `.list-filter-statuses` の `gap` を `6px` にする。
- `.list-filter-status` を `.list-filter-label-pill` 同等のピルスタイル（ただし `flex-shrink: 0; max-width: 100%;` を維持し、ラベル側の `max-width: 180px`・`nowrap`・`ellipsis` は適用しない）にし、`.active` 時の `font-weight: 600` および `[data-status='doing' | 'review' | 'done']` 時の背景色・文字色・枠線色と、`.list-filter-status-dot`（非選択・選択とも色付き）、`.list-filter-status-name { overflow-wrap: anywhere; }` を定義する。
- 不要になった `.list-filter-status input`・`.list-filter-status span` を削除する。

### タスク 4: `board.html` の `aria-label` と CSS 契約スクリプトを更新する
- ファイル: `frontend/src/app/board.html`
  - `.board-scroll` の `aria-label` の「ステータスのチェックボックスで表示する列を絞り込めます。」を「ステータスを選んで表示する列を絞り込めます。」に変更する。
- ファイル: `frontend/scripts/check-dialog-modal-open-css.mjs`
  - `marginIsResetByRule(listFilterCss, '.list-filter-query')` に変更する。
  - `.list-filter-status` の `flex-shrink: 0`・`max-width: 100%`、および `.list-filter-status-name` の `overflow-wrap: anywhere` を検査し、廃止した `.list-filter-status input`・`.list-filter-status span` の検査を削除する。

### タスク 5: テストを更新・追加する
- `frontend/src/app/list-filter-bar.spec.ts`:
  - `button.list-filter-status` のクリックで選択/解除・`aria-pressed`・`.active` クラスが切り替わること、`Review` 列も含めて `data-status` が `default` / `doing` / `review` / `done` になること、最後の 1 件を解除すると全表示に戻ること、`クリア` で全選択に戻ることを検証する（2 つ目のテスト `list-filter-bar.spec.ts:108` の `.list-filter-status input` も `button.list-filter-status` に更新する）。
- `frontend/src/app/board-mobile-column.spec.ts`:
  - `toggle()` / `ticked()` を `button.list-filter-status` と `aria-pressed === 'true'` ベースに更新する。
  - `.board-scroll` の `aria-label` 期待値を「ステータスを選んで表示する列を絞り込めます。」に更新する。

### タスク 6: 検証
- `cd frontend && npm run test:css-contract && npm run test:css-contract-unit && npm run test:run-ng-test-options && npx ng test --watch=false && npm run build` がすべて成功すること。
