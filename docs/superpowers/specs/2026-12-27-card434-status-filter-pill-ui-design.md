# カード #434 設計書: ボードのステータス絞り込みチェックボックスをラベル UI（ピルボタン）にする

## 背景・課題
- 現在のフィルタバー（`app-list-filter-bar`）では、ステータス絞り込みが `<label class="list-filter-status"><input type="checkbox"><span>...</span></label>` で実装されており、すぐ横にあるラベル絞り込み（`.list-filter-label-pill`）と見た目が揃っていない。
- `#434` の要件: ステータス絞り込みをラベルと同じピル型のトグルボタン UI に変更し、クリックで選択・解除できるようにする。

## 決めたこと
1. **対象範囲**
   - ボードとバックログで共通利用している `app-list-filter-bar` のステータス絞り込み UI をピル型のトグルボタン（`<button type="button" class="list-filter-status">`）に統一する（画面ごとの分岐は作らない）。
   - ボードツールバーの「自由配置」チェックボックスは別機能のため変更しない。
2. **マークアップ・アクセシビリティ**（`frontend/src/app/list-filter-bar.html`）
   - 各ステータスを `<button type="button" class="list-filter-status">` とし、`[class.active]="isStatusShown(column.id)"`、`[attr.data-status]="statusKind(column.name)"`、`[attr.aria-pressed]="isStatusShown(column.id)"`、`(click)="toggleStatus(column.id)"` を設定する。
   - ボタン内部は `.list-filter-label-pill` と揃えて `<span class="list-filter-status-dot" aria-hidden="true"></span>` と `<span class="list-filter-status-name">{{ column.name }}</span>` にする。
   - `board.html` の `.board-scroll` の `aria-label` にある「ステータスのチェックボックスで表示する列を絞り込めます。」を「ステータスを選んで表示する列を絞り込めます。」に更新する。
3. **コンポーネントロジック**（`frontend/src/app/list-filter-bar.ts`）
   - `isStatusShown(columnId: number): boolean` を追加し、`this.shownStatusIds().includes(columnId)` を返す。
   - `onStatusChange(box: HTMLInputElement, columnId: number)` を `toggleStatus(columnId: number): void` に置き換え、`this.session.setStatusShown(this.view(), this.columnIds(), columnId, !this.isStatusShown(columnId))` を呼ぶ。
   - 最後の 1 件を解除したときに全ステータスが再表示される既存の仕様（`withStatusShown`）はそのまま維持する。ボタンは `aria-pressed` と `.active` をリアクティブに反映するため、手動の `box.checked` 同期は不要になる。
   - `statusKind(name: string): 'doing' | 'review' | 'done' | 'default'` を追加する（`Doing` → `'doing'`、`Review` → `'review'`、`isDoneColumnName(name)` → `'done'`、それ以外 → `'default'`）。
4. **スタイルと CSS 契約**（`frontend/src/app/list-filter-bar.css`、`frontend/scripts/check-dialog-modal-open-css.mjs`）
   - グローバル `label { margin: 23px 0 10px }` 打ち消しは `.list-filter-query { margin: 0; }` のみに整理し、コメントも更新する。
   - `.list-filter-statuses` の `gap` をラベル側に合わせて `6px` にする。
   - `.list-filter-status` の基本スタイルは `.list-filter-label-pill` の見た目（`display: inline-flex; align-items: center; gap: 5px; padding: 3px 9px; border-radius: 999px; border: 1px solid var(--line); background: var(--paper); color: var(--muted); font-size: 12px; cursor: pointer;`）に揃え、幅上限と折り返しだけは `flex-shrink: 0; max-width: 100%;` と `.list-filter-status-name { overflow-wrap: anywhere; }` で長いステータス名を省略せず折り返せるようにする（ラベル側の `max-width: 180px`・`nowrap`・`ellipsis` は適用しない）。
   - `.list-filter-status-dot`（`width: 7px; height: 7px; border-radius: 50%; flex: none;`）の色は非選択・選択を問わず各ステータスのドット色（`default`: `#9ba698`、`data-status="doing"`: `#6b9ac9`、`data-status="review"`: `#cfb56b`、`data-status="done"`: `var(--accent)`）を表示する（`.list-filter-label-pill` と同様、非選択時もドットで種別を識別可能にする）。
   - `.list-filter-status.active` 時のみ選択状態の背景色・文字色・枠線色・`font-weight: 600` を適用する：
     - `default`（`Todo` 等）: `background: #edf4ed; color: var(--ink); border-color: var(--accent);`
     - `[data-status='doing']`: `background: #dce8f5; color: #2f4f6a; border-color: #4a7ab0;`
     - `[data-status='review']`: `background: #f6efdc; color: #93712e; border-color: #b99342;`
     - `[data-status='done']`: `background: #e9f0e9; color: #3e775c; border-color: var(--accent);`
   - 不要になる `.list-filter-status input`・`.list-filter-status span` を削除する。
   - `frontend/scripts/check-dialog-modal-open-css.mjs` を新構造（`.list-filter-query` の margin reset、`.list-filter-status` の `flex-shrink: 0`・`max-width: 100%`、`.list-filter-status-name` の `overflow-wrap: anywhere`）に更新する。

## 変更対象ファイル
- `frontend/src/app/list-filter-bar.ts`
- `frontend/src/app/list-filter-bar.html`
- `frontend/src/app/list-filter-bar.css`
- `frontend/src/app/board.html`
- `frontend/scripts/check-dialog-modal-open-css.mjs`
- `frontend/src/app/list-filter-bar.spec.ts`
- `frontend/src/app/board-mobile-column.spec.ts`

## 境界条件
- 初期状態（`statusIds: []`）: 全ボタンが `aria-pressed="true"` かつ `.active`。
- 一部のボタンをクリックして解除: 該当ボタンが `aria-pressed="false"`（`.active` なし）になり、`statusIds` から除外される。
- 最後の 1 件をクリックして解除: `withStatusShown` により `statusIds: []`（全表示）に戻り、全ボタンが `aria-pressed="true"` かつ `.active` になる。
- 「クリア」ボタン: `statusIds: []` に戻り、全ボタンが `aria-pressed="true"` かつ `.active` になる。
- 長いステータス名: `max-width: 100%` と `overflow-wrap: anywhere` で折り返し、横溢れしない。

## 反映するレビュー知見
- **L-8460**: UI 変更と合わせて `board.html` の `aria-label`・CSS 契約スクリプト（`check-dialog-modal-open-css.mjs`）・既存テスト期待値を同時に更新する（ドラッグ&ドロップのガード部分は本件の対象外）。
- （注: `L-001`・`L-002` は既存の `ListFilterSession` の保存・エラー契約および欠損時の保護には変更を加えないため該当なし）

## 検証方法
- `cd frontend && npm run test:css-contract && npm run test:css-contract-unit && npm run test:run-ng-test-options && npx ng test --watch=false && npm run build` がすべて成功すること。
