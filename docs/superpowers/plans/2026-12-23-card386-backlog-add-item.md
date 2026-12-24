# バックログの「アイテムを追加」をボードと共通にする Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** バックログの追加フォームを `AddItemPanel` に置き換え、ボードと重複する作成の処理とコピーの配線を 1 か所にする（振る舞いと見た目は変えない）。

**Architecture:** 先に、両画面の追加ダイアログの振る舞いを今のコードで通るテストで固定し、変更前のビルドの計算値を取る。そのあと、部品の共通化、`AddItemDraft`、`createItemCopyActions` の順に置き換える。

**Tech Stack:** Angular 22、RxJS、Vitest、Node 24（`http` と `WebSocket`）、手元の `chrome-headless-shell`。依存の追加とダウンロードはしない。

設計書: `docs/superpowers/specs/2026-12-23-card386-backlog-add-item-design.md`（差の扱い・触らない場所はこちらが正）。

## Global Constraints

- DOM の id、エラー文言、API に送る内容、コンポーネントの公開している名前は変えない。
- 作成の購読に `takeUntilDestroyed` は付けない。
- ガードの条件と評価の順、成功したときの順序は変えない。
- 道具と出力は `C=/private/tmp/claude-501/s/584194714422/scratchpad/c386` に置き、リポジトリに入れない。
- コマンドはリポジトリのルートから始める。1 つのコードの塊を 1 回の呼び出しで実行する（`cd` を次の呼び出しに持ち越さない）。出力先は実行の前に消し、成否は終了コードで見る。
- コミット・push・stash はしない。`git checkout` でファイルを戻さない。動いているコンテナは使わない・止めない。
- Task 1〜4 がそれぞれ 1 つのコミットの単位。Task 5 はリポジトリを変えない。
- コードは、各 Task の diff を `git apply` で当てる（diff はこの文書から取り出す）。Prettier の `--write` はかけない（`board.ts`・`backlog.ts`・2 つの HTML は元から整形の規則に合っていない）。
- 気をつける知見: L-296、L-309、L-1216、L-1610、L-7600、L-7796、L-7797、L-7935。

ローカルレビューで、次の 2 つを diff のあとに足した: `board-split-wiring.spec.ts` の先頭のコメント（バックログも対象になった）と、`README.md` の構成の説明。

このプランの diff・テストの件数・変異の結果・比較の結果は、`frontend/` の写しで実行して確かめた（変更前は 194 ファイル / 2544 件、Task 1 以降は 195 ファイル / 2573 件）。

---

### Task 1: 変更前の見た目を取り、両画面の振る舞いをテストで固定する

**Files:**
- Create: `frontend/src/app/add-item-screens.spec.ts`
- Modify: `frontend/src/app/board-split-wiring.spec.ts`（アイテムのフォームの 6 ケースを両画面で回す。列のフォームとメニューのケースは変えない）

**Interfaces:**
- Consumes: 今の `Board`・`Backlog` の公開している名前だけ。
- Produces: `$C/before/`、`$C/before.json`、29 件の追加のテスト。

比較の道具（`$C` に作成済み）:

| ファイル | 内容 |
| --- | --- |
| `server.mjs` | `c385/server.mjs` のコピー。`dist/browser` を配信し、`/api` は固定の応答を返す。`POST /api/items` は応答が無いので 404 になる |
| `capture.mjs <dist> <out.json>` | ボードとバックログ × 幅 1280 / 375 で追加ダイアログを開き、開いた直後・空で送信・添付を 1 件選んだあと・作成の失敗の 4 状態（合わせて 16 個）を撮る。`body` 以下の全要素の計算値・位置・属性・文字、開いた直後の `activeElement` の id、ダイアログ内の入力とボタンの `:hover` / `:focus` / `:focus-visible`。要素のパスは `app-add-item-panel` の子をその位置に並べて数え、その要素と `script` は外す。属性は `_ng*` と `selectid` を外す。状態ごとの目印の要素が 1 つでなければ終了コード 1 |
| `diff.mjs <a.json> <b.json>` | 差（要素の過不足を含む）が 1 つでもあれば終了コード 1 |

`selectid` を外すのは、テンプレートの選択の要素に静的な属性として出ていた `selectid="…"` が、束縛にすると DOM に出なくなるためである（id ではなく、CSS もテストも参照しない）。

`$C` の道具が消えていた場合は、`/private/tmp/claude-501/s/584194714422/scratchpad/c385/` の 3 つを写し、上の表のとおりに直す。

- [ ] **Step 1: 変更前であることを確かめる。** `git status --short -- frontend` が何も出さない。
- [ ] **Step 2: 変更前をビルドする。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; rm -rf $C/before $C/before.json $C/before2.json
cd frontend && npm run build -- --output-path $C/before > $C/build-before.log 2>&1; echo build=$?
```

期待: `build=0`。

- [ ] **Step 3: 取得し、同じ版どうしで差が無いことを確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; cd $C
node capture.mjs before before.json && node capture.mjs before before2.json && node diff.mjs before.json before2.json; echo compare=$?
```

期待: 16 行の一覧（`focus=card-title` と `focus=backlog-card-title`）、`未定義の /api: POST /api/items` だけ、`snapshots=16 差=0`、`compare=0`。

- [ ] **Step 4: テストを足す。** 変えるのはスペックだけなので、今のコードのままで通る。

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; mkdir -p $C
rm -f $C/task1.patch
python3 -I - docs/superpowers/plans/2026-12-23-card386-backlog-add-item.md task1 > $C/task1.patch <<'EOF'
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
EOF
git apply --check $C/task1.patch && git apply $C/task1.patch; echo apply=$?
```

期待: `apply=0`。失敗したら、何も適用されていない。原因（先の Task の抜け、プランの行末の空白が消えた、など）を直してから、もう一度実行する。

<!-- patch:task1 -->
```diff
diff --git a/frontend/src/app/add-item-screens.spec.ts b/frontend/src/app/add-item-screens.spec.ts
new file mode 100644
index 00000000..31c63feb
--- /dev/null
+++ b/frontend/src/app/add-item-screens.spec.ts
@@ -0,0 +1,323 @@
+import { ComponentFixture, TestBed } from '@angular/core/testing';
+import { provideRouter } from '@angular/router';
+import { of, Subject } from 'rxjs';
+import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
+import { Api } from './api';
+import { ATTACHMENT_IMAGE_BUSY_HINT } from './attachment-image';
+import { Backlog } from './backlog';
+import { Board } from './board';
+import { ProjectBoardCache } from './project-board-cache';
+import { ProjectSession } from './project-session';
+
+/** #386: what both add-item dialogs do, fixed before the two screens share one implementation. */
+const columns = [{ id: 1, name: 'Todo', position: 0 }];
+const createdCard = {
+  id: 10,
+  number: 5,
+  projectId: 1,
+  columnId: 1,
+  title: 'New',
+  description: '',
+  position: 0,
+};
+
+const makeApi = () => ({
+  backlog: () => of({ items: [] }),
+  board: () => of({ columns, items: [], settings: { cardLayout: 'pack', activeProjectId: 1 } }),
+  createItem: vi.fn(),
+  uploadAttachment: vi.fn(),
+  listCommandTemplates: () => of({ templates: [] }),
+  listItemTemplates: vi.fn(() =>
+    of({
+      templates: [{ id: 3, name: 'bug', titleTemplate: '[bug] ', descriptionTemplate: 'steps' }],
+    }),
+  ),
+  listItemCommandTemplatesByNumber: () => of({ templates: [] }),
+  listLabels: () => of({ labels: [{ id: 7, name: 'ui', color: 'red' }] }),
+  listFilter: () =>
+    of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
+  putListFilter: (f: unknown) => of(f),
+});
+
+const screens = [
+  {
+    name: 'Board',
+    component: Board,
+    prefix: '',
+    listed: (c: Board | Backlog) => (c as Board).data().items,
+    cached: (cache: ProjectBoardCache) => cache.getBoardSnapshot(1)?.items,
+  },
+  {
+    name: 'Backlog',
+    component: Backlog,
+    prefix: 'backlog-',
+    listed: (c: Board | Backlog) => (c as Backlog).items(),
+    cached: (cache: ProjectBoardCache) => cache.getBacklog(1),
+  },
+];
+
+const pdf = (name: string) => new File(['x'], name, { type: 'application/pdf' });
+
+function pasteEvent(files: File[]): Event {
+  const event = new Event('paste', { bubbles: true, cancelable: true });
+  Object.defineProperty(event, 'clipboardData', {
+    value: { getData: () => 'text', files, items: [], types: [] },
+  });
+  return event;
+}
+
+describe.each(screens)(
+  '$name add-item dialog (#386)',
+  ({ name, component, prefix, listed, cached }) => {
+    let api: ReturnType<typeof makeApi>;
+    let f: ComponentFixture<Board | Backlog>;
+    let restoreDialog: () => void;
+
+    beforeEach(() => {
+      const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
+        showModal?: () => void;
+        close?: () => void;
+      };
+      const { showModal, close } = proto;
+      proto.showModal = function () {
+        this.open = true;
+      };
+      proto.close = function () {
+        this.open = false;
+      };
+      restoreDialog = () => {
+        proto.showModal = showModal;
+        proto.close = close;
+      };
+      api = makeApi();
+    });
+
+    afterEach(() => {
+      TestBed.resetTestingModule();
+      restoreDialog();
+    });
+
+    async function settle() {
+      f.detectChanges();
+      await f.whenStable();
+      f.detectChanges();
+    }
+    async function open() {
+      TestBed.configureTestingModule({
+        imports: [component],
+        providers: [provideRouter([]), { provide: Api, useValue: api }],
+      });
+      TestBed.inject(ProjectSession).activeId.set(1);
+      f = TestBed.createComponent<Board | Backlog>(component);
+      await settle();
+      f.componentInstance.openItem();
+      await settle();
+    }
+    const q = <T extends Element = HTMLElement>(selector: string) =>
+      f.nativeElement.querySelector(selector) as T;
+    const title = () => q<HTMLInputElement>(`#${prefix}card-title`);
+    const description = () => q<HTMLTextAreaElement>(`#${prefix}card-description`);
+    const template = () => q<HTMLSelectElement>(`#${prefix}item-template`);
+    const fileInput = () => q<HTMLInputElement>('.create-pending-attach input');
+    async function type(input: HTMLInputElement | HTMLTextAreaElement, value: string) {
+      input.value = value;
+      input.dispatchEvent(new Event('input'));
+      await settle();
+    }
+    async function selectFile(file: File) {
+      Object.defineProperty(fileInput(), 'files', { configurable: true, value: [file] });
+      fileInput().dispatchEvent(new Event('change'));
+      await settle();
+    }
+    /** Opens with a title, a label and an attachment, and a createItem that is still pending. */
+    async function openFilled() {
+      const pending = new Subject<typeof createdCard>();
+      api.createItem.mockReturnValue(pending);
+      await open();
+      await type(title(), 'New');
+      q<HTMLButtonElement>('.modal .picker-option').click();
+      await selectFile(pdf('a.pdf'));
+      return pending;
+    }
+
+    it('ties the three ids to their labels', async () => {
+      await open();
+      for (const id of ['item-template', 'card-title', 'card-description']) {
+        expect(q(`.modal #${prefix}${id}`)).toBeTruthy();
+        expect(q(`.modal label[for="${prefix}${id}"]`)).toBeTruthy();
+      }
+    });
+
+    it('cannot be closed while saving', async () => {
+      const pending = await openFilled();
+      f.componentInstance.addItem();
+      await settle();
+      const closeButton = q<HTMLButtonElement>('.modal-header button');
+      expect(closeButton.disabled).toBe(true);
+      f.componentInstance.close();
+      await settle();
+      expect(q('dialog')).toBeTruthy();
+      expect(f.componentInstance.newItemLabelIds()).toEqual([7]);
+      pending.complete();
+    });
+
+    it('reflects the created item into the list and the cache, and closes the dialog', async () => {
+      api.createItem.mockReturnValue(of(createdCard));
+      await open();
+      await type(title(), 'New');
+      f.componentInstance.addItem();
+      await settle();
+      const cache = TestBed.inject(ProjectBoardCache);
+      expect(listed(f.componentInstance).map((c) => c.number)).toEqual([5]);
+      expect(cached(cache)?.map((c) => c.number)).toEqual([5]);
+      expect(q('dialog')).toBeNull();
+    });
+
+    it('uploads the attachment even when the screen is destroyed before the answer', async () => {
+      api.uploadAttachment.mockReturnValue(of({ id: 1 }));
+      const pending = await openFilled();
+      f.componentInstance.addItem();
+      f.destroy();
+      pending.next(createdCard);
+      pending.complete();
+      await vi.waitFor(() =>
+        expect(api.uploadAttachment).toHaveBeenCalledWith(5, expect.any(File), 'description', 1),
+      );
+    });
+
+    it('clears the labels and the attachment before the upload, and ends saving after it starts', async () => {
+      const pending = await openFilled();
+      const seen: unknown[] = [];
+      api.uploadAttachment.mockImplementation(() => {
+        const c = f.componentInstance;
+        seen.push([
+          c.saving(),
+          c.itemForm.disabled,
+          c.newItemLabelIds(),
+          c.pendingFiles(),
+          c.modal(),
+        ]);
+        return of({ id: 1 });
+      });
+      f.componentInstance.addItem();
+      pending.next(createdCard);
+      expect(seen).toEqual([[true, true, [], [], null]]);
+      pending.complete();
+      expect(f.componentInstance.saving()).toBe(false);
+      expect(f.componentInstance.itemForm.enabled).toBe(true);
+    });
+
+    it('does not create while the project is switching', async () => {
+      await open();
+      await type(title(), 'New');
+      TestBed.inject(ProjectSession).switching.set(true);
+      f.componentInstance.addItem();
+      expect(api.createItem).not.toHaveBeenCalled();
+    });
+
+    it(`${name === 'Board' ? 'does not create' : 'still creates'} while a reorder is being saved`, async () => {
+      api.createItem.mockReturnValue(new Subject<never>());
+      await open();
+      await type(title(), 'New');
+      f.componentInstance.reordering.set(true);
+      f.componentInstance.addItem();
+      expect(api.createItem).toHaveBeenCalledTimes(name === 'Board' ? 0 : 1);
+    });
+
+    it('forgets everything of the previous time when opened again', async () => {
+      api.createItem.mockReturnValue(new Subject<never>());
+      await open();
+      template().value = '3';
+      template().dispatchEvent(new Event('change'));
+      await settle();
+      q<HTMLButtonElement>('.modal .picker-option').click();
+      await selectFile(pdf('a.pdf'));
+      f.componentInstance.createPending.setHint('hint');
+      f.componentInstance.formError.set('失敗');
+      await type(title(), '');
+      f.componentInstance.addItem();
+      await settle();
+      expect(f.nativeElement.querySelectorAll('.modal .form-error')).toHaveLength(2);
+      await type(title(), 'x');
+
+      f.componentInstance.close();
+      await settle();
+      // close() empties the labels itself: put one back so that only the reopening can clear it.
+      f.componentInstance.newItemLabelIds.set([7]);
+      api.listItemTemplates.mockClear();
+      f.componentInstance.openItem();
+      await settle();
+
+      expect(api.listItemTemplates).toHaveBeenCalledTimes(1);
+      expect(f.componentInstance.itemTemplates.selectedId()).toBeNull();
+      expect(template().value).toBe('');
+      expect(title().value).toBe('');
+      expect(description().value).toBe('');
+      expect(q('.modal .form-error')).toBeNull();
+      expect(q('.modal .pending-hint')).toBeNull();
+      expect(q('.modal .create-pending-file')).toBeNull();
+      expect(f.componentInstance.newItemLabelIds()).toEqual([]);
+      expect(q('.modal .picker-option').getAttribute('aria-pressed')).not.toBe('true');
+    });
+
+    it('leaves a text-only paste to the browser', async () => {
+      await open();
+      const event = pasteEvent([]);
+      description().dispatchEvent(event);
+      expect(event.defaultPrevented).toBe(false);
+    });
+
+    it('empties the file input so that the same file can be selected again', async () => {
+      await open();
+      Object.defineProperty(fileInput(), 'value', {
+        configurable: true,
+        writable: true,
+        value: 'C:\\fakepath\\a.pdf',
+      });
+      await selectFile(pdf('a.pdf'));
+      expect(fileInput().value).toBe('');
+    });
+
+    it('accepts no paste, selection or removal while saving', async () => {
+      const pending = await openFilled();
+      f.componentInstance.addItem();
+      await settle();
+      description().dispatchEvent(pasteEvent([pdf('b.pdf')]));
+      await selectFile(pdf('c.pdf'));
+      f.componentInstance.removeCreatePendingAt(0);
+      expect(f.componentInstance.pendingFiles().map((file) => file.name)).toEqual(['a.pdf']);
+      expect(f.componentInstance.pendingHint()).toBe(ATTACHMENT_IMAGE_BUSY_HINT);
+      pending.complete();
+    });
+  },
+);
+
+describe('Board add-item order (#386)', () => {
+  afterEach(() => TestBed.resetTestingModule());
+
+  it('closes the dialog, then measures the cards, then starts the upload', () => {
+    const api = makeApi();
+    api.createItem.mockReturnValue(of(createdCard));
+    const order: string[] = [];
+    api.uploadAttachment.mockImplementation(() => {
+      order.push('upload');
+      return of({ id: 1 });
+    });
+    TestBed.configureTestingModule({
+      imports: [Board],
+      providers: [provideRouter([]), { provide: Api, useValue: api }],
+    });
+    const board = TestBed.createComponent(Board).componentInstance;
+    board.data.set({ ...board.data(), columns });
+    board.loading.set(false);
+    board.openItem();
+    board.itemForm.setValue({ title: 'New', description: '' });
+    board.createPending.seedPending([pdf('a.pdf')]);
+    vi.spyOn(
+      board as unknown as { scheduleCardHeightMeasure(): void },
+      'scheduleCardHeightMeasure',
+    ).mockImplementation(() => order.push(`measure:${board.modal()}`));
+    board.addItem();
+    expect(order).toEqual(['measure:null', 'upload']);
+  });
+});
diff --git a/frontend/src/app/board-split-wiring.spec.ts b/frontend/src/app/board-split-wiring.spec.ts
index 27639801..f500315d 100644
--- a/frontend/src/app/board-split-wiring.spec.ts
+++ b/frontend/src/app/board-split-wiring.spec.ts
@@ -1,4 +1,4 @@
-import { WritableSignal } from '@angular/core';
+import { Type, WritableSignal } from '@angular/core';
 import { ComponentFixture, TestBed } from '@angular/core/testing';
 import { provideRouter } from '@angular/router';
 import { of, Subject, throwError } from 'rxjs';
@@ -42,9 +42,9 @@ const makeApi = () => ({
   putListFilter: (f: unknown) => of(f),
 });
 
-describe('Board split wiring (#326)', () => {
+function setUpScreen() {
   let api: ReturnType<typeof makeApi>;
-  let f: ComponentFixture<Board>;
+  let f: ComponentFixture<Board | Backlog>;
   let restoreDialog: () => void;
 
   beforeEach(() => {
@@ -78,13 +78,13 @@ describe('Board split wiring (#326)', () => {
     await f.whenStable();
     f.detectChanges();
   }
-  async function render() {
+  async function render(screen: Type<Board | Backlog> = Board) {
     TestBed.configureTestingModule({
-      imports: [Board],
+      imports: [screen],
       providers: [provideRouter([]), { provide: Api, useValue: api }],
     });
     TestBed.inject(ProjectSession).activeId.set(1);
-    f = TestBed.createComponent(Board);
+    f = TestBed.createComponent(screen);
     await settle();
   }
   const q = <T extends Element = HTMLElement>(selector: string) =>
@@ -99,40 +99,39 @@ describe('Board split wiring (#326)', () => {
     q<HTMLFormElement>('.modal form').dispatchEvent(new Event('submit'));
     await settle();
   }
-  async function openItemForm() {
+  async function openItemForm(screen: Type<Board | Backlog> = Board) {
+    await render(screen);
     f.componentInstance.openItem();
     await settle();
   }
 
-  it('submits the column form', async () => {
-    await render();
-    q<HTMLButtonElement>('.add-column-tile').click();
-    await settle();
-    await type('#column-name', ' Review ');
-    await submit();
-    expect(api.createColumn).toHaveBeenCalledWith('Review');
-    expect(q('.modal .form-actions button').textContent).toContain('追加中…');
-  });
+  return {
+    render,
+    openItemForm,
+    q,
+    type,
+    submit,
+    settle,
+    api: () => api,
+    fixture: () => f,
+  };
+}
 
-  it('shows the column name error on an empty submit', async () => {
-    await render();
-    q<HTMLButtonElement>('.add-column-tile').click();
-    await settle();
-    await submit();
-    expect(q('.modal .form-error').textContent).toContain('列名を1〜60文字で入力してください。');
-    expect(api.createColumn).not.toHaveBeenCalled();
-  });
+describe.each([
+  { name: 'Board', component: Board, prefix: '' },
+  { name: 'Backlog', component: Backlog, prefix: 'backlog-' },
+])('$name add-item form wiring (#326, #386)', ({ component, prefix }) => {
+  const { openItemForm, q, type, submit, settle, api, fixture } = setUpScreen();
 
   it('shows the title error, the save in progress and the failure of the item form', async () => {
     const pending = new Subject<never>();
-    api.createItem.mockReturnValue(pending);
-    await render();
-    await openItemForm();
+    api().createItem.mockReturnValue(pending);
+    await openItemForm(component);
     await submit();
     expect(q('.modal .form-error').textContent).toContain(
       'タイトルを1〜200文字で入力してください。',
     );
-    await type('#card-title', 'T');
+    await type(`#${prefix}card-title`, 'T');
     await submit();
     const button = q<HTMLButtonElement>('.modal .form-actions button');
     expect(button.disabled).toBe(true);
@@ -144,9 +143,8 @@ describe('Board split wiring (#326)', () => {
   });
 
   it('disables the attachment controls while a file is read and shows the hint', async () => {
-    await render();
-    await openItemForm();
-    const pending = f.componentInstance.createPending as unknown as {
+    await openItemForm(component);
+    const pending = fixture().componentInstance.createPending as unknown as {
       _pendingBusy: WritableSignal<boolean>;
       _pendingHint: WritableSignal<string>;
     };
@@ -159,8 +157,7 @@ describe('Board split wiring (#326)', () => {
   });
 
   it('queues pasted and selected files and removes them', async () => {
-    await render();
-    await openItemForm();
+    await openItemForm(component);
     const paste = new Event('paste', { bubbles: true, cancelable: true });
     Object.defineProperty(paste, 'clipboardData', {
       value: {
@@ -170,7 +167,7 @@ describe('Board split wiring (#326)', () => {
         types: [],
       },
     });
-    q('#card-description').dispatchEvent(paste);
+    q(`#${prefix}card-description`).dispatchEvent(paste);
     await settle();
     const input = q<HTMLInputElement>('.create-pending-attach input');
     Object.defineProperty(input, 'files', {
@@ -180,7 +177,7 @@ describe('Board split wiring (#326)', () => {
     input.dispatchEvent(new Event('change'));
     await settle();
     const names = () =>
-      Array.from(f.nativeElement.querySelectorAll('.create-pending-file span')).map(
+      Array.from(fixture().nativeElement.querySelectorAll('.create-pending-file span')).map(
         (el) => (el as HTMLElement).textContent,
       );
     expect(names()).toEqual(['paste.pdf', 'pick.pdf']);
@@ -190,25 +187,23 @@ describe('Board split wiring (#326)', () => {
   });
 
   it('applies the selected item template to the form, outside the form element', async () => {
-    await render();
-    await openItemForm();
-    const select = q<HTMLSelectElement>('#item-template');
+    await openItemForm(component);
+    const select = q<HTMLSelectElement>(`#${prefix}item-template`);
     expect(select.closest('form')).toBeNull();
     select.value = '3';
     select.dispatchEvent(new Event('change'));
     await settle();
-    expect(q<HTMLInputElement>('#card-title').value).toBe('[bug] ');
-    expect(q<HTMLTextAreaElement>('#card-description').value).toBe('steps');
+    expect(q<HTMLInputElement>(`#${prefix}card-title`).value).toBe('[bug] ');
+    expect(q<HTMLTextAreaElement>(`#${prefix}card-description`).value).toBe('steps');
   });
 
   it('sends the picked labels with the new item', async () => {
-    await render();
-    await openItemForm();
-    await type('#card-title', 'T');
-    q<HTMLButtonElement>('.picker-option').click();
+    await openItemForm(component);
+    await type(`#${prefix}card-title`, 'T');
+    q<HTMLButtonElement>('.modal .picker-option').click();
     await settle();
     await submit();
-    expect(api.createItem).toHaveBeenCalledWith({
+    expect(api().createItem).toHaveBeenCalledWith({
       title: 'T',
       description: '',
       columnId: 1,
@@ -217,15 +212,45 @@ describe('Board split wiring (#326)', () => {
   });
 
   it('retries loading the labels', async () => {
-    api.listLabels.mockReturnValueOnce(throwError(() => ({ status: 500 })) as never);
-    await render();
-    await openItemForm();
-    const before = api.listLabels.mock.calls.length;
-    const retry = q<HTMLButtonElement>('.picker-retry');
+    api().listLabels.mockReturnValueOnce(throwError(() => ({ status: 500 })) as never);
+    await openItemForm(component);
+    const before = api().listLabels.mock.calls.length;
+    const retry = q<HTMLButtonElement>('.modal .picker-retry');
     retry.click();
     await settle();
-    expect(api.listLabels.mock.calls.length).toBe(before + 1);
-    expect(q('.picker-option')).toBeTruthy();
+    expect(api().listLabels.mock.calls.length).toBe(before + 1);
+    expect(q('.modal .picker-option')).toBeTruthy();
+  });
+});
+
+describe('Board split wiring (#326)', () => {
+  const screen = setUpScreen();
+  const { render, q, type, submit, settle } = screen;
+  let api: ReturnType<typeof makeApi>;
+  let f: ComponentFixture<Board | Backlog>;
+  beforeEach(() => (api = screen.api()));
+  const open = async (component?: Type<Board | Backlog>) => {
+    await render(component);
+    f = screen.fixture();
+  };
+
+  it('submits the column form', async () => {
+    await open();
+    q<HTMLButtonElement>('.add-column-tile').click();
+    await settle();
+    await type('#column-name', ' Review ');
+    await submit();
+    expect(api.createColumn).toHaveBeenCalledWith('Review');
+    expect(q('.modal .form-actions button').textContent).toContain('追加中…');
+  });
+
+  it('shows the column name error on an empty submit', async () => {
+    await open();
+    q<HTMLButtonElement>('.add-column-tile').click();
+    await settle();
+    await submit();
+    expect(q('.modal .form-error').textContent).toContain('列名を1〜60文字で入力してください。');
+    expect(api.createColumn).not.toHaveBeenCalled();
   });
 
   async function openMenu() {
@@ -241,7 +266,7 @@ describe('Board split wiring (#326)', () => {
     ['outside click', () => document.body.click()],
     ['Escape', () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))],
   ])('closes the command menu on %s', async (_, act) => {
-    await render();
+    await open();
     await openMenu();
     act();
     await settle();
@@ -261,7 +286,7 @@ describe('Board split wiring (#326)', () => {
     );
     vi.stubGlobal('navigator', { clipboard: { write } });
     api.listItemCommandTemplatesByNumber.mockReturnValue(of({ templates: [commandTemplates[0]] }));
-    await render();
+    await open();
     q<HTMLButtonElement>('.copy-command-button').click();
     window.dispatchEvent(new Event('scroll'));
     finish();
@@ -274,13 +299,8 @@ describe('Board split wiring (#326)', () => {
   it.each([
     ['Board', Board],
     ['Backlog', Backlog],
-  ] as const)('positions the %s command menu as fixed under its button', async (_, screen) => {
-    TestBed.configureTestingModule({
-      imports: [screen],
-      providers: [provideRouter([]), { provide: Api, useValue: api }],
-    });
-    TestBed.inject(ProjectSession).activeId.set(1);
-    f = TestBed.createComponent(screen as typeof Board);
+  ] as const)('positions the %s command menu as fixed under its button', async (_, component) => {
+    await open(component);
     document.body.appendChild(f.nativeElement);
     await settle();
     await openMenu();
```

- [ ] **Step 5: 確認する。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; cd frontend
rm -rf $C/dist $C/test.log $C/build.log $C/tsc-app.log $C/tsc-spec.log
npm test -- --watch=false > $C/test.log 2>&1; echo test=$?
sed 's/\x1b\[[0-9;]*m//g' $C/test.log | grep -E '^ +(Test Files|Tests) '
npm run build -- --output-path $C/dist > $C/build.log 2>&1; echo build=$?
for p in app spec; do
  npx tsc --noEmit --noUnusedLocals -p tsconfig.$p.json > $C/tsc-$p.log 2>&1
  echo tsc-$p TS6133=$(grep -c TS6133 $C/tsc-$p.log) other=$(grep 'error TS' $C/tsc-$p.log | grep -vc TS6133)
done
```

期待: `test=0`、`Test Files 195 passed`、`Tests 2573 passed`、`build=0`（`board.css`・`item-detail.css` の予算の警告は元からある）、`tsc-app TS6133=7 other=0`、`tsc-spec TS6133=15 other=0`。

- [ ] **Step 6: 差分を残す。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; rm -f $C/idx $C/task1.diff $C/task1.tree
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src && GIT_INDEX_FILE=$C/idx git write-tree > $C/task1.tree \
  && git diff HEAD $(cat $C/task1.tree) > $C/task1.diff; echo snapshot=$?
git diff --stat HEAD $(cat $C/task1.tree)
```

期待: `snapshot=0`。一覧は、この Task の Files だけ。別の索引（`$C/idx`）を使うので、リポジトリの索引とブランチは変わらない。`task1.diff` はこの Task の分だけで、新しいファイルも含む。

- [ ] **Step 7: 壊すと落ちることを確かめる。** 次の内容を `$C/mutate.py` に置く（作成済み。同じ内容である）。このスクリプトは Task 2〜4 でも使う。写し（`$C/mutate.bak`）を取って戻し、`filecmp` で一致を確かめる。

```python
# 使い方（リポジトリのルートで）: python3 -I mutate.py <task1|task2|task3|task4>
# 1 つずつ壊し、テスト（task2 の N3 はビルド）が落ちることを見て、写しから戻して一致を確かめる。
import filecmp, re, shutil, subprocess, sys

A = 'frontend/src/app/'
TEST = ['node', 'scripts/run-ng-test.mjs', '--watch=false']
C = '/private/tmp/claude-501/s/584194714422/scratchpad/c386'
BUILD = ['npx', 'ng', 'build', '--output-path', C + '/mut-dist']

M = {
 'task1': [
  ('M1', 'backlog.html', '[disabled]="saving() || pendingBusy()"\n            (change)', '(change)'),
  ('M2', 'backlog.ts', '    this.createPending.clear();\n', ''),
  ('M3', 'board.ts', 'this.modal.set(null);\n          this.scheduleCardHeightMeasure();\n', 'this.scheduleCardHeightMeasure();\n          this.modal.set(null);\n'),
  ('M4', 'board.ts', 'finalize(() => {\n          this.saving.set(false);\n          this.itemForm.enable', 'takeUntilDestroyed(this.destroyRef),\n        finalize(() => {\n          this.saving.set(false);\n          this.itemForm.enable'),
  ('M5', 'backlog.ts', '          this.rememberBacklogCache(this.items(), this.columns());\n          this.newItemLabelIds', '          this.newItemLabelIds'),
  ('M6', 'backlog.ts', 'this.itemForm.invalid || this.saving() || this.projectSession.switching()', 'this.itemForm.invalid || this.saving() || this.reordering() || this.projectSession.switching()'),
  ('M7', 'backlog.ts', "    if (input) input.value = '';\n", ''),
  ('M8', 'board.ts', '    if (!files.length) return;\n    event.preventDefault();\n', '    event.preventDefault();\n    if (!files.length) return;\n'),
  ('M9', 'board.html', '(click)="close()" [disabled]="saving()"', '(click)="close()"'),
  ('M10', 'board.ts', '          this.newItemLabelIds.set([]);\n          const files', '          const files'),
  ('M11', 'backlog.html', '<label for="backlog-card-title">', '<label for="card-title">'),
  ('M12', 'backlog.ts', 'this.itemForm.invalid || this.saving() || this.projectSession.switching()', 'this.itemForm.invalid || this.saving()'),
  ('M13', 'backlog.html', '(applied)="onItemTemplateApplied($event)"', ''),
  ('M14', 'board.ts', '    this.newItemLabelIds.set([]);\n    this.createPending.clear();\n', '    this.createPending.clear();\n'),
 ],
 'task2': [
  ('N1', 'backlog.html', 'idPrefix="backlog-"', 'idPrefix=""'),
  ('N2', 'backlog.html', '        (labelIdsChange)="newItemLabelIds.set($event)"\n', ''),
  ('N3', 'backlog.html', '        [error]="formError()"\n', ''),
 ],
 'task3': [
  ('D1', 'add-item-draft.ts', '          options.closeDialog();\n          options.afterClose?.();\n', '          options.afterClose?.();\n          options.closeDialog();\n'),
  ('D2', 'add-item-draft.ts', '          this.labelIds.set([]);\n          const files', '          const files'),
  ('D3', 'add-item-draft.ts', '    this.pending.clear();\n', ''),
  ('D4', 'backlog.ts', 'blocked: () => this.projectSession.switching(),', 'blocked: () => this.reordering() || this.projectSession.switching(),'),
  ('D5', 'add-item-draft.ts', '          this.form.enable({ emitEvent: false });\n', ''),
  ('D6', 'add-item-draft.ts', "    this.form.reset({ title: '', description: '' });\n", ''),
  ('D7', 'add-item-draft.ts', '    this.titleErrorArmed.set(false);\n', ''),
  ('D8', 'add-item-draft.ts', "    this.deps.formError.set('');\n", ''),
  ('D9', 'add-item-draft.ts', '    this.labelIds.set([]);\n    this.pending.clear();\n', '    this.pending.clear();\n'),
  ('D10', 'add-item-draft.ts', '    this.deps.itemTemplates.resetSelection();\n', ''),
  ('D11', 'add-item-draft.ts', '    this.deps.itemTemplates.load(this.deps.projectSession.activeId());\n', ''),
 ],
 'task4': [
  ('C1', 'item-copy-actions.ts', 'new CopyCommandFeedback(destroyRef, copyStatus)', 'new CopyCommandFeedback(destroyRef)'),
  ('C2', 'item-copy-actions.ts', 'linkCopy.copyItemNumber(number, origin, scopedProjectId(projectId))', 'linkCopy.copyItemNumber(number, origin)'),
 ],
}

bad = []
for name, file, old, new in M[sys.argv[1]]:
    path, bak = A + file, f'{C}/mutate.bak'
    src = open(path).read()
    assert src.count(old) == 1, (name, src.count(old))
    shutil.copyfile(path, bak)
    try:
        open(path, 'w').write(src.replace(old, new))
        r = subprocess.run(BUILD if name == 'N3' else TEST, cwd='frontend', capture_output=True, text=True)
    finally:
        shutil.copyfile(bak, path)
    assert filecmp.cmp(bak, path, shallow=False), name
    out = re.sub(r'\x1b\[[0-9;]*m', '', r.stdout + r.stderr)
    open(f'{C}/mutate-{name}.log', 'w').write(out)
    failed = sorted({l.strip() for l in out.splitlines() if re.match(r'\s*(FAIL|✘|\[ERROR\]) ', l)})
    print(name, 'exit', r.returncode)
    for line in failed:
        print('   ', line)
    if r.returncode == 0 or not failed:
        bad.append(name)
print('落ちなかった:', bad)
sys.exit(1 if bad else 0)
```

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; python3 -I $C/mutate.py task1; echo mutate=$?
rm -f $C/idx && GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src \
  && test "$(GIT_INDEX_FILE=$C/idx git write-tree)" = "$(cat $C/task1.tree)"; echo same=$?
```

期待: `落ちなかった: []`、`mutate=0`、`same=0`（新しいファイルも含めて、差分を残した時点の内容に戻っている）。テストを順に回すので時間がかかる。バックグラウンドで実行する。同時に複数走らせない（負荷で無関係のテストが時間切れになる）。下の表のテストが落ちた一覧にあることを確かめる。表に無いテストが時間切れ（ログに `timed out`）で混ざっていても、数えない。

| 変異 | 壊す内容 | 落ちるテスト |
| --- | --- | --- |
| M1 | バックログのファイル入力の `[disabled]` を消す | wiring（Backlog）`disables the attachment controls …` |
| M2 | バックログの `openItem` の `createPending.clear()` を消す | screens（Backlog）`forgets everything …`、`backlog.spec` の open-clear |
| M3 | ボードの計測を `modal.set(null)` の前にする | `closes the dialog, then measures …` |
| M4 | ボードの作成の購読に `takeUntilDestroyed` を付ける | screens（Board）`uploads the attachment even when …destroyed…` |
| M5 | バックログの作成後の `rememberBacklogCache` を消す | screens（Backlog）`reflects the created item …`、`backlog-cached-return.spec` の追加 |
| M6 | バックログの `addItem` のガードに `reordering` を足す | screens（Backlog）`still creates while a reorder …` |
| M7 | バックログの `input.value = ''` を消す | screens（Backlog）`empties the file input …` |
| M8 | ボードの `preventDefault` を件数の確認の前にする | screens（Board）`leaves a text-only paste …` |
| M9 | ボードの × の `[disabled]` を消す | screens（Board）`cannot be closed while saving` |
| M10 | ボードの成功時の `newItemLabelIds.set([])` を消す | screens（Board）`clears the labels and the attachment before the upload …` |
| M11 | バックログのタイトルの `label for` を変える | screens（Backlog）`ties the three ids …` |
| M12 | バックログの `addItem` のガードから `switching` を消す | screens（Backlog）`does not create while the project is switching` |
| M13 | バックログのテンプレートの `(applied)` を消す | wiring（Backlog）`applies the selected item template …` |
| M14 | ボードの `openItem` の `newItemLabelIds.set([])` を消す | screens（Board）`forgets everything …` |

### Task 2: `AddItemPanel` に `idPrefix` を足し、バックログでも使う

**Files（`frontend/src/app`）:**
- Modify: `add-item-panel.ts`、`add-item-panel.html`、`board.html`、`backlog.html`、`backlog.ts`

**Interfaces:**
- Produces: `AddItemPanel.idPrefix = input.required<string>()`。`error`・`titleErrorArmed`・`pendingHint`・`pendingBusy` も必須の入力になる。
- Consumes: `backlog.ts` の今のフィールドとメソッド（名前は変えない）。

- [ ] **Step 1: 当てる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; mkdir -p $C
rm -f $C/task2.patch
python3 -I - docs/superpowers/plans/2026-12-23-card386-backlog-add-item.md task2 > $C/task2.patch <<'EOF'
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
EOF
git apply --check $C/task2.patch && git apply $C/task2.patch; echo apply=$?
```

期待: `apply=0`。失敗したら、何も適用されていない。原因（先の Task の抜け、プランの行末の空白が消えた、など）を直してから、もう一度実行する。

<!-- patch:task2 -->
```diff
diff --git a/frontend/src/app/add-item-panel.html b/frontend/src/app/add-item-panel.html
index 9e07e94..ff9455c 100644
--- a/frontend/src/app/add-item-panel.html
+++ b/frontend/src/app/add-item-panel.html
@@ -1,18 +1,23 @@
 <app-item-template-create-panel
-  selectId="item-template"
+  [selectId]="idPrefix() + 'item-template'"
   [busy]="saving()()"
   [saving]="saving()"
   (applied)="templateApplied.emit($event)"
 />
 <form [formGroup]="form()" (ngSubmit)="submitted.emit()">
-  <label for="card-title">タイトル <span class="required">必須</span></label
-  ><input id="card-title" formControlName="title" placeholder="何に取り組みますか？" autofocus />
+  <label [attr.for]="idPrefix() + 'card-title'">タイトル <span class="required">必須</span></label
+  ><input
+    [id]="idPrefix() + 'card-title'"
+    formControlName="title"
+    placeholder="何に取り組みますか？"
+    autofocus
+  />
   @if (titleErrorArmed() && form().controls.title.invalid) {
     <p class="form-error">タイトルを1〜200文字で入力してください。</p>
   }
-  <label for="card-description">説明 <span class="optional">任意</span></label
+  <label [attr.for]="idPrefix() + 'card-description'">説明 <span class="optional">任意</span></label
   ><textarea
-    id="card-description"
+    [id]="idPrefix() + 'card-description'"
     formControlName="description"
     rows="4"
     placeholder="タスクの背景や、完了の条件など"
diff --git a/frontend/src/app/add-item-panel.ts b/frontend/src/app/add-item-panel.ts
index 83b6638..32c4fd9 100644
--- a/frontend/src/app/add-item-panel.ts
+++ b/frontend/src/app/add-item-panel.ts
@@ -12,8 +12,8 @@ import { LabelPicker } from './label-picker';
 import { LabelsSession } from './labels-session';
 
 /**
- * The "new item" part of the board's dialog: the template select and the form. The board owns the
- * form, the attachments and the labels picked, and submits.
+ * The "new item" part of the board's and the backlog's dialogs: the template select and the form.
+ * The screen owns the form, the attachments and the labels picked, and submits.
  */
 @Component({
   selector: 'app-add-item-panel',
@@ -23,16 +23,18 @@ import { LabelsSession } from './labels-session';
   styles: ':host { display: contents; }',
 })
 export class AddItemPanel {
+  /** Put before the ids of the template select, the title and the description. */
+  readonly idPrefix = input.required<string>();
   readonly form =
     input.required<FormGroup<{ title: FormControl<string>; description: FormControl<string> }>>();
-  readonly error = input('');
+  readonly error = input.required<string>();
   /** The signal itself: the template select takes it as it is. */
   readonly saving = input.required<WritableSignal<boolean>>();
-  readonly titleErrorArmed = input(false);
+  readonly titleErrorArmed = input.required<boolean>();
   readonly attachmentAccept = input.required<string>();
   readonly pendingFiles = input.required<readonly File[]>();
-  readonly pendingHint = input('');
-  readonly pendingBusy = input(false);
+  readonly pendingHint = input.required<string>();
+  readonly pendingBusy = input.required<boolean>();
   readonly labelIds = input.required<number[]>();
 
   readonly submitted = output<void>();
diff --git a/frontend/src/app/backlog.html b/frontend/src/app/backlog.html
index f62943c..1b495a3 100644
--- a/frontend/src/app/backlog.html
+++ b/frontend/src/app/backlog.html
@@ -231,85 +231,24 @@
           ×
         </button>
       </header>
-      <app-item-template-create-panel
-        selectId="backlog-item-template"
-        [busy]="saving()"
+      <app-add-item-panel
+        idPrefix="backlog-"
+        [form]="itemForm"
+        [error]="formError()"
         [saving]="saving"
-        (applied)="onItemTemplateApplied($event)"
+        [titleErrorArmed]="titleErrorArmed()"
+        [attachmentAccept]="attachmentAccept"
+        [pendingFiles]="pendingFiles()"
+        [pendingHint]="pendingHint()"
+        [pendingBusy]="pendingBusy()"
+        [labelIds]="newItemLabelIds()"
+        (submitted)="addItem()"
+        (templateApplied)="onItemTemplateApplied($event)"
+        (descriptionPaste)="onCreateDescriptionPaste($event)"
+        (filesSelected)="onCreateAttachmentSelected($event)"
+        (fileRemoved)="removeCreatePendingAt($event)"
+        (labelIdsChange)="newItemLabelIds.set($event)"
       />
-      <form [formGroup]="itemForm" (ngSubmit)="addItem()">
-        <label for="backlog-card-title">タイトル <span class="required">必須</span></label
-        ><input
-          id="backlog-card-title"
-          formControlName="title"
-          placeholder="何に取り組みますか？"
-          autofocus
-        />
-        @if (titleErrorArmed() && itemForm.controls.title.invalid) {
-          <p class="form-error">タイトルを1〜200文字で入力してください。</p>
-        }
-        <label for="backlog-card-description">説明 <span class="optional">任意</span></label
-        ><textarea
-          id="backlog-card-description"
-          formControlName="description"
-          rows="4"
-          placeholder="タスクの背景や、完了の条件など"
-          (paste)="onCreateDescriptionPaste($event)"
-        ></textarea>
-        @if (itemForm.controls.description.invalid) {
-          <p class="form-error">説明は10000文字以内で入力してください。</p>
-        }
-        <label class="secondary create-pending-attach">
-          <input
-            type="file"
-            class="sr-only"
-            [accept]="attachmentAccept"
-            multiple
-            [disabled]="saving() || pendingBusy()"
-            (change)="onCreateAttachmentSelected($event)"
-          />
-          ファイルを添付
-        </label>
-        @if (pendingFiles().length) {
-          <ul class="create-pending-files" aria-label="追加する添付">
-            @for (file of pendingFiles(); track $index) {
-              <li class="create-pending-file">
-                <span>{{ file.name }}</span>
-                <button
-                  type="button"
-                  class="secondary"
-                  (click)="removeCreatePendingAt($index)"
-                  [disabled]="saving() || pendingBusy()"
-                >
-                  削除
-                </button>
-              </li>
-            }
-          </ul>
-        }
-        @if (pendingHint()) {
-          <p class="pending-hint" role="alert">{{ pendingHint() }}</p>
-        }
-        <app-label-picker
-          [availableLabels]="labelsSession.labels()"
-          [selectedIds]="newItemLabelIds()"
-          [loaded]="labelsSession.loaded()"
-          [catalogLoaded]="labelsSession.loaded() && !labelsSession.loadError()"
-          [loading]="labelsSession.loading()"
-          [loadError]="labelsSession.loadError()"
-          [disabled]="saving()"
-          (selectedIdsChange)="newItemLabelIds.set($event)"
-          (retryLoad)="labelsSession.load({ force: true })"
-        />
-        @if (formError()) {
-          <p class="form-error" role="alert">{{ formError() }}</p>
-        }
-        <div class="form-actions">
-          <button class="primary" type="submit" [disabled]="saving() || pendingBusy()">
-            {{ saving() ? '追加中…' : 'アイテムを追加' }}
-          </button>
-        </div>
-      </form>
     </section>
   </dialog>
 }
diff --git a/frontend/src/app/backlog.ts b/frontend/src/app/backlog.ts
index ca33538..7b1e027 100644
--- a/frontend/src/app/backlog.ts
+++ b/frontend/src/app/backlog.ts
@@ -19,7 +19,7 @@ import {
   ChangeDetectionStrategy,
 } from '@angular/core';
 import { Location } from '@angular/common';
-import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
+import { FormControl, FormGroup } from '@angular/forms';
 import { Router, RouterLink } from '@angular/router';
 import { EMPTY, Observable, Subscription, finalize, forkJoin, map, mergeMap, tap } from 'rxjs';
 import { mergeBacklogBoardPoll } from './backlog-board-poll';
@@ -57,7 +57,6 @@ import { ListFilterBar } from './list-filter-bar';
 import { ListFilterSession } from './list-filter-session';
 import { LabelCatalogChange, applyLabelCatalogChangeToItems } from './label';
 import { LabelBadges } from './label-badges';
-import { LabelPicker } from './label-picker';
 import { LabelsSession } from './labels-session';
 import { BoardMeta, Item, Column } from './models';
 import { sameJson, startLiveRefresh, zoneAwareTimers } from './live-refresh';
@@ -67,7 +66,6 @@ import { ProjectSession } from './project-session';
 import { bindProjectSwitchReload } from './project-switch-reload';
 import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';
 import { AuthSession } from './auth-session';
-import { ItemTemplateCreatePanel } from './item-template-create-panel';
 import { ItemTemplatesCreateSession } from './item-templates-create-session';
 import { ATTACHMENT_IMAGE_ACCEPT } from './attachment-image';
 import {
@@ -79,6 +77,7 @@ import { clipboardFilesToAttach } from './paste-content';
 import { scopedProjectId } from './api-query';
 import { CommandMenu } from './command-menu';
 import { CommandMenuList } from './command-menu-list';
+import { AddItemPanel } from './add-item-panel';
 
 type RowBounds = { top: number; height: number };
 type RowSnapshot = { elements: HTMLElement[]; bounds: RowBounds[]; scrollOffset: number };
@@ -86,15 +85,13 @@ type RowSnapshot = { elements: HTMLElement[]; bounds: RowBounds[]; scrollOffset:
 @Component({
   selector: 'app-backlog',
   imports: [
-    ReactiveFormsModule,
+    AddItemPanel,
     RouterLink,
     Modal,
     ListFilterBar,
     LabelBadges,
-    LabelPicker,
     CopyFeedbackBanner,
     CommandMenuList,
-    ItemTemplateCreatePanel,
   ],
   templateUrl: './backlog.html',
   styleUrl: './backlog.css',
diff --git a/frontend/src/app/board.html b/frontend/src/app/board.html
index 9b465b9..0280473 100644
--- a/frontend/src/app/board.html
+++ b/frontend/src/app/board.html
@@ -381,6 +381,7 @@
         />
       } @else {
         <app-add-item-panel
+          idPrefix=""
           [form]="itemForm"
           [error]="formError()"
           [saving]="saving"
```

- [ ] **Step 2: 確認する。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; cd frontend
rm -rf $C/dist $C/test.log $C/build.log $C/tsc-app.log $C/tsc-spec.log
npm test -- --watch=false > $C/test.log 2>&1; echo test=$?
sed 's/\x1b\[[0-9;]*m//g' $C/test.log | grep -E '^ +(Test Files|Tests) '
npm run build -- --output-path $C/dist > $C/build.log 2>&1; echo build=$?
for p in app spec; do
  npx tsc --noEmit --noUnusedLocals -p tsconfig.$p.json > $C/tsc-$p.log 2>&1
  echo tsc-$p TS6133=$(grep -c TS6133 $C/tsc-$p.log) other=$(grep 'error TS' $C/tsc-$p.log | grep -vc TS6133)
done
```

期待: `test=0`、`Test Files 195 passed`、`Tests 2573 passed`、`build=0`（`board.css`・`item-detail.css` の予算の警告は元からある）、`tsc-app TS6133=7 other=0`、`tsc-spec TS6133=15 other=0`。

- [ ] **Step 3: 差分を残す。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; rm -f $C/idx $C/task2.diff $C/task2.tree
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src && GIT_INDEX_FILE=$C/idx git write-tree > $C/task2.tree \
  && git diff $(cat $C/task1.tree) $(cat $C/task2.tree) > $C/task2.diff; echo snapshot=$?
git diff --stat $(cat $C/task1.tree) $(cat $C/task2.tree)
```

期待: `snapshot=0`。一覧は、この Task の Files だけ。別の索引（`$C/idx`）を使うので、リポジトリの索引とブランチは変わらない。`task2.diff` はこの Task の分だけで、新しいファイルも含む。

- [ ] **Step 4: 壊すと落ちることを確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; python3 -I $C/mutate.py task2; echo mutate=$?
rm -f $C/idx && GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src \
  && test "$(GIT_INDEX_FILE=$C/idx git write-tree)" = "$(cat $C/task2.tree)"; echo same=$?
```

期待: `落ちなかった: []`、`mutate=0`、`same=0`（新しいファイルも含めて、差分を残した時点の内容に戻っている）。テストを順に回すので時間がかかる。バックグラウンドで実行する。同時に複数走らせない（負荷で無関係のテストが時間切れになる）。下の表のテストが落ちた一覧にあることを確かめる。表に無いテストが時間切れ（ログに `timed out`）で混ざっていても、数えない。

| 変異 | 壊す内容 | 落ちるもの |
| --- | --- | --- |
| N1 | バックログの `idPrefix` を `""` にする | screens・wiring・validation-timing の Backlog の各ケース、`backlog.spec` の `wires the template select …` |
| N2 | バックログの `(labelIdsChange)` を消す | wiring（Backlog）`sends the picked labels …`、screens（Backlog）`cannot be closed while saving` |
| N3 | バックログの `[error]` の束縛を消す | ビルドが `NG8008: Required input 'error'` で失敗する |

### Task 3: 作成の状態と処理を `AddItemDraft` に移す

**Files（`frontend/src/app`）:**
- Create: `add-item-draft.ts`
- Modify: `board.ts`、`backlog.ts`

**Interfaces:**
- Produces: `AddItemDraft`（`form`・`titleErrorArmed`・`labelIds`・`pending`・`attachError`・`reset()`・`paste()`・`selectFiles()`・`removeFile()`・`submit(AddItemSubmit)`）。両コンポーネントは `private readonly addDraft` として持つ。
- Consumes: `CreateItemPendingAttachments` と `uploadCreateItemPendingAttachments`（変えない）。

`addDraft` は `saving` と `formError` の宣言の後ろに置く。別名のフィールド（`itemForm` など）はその直後で、これより前の初期化子から読まない。

- [ ] **Step 1: 当てる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; mkdir -p $C
rm -f $C/task3.patch
python3 -I - docs/superpowers/plans/2026-12-23-card386-backlog-add-item.md task3 > $C/task3.patch <<'EOF'
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
EOF
git apply --check $C/task3.patch && git apply $C/task3.patch; echo apply=$?
```

期待: `apply=0`。失敗したら、何も適用されていない。原因（先の Task の抜け、プランの行末の空白が消えた、など）を直してから、もう一度実行する。

<!-- patch:task3 -->
```diff
diff --git a/frontend/src/app/add-item-draft.ts b/frontend/src/app/add-item-draft.ts
new file mode 100644
index 0000000..8b82059
--- /dev/null
+++ b/frontend/src/app/add-item-draft.ts
@@ -0,0 +1,132 @@
+import { signal, WritableSignal } from '@angular/core';
+import { FormControl, FormGroup } from '@angular/forms';
+import { finalize } from 'rxjs';
+import { Api } from './api';
+import { errorMessage } from './api-error';
+import {
+  CreateItemPendingAttachments,
+  resolveCreateAttachProjectId,
+  uploadCreateItemPendingAttachments,
+} from './create-item-pending-attachments';
+import { textLimit } from './form-validation';
+import { ItemTemplatesCreateSession } from './item-templates-create-session';
+import { Column, Item } from './models';
+import { clipboardFilesToAttach } from './paste-content';
+import { ProjectSession } from './project-session';
+import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';
+
+export type AddItemDraftDeps = {
+  api: Api;
+  projectSession: ProjectSession;
+  itemTemplates: ItemTemplatesCreateSession;
+  saving: WritableSignal<boolean>;
+  formError: WritableSignal<string>;
+};
+
+export type AddItemSubmit = {
+  /** The screen's own guard, asked after the form and `saving`. */
+  blocked: () => boolean;
+  columns: () => Column[];
+  /** Puts the new item into the screen's list and cache; returns the item the attachments go to. */
+  created: (card: Item) => Item;
+  closeDialog: () => void;
+  afterClose?: () => void;
+};
+
+/**
+ * What the board's and the backlog's add-item dialogs share: the form, the labels picked, the
+ * attachments waiting to be uploaded, and creating the item.
+ */
+export class AddItemDraft {
+  readonly form = new FormGroup({
+    title: new FormControl('', { nonNullable: true, validators: [textLimit(200, true)] }),
+    description: new FormControl('', { nonNullable: true, validators: [textLimit(10000)] }),
+  });
+  /** The title error is armed only when the add button was pressed with an invalid title, never by blur (#255). */
+  readonly titleErrorArmed = signal(false);
+  readonly labelIds = signal<number[]>([]);
+  readonly pending = new CreateItemPendingAttachments();
+  /** A failed upload after the item was created; it outlives the dialog. */
+  readonly attachError = signal('');
+
+  constructor(private readonly deps: AddItemDraftDeps) {}
+
+  /** Empties what the last dialog left; the screen opens the dialog after this. */
+  reset() {
+    this.form.reset({ title: '', description: '' });
+    this.titleErrorArmed.set(false);
+    this.deps.formError.set('');
+    this.labelIds.set([]);
+    this.pending.clear();
+    this.deps.itemTemplates.resetSelection();
+    this.deps.itemTemplates.load(this.deps.projectSession.activeId());
+  }
+
+  paste(event: ClipboardEvent) {
+    const files = clipboardFilesToAttach(event.clipboardData);
+    if (!files.length) return;
+    event.preventDefault();
+    void this.pending.queue(files, this.deps.saving());
+  }
+
+  selectFiles(event: Event) {
+    const input = event.target as HTMLInputElement | null;
+    const list = input?.files;
+    if (!list?.length) return;
+    const files = Array.from(list);
+    if (input) input.value = '';
+    void this.pending.queue(files, this.deps.saving());
+  }
+
+  removeFile(index: number) {
+    this.pending.removeAt(index, this.deps.saving());
+  }
+
+  /** No unsubscribe on destroy: an item created after the screen is left still gets its attachments. */
+  submit(options: AddItemSubmit) {
+    const { api, projectSession, saving, formError } = this.deps;
+    if (this.form.controls.title.invalid) this.titleErrorArmed.set(true);
+    if (this.form.invalid || saving() || options.blocked()) return;
+    if (this.pending.blockSubmitIfBusy()) return;
+    const todoId = todoColumnId(options.columns());
+    if (todoId == null) {
+      formError.set(TODO_COLUMN_MISSING);
+      return;
+    }
+    saving.set(true);
+    formError.set('');
+    const value = this.form.getRawValue();
+    const labelIds = this.labelIds();
+    this.form.disable({ emitEvent: false });
+    api
+      .createItem({
+        ...value,
+        title: value.title.trim(),
+        columnId: todoId,
+        ...(labelIds.length > 0 ? { labelIds } : {}),
+      })
+      .pipe(
+        finalize(() => {
+          saving.set(false);
+          this.form.enable({ emitEvent: false });
+        }),
+      )
+      .subscribe({
+        next: (card) => {
+          const item = options.created(card);
+          this.labelIds.set([]);
+          const files = this.pending.takeSnapshotAndClear();
+          const itemNumber = item.number;
+          const projectId = resolveCreateAttachProjectId(item.projectId, projectSession.activeId());
+          options.closeDialog();
+          options.afterClose?.();
+          uploadCreateItemPendingAttachments({
+            files,
+            upload: (file) => api.uploadAttachment(itemNumber, file, 'description', projectId),
+            onFailure: (message) => this.attachError.set(message),
+          });
+        },
+        error: (e) => formError.set(errorMessage(e)),
+      });
+  }
+}
diff --git a/frontend/src/app/backlog.ts b/frontend/src/app/backlog.ts
index 7b1e027..b3d9618 100644
--- a/frontend/src/app/backlog.ts
+++ b/frontend/src/app/backlog.ts
@@ -19,7 +19,6 @@ import {
   ChangeDetectionStrategy,
 } from '@angular/core';
 import { Location } from '@angular/common';
-import { FormControl, FormGroup } from '@angular/forms';
 import { Router, RouterLink } from '@angular/router';
 import { EMPTY, Observable, Subscription, finalize, forkJoin, map, mergeMap, tap } from 'rxjs';
 import { mergeBacklogBoardPoll } from './backlog-board-poll';
@@ -35,7 +34,6 @@ import { computeAutoScrollDelta, computeDropSlot, moveItem, targetIndex } from '
 import { mergeReorderedCards } from './backlog-reorder-merge';
 import { applyBoardDataWithActiveSync } from './board-active-sync';
 import { normalizeBoardMeta } from './board-data';
-import { textLimit } from './form-validation';
 import { formatItemNumber } from './item-number';
 import { viewAccessLabel } from './item-acl';
 import { itemAppPath } from './item-link';
@@ -64,20 +62,14 @@ import { itemsForActiveProject } from './project-items';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
 import { bindProjectSwitchReload } from './project-switch-reload';
-import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';
 import { AuthSession } from './auth-session';
 import { ItemTemplatesCreateSession } from './item-templates-create-session';
 import { ATTACHMENT_IMAGE_ACCEPT } from './attachment-image';
-import {
-  CreateItemPendingAttachments,
-  resolveCreateAttachProjectId,
-  uploadCreateItemPendingAttachments,
-} from './create-item-pending-attachments';
-import { clipboardFilesToAttach } from './paste-content';
 import { scopedProjectId } from './api-query';
 import { CommandMenu } from './command-menu';
 import { CommandMenuList } from './command-menu-list';
 import { AddItemPanel } from './add-item-panel';
+import { AddItemDraft } from './add-item-draft';
 
 type RowBounds = { top: number; height: number };
 type RowSnapshot = { elements: HTMLElement[]; bounds: RowBounds[]; scrollOffset: number };
@@ -139,12 +131,6 @@ export class Backlog implements OnInit {
   readonly listFilter = inject(ListFilterSession);
   readonly labelsSession = inject(LabelsSession);
   readonly managingLabels = signal(false);
-  readonly newItemLabelIds = signal<number[]>([]);
-  readonly createPending = new CreateItemPendingAttachments();
-  readonly pendingFiles = this.createPending.pendingFiles;
-  readonly pendingHint = this.createPending.pendingHint;
-  readonly pendingBusy = this.createPending.pendingBusy;
-  readonly createAttachError = signal('');
   readonly attachmentAccept = ATTACHMENT_IMAGE_ACCEPT;
   private readonly backlogScroll = viewChild<ElementRef<HTMLElement>>('backlogScroll');
   private readonly listContainer = viewChild<ElementRef<HTMLElement>>('listContainer');
@@ -173,6 +159,21 @@ export class Backlog implements OnInit {
   readonly dropSlot = signal<number | null>(null);
   readonly modal = signal<'item' | null>(null);
   readonly formError = signal('');
+  private readonly addDraft = new AddItemDraft({
+    api: this.api,
+    projectSession: this.projectSession,
+    itemTemplates: this.itemTemplates,
+    saving: this.saving,
+    formError: this.formError,
+  });
+  readonly itemForm = this.addDraft.form;
+  readonly titleErrorArmed = this.addDraft.titleErrorArmed;
+  readonly newItemLabelIds = this.addDraft.labelIds;
+  readonly createPending = this.addDraft.pending;
+  readonly pendingFiles = this.createPending.pendingFiles;
+  readonly pendingHint = this.createPending.pendingHint;
+  readonly pendingBusy = this.createPending.pendingBusy;
+  readonly createAttachError = this.addDraft.attachError;
   readonly appliedFilter = computed(() =>
     appliedListFilter(
       this.listFilter.filter('backlog'),
@@ -225,12 +226,6 @@ export class Backlog implements OnInit {
     for (const column of this.columns()) map.set(column.id, column.name);
     return map;
   });
-  readonly itemForm = new FormGroup({
-    title: new FormControl('', { nonNullable: true, validators: [textLimit(200, true)] }),
-    description: new FormControl('', { nonNullable: true, validators: [textLimit(10000)] }),
-  });
-  /** The title error is armed only when the add button was pressed with an invalid title, never by blur (#255). */
-  readonly titleErrorArmed = signal(false);
 
   ngOnInit() {
     this.aiChat.setBacklog();
@@ -547,13 +542,7 @@ export class Backlog implements OnInit {
     ) {
       return;
     }
-    this.itemForm.reset({ title: '', description: '' });
-    this.titleErrorArmed.set(false);
-    this.formError.set('');
-    this.newItemLabelIds.set([]);
-    this.createPending.clear();
-    this.itemTemplates.resetSelection();
-    this.itemTemplates.load(this.projectSession.activeId());
+    this.addDraft.reset();
     this.modal.set('item');
   }
 
@@ -578,73 +567,28 @@ export class Backlog implements OnInit {
   }
 
   onCreateDescriptionPaste(event: ClipboardEvent) {
-    const files = clipboardFilesToAttach(event.clipboardData);
-    if (!files.length) return;
-    event.preventDefault();
-    void this.createPending.queue(files, this.saving());
+    this.addDraft.paste(event);
   }
 
   onCreateAttachmentSelected(event: Event) {
-    const input = event.target as HTMLInputElement | null;
-    const list = input?.files;
-    if (!list?.length) return;
-    const files = Array.from(list);
-    if (input) input.value = '';
-    void this.createPending.queue(files, this.saving());
+    this.addDraft.selectFiles(event);
   }
 
   removeCreatePendingAt(index: number) {
-    this.createPending.removeAt(index, this.saving());
+    this.addDraft.removeFile(index);
   }
 
   addItem() {
-    if (this.itemForm.controls.title.invalid) this.titleErrorArmed.set(true);
-    if (this.itemForm.invalid || this.saving() || this.projectSession.switching()) return;
-    if (this.createPending.blockSubmitIfBusy()) return;
-    const todoId = todoColumnId(this.columns());
-    if (todoId == null) {
-      this.formError.set(TODO_COLUMN_MISSING);
-      return;
-    }
-    this.saving.set(true);
-    this.formError.set('');
-    const value = this.itemForm.getRawValue();
-    const labelIds = this.newItemLabelIds();
-    this.itemForm.disable({ emitEvent: false });
-    this.api
-      .createItem({
-        ...value,
-        title: value.title.trim(),
-        columnId: todoId,
-        ...(labelIds.length > 0 ? { labelIds } : {}),
-      })
-      .pipe(
-        finalize(() => {
-          this.saving.set(false);
-          this.itemForm.enable({ emitEvent: false });
-        }),
-      )
-      .subscribe({
-        next: (card) => {
-          this.items.update((list) => [...list, card]);
-          this.rememberBacklogCache(this.items(), this.columns());
-          this.newItemLabelIds.set([]);
-          const files = this.createPending.takeSnapshotAndClear();
-          const itemNumber = card.number;
-          const projectId = resolveCreateAttachProjectId(
-            card.projectId,
-            this.projectSession.activeId(),
-          );
-          this.modal.set(null);
-          uploadCreateItemPendingAttachments({
-            files,
-            upload: (file) =>
-              this.api.uploadAttachment(itemNumber, file, 'description', projectId),
-            onFailure: (message) => this.createAttachError.set(message),
-          });
-        },
-        error: (e) => this.formError.set(errorMessage(e)),
-      });
+    this.addDraft.submit({
+      blocked: () => this.projectSession.switching(),
+      columns: () => this.columns(),
+      created: (card) => {
+        this.items.update((list) => [...list, card]);
+        this.rememberBacklogCache(this.items(), this.columns());
+        return card;
+      },
+      closeDialog: () => this.modal.set(null),
+    });
   }
 
   private applyCatalogLabelChange(change: LabelCatalogChange) {
diff --git a/frontend/src/app/board.ts b/frontend/src/app/board.ts
index 6ad7763..8054df2 100644
--- a/frontend/src/app/board.ts
+++ b/frontend/src/app/board.ts
@@ -95,21 +95,15 @@ import { ProjectBoardCache } from './project-board-cache';
 import { itemsForActiveProject } from './project-items';
 import { ProjectSession } from './project-session';
 import { bindProjectSwitchReload } from './project-switch-reload';
-import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';
 import { AuthSession } from './auth-session';
 import { isDoneColumnName } from './column-role';
 import { ItemTemplatesCreateSession } from './item-templates-create-session';
 import { ATTACHMENT_IMAGE_ACCEPT } from './attachment-image';
-import {
-  CreateItemPendingAttachments,
-  resolveCreateAttachProjectId,
-  uploadCreateItemPendingAttachments,
-} from './create-item-pending-attachments';
-import { clipboardFilesToAttach } from './paste-content';
 import { scopedProjectId } from './api-query';
 import { ColumnDragDirective } from './column-drag.directive';
 import { AddColumnPanel } from './add-column-panel';
 import { AddItemPanel } from './add-item-panel';
+import { AddItemDraft } from './add-item-draft';
 import { CommandMenu } from './command-menu';
 import { CommandMenuList } from './command-menu-list';
 
@@ -168,12 +162,6 @@ export class Board implements OnInit {
   readonly listFilter = inject(ListFilterSession);
   readonly labelsSession = inject(LabelsSession);
   readonly managingLabels = signal(false);
-  readonly newItemLabelIds = signal<number[]>([]);
-  readonly createPending = new CreateItemPendingAttachments();
-  readonly pendingFiles = this.createPending.pendingFiles;
-  readonly pendingHint = this.createPending.pendingHint;
-  readonly pendingBusy = this.createPending.pendingBusy;
-  readonly createAttachError = signal('');
   readonly attachmentAccept = ATTACHMENT_IMAGE_ACCEPT;
   private readonly boardScroll = viewChild<ElementRef<HTMLElement>>('boardScroll');
   private readonly columnsContainer = viewChild<ElementRef<HTMLElement>>('columnsContainer');
@@ -231,6 +219,21 @@ export class Board implements OnInit {
   readonly dropSlot = signal<number | null>(null);
   readonly modal = signal<'column' | 'item' | null>(null);
   readonly formError = signal('');
+  private readonly addDraft = new AddItemDraft({
+    api: this.api,
+    projectSession: this.projectSession,
+    itemTemplates: this.itemTemplates,
+    saving: this.saving,
+    formError: this.formError,
+  });
+  readonly itemForm = this.addDraft.form;
+  readonly titleErrorArmed = this.addDraft.titleErrorArmed;
+  readonly newItemLabelIds = this.addDraft.labelIds;
+  readonly createPending = this.addDraft.pending;
+  readonly pendingFiles = this.createPending.pendingFiles;
+  readonly pendingHint = this.createPending.pendingHint;
+  readonly pendingBusy = this.createPending.pendingBusy;
+  readonly createAttachError = this.addDraft.attachError;
   readonly isBoardMobile = signal(false);
   readonly canReorder = computed(
     () =>
@@ -296,12 +299,6 @@ export class Board implements OnInit {
   readonly columnForm = new FormGroup({
     name: new FormControl('', { nonNullable: true, validators: [textLimit(60, true)] }),
   });
-  readonly itemForm = new FormGroup({
-    title: new FormControl('', { nonNullable: true, validators: [textLimit(200, true)] }),
-    description: new FormControl('', { nonNullable: true, validators: [textLimit(10000)] }),
-  });
-  /** The title error is armed only when the add button was pressed with an invalid title, never by blur (#255). */
-  readonly titleErrorArmed = signal(false);
   readonly appliedFilter = computed(() =>
     appliedListFilter(
       this.listFilter.filter('board'),
@@ -684,13 +681,7 @@ export class Board implements OnInit {
 
   openItem(_columnId?: number) {
     if (this.loading() || this.reordering() || this.projectSession.switching()) return;
-    this.itemForm.reset({ title: '', description: '' });
-    this.titleErrorArmed.set(false);
-    this.formError.set('');
-    this.newItemLabelIds.set([]);
-    this.createPending.clear();
-    this.itemTemplates.resetSelection();
-    this.itemTemplates.load(this.projectSession.activeId());
+    this.addDraft.reset();
     this.modal.set('item');
   }
 
@@ -715,23 +706,15 @@ export class Board implements OnInit {
   }
 
   onCreateDescriptionPaste(event: ClipboardEvent) {
-    const files = clipboardFilesToAttach(event.clipboardData);
-    if (!files.length) return;
-    event.preventDefault();
-    void this.createPending.queue(files, this.saving());
+    this.addDraft.paste(event);
   }
 
   onCreateAttachmentSelected(event: Event) {
-    const input = event.target as HTMLInputElement | null;
-    const list = input?.files;
-    if (!list?.length) return;
-    const files = Array.from(list);
-    if (input) input.value = '';
-    void this.createPending.queue(files, this.saving());
+    this.addDraft.selectFiles(event);
   }
 
   removeCreatePendingAt(index: number) {
-    this.createPending.removeAt(index, this.saving());
+    this.addDraft.removeFile(index);
   }
 
   addColumn() {
@@ -762,62 +745,18 @@ export class Board implements OnInit {
   }
 
   addItem() {
-    if (this.itemForm.controls.title.invalid) this.titleErrorArmed.set(true);
-    if (
-      this.itemForm.invalid ||
-      this.saving() ||
-      this.reordering() ||
-      this.projectSession.switching()
-    ) {
-      return;
-    }
-    if (this.createPending.blockSubmitIfBusy()) return;
-    const todoId = todoColumnId(this.data().columns);
-    if (todoId == null) {
-      this.formError.set(TODO_COLUMN_MISSING);
-      return;
-    }
-    this.saving.set(true);
-    this.formError.set('');
-    const value = this.itemForm.getRawValue();
-    const labelIds = this.newItemLabelIds();
-    this.itemForm.disable({ emitEvent: false });
-    this.api
-      .createItem({
-        ...value,
-        title: value.title.trim(),
-        columnId: todoId,
-        ...(labelIds.length > 0 ? { labelIds } : {}),
-      })
-      .pipe(
-        finalize(() => {
-          this.saving.set(false);
-          this.itemForm.enable({ emitEvent: false });
-        }),
-      )
-      .subscribe({
-        next: (card) => {
-          const normalized = normalizeItem(card);
-          this.data.update((d) => ({ ...d, items: [...d.items, normalized] }));
-          this.rememberBoardCache(this.data());
-          this.newItemLabelIds.set([]);
-          const files = this.createPending.takeSnapshotAndClear();
-          const itemNumber = normalized.number;
-          const projectId = resolveCreateAttachProjectId(
-            normalized.projectId,
-            this.projectSession.activeId(),
-          );
-          this.modal.set(null);
-          this.scheduleCardHeightMeasure();
-          uploadCreateItemPendingAttachments({
-            files,
-            upload: (file) =>
-              this.api.uploadAttachment(itemNumber, file, 'description', projectId),
-            onFailure: (message) => this.createAttachError.set(message),
-          });
-        },
-        error: (e) => this.formError.set(errorMessage(e)),
-      });
+    this.addDraft.submit({
+      blocked: () => this.reordering() || this.projectSession.switching(),
+      columns: () => this.data().columns,
+      created: (card) => {
+        const normalized = normalizeItem(card);
+        this.data.update((d) => ({ ...d, items: [...d.items, normalized] }));
+        this.rememberBoardCache(this.data());
+        return normalized;
+      },
+      closeDialog: () => this.modal.set(null),
+      afterClose: () => this.scheduleCardHeightMeasure(),
+    });
   }
 
   private applyCatalogLabelChange(change: LabelCatalogChange) {
```

- [ ] **Step 2: 確認する。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; cd frontend
rm -rf $C/dist $C/test.log $C/build.log $C/tsc-app.log $C/tsc-spec.log
npm test -- --watch=false > $C/test.log 2>&1; echo test=$?
sed 's/\x1b\[[0-9;]*m//g' $C/test.log | grep -E '^ +(Test Files|Tests) '
npm run build -- --output-path $C/dist > $C/build.log 2>&1; echo build=$?
for p in app spec; do
  npx tsc --noEmit --noUnusedLocals -p tsconfig.$p.json > $C/tsc-$p.log 2>&1
  echo tsc-$p TS6133=$(grep -c TS6133 $C/tsc-$p.log) other=$(grep 'error TS' $C/tsc-$p.log | grep -vc TS6133)
done
```

期待: `test=0`、`Test Files 195 passed`、`Tests 2573 passed`、`build=0`（`board.css`・`item-detail.css` の予算の警告は元からある）、`tsc-app TS6133=7 other=0`、`tsc-spec TS6133=15 other=0`。

- [ ] **Step 3: 差分を残す。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; rm -f $C/idx $C/task3.diff $C/task3.tree
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src && GIT_INDEX_FILE=$C/idx git write-tree > $C/task3.tree \
  && git diff $(cat $C/task2.tree) $(cat $C/task3.tree) > $C/task3.diff; echo snapshot=$?
git diff --stat $(cat $C/task2.tree) $(cat $C/task3.tree)
```

期待: `snapshot=0`。一覧は、この Task の Files だけ。別の索引（`$C/idx`）を使うので、リポジトリの索引とブランチは変わらない。`task3.diff` はこの Task の分だけで、新しいファイルも含む。

- [ ] **Step 4: 壊すと落ちることを確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; python3 -I $C/mutate.py task3; echo mutate=$?
rm -f $C/idx && GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src \
  && test "$(GIT_INDEX_FILE=$C/idx git write-tree)" = "$(cat $C/task3.tree)"; echo same=$?
```

期待: `落ちなかった: []`、`mutate=0`、`same=0`（新しいファイルも含めて、差分を残した時点の内容に戻っている）。テストを順に回すので時間がかかる。バックグラウンドで実行する。同時に複数走らせない（負荷で無関係のテストが時間切れになる）。下の表のテストが落ちた一覧にあることを確かめる。表に無いテストが時間切れ（ログに `timed out`）で混ざっていても、数えない。

| 変異 | 壊す内容 | 落ちるテスト |
| --- | --- | --- |
| D1 | `closeDialog` と `afterClose` の順を入れ替える | `closes the dialog, then measures …` |
| D2 | 成功時の `labelIds.set([])` を消す | screens（両画面）`clears the labels …` |
| D3 | `reset()` の `pending.clear()` を消す | screens（両画面）`forgets everything …`、両画面の open-clear |
| D4 | バックログの `blocked` に `reordering` を足す | screens（Backlog）`still creates while a reorder …` |
| D5 | `finalize` の `form.enable` を消す | screens（両画面）`clears the labels … ends saving …`、`board.spec` の `freezes card inputs …` |
| D6 | `reset()` の `form.reset` を消す | screens（両画面）`forgets everything …` |
| D7 | `reset()` の `titleErrorArmed.set(false)` を消す | screens（両画面）`forgets everything …` |
| D8 | `reset()` の `formError.set('')` を消す | screens（両画面）`forgets everything …` |
| D9 | `reset()` の `labelIds.set([])` を消す | screens（両画面）`forgets everything …` |
| D10 | `reset()` の `resetSelection()` を消す | screens（両画面）`forgets everything …` |
| D11 | `reset()` の `itemTemplates.load` を消す | screens（両画面）`forgets everything …` |

### Task 4: コピーとコマンドのメニューの生成を `createItemCopyActions` にする

**Files（`frontend/src/app`）:**
- Create: `item-copy-actions.ts`
- Modify: `board.ts`、`backlog.ts`

**Interfaces:**
- Produces: `createItemCopyActions({ api, appOrigin, destroyRef, zone, injector })`（戻り値は `copyLinkAnnouncement`・`copyCommandAnnouncement`・`copyFeedback`・`copyFeedbackKind`・`commandMenu`・`copyItemLink`）。
- コンポーネントの `copyItemLink`・`HostListener`・`openCommandItemId` は残る。

- [ ] **Step 1: 当てる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; mkdir -p $C
rm -f $C/task4.patch
python3 -I - docs/superpowers/plans/2026-12-23-card386-backlog-add-item.md task4 > $C/task4.patch <<'EOF'
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
EOF
git apply --check $C/task4.patch && git apply $C/task4.patch; echo apply=$?
```

期待: `apply=0`。失敗したら、何も適用されていない。原因（先の Task の抜け、プランの行末の空白が消えた、など）を直してから、もう一度実行する。

<!-- patch:task4 -->
```diff
diff --git a/frontend/src/app/backlog.ts b/frontend/src/app/backlog.ts
index b3d9618..7008d75 100644
--- a/frontend/src/app/backlog.ts
+++ b/frontend/src/app/backlog.ts
@@ -38,10 +38,8 @@ import { formatItemNumber } from './item-number';
 import { viewAccessLabel } from './item-acl';
 import { itemAppPath } from './item-link';
 import { AppOrigin } from './app-origin';
-import { CopyCommandFeedback } from './copy-command-feedback';
 import { CopyFeedbackBanner } from './copy-feedback-banner';
-import { CopyLinkFeedback } from './copy-link-feedback';
-import { LatestCopyFeedback } from './latest-copy-feedback';
+import { createItemCopyActions } from './item-copy-actions';
 import { scheduleScrollRestore } from './list-scroll-restore';
 import { isUnmodifiedPrimaryClick } from './primary-click';
 import {
@@ -66,7 +64,6 @@ import { AuthSession } from './auth-session';
 import { ItemTemplatesCreateSession } from './item-templates-create-session';
 import { ATTACHMENT_IMAGE_ACCEPT } from './attachment-image';
 import { scopedProjectId } from './api-query';
-import { CommandMenu } from './command-menu';
 import { CommandMenuList } from './command-menu-list';
 import { AddItemPanel } from './add-item-panel';
 import { AddItemDraft } from './add-item-draft';
@@ -111,21 +108,18 @@ export class Backlog implements OnInit {
   private readonly injector = inject(Injector);
   private readonly destroyRef = inject(DestroyRef);
   private readonly zone = inject(NgZone);
-  private readonly appOrigin = inject(AppOrigin);
-  private readonly copyStatus = new LatestCopyFeedback(this.destroyRef);
-  private readonly linkCopy = new CopyLinkFeedback(this.destroyRef, this.copyStatus);
-  private readonly commandCopy = new CopyCommandFeedback(this.destroyRef, this.copyStatus);
-  readonly copyLinkAnnouncement = this.linkCopy.message;
-  readonly copyCommandAnnouncement = this.commandCopy.message;
-  readonly copyFeedback = this.copyStatus.message;
-  readonly copyFeedbackKind = this.copyStatus.kind;
-  readonly commandMenu = new CommandMenu({
+  private readonly copyActions = createItemCopyActions({
     api: this.api,
-    appOrigin: this.appOrigin,
-    commandCopy: this.commandCopy,
+    appOrigin: inject(AppOrigin),
+    destroyRef: this.destroyRef,
     zone: this.zone,
     injector: this.injector,
   });
+  readonly copyLinkAnnouncement = this.copyActions.copyLinkAnnouncement;
+  readonly copyCommandAnnouncement = this.copyActions.copyCommandAnnouncement;
+  readonly copyFeedback = this.copyActions.copyFeedback;
+  readonly copyFeedbackKind = this.copyActions.copyFeedbackKind;
+  readonly commandMenu = this.copyActions.commandMenu;
   /** An alias of commandMenu.openItemId that backlog.spec reads. */
   readonly openCommandItemId = this.commandMenu.openItemId;
   readonly listFilter = inject(ListFilterSession);
@@ -471,10 +465,8 @@ export class Backlog implements OnInit {
     }
   }
 
-  async copyItemLink(number: number, projectId?: number) {
-    const origin = await this.appOrigin.resolve();
-    const scopedId = scopedProjectId(projectId);
-    return this.linkCopy.copyItemNumber(number, origin, scopedId);
+  copyItemLink(number: number, projectId?: number) {
+    return this.copyActions.copyItemLink(number, projectId);
   }
 
   @HostListener('document:click', ['$event'])
diff --git a/frontend/src/app/board.ts b/frontend/src/app/board.ts
index 8054df2..c11f8d3 100644
--- a/frontend/src/app/board.ts
+++ b/frontend/src/app/board.ts
@@ -70,10 +70,8 @@ import { formatItemNumber } from './item-number';
 import { viewAccessLabel } from './item-acl';
 import { BoardData, BoardSettings, CardLayout, Item, Column } from './models';
 import { AppOrigin } from './app-origin';
-import { CopyCommandFeedback } from './copy-command-feedback';
 import { CopyFeedbackBanner } from './copy-feedback-banner';
-import { CopyLinkFeedback } from './copy-link-feedback';
-import { LatestCopyFeedback } from './latest-copy-feedback';
+import { createItemCopyActions } from './item-copy-actions';
 import { ConditionalGetResult, etagFetchKey, resolveBoardConditional } from './conditional-get';
 import { sameJson, startLiveRefresh, zoneAwareTimers } from './live-refresh';
 import { scheduleScrollRestore } from './list-scroll-restore';
@@ -104,7 +102,6 @@ import { ColumnDragDirective } from './column-drag.directive';
 import { AddColumnPanel } from './add-column-panel';
 import { AddItemPanel } from './add-item-panel';
 import { AddItemDraft } from './add-item-draft';
-import { CommandMenu } from './command-menu';
 import { CommandMenuList } from './command-menu-list';
 
 @Component({
@@ -153,7 +150,6 @@ export class Board implements OnInit {
   /** ETag by fetchKey (projectId query or 0). */
   private boardEtags = new Map<number, string>();
   private projectSwitchSub?: Subscription;
-  private readonly appOrigin = inject(AppOrigin);
   private readonly router = inject(Router);
   private readonly location = inject(Location);
   private readonly injector = inject(Injector);
@@ -183,9 +179,6 @@ export class Board implements OnInit {
   readonly reorderError = signal('');
   readonly reorderConflict = signal(false);
   readonly reorderAnnouncement = signal('');
-  private readonly copyStatus = new LatestCopyFeedback(this.destroyRef);
-  private readonly linkCopy = new CopyLinkFeedback(this.destroyRef, this.copyStatus);
-  private readonly commandCopy = new CopyCommandFeedback(this.destroyRef, this.copyStatus);
   private autoScrollTimer: ReturnType<typeof setInterval> | null = null;
   private dragPointer: { x: number; y: number } | null = null;
   private dragMovedSub: Subscription | null = null;
@@ -198,17 +191,18 @@ export class Board implements OnInit {
     this.stopAutoScrollTimer();
     this.stopDragMoved();
   });
-  readonly copyLinkAnnouncement = this.linkCopy.message;
-  readonly copyCommandAnnouncement = this.commandCopy.message;
-  readonly copyFeedback = this.copyStatus.message;
-  readonly copyFeedbackKind = this.copyStatus.kind;
-  readonly commandMenu = new CommandMenu({
+  private readonly copyActions = createItemCopyActions({
     api: this.api,
-    appOrigin: this.appOrigin,
-    commandCopy: this.commandCopy,
+    appOrigin: inject(AppOrigin),
+    destroyRef: this.destroyRef,
     zone: this.zone,
     injector: this.injector,
   });
+  readonly copyLinkAnnouncement = this.copyActions.copyLinkAnnouncement;
+  readonly copyCommandAnnouncement = this.copyActions.copyCommandAnnouncement;
+  readonly copyFeedback = this.copyActions.copyFeedback;
+  readonly copyFeedbackKind = this.copyActions.copyFeedbackKind;
+  readonly commandMenu = this.copyActions.commandMenu;
   readonly draggingColumnId = signal<number | null>(null);
   /**
    * The card CDK is dragging: from (cdkDragStarted) until (cdkDragEnded), which CDK emits only after the preview has
@@ -466,10 +460,8 @@ export class Board implements OnInit {
     return resolveBoardConditional(this.api, projectId, etag);
   }
 
-  async copyItemLink(number: number, projectId?: number) {
-    const origin = await this.appOrigin.resolve();
-    const scopedId = scopedProjectId(projectId);
-    return this.linkCopy.copyItemNumber(number, origin, scopedId);
+  copyItemLink(number: number, projectId?: number) {
+    return this.copyActions.copyItemLink(number, projectId);
   }
 
   @HostListener('document:click', ['$event'])
diff --git a/frontend/src/app/item-copy-actions.ts b/frontend/src/app/item-copy-actions.ts
new file mode 100644
index 0000000..49f715c
--- /dev/null
+++ b/frontend/src/app/item-copy-actions.ts
@@ -0,0 +1,33 @@
+import { DestroyRef, Injector, NgZone } from '@angular/core';
+import { Api } from './api';
+import { scopedProjectId } from './api-query';
+import { AppOrigin } from './app-origin';
+import { CommandMenu } from './command-menu';
+import { CopyCommandFeedback } from './copy-command-feedback';
+import { CopyLinkFeedback } from './copy-link-feedback';
+import { LatestCopyFeedback } from './latest-copy-feedback';
+
+/** A list of items' copy actions: the link and the command menu, which share one status banner. */
+export function createItemCopyActions(deps: {
+  api: Api;
+  appOrigin: AppOrigin;
+  destroyRef: DestroyRef;
+  zone: NgZone;
+  injector: Injector;
+}) {
+  const { api, appOrigin, destroyRef, zone, injector } = deps;
+  const copyStatus = new LatestCopyFeedback(destroyRef);
+  const linkCopy = new CopyLinkFeedback(destroyRef, copyStatus);
+  const commandCopy = new CopyCommandFeedback(destroyRef, copyStatus);
+  return {
+    copyLinkAnnouncement: linkCopy.message,
+    copyCommandAnnouncement: commandCopy.message,
+    copyFeedback: copyStatus.message,
+    copyFeedbackKind: copyStatus.kind,
+    commandMenu: new CommandMenu({ api, appOrigin, commandCopy, zone, injector }),
+    async copyItemLink(number: number, projectId?: number): Promise<void> {
+      const origin = await appOrigin.resolve();
+      return linkCopy.copyItemNumber(number, origin, scopedProjectId(projectId));
+    },
+  };
+}
```

- [ ] **Step 2: 確認する。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; cd frontend
rm -rf $C/dist $C/test.log $C/build.log $C/tsc-app.log $C/tsc-spec.log
npm test -- --watch=false > $C/test.log 2>&1; echo test=$?
sed 's/\x1b\[[0-9;]*m//g' $C/test.log | grep -E '^ +(Test Files|Tests) '
npm run build -- --output-path $C/dist > $C/build.log 2>&1; echo build=$?
for p in app spec; do
  npx tsc --noEmit --noUnusedLocals -p tsconfig.$p.json > $C/tsc-$p.log 2>&1
  echo tsc-$p TS6133=$(grep -c TS6133 $C/tsc-$p.log) other=$(grep 'error TS' $C/tsc-$p.log | grep -vc TS6133)
done
```

期待: `test=0`、`Test Files 195 passed`、`Tests 2573 passed`、`build=0`（`board.css`・`item-detail.css` の予算の警告は元からある）、`tsc-app TS6133=7 other=0`、`tsc-spec TS6133=15 other=0`。

- [ ] **Step 3: 差分を残す。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; rm -f $C/idx $C/task4.diff $C/task4.tree
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src && GIT_INDEX_FILE=$C/idx git write-tree > $C/task4.tree \
  && git diff $(cat $C/task3.tree) $(cat $C/task4.tree) > $C/task4.diff; echo snapshot=$?
git diff --stat $(cat $C/task3.tree) $(cat $C/task4.tree)
```

期待: `snapshot=0`。一覧は、この Task の Files だけ。別の索引（`$C/idx`）を使うので、リポジトリの索引とブランチは変わらない。`task4.diff` はこの Task の分だけで、新しいファイルも含む。

- [ ] **Step 4: 壊すと落ちることを確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; python3 -I $C/mutate.py task4; echo mutate=$?
rm -f $C/idx && GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src \
  && test "$(GIT_INDEX_FILE=$C/idx git write-tree)" = "$(cat $C/task4.tree)"; echo same=$?
```

期待: `落ちなかった: []`、`mutate=0`、`same=0`（新しいファイルも含めて、差分を残した時点の内容に戻っている）。テストを順に回すので時間がかかる。バックグラウンドで実行する。同時に複数走らせない（負荷で無関係のテストが時間切れになる）。下の表のテストが落ちた一覧にあることを確かめる。表に無いテストが時間切れ（ログに `timed out`）で混ざっていても、数えない。

| 変異 | 壊す内容 | 落ちるテスト |
| --- | --- | --- |
| C1 | コマンドのコピーに共通の `copyStatus` を渡さない | 両画面の copy command menu（`shows only the latest copy feedback …` など） |
| C2 | リンクのコピーに `projectId` を渡さない | 両画面の `copies the public … detail URL on success …` |

### Task 5: 見た目の比較と全体の確認

**Files:** リポジトリの中は無し。

**Interfaces:**
- Consumes: Task 1 の `$C/before.json`、Task 1〜4 の `$C/task*.diff`。

- [ ] **Step 1: 変更後をビルドして比べる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; rm -rf $C/after $C/after.json
(cd frontend && npm run build -- --output-path $C/after > $C/build-after.log 2>&1); echo build=$?
cd $C && node capture.mjs after after.json && node diff.mjs before.json after.json; echo compare=$?
```

期待: `build=0`、`snapshots=16 差=0`、`compare=0`。`before.json` が無い場合は、`git archive HEAD frontend` を `$C/base/` に展開し、`node_modules` をリンクしてビルドしたものを「変更前」にする（作業ツリーは戻さない）。

- [ ] **Step 2: 比較が差を拾うことを確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; f=frontend/src/app/backlog.html
rm -rf $C/neg $C/neg.json; cp $f $C/neg.bak
sed -i '' 's/idPrefix="backlog-"/idPrefix=""/' $f
(cd frontend && npm run build -- --output-path $C/neg > $C/build-neg.log 2>&1); echo build=$?
cp $C/neg.bak $f; cmp $C/neg.bak $f; echo restored=$?
cd $C && node capture.mjs neg neg.json > cap-neg.log 2>&1; echo capture=$?
node diff.mjs before.json neg.json > diff-neg.log; echo compare=$?; grep -m3 -E 'snapshots|id=' diff-neg.log
```

期待: `build=0`、`restored=0`、`capture=0`、`compare=1`。差は、バックログの 3 つの id と `for`（`backlog-card-title -> card-title` など）。

- [ ] **Step 3: 全体を確認する。** Task 4 の Step 2 と同じコマンドを実行する。期待も同じ。
- [ ] **Step 4: 差分ファイルをコミットの単位に使えることを確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c386; rm -f $C/idx2
GIT_INDEX_FILE=$C/idx2 git read-tree HEAD
for n in 1 2 3 4; do GIT_INDEX_FILE=$C/idx2 git apply --cached $C/task$n.diff || echo NG task$n; done
test "$(GIT_INDEX_FILE=$C/idx2 git write-tree)" = "$(cat $C/task4.tree)"; echo same=$?
rm -f $C/idx $C/idx2; git status --short
```

期待: `NG` が出ず `same=0`。`git status` は、Files に挙げた `frontend/src/app` のファイルと、この設計書とプランだけ。
