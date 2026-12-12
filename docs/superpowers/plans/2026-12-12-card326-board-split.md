# board.ts の切り出し（カード #326）実装プラン

設計書: `docs/superpowers/specs/2026-12-12-card326-board-split-design.md`

**目的:** `board.ts` からコマンドメニュー・列ドラッグ・追加フォームを切り出す。DOM のクラス名・role・動きは変えない。

**気をつける知見:** L-7792（固定テストは分割前に緑にする）、L-792（CSS をグローバルへ移さない）、L-310（移動の後の名前・依存・コメントのずれ）。

検証は `frontend/` で `npm test` と `npm run build`。変更前は 172 ファイル 2188 件がすべて成功。

## タスク 1: 配線を固定する（分割前）

- [ ] `frontend/src/app/board-split-wiring.spec.ts` を足し、今のコードで緑にする（14 件。`board`・`backlog` のメニューの計算後の `position: fixed` とインラインの座標を含む）。以後、既にある照合は変えない（レビューで足す照合は、分ける前のコードでも緑であることを確かめる）。
- [ ] コミット: `test(frontend): ボードの追加フォームとコマンドメニューの配線を固定する`

## タスク 2: コマンドメニュー

ファイル: `command-menu.ts`・`command-menu-list.{ts,html,css}`・`command-menu.spec.ts`（新規）、`board.{ts,html,css}`、`backlog.{ts,html,css}`、`item-detail.{ts,html,css}`

- [ ] `command-menu.spec.ts` を書き、失敗を確かめる。位置（下に開く・上に開く・端の 8px）、`toggle` の開閉、閉じた後に届いた一覧を捨てる、`closeIfOpen` は開いていなければ世代を進めない、`closeOnOutsideClick` は `.copy-command` の内側なら閉じない。
- [ ] `command-menu.ts` を次の内容で作る。

```ts
import { afterNextRender, Injector, NgZone, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { scopedProjectId } from './api-query';
import { AppOrigin } from './app-origin';
import { CommandTemplate, resolveCommand } from './command-template';
import { CopyCommandFeedback } from './copy-command-feedback';
import { itemDetailUrl } from './item-link';

const MENU_MAX_HEIGHT = 240;
const MENU_GAP = 4;
const VIEWPORT_MARGIN = 8;

/** Fixed coordinates under the button, or above it when there is more room there. */
export function commandMenuPosition(
  rect: { top: number; bottom: number; right: number },
  viewport: { width: number; height: number },
): Record<string, string> {
  const spaceBelow = viewport.height - rect.bottom - MENU_GAP;
  const openUp = spaceBelow < MENU_MAX_HEIGHT && rect.top > spaceBelow;
  const right = `${Math.max(VIEWPORT_MARGIN, viewport.width - rect.right)}px`;
  return openUp
    ? {
        top: 'auto',
        bottom: `${Math.max(VIEWPORT_MARGIN, viewport.height - rect.top + MENU_GAP)}px`,
        left: 'auto',
        right,
      }
    : { top: `${rect.bottom + MENU_GAP}px`, bottom: 'auto', left: 'auto', right };
}

export function isInsideCommandMenu(target: EventTarget | null): boolean {
  return target instanceof Element && target.closest('.copy-command') !== null;
}

export type CommandMenuDeps = {
  api: Api;
  appOrigin: AppOrigin;
  commandCopy: CopyCommandFeedback;
  zone: NgZone;
  injector: Injector;
};

/** The "copy command" menu of a list of cards: which card it is open for, what it shows, and copying. */
export class CommandMenu {
  readonly openItemId = signal<number | null>(null);
  readonly templates = signal<CommandTemplate[]>([]);
  readonly error = signal('');
  readonly loading = signal(false);
  readonly style = signal<Record<string, string>>({});
  /** A result of an earlier open (or one closed since) is dropped. */
  private generation = 0;

  constructor(private readonly deps: CommandMenuDeps) {}

  toggle(itemId: number, itemNumber: number, projectId: number, event: Event) {
    event.preventDefault();
    event.stopPropagation();
    const opening = this.openItemId() !== itemId;
    if (!opening) {
      this.close();
      return;
    }
    const button = event.currentTarget;
    if (!(button instanceof HTMLElement)) return;
    const generation = ++this.generation;
    const scopedId = scopedProjectId(projectId);
    const listPromise = firstValueFrom(
      this.deps.api.listItemCommandTemplatesByNumber(itemNumber, scopedId),
    );

    // Preserve user activation: write ClipboardItem during the click, resolve text after fetch.
    if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
      const textPromise = listPromise.then(async (res) => {
        const templates = res?.templates ?? [];
        if (templates.length !== 1) {
          throw new Error('not-single');
        }
        const origin = await this.deps.appOrigin.resolve();
        return resolveCommand(templates[0].template, itemDetailUrl(origin, itemNumber, scopedId));
      });
      void navigator.clipboard
        .write([new ClipboardItem({ 'text/plain': textPromise })])
        .then(() => {
          this.deps.zone.run(() => {
            if (generation !== this.generation) return;
            this.deps.commandCopy.announce(true);
            this.close();
          });
        })
        .catch(() => {
          this.deps.zone.run(() => {
            if (generation !== this.generation) return;
            this.openAfterList(itemId, itemNumber, scopedId, button, generation, listPromise);
          });
        });
      return;
    }

    this.openAfterList(itemId, itemNumber, scopedId, button, generation, listPromise);
  }

  copy(templateText: string, number: number, projectId: number | undefined, event: Event) {
    event.preventDefault();
    event.stopPropagation();
    return this.closeAndCopy(templateText, number, projectId);
  }

  close() {
    this.generation++;
    this.openItemId.set(null);
    this.style.set({});
    this.templates.set([]);
    this.error.set('');
    this.loading.set(false);
  }

  /** Leaves a pending clipboard write alone: nothing is open yet. */
  closeIfOpen() {
    if (this.openItemId() === null) return;
    this.close();
  }

  closeOnOutsideClick(target: EventTarget | null) {
    if (isInsideCommandMenu(target)) return;
    this.close();
  }

  private openAfterList(
    itemId: number,
    itemNumber: number,
    projectId: number | undefined,
    button: HTMLElement,
    generation: number,
    listPromise: Promise<{ templates?: CommandTemplate[] }>,
  ) {
    // Apply .command-menu-open first so hover transform is cleared (it would be the fixed containing block).
    this.style.set({});
    this.templates.set([]);
    this.error.set('');
    this.loading.set(true);
    this.openItemId.set(itemId);
    const stale = () => generation !== this.generation || this.openItemId() !== itemId;
    void listPromise.then(
      (res) => {
        this.deps.zone.run(() => {
          if (stale()) return;
          const templates = res?.templates ?? [];
          this.templates.set(templates);
          this.error.set('');
          this.loading.set(false);
          if (templates.length === 1) {
            void this.closeAndCopy(templates[0].template, itemNumber, projectId);
          }
        });
      },
      (error) => {
        this.deps.zone.run(() => {
          if (stale()) return;
          this.templates.set([]);
          this.error.set(errorMessage(error));
          this.loading.set(false);
        });
      },
    );
    afterNextRender(
      () => {
        if (this.openItemId() !== itemId) return;
        this.style.set(
          commandMenuPosition(button.getBoundingClientRect(), {
            width: window.innerWidth,
            height: window.innerHeight,
          }),
        );
      },
      { injector: this.deps.injector },
    );
  }

  private async closeAndCopy(templateText: string, number: number, projectId?: number) {
    this.close();
    const origin = await this.deps.appOrigin.resolve();
    const scopedId = scopedProjectId(projectId);
    return this.deps.commandCopy.copyResolved(templateText, number, origin, scopedId);
  }
}
```

- [ ] `command-menu-list` を作る。CSS は `:host { display: contents; }` に続けて、`board.css` の `.copy-command-menu`・`.copy-command-menu.fixed`（元は `.task-card .copy-command-menu`）・`.copy-command-menu button`・`button:hover`・`.copy-command-empty` の規則をそのまま移す。`fixed` の規則のコメントは「`fixed` の入力（board・backlog）。座標は `CommandMenu` が渡し、スクロール要素の overflow で切れないようにする」に書き直し、`board.css` 側のコメントは規則と一緒に消す。`command-menu.spec.ts` で、`fixed` を指定しないリスト（item-detail）の `position` が `absolute` であることも確かめる。

```ts
import { NgStyle } from '@angular/common';
import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { COMMAND_ITEM_MENU_EMPTY, CommandTemplate } from './command-template';

/** The list of a "copy command" menu: the error, loading, empty or command rows. */
@Component({
  selector: 'app-command-menu-list',
  imports: [NgStyle],
  changeDetection: ChangeDetectionStrategy.Eager,
  templateUrl: './command-menu-list.html',
  styleUrl: './command-menu-list.css',
})
export class CommandMenuList {
  readonly templates = input.required<CommandTemplate[]>();
  readonly loading = input(false);
  readonly error = input('');
  readonly menuStyle = input<Record<string, string>>({});
  /** Fixed coordinates, so a scrolling list cannot clip the menu. */
  readonly fixed = input(false);
  readonly picked = output<{ template: string; event: Event }>();

  readonly emptyLabel = COMMAND_ITEM_MENU_EMPTY;
}
```

```html
<ul class="copy-command-menu" role="menu" [class.fixed]="fixed()" [ngStyle]="menuStyle()">
  @if (error()) {
    <li class="copy-command-empty" role="status">{{ error() }}</li>
  } @else if (loading()) {
    <li class="copy-command-empty" role="status">読み込み中…</li>
  } @else if (templates().length === 0) {
    <li class="copy-command-empty">{{ emptyLabel }}</li>
  } @else {
    @for (command of templates(); track command.id) {
      <li role="none">
        <button
          type="button"
          role="menuitem"
          (click)="picked.emit({ template: command.template, event: $event })"
        >
          {{ command.name }}
        </button>
      </li>
    }
  }
</ul>
```

- [ ] `board.ts`・`backlog.ts`: 次のフィールドを置き、signal と `toggleCommandMenu`・`openCommandMenuAfterList`・`fixedCommandMenuStyle`・`closeCommandMenu`・`copyCommand`・`closeMenuAndCopyCommand`・`commandMenuEmpty` を消す。`closeCommandMenu()` の呼び出しはすべて `this.commandMenu.close()` にする。`backlog` は `readonly openCommandItemId = this.commandMenu.openItemId;` を残す。

```ts
readonly commandMenu = new CommandMenu({
  api: this.api,
  appOrigin: this.appOrigin,
  commandCopy: this.commandCopy,
  zone: inject(NgZone),
  injector: inject(Injector),
});

@HostListener('document:click', ['$event'])
closeCommandMenuFromPointer(event: Event) {
  this.commandMenu.closeOnOutsideClick(event.target);
}

@HostListener('document:keydown.escape')
closeCommandMenuFromKeyboard() {
  this.commandMenu.close();
}

@HostListener('window:resize')
@HostListener('window:scroll')
closeCommandMenuOnViewportChange() {
  this.commandMenu.closeIfOpen();
}
```

  `backlog` の `closeCommandMenuOnBacklogScroll` も `closeIfOpen()` にする。このフィールドは `api`・`appOrigin`・`commandCopy` より後に宣言する。
- [ ] テンプレート:

```html
<button … [attr.aria-expanded]="commandMenu.openItemId() === card.id ? 'true' : 'false'"
  (click)="commandMenu.toggle(card.id, card.number, card.projectId, $event)">
@if (commandMenu.openItemId() === card.id) {
  <app-command-menu-list
    [fixed]="true"
    [templates]="commandMenu.templates()"
    [loading]="commandMenu.loading()"
    [error]="commandMenu.error()"
    [menuStyle]="commandMenu.style()"
    (picked)="commandMenu.copy($event.template, card.number, card.projectId, $event.event)"
  />
}
```

  行の `[class.command-menu-open]` も `commandMenu.openItemId()` を読む。
- [ ] `item-detail`: `<ul>` を次にし、`closeCommandMenuFromPointer` は `if (isInsideCommandMenu(event.target)) return;` にする。`commandMenuEmpty` を消す。

```html
<app-command-menu-list
  [templates]="itemCommands.templates()"
  [loading]="itemCommands.loading()"
  [error]="itemCommands.loadError()"
  (picked)="copyCommand($event.template, $event.event)"
/>
```

- [ ] `CommandMenuList` を `board`・`backlog`・`item-detail` の `imports` に足し、`board`・`backlog` の使わなくなった `NgStyle` を消す。
- [ ] 3 つの CSS から `.copy-command-menu`・`.copy-command-empty` の規則を消す（`.command-menu-open` の規則は残す）。
- [ ] `npm test`・`npm run build` を通してコミット: `refactor(frontend): コマンドメニューを command-menu にまとめる`

## タスク 3: 列ドラッグ

ファイル: `column-drag.directive.ts`・`column-drag.directive.spec.ts`（新規）、`board.{ts,html}`

- [ ] spec を書き、失敗を確かめる。`canReorder` が false なら `start` が `preventDefault` して何も持たない、右矢印で `moved` が `{fromIndex: 0, toIndex: 1, focusColumnId}`、左端の左矢印と他のキーは何も出さない。
- [ ] 次の内容で作る。

```ts
import { Directive, ElementRef, inject, input, output, WritableSignal } from '@angular/core';
import { computeAutoScrollDelta, computeDropSlot, targetColumnIndex } from './column-order';
import { Column } from './models';

export type ColumnMove = { fromIndex: number; toIndex: number; focusColumnId?: number };

/**
 * Column reordering by HTML drag and drop and by the arrow keys. Put it on the element that
 * scrolls the columns sideways; the column headings call start, end and keydown.
 */
@Directive({
  selector: '[appColumnDrag]',
  exportAs: 'appColumnDrag',
  host: {
    '(dragover)': 'over($event)',
    '(dragleave)': 'leave($event)',
    '(drop)': 'drop($event)',
  },
})
export class ColumnDragDirective {
  readonly columns = input.required<readonly Column[]>({ alias: 'appColumnDrag' });
  readonly canReorder = input.required<boolean>();
  readonly draggingColumnId = input.required<WritableSignal<number | null>>();
  readonly dropSlot = input.required<WritableSignal<number | null>>();
  readonly moved = output<ColumnMove>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  start(event: DragEvent, column: Column, columnEl: HTMLElement) {
    const target = event.target instanceof Element ? event.target : null;
    if (!this.canReorder() || !target || target.closest('.icon-button')) {
      event.preventDefault();
      return;
    }
    this.draggingColumnId().set(column.id);
    this.dropSlot().set(null);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', String(column.id));
      const rect = columnEl.getBoundingClientRect();
      event.dataTransfer.setDragImage?.(
        columnEl,
        Math.max(0, event.clientX - rect.left),
        Math.max(0, event.clientY - rect.top),
      );
    }
  }

  end() {
    this.reset();
  }

  keydown(event: KeyboardEvent, columnIndex: number) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    const columns = this.columns();
    if (!this.canReorder() || columnIndex < 0 || columnIndex >= columns.length) return;
    const toIndex = event.key === 'ArrowLeft' ? columnIndex - 1 : columnIndex + 1;
    if (toIndex < 0 || toIndex >= columns.length) return;
    event.preventDefault();
    this.moved.emit({ fromIndex: columnIndex, toIndex, focusColumnId: columns[columnIndex].id });
  }

  over(event: DragEvent) {
    const draggingId = this.draggingColumnId()();
    if (draggingId === null) return;
    event.preventDefault();
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    const scrollRect = this.host.getBoundingClientRect();
    const delta = computeAutoScrollDelta(event.clientX, scrollRect.left, scrollRect.right);
    if (delta !== 0) this.host.scrollLeft += delta;
    const slot = this.slotAt(event.clientX);
    if (slot === null) return;
    const columns = this.columns();
    const fromIndex = columns.findIndex((c) => c.id === draggingId);
    const targetIndex = targetColumnIndex(fromIndex, slot, columns.length);
    this.dropSlot().set(targetIndex === null ? null : slot);
  }

  leave(event: DragEvent) {
    if (!this.host.contains(event.relatedTarget as Node | null)) {
      this.dropSlot().set(null);
    }
  }

  drop(event: DragEvent) {
    const draggingId = this.draggingColumnId()();
    if (draggingId === null) return;
    event.preventDefault();
    const slot = this.dropSlot()() ?? this.slotAt(event.clientX);
    this.reset();
    if (slot === null || !this.canReorder()) return;
    const columns = this.columns();
    const fromIndex = columns.findIndex((c) => c.id === draggingId);
    const toIndex = targetColumnIndex(fromIndex, slot, columns.length);
    if (toIndex !== null) {
      this.moved.emit({ fromIndex, toIndex });
    }
  }

  private slotAt(clientX: number): number | null {
    const bounds = Array.from(this.host.querySelectorAll<HTMLElement>('.kanban-column')).map(
      (el) => {
        const rect = el.getBoundingClientRect();
        return { left: rect.left, width: rect.width };
      },
    );
    return computeDropSlot(clientX, bounds);
  }

  private reset() {
    this.draggingColumnId().set(null);
    this.dropSlot().set(null);
  }
}
```

- [ ] `board.ts` から `onColumnDragStart`・`onColumnsDragOver`・`onColumnsDragLeave`・`onColumnsDrop`・`onColumnDragEnd`・`onHandleKeydown`・`computeSlotFromPointer`・`resetDragState` を消す。`applyReorder`（テンプレートから呼ぶので `private` を外す）と `draggingColumnId`・`dropSlot` は残す。`ColumnDragDirective` を `imports` に足す。
- [ ] `board.html`: スクロール要素の `(dragover)`・`(dragleave)`・`(drop)` を消して次を足し、見出しの呼び出しを `columnDrag.start($event, column, colSection)`・`columnDrag.end()`・`columnDrag.keydown($event, index)` にする。

```html
#columnDrag="appColumnDrag"
[appColumnDrag]="data().columns"
[canReorder]="canReorder()"
[draggingColumnId]="draggingColumnId"
[dropSlot]="dropSlot"
(moved)="applyReorder($event.fromIndex, $event.toIndex, $event.focusColumnId)"
```

- [ ] `npm test`・`npm run build` を通してコミット: `refactor(frontend): 列のドラッグをディレクティブに切り出す`

## タスク 4: 追加フォーム

ファイル: `add-column-panel.{ts,html}`・`add-item-panel.{ts,html}`（新規）、`board.{ts,html}`

- [ ] `board.html` の `<dialog>` 内の 2 つのフォームを、そのまま各 html へ移す。式の置き換えは次のとおり。
  - `columnForm`/`itemForm` → `form()`、`formError()` → `error()`、`saving()` → 列は `saving()`、アイテムは `saving()()`。
  - `(ngSubmit)="addColumn()"`/`addItem()` → `submitted.emit()`。
  - `onItemTemplateApplied($event)` → `templateApplied.emit($event)`、`onCreateDescriptionPaste($event)` → `descriptionPaste.emit($event)`、`onCreateAttachmentSelected($event)` → `filesSelected.emit($event)`、`removeCreatePendingAt($index)` → `fileRemoved.emit($index)`、`newItemLabelIds.set($event)` → `labelIdsChange.emit($event)`、`newItemLabelIds()` → `labelIds()`。
  - `attachmentAccept` → `attachmentAccept()`。テンプレート選択の `[saving]="saving"` → `[saving]="saving()"`、`[busy]="saving()"` → `[busy]="saving()()"`。
  - `labelsSession` は `add-item-panel` が `inject(LabelsSession)` する。
- [ ] 2 つのコンポーネントは `changeDetection: ChangeDetectionStrategy.Eager`、`styles: ':host { display: contents; }'`。入力は次のとおり。
  - `AddColumnPanel`（`app-add-column-panel`）: `form`（`Board['columnForm']` と同じ型）、`error`、`saving: boolean`。出力 `submitted`。
  - `AddItemPanel`（`app-add-item-panel`）: `form`、`error`、`saving: WritableSignal<boolean>`、`titleErrorArmed`、`attachmentAccept`、`pendingFiles: File[]`（`readonly`）、`pendingHint`、`pendingBusy`、`labelIds: number[]`。出力 `submitted`・`templateApplied`・`descriptionPaste`・`filesSelected`・`fileRemoved`・`labelIdsChange`。
- [ ] `board.ts` の `imports` から `LabelPicker`・`ItemTemplateCreatePanel` を消し（他で使わなければ）、2 つのパネルを足す。処理のメソッドは残す。
- [ ] `npm test`・`npm run build` を通してコミット: `refactor(frontend): 追加フォームの表示をパネルに切り出す`

## タスク 5: README

- [ ] 構成一覧に `command-menu*`・`column-drag.directive.ts`・`add-*-panel.*` の行を足し、`board.ts/html/css` の説明を実態に合わせる。コミット: `docs: README の構成一覧にボードから切り出したファイルを足す`
