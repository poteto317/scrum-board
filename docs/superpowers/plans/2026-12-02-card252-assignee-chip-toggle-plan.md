# カード #252 対応チップのトグル 実装プラン

設計: `docs/superpowers/specs/2026-12-02-card252-assignee-chip-toggle-design.md`

## Task 1: テスト（失敗を先に確認）

ファイル: `frontend/src/app/item-detail.spec.ts`（assignee チップのテストは 816 行付近。モックは `api.listUsers` / `api.updateItem`、`Subject` パターンは 244 行付近）

- 既存の「clears the free-text draft when the selected preset is clicked again」を書き換える: 再タップで `updateItem` が `(18, { assignee: '' })` で 1 回呼ばれ、成功後に `item().assignee` が `''`、チップの `selected` が外れ、下書きが空。
- 追加: 解除 PATCH が失敗（`throwError`）したとき、`assignee` が元のまま・チップが選択のまま・下書きが残り・エラーが表示される。
- 追加: 保存中の再タップ。assignee が `Cursor` の選択済みチップを対象にし、`updateItem` が未完了の `Subject` を返すようにして、`f.detectChanges()` を挟まずに同じチップを 2 回続けて `click()` し、`updateItem` の呼び出しが 1 回であること（`togglePreset` / `clear` の `saving()` ガードを外すと 2 回になり赤になる）。
- 追加: disabled チップ。`api.listUsers` が `{ id, displayName: 'Cursor', disabled: true }` を返すようにし（`assigneeChips` は users の `disabled` を反映する）、選択中の `Cursor` チップが `disabled` 属性を持ち、クリックしても `updateItem` が呼ばれない。
- 回帰（既存テストで担保。変更しない）: 未選択チップのタップ＝「sets a preset assignee with immediate PATCH」、自由テキスト適用とクリアボタン＝「applies free-text assignee and clears it」。
- 実装前に Task 3 のテストコマンドを実行し、書き換え分（再タップで PATCH）と失敗時のテストが赤になることを確認する。保存中・disabled のテストは既存ガード（`saving()`、テンプレートの `[disabled]`）の回帰テストなので、旧コードでも緑でよい。保存中のテストは PATCH 1 回を期待するため、旧コードでは 0 回で赤になる。

## Task 2: 実装

ファイル: `frontend/src/app/item-assignee.ts`

- `togglePreset` の `card.assignee === name` 分岐の `this.draft.reset(...); return;`（PATCH 前の即時リセット）を削除し、`this.clear()` への委譲（`return`）に置き換える。`clear()` が `this.save('', () => this.draft.reset('', { emitEvent: false }))` を呼ぶ。

## Task 3: 検証

- テスト: `cd frontend && node scripts/run-ng-test.mjs --include src/app/item-detail.spec.ts`（Task 1 の赤確認も同じコマンド）。最後に全体 `node scripts/run-ng-test.mjs`。
- ビルド（型チェックを兼ねる）: `cd frontend && npx ng build`。lint script は無い。
