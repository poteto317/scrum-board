# スペックの dialog の差し替えと Item のテストデータを共通にする 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/389?project=1

## 目的

フロントエンドのスペックに別々に書かれている次の 2 つを、`frontend/src/app/test/` の補助にまとめる。

- `HTMLDialogElement.prototype` の `showModal` / `close` の差し替え → `stubDialog()`
- `Item` のテストデータの組み立て → `itemFixture()`

本番のコードは変えない。

カードの記述との違いは次のとおり。

- dialog の差し替えは 14 ファイル 30 か所ではなく、15 ファイル 32 か所である。このほかに `item-search.spec.ts` が要素 1 個だけを差し替えている。
- 32 か所のうち `board.spec.ts` の 2 つ（`Board add dialog accidental close` と `Board item templates` の `stubDialog`）は、定義だけで呼ばれていない。
- `Item` を組み立てる関数は 24 ファイルにある。定数とデータの組み立てを含めると、対象は 35 ファイルになる。
- 「引数まで同じ」のうち `item-order.spec.ts` は `projectId` が 0 で、同じ引数のほかの 4 ファイルと違う。`board-cdk-wiring`・`board-column-role` は `offsetY` の引数がなく、題名も `card ${id}` で違う。
- カードの完了条件「スペックの件数と結果が変わらない」は、「既存のテストの件数・名前・結果が変わらない」と読む。戻し忘れは今のスペックで検出できない（前提 4）ので、補助のスペックを足し、全体は 2749 件から 2754 件に 5 件増える。
- `frontend/src/app/test/` はまだない。同じ役割の既存の補助もない（`src/app` は平らで、補助のファイルは 1 つもない）。

## 調べて分かった前提

1. jsdom 31.3.0 の `HTMLDialogElement.prototype` には `showModal` も `close` もない（`constructor` と `open` だけ）。差し替えを「元に戻す」と、値は `undefined` になる。
2. jsdom の `open` は属性を映す。`this.open = true` だけで `open` 属性が付き、`false` で消える。
3. `ng test` の既定は `isolate: false`（`@angular/build` の `runners/vitest/plugins.js`）。戻さない差し替えは、後のテストに残りうる。
4. `backlog.spec.ts` の `wires the template select on the create dialog` だけが差し替えを戻していない。後の `Backlog create-item pending attachments (#251)` の `mount` は、残った差し替えを「元の値」として控えている。このため `restore` が「戻す → `f.destroy()`」の順でも通っている。
5. このテストは作成モーダルを開いたまま終わる。戻してから TestBed の後片付けが fixture を破棄すると、`Modal.ngOnDestroy` の `this.dialog.close()` が失敗する。戻す前に破棄する必要がある。
6. 写しで全件を走らせた結果は次のとおり（通常と `--isolate` で同じ）。今のままでは 198 ファイル 2749 件が成功する。下の表は、1584 行の `finally` の中身と、`mount` の `restore` の順を組み合わせたもの。`paste` は `paste/select/remove/open-clear and uploads after create`、`wires` は `wires the template select on the create dialog` を指す。

| 1584 行の `finally` | `mount` の `restore` | 結果 |
| --- | --- | --- |
| 戻すだけ | 今のまま（戻す → 破棄） | 2 件失敗（`wires`・`paste`） |
| 戻すだけ | 破棄 → 戻す | 1 件失敗（`wires`。後片付けで `1 fixture threw errors during cleanup`） |
| 破棄 → 戻す | 今のまま | 1 件失敗（`paste`。`this.dialog.close is not a function`） |
| 破棄 → 戻す | 破棄 → 戻す | 2749 件が成功 |

## 変えないこと

1. 本番のコード（`src/app` の `*.spec.ts` と `test/` 以外）は 1 行も変えない。
2. 既存のテストは、名前・件数・結果が同じ。
3. 差し替えた `showModal` は `open` を立て、`close` は下ろす。`close` イベントは出さず、呼び出しは数えない。
4. 差し替える時点と戻す時点、`finally`・`afterEach` の中の文の順は、「変わること」2 の 2 か所を除いて同じ。
5. 置き換えた場所で出来上がる `Item` は、キーの有無も含めて前と同じ値になる。キーの順は比べない。
6. `Item` の配列のフィールド（`prUrls`・`relatedItems`）は、呼ぶたびに新しい配列になる。
7. 期待値（`expect`）は書き換えない。

## 変わること（決めたこと）

1. 同じ中身の差し替えは `stubDialog()` の呼び出しにする。`this.setAttribute('open', '')` / `removeAttribute('open')` を併記する書き方（`Board layout styles`）も同じ中身として扱う（前提 2）。
2. `backlog.spec.ts` の戻し忘れを直す。次の 2 つは必ず一緒に変える（前提 4〜6）。
   - `wires the template select on the create dialog`: 差し替えた後の本体を `try` で囲み、`finally` で `f.destroy()` → `restoreDialog()` の順に実行する。
   - `Backlog create-item pending attachments (#251)` の `mount`: `restore` を `f.destroy()` → `restoreDialog()` の順にする。
3. 呼ばれていない `stubDialog` の 2 つは、置き換えずに消す。
4. `itemFixture` は `id`・`title`・`columnId`・`position` を必須にする。テストが結果を確かめるこの 4 つに、隠れた既定値を作らない。
5. `tsconfig.app.json` の `exclude` に `src/app/test/**/*.ts` を足し、`tsconfig.spec.json` の `include` に同じ指定を足す。
6. 補助そのもののスペックを 2 ファイル足す。テストの件数はその分だけ増える。

## 新しい関数・ファイル

### `frontend/src/app/test/dialog-stub.ts`

```ts
/** jsdom has no showModal/close. Returns the function that puts the previous ones back. */
export function stubDialog(): () => void {
  const proto = HTMLDialogElement.prototype as { showModal?: () => void; close?: () => void };
  const { showModal, close } = proto;
  proto.showModal = function (this: HTMLDialogElement) {
    this.open = true;
  };
  proto.close = function (this: HTMLDialogElement) {
    this.open = false;
  };
  return () => {
    proto.showModal = showModal;
    proto.close = close;
  };
}
```

引数は付けない。まとめる 28 か所の中身が同じで、切り替えるものがない。

### `frontend/src/app/test/item-fixture.ts`

```ts
import { Item } from '../models';

export function itemFixture(
  fields: Partial<Item> & Pick<Item, 'id' | 'title' | 'columnId' | 'position'>,
): Item {
  return {
    number: fields.id,
    projectId: 1,
    description: '',
    solution: '',
    backlogPosition: 0,
    offsetY: 0,
    prUrls: [],
    relatedItems: [],
    assignee: '',
    closeReason: '',
    favorite: false,
    dueAt: null,
    createdAt: '',
    updatedAt: '',
    ...fields,
  };
}
```

- 返すキーは 18 個（`Item` の必須のキー）と、渡したキーだけ。`labels`・`doneAt`・`canEdit` などは足さない。
- `??` ではなく展開を使う。`undefined` を明示して渡すと `undefined` が残る。今の関数で `??` を使うのは `archive`・`sprint-detail` で、呼び出し側に `undefined` を渡す場所はない（`null` は展開でもそのまま残る）。
- `number` が `id` と違うもの、`projectId` が 1 でないもの、`backlogPosition` が 0 でないものは、呼び出し側が渡す。
- 値を確かめているスペックが頼る `projectId`・`number` は、引数を持つ関数ではそのまま渡す。

### ビルド・型検査・集計・実行対象

| 確かめること | 読んだ設定と結果 |
| --- | --- |
| アプリのビルドに入らない | `tsconfig.app.json` は `include: src/**/*.ts`、`exclude: src/**/*.spec.ts`。今のままでは補助が型検査の対象に入るので、`exclude` に足す。`tsc -p tsconfig.app.json --listFilesOnly` に `src/app/test/` が出ないことを確かめる |
| スペックの型検査に入る | `tsconfig.spec.json` は `*.d.ts` と `*.spec.ts`。import された補助は入るが、`include` にも明示する。`tsc -p tsconfig.spec.json --listFilesOnly` に 4 ファイルが出ること、`tsc --noEmit --noUnusedLocals -p tsconfig.spec.json` のエラーが元からある TS6133 だけであることを確かめる |
| 行数の集計でテストになる | `scripts/count-code-lines.mjs` の `TEST_DIRS` に `test` があり、`classifyPath` は `'test'` を返す |
| 実行対象に誤って入らない | `@angular/build:unit-test` の `include` の既定は `**/*.spec.ts` と `**/*.test.ts`。`angular.json` は上書きしていない。`dialog-stub.ts`・`item-fixture.ts` は当たらない |

## 置き換える場所

パスは `frontend/src/app/` からの相対。行番号は置き換え前。

### dialog の差し替え（32 か所）

書き方は次の記号で表す。

- A: `beforeEach` で差し替え、`restoreDialog` に戻す関数を入れる → `restoreDialog = stubDialog();`
- B: テストの中で差し替え、`finally` で戻す → `const restoreDialog = stubDialog();` と `restoreDialog();`
- C: 関数の中で差し替える（行ごとに書く）

| ファイル:行 | 場所（describe / 関数 / テスト） | 書き方 | 置き換え後 |
| --- | --- | --- | --- |
| `trash.spec.ts:31` | `Trash page` | A | `stubDialog` |
| `recurring.spec.ts:86` | `Recurring page` | A | 同 |
| `sprints.spec.ts:49` | `Sprints page` | A | 同 |
| `sprint-detail.spec.ts:55` | `SprintDetail page` | A（`confirmSpy` の文は残す） | 同 |
| `item-solution.spec.ts:49` | `ItemSolution` | A | 同 |
| `list-filter-bar.spec.ts:16` | `ListFilterBar` | A | 同 |
| `label-manager-dialog.spec.ts:14` | `LabelManagerDialog` | A | 同 |
| `add-item-validation-timing.spec.ts:41` | `$name add-item validation timing (#255)` | A | 同 |
| `board-split-wiring.spec.ts:51` | `setUpScreen()` | A | 同 |
| `add-item-screens.spec.ts:77` | `$name add-item dialog (#386)` | A | 同 |
| `item-detail.spec.ts:94` | `ItemDetail autosave` | A | 同 |
| `item-detail.spec.ts:1207` | `ItemDetail copy command menu and management` | A | 同 |
| `item-detail.spec.ts:2040` | `ItemDetail Close reason` | A | 同 |
| `item-detail.spec.ts:2252` | `ItemDetail description text links` | A | 同 |
| `board.spec.ts:225` | `omits the status select from the card modal` | B | 同 |
| `board.spec.ts:1310` | `handles non-element dragstart targets ...` | B（`finally` の `close()` と `detectChanges` の後で戻す） | 同 |
| `board.spec.ts:2469` | `keeps the card add dialog open on backdrop click ...` | B | 同 |
| `board.spec.ts:2515` | `keeps the column add dialog open on backdrop click ...` | B | 同 |
| `board.spec.ts:2992` | `wires the template select and applies a chosen template` | B（`f.destroy()` の後で戻す） | 同 |
| `board.spec.ts:3066` | `shows list load failure and hides manage for non-admin` | B（同上） | 同 |
| `board.spec.ts:3269` | `sends selected labelIds from create modal ...` | B（同上） | 同 |
| `backlog.spec.ts:460` | `creates a card from the backlog modal ...` | B | 同 |
| `backlog.spec.ts:979` | `keeps the add dialog open on backdrop click ...` | B | 同 |
| `backlog.spec.ts:1722` | `displays labels on backlog rows ...` | B（`finally` の「戻す → `f.destroy()`」の順は変えない） | 同 |
| `board.spec.ts:2662` | `Board layout styles` の `stubDialog()` | C（属性も操作する） | 関数を消して import を使う。呼び出し（`const restore = stubDialog();`）はそのまま |
| `projects.spec.ts:60` | `withDialogPolyfill()` | C | 関数は残し、中の差し替えと戻しだけを置き換える。`saving`・`modalOpen` の片付けの後で戻す |
| `backlog.spec.ts:1584` | `wires the template select on the create dialog` | C（戻していない） | 「変わること」2 |
| `backlog.spec.ts:1826` | `#251` の `mount()` | C（`restore` を返す） | 「変わること」2 |
| `board.spec.ts:2417` | `Board add dialog accidental close` の `stubDialog()` | C（未使用） | 消す |
| `board.spec.ts:2910` | `Board item templates` の `stubDialog()` | C（未使用） | 消す |
| `description-rich-text.spec.ts:237` | `opens lightbox on image click ...` | 別の中身 | 触らない |
| `description-rich-text.spec.ts:291` | `hides size controls ...` | 別の中身 | 触らない |

`backlog.spec.ts:1722` は、戻してから `f.destroy()` を呼ぶ順のままで通ることを、写しで確かめた（前提 5）。

### Item を返す関数（24 ファイル）

「共通」は、今のリテラルのうち `itemFixture` の既定値と同じで、書かなくてよい値を指す。各関数の名前と引数は変えず、`Item` のリテラルだけを `itemFixture({ ... })` にする。リテラルを包む呼び出しは残す。呼び出し側は変えない。

| ファイル | 関数（引数） | `itemFixture` に渡す値 |
| --- | --- | --- |
| `board-free-layout.spec.ts` | `card(id, columnId, position, offsetY = 0)` | `id, columnId, position, offsetY, title: \`c${id}\`, backlogPosition: position` |
| `board-layout-measure.spec.ts` | 同じ引数 | 同じ値 |
| `board-layout-switch.spec.ts` | 同じ引数 | 同じ値。`return normalizeItem(itemFixture({ ... }))` |
| `board-layout-y.spec.ts` | 同じ引数 | 同じ値 |
| `item-order.spec.ts` | 同じ引数 | 同じ値と `projectId: 0` |
| `board-cdk-wiring.spec.ts` | `card(id, columnId, position)` | `id, columnId, position, title: \`card ${id}\`, backlogPosition: position` |
| `board-column-role.spec.ts` | 同じ引数 | 同じ値 |
| `board-card-structure.spec.ts` | `card(id, position)` | `id, position, columnId: 1, title: \`card ${id}\`, backlogPosition: position` |
| `board-card-drag-live-refresh.spec.ts` | `card(id, position, title)` | `id, position, title, columnId: 1, backlogPosition: position` |
| `board-card-reorder-state.spec.ts` | `card(id, columnId, position, title)` | `id, columnId, position, title, backlogPosition: position`。`return normalizeItem(itemFixture({ ... }))` |
| `backlog-cached-return.spec.ts` | `card(id, title)` | `id, title, columnId: 1, position: id - 1, backlogPosition: id - 1` |
| `board-cached-return.spec.ts` | 同じ引数 | 同じ値 |
| `backlog-project-switch.spec.ts` | `card(id, title, projectId)` | 上の値と `projectId` |
| `board-project-switch.spec.ts` | 同じ引数 | 同じ値 |
| `drag-change-detection.spec.ts` | `card(id)` | `id, title: \`card ${id}\`, columnId: 1, position: id - 1, backlogPosition: id - 1` |
| `auth-session.spec.ts` | `item(id)` | `id, title: \`t${id}\`, columnId: 1, position: 0` |
| `project-items.spec.ts` | `stub(projectId, id)` | 同上と `projectId` |
| `project-board-cache.spec.ts` | `item(id, projectId, columnId = 1)` | `id, projectId, columnId, title: \`t${id}\`, position: 0` |
| `project-switcher.spec.ts` | `cacheItem(id, projectId, columnId)` | 同上 |
| `archive.spec.ts` | `archivedItem(partial)` | `columnId: 3, position: 0, doneAt: '2026-11-01T00:00:00.000Z', archivedAt: '2026-11-12T12:00:00.000Z', canEdit: true, ...partial` |
| `sprint-detail.spec.ts` | `item(partial)` | `columnId: 1, position: 0, canEdit: true, ...partial` |
| `sprint-detail-helpers.spec.ts` | `item(partial)` | 同上 |
| `item-detail-project.spec.ts` | `card(projectId)` | `id: 18, number: 3, projectId, columnId: 1, position: 0, title: '学習', description: '元の説明', canEdit: true, canManage: true, viewAccess: 'open', editAccess: 'open'` |
| `labels-session.spec.ts` | `itemWithLabels(labels)` | `id: 1, title: 'A', columnId: 1, position: 0, labels` |

`board-layout-switch` と `board-card-reorder-state` は、今のリテラルを `normalizeItem` で包んでいる。包みを外すと、`labels`・`doneAt`・`archivedAt`・`viewAccess`・`editAccess`・`createdByUserId`・`canEdit`・`canManage`・`acl` のキーが消える。

48 単位を見直した結果、値に関わる包みはこの 2 つの `normalizeItem` だけである。ほかは次のとおり。

- 外側の `normalizeBoardData`（`sampleBoard`・`sample`・`board-height-measure` の `mount`）と `of`（`singleCardBoard`）は、リテラルの外にあるので残る。
- 型だけの指定は、`board-height-measure` の `satisfies Item`、`item-acl` の `as const`、`crossed` の `base` の `as string[]`。`itemFixture` の引数と戻り値の型で足りるので消える。
- 組み立てた後に代入や配列の操作をするものはない。

### 定数（5 ファイル）

| ファイル | 定数 | `itemFixture` に渡す値 |
| --- | --- | --- |
| `close-reason.spec.ts` | `base` | `id: 1, title: 't', columnId: 1, position: 0, projectId: 0, prUrls: ['https://github.com/a/b/pull/1'], assignee: 'Cursor'` |
| `item-acl.spec.ts` | `base` | `id: 1, title: 't', columnId: 1, position: 0, viewAccess: 'open', editAccess: 'open', createdByUserId: 10` |
| `item-autosave.spec.ts` | `initial` | `id: 27, number: 12, projectId: 0, columnId: 1, position: 0, title: '元のタイトル', description: '本文'` |
| `item-solution.spec.ts` | `card` | `id: 18, number: 3, columnId: 1, position: 0, title: '学習', description: '元の説明'` |
| `item-detail.spec.ts` | `card`（48 行） | 同上と `projectId: 0, canEdit: true, canManage: true` |

### 一覧のデータを組み立てる場所（6 ファイル、19 個のリテラル）

外側の関数・`columns`・`settings` は残し、`Item` のリテラルだけを置き換える。どれも `columnId`・`position`・`title` を今の値のまま渡し、下の値を足す。

| ファイル | 場所 | 個数 | 足す値 |
| --- | --- | --- | --- |
| `backlog.spec.ts` | `makeCards()` | 4 | `id`（1・2・3・9）、`backlogPosition` |
| `backlog-order.spec.ts` | `items` | 4 | `id`（1・2・3・9）、`backlogPosition` |
| `board.spec.ts` | `singleCardBoard(assignee)` | 1 | `id: 17, number: 2, assignee` |
| `board.spec.ts` | `sampleBoard(columns)` | 1 | `id: 1`（`columnId` は `columns[0].id`） |
| `board.spec.ts` | `twoCardBoard()` | 3 | `id`、`backlogPosition`（0・1・0） |
| `board.spec.ts` | `Board card identity` の `crossed()` | 3 | `id`・`number`（1・2、2・3、3・1）。`base` は消す |
| `board-height-measure.spec.ts` | `mount()` | 1 | `id: 1, offsetY: 40`（`satisfies Item` は不要になる） |
| `board-mobile-column.spec.ts` | `sample()` | 1 | `id: 1, offsetY: 40` |
| `board-touch-drag.spec.ts` | `renderCard()` | 1 | `id: 1` |

`board.spec.ts` は 4 か所 8 個である。対象のファイル数は、関数 24・定数 5・一覧のデータ 6 の 35。

置き換えで使わなくなる `Item` の import は消す（型注釈に残る場合は残す）。

README の構成には `frontend/src/app/test/`（スペックで使う補助）の 1 行を足す。

## 触らない場所と理由

### dialog

| 場所 | 理由 |
| --- | --- |
| `description-rich-text.spec.ts:237` | `close` が `close` イベントを出し（`onLightboxClosed` を通る）、局所の `open` をテストが読み書きする。`stubDialog` にイベントの引数を足しても、この 1 か所にしか使わない |
| `description-rich-text.spec.ts:291` | `showModal` だけを差し替え、呼ばれた印を見る |
| `item-search.spec.ts:47` | 要素 1 個だけの差し替えで、要素はテストごとに作り直す。戻す必要がなく、prototype を差し替えると対象が広がる |

`dialog.click()` などの操作や、`board.spec.ts` の `[open]` の CSS を足して確かめる部分も変えない。

### Item

規則: 置き換えるのは、モジュールや describe の直下の定数と、データを組み立てる名前付きの関数の中にある、18 キーがそろったリテラルである。ただし、API の代わりが返す応答（`vi.fn` に渡した関数などの中に直接書いた値）は、名前付きの関数の中にあっても除く。

| 対象 | 理由 |
| --- | --- |
| テストの中に直接書いた応答・期待値（`app.spec.ts:306`、`backlog.spec.ts:417・1630・1651`、`board.spec.ts:314・334・1555・2277・2565・2585・3141・3162・3295・3470`、`item-detail.spec.ts:2895・3019`、`models.spec.ts:18`） | そのテストが確かめる値がその場に並んでいる。まとめると読む場所が分かれる |
| 名前付きの関数の中の、API の代わりが返す応答（`backlog.spec.ts:1774` の `mount` の `createItem`、`board.spec.ts:3363` の `mountBoard` の `createItem`） | 応答の偽物で、描画の一覧のデータではない。テストが確かめる `number`・`projectId` がその場に並んでいる |
| キーが欠けたリテラル（`backlog-reorder-merge` の `card`、`add-item-screens` の `createdCard`、`board-split-wiring` の `card`、`api.spec`、`favorites-session.spec`、`project-ai-chat.spec`、`sprint-detail.spec` のメンバー、`sprint-detail-helpers.spec.ts:110`、`board.spec.ts:67・117`） | 欠けていることが入力の条件になる（正規化、部分的な応答）。既定値を足すと値が変わる |
| `project-ai-proposal-card.spec.ts`・`project-ai-proposal-rules.spec.ts` の `item()` | 4 キーだけを持つ `as Item` |
| `item-autosave-routing.spec.ts` の `base` | テストの中の応答の共通部分で、`id`・`number`・`title` がない |
| `trash.spec.ts` の `trashItem` | 型が `TrashItem` |
| 展開して一部を変える式（`{ ...items[0], offsetY: 40 }` など） | 組み立てではない |

## テスト

### 置き換える前に足すもの

補助のスペックを先に書く。

- `test/dialog-stub.spec.ts`
  1. 差し替え中は、`showModal()` で `open` が真になり `open` 属性が付く。`close()` で両方消える。`close` イベントは出ない。
  2. 目印の関数を prototype に入れてから差し替え、戻すと、同じ 2 つの関数に戻る。最後に元の値を書き戻す。
- `test/item-fixture.spec.ts`
  1. 必須の 4 つだけを渡した結果が、18 キーの値と `toStrictEqual` で一致する（`number` は `id`）。
  2. 渡した値が既定値に勝ち、18 キー以外（`labels` など）も残る。
  3. 2 回呼んだ結果は、`prUrls`・`relatedItems` が別の配列になる。

今のスペックは戻し忘れを検出しない（前提 4）ので、戻すことは `dialog-stub.spec.ts` の 2 が固定する。

### 出来上がる Item が同じであること

作業場所（scratchpad）に使い捨ての確認スクリプトを置く。リポジトリには入れない。

- 置き換え前のファイルは `git show HEAD:<path>` で取る。
- TypeScript の構文木で、前の `Item` のリテラル（関数は関数の宣言全体）と、後の `itemFixture` の呼び出し（同）を、上の表の単位で取り出す。変換して Node で評価する。
- 関数には、引数の値を複数組渡す。1 組の中の数値は互いに違う値にする（例: `card(9, 2, 5, 40)` の `id`・`columnId`・`position`・`offsetY`、`projectId` は 4 か 6）。同じ値だと、`backlogPosition: position` を `columnId` に取り違えても一致する。省略できる引数（`offsetY`・`columnId = 1`）は省略した組も渡し、`partial` を受ける関数には `number` が `id` と違う組、`null` を明示した組を渡す。`labels`・`assignee`・`columns` などの外の名前は、前後に同じ値を与える。`normalizeItem` は `board-data.ts` の実物を与える（素通しの代用では、包みを落としても差が出ない）。
- `util.isDeepStrictEqual` で比べる。`{ a: undefined }` と `{}` を区別するので、キーの有無も比べられる。JSON の文字列は `undefined` のキーが落ちるので使わない。
- 比べた組の数が、上の表の関数 24・定数 5・リテラル 19 の 48 単位をすべて含むことを出力する。1 単位でも取り出せなければ失敗にする。
- スクリプトが違いを検出することを、後の側を 1 か所ずつ壊した写し（`projectId: 0` を落とす、`backlogPosition: position` を `columnId` にする、`normalizeItem` の包みを落とす）で確かめる。

### テストの一覧が同じであること

置き換えの前後で `node scripts/run-ng-test.mjs --watch=false --reporters=json --output-file=<scratchpad のパス>` を実行し、「ファイル・テストの完全な名前・結果」を並べ替えて比べる。差は、足した 2 ファイルの 5 件だけ。基準は 198 ファイル 2749 件で、後は 200 ファイル 2754 件。`--isolate` でも全件が成功することを確かめる。全件の実行は 1 つずつ行う（8 本を同時に走らせると、5000 ms の時間切れで失敗が出る）。出力に `Error during cleanup` と `is not a function` がないことも見る。

### 戻しの呼び出しが抜けていないこと

既存のスペックは戻し忘れを検出せず、`dialog-stub.spec.ts` は戻す関数の中身しか固定しない。写しだけに一時の setup ファイルを置き、`--setup-files` で渡して全件を走らせる。

- 各テストの `onTestFinished`（すべての `afterEach` と TestBed の後片付けの後に走る）で、`HTMLDialogElement.prototype` に `showModal` か `close` の関数が残っていれば、そのテストを失敗にし、次のテストのために消す。
- 置き換え前は、1584 行のテストと、残った差し替えに頼る `paste/...` の 2 件が失敗する。置き換え後は 0 件。
- 触らない 2 か所（`description-rich-text.spec.ts`）は自分の `finally` で戻すので残さない。例外は設けない。`item-search.spec.ts` は要素の差し替えで、prototype には触れない。
- 呼び出し側の確認（L-8016）: 写しで、戻しを呼ぶ行（`restoreDialog();`・`restoreDialog?.();`・`restore();`）を 1 行ずつ消して、そのスペックをこの検査付きで走らせる。30 行すべてで失敗することを期待する（差し替え 28 か所のうち 27 か所の戻しが 1 行ずつ、`#251` の `mount` が返す `restore` の中の 1 行、それを呼ぶ 2 行）。

### 検出する力が同じであること

変えるのはテストの準備だけで、`Item` は値の比較で前後が同じと確かめ、期待値も書き換えない。値の比較が扱わない dialog の差し替えに関わる変異だけを、置き換え前と後の写しに 1 つずつ入れ、失敗するテストの名前の一覧を比べる。順序の影響を除くため `--isolate` を付ける。

| 変異 | 内容 | 失敗する件数（前後で同じ） |
| --- | --- | --- |
| M1 | `modal.ts`: `afterNextRender` の中の `showModal()` を消す（開かない） | 9 |
| M2 | `modal.ts`: `ngOnDestroy` の `close()` を消す（閉じない） | 0（今のスペックに、閉じることを確かめるテストはない。このカードでは足さない） |

補助の中を壊す確認（呼び出し側の確認ではなく、補助が使われていることの確認）。置き換え後の写しで 1 つずつ入れ、どれも失敗するテストがあること。

| 名前 | 壊し方 |
| --- | --- |
| `helper-title` | `itemFixture` の `title` を固定値にする |
| `helper-columnId` | `itemFixture` の `columnId` を固定値にする |
| `helper-showModal` | `stubDialog` の `showModal` で `open` を立てない |
| `helper-restore` | `stubDialog` の戻す関数を空にする |

変異が適用されたことを、差分かスクリプトの確認で見てから実行する（L-175）。

### そのほか

- `npm run build`（CSS の予算の警告は元からある）。
- `node --test scripts/count-code-lines.test.mjs`。
- `git diff` で、`frontend/src` の変更が `*.spec.ts` と `src/app/test/` だけであること。
- `grep -c "HTMLDialogElement.prototype"` が残るのは、`test/` と `description-rich-text.spec.ts` だけであること。

## 気をつける知見

- L-296: 置き換える前に、今の振る舞いを固定する手段（補助のスペック、値の比較、変異の基準）を用意する。
- L-616: `id` と `number`、`position` と `backlogPosition` が同じ値の行では取り違えが分からない。値の比較は、違う値の組（`board card identity`、`singleCardBoard`）も通す。
- L-175: 変異が適用されたことと、基準が成功することを確かめてから結果を読む。
- L-8016: 変異は共通の部品だけでなく、書き換えた呼び出し側の行も対象にする（戻しの呼び出しを 1 行ずつ消す）。
- L-309: 中身の違う差し替えはまとめない。

## 範囲外

- `description-rich-text.spec.ts` の差し替えの整理。
- テストの中に直接書いた `Item` のリテラルと、キーが欠けたリテラル。
- `navigator.clipboard`・`dataTransfer`・`matchMedia` の差し替え、`makeColumns()` などの重複。
- `isolate` の既定を変えること。
