import { CDK_DRAG_CONFIG, CdkDrag, DragRefConfig } from '@angular/cdk/drag-drop';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Board } from './board';
import { ITEM_TOUCH_DRAG_DELAY_MS } from './item-order';
import { itemFixture } from './test/item-fixture';

// A card has no grip: its body (.task-card-body, which fills the card) is the drag handle (#457). A mouse drags at
// once; a finger drags after a long press, so a swipe still scrolls.
describe('Board card drag start', () => {
  // CDK reads the pointer from touches[0].pageX/pageY and listens for touchmove on the document.
  function touch(type: string, x: number, y: number) {
    const e = new Event(type, { bubbles: true, cancelable: true });
    const point = { identifier: 0, pageX: x, pageY: y, clientX: x, clientY: y };
    for (const key of ['touches', 'targetTouches']) {
      Object.defineProperty(e, key, { value: type === 'touchend' ? [] : [point] });
    }
    Object.defineProperty(e, 'changedTouches', { value: [point] });
    return e;
  }

  function press(el: HTMLElement, init: MouseEventInit = {}) {
    const e = new MouseEvent('mousedown', {
      bubbles: true,
      cancelable: true,
      button: 0,
      buttons: 1,
      detail: 1,
      clientX: 100,
      clientY: 100,
      ...init,
    });
    el.dispatchEvent(e);
    return e;
  }

  const moveTo = (x: number, y: number) =>
    document.dispatchEvent(
      new MouseEvent('mousemove', { bubbles: true, cancelable: true, clientX: x, clientY: y }),
    );

  const releaseAt = (x: number, y: number) =>
    document.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, clientX: x, clientY: y }));

  async function renderCard() {
    const board = {
      columns: [{ id: 1, name: 'Todo', position: 0 }],
      items: [
        itemFixture({ id: 1, columnId: 1, title: 'A', position: 0 }),
      ],
      settings: { cardLayout: 'pack' as const, activeProjectId: 1 },
    };
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board: () => of(board),
            reorderItems: vi.fn(),
            listCommandTemplates: () => of({ templates: [] }),
            listItemTemplates: () => of({ templates: [] }),
            listItemCommandTemplatesByNumber: () => of({ templates: [] }),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
            putListFilter: (f: { board: { query: string; statusIds: number[] }; backlog: { query: string; statusIds: number[] } }) => of(f),
        },
        },
      ],
    });
    const f = TestBed.createComponent(Board);
    f.detectChanges();
    await f.whenStable();
    const target = (selector: string): HTMLElement => f.nativeElement.querySelector(selector);
    const started = vi.fn();
    const drag = f.debugElement.query(By.directive(CdkDrag));
    drag.injector.get(CdkDrag).started.subscribe(started);
    const config = drag.injector.get(CDK_DRAG_CONFIG) as DragRefConfig;
    return { f, target, started, config };
  }

  const bodyTargets = ['.task-card-body', '.task-card-body h3'];
  const neverDragTargets = ['.task-card', '.copy-card-link', '.copy-command-button'];

  /** The command menu is a sibling of the body too: nothing in it drags the card. */
  async function openCommandMenu(f: { detectChanges(): void; whenStable(): Promise<unknown> }, button: HTMLElement) {
    button.click();
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
  }

  it.each([...bodyTargets, ...neverDragTargets])(
    'does not start a drag when a quick swipe begins on %s, so the page and lists can scroll',
    async (selector) => {
      vi.useFakeTimers();
      try {
        const { target, started } = await renderCard();
        const el = target(selector);
        el.dispatchEvent(touch('touchstart', 100, 100));
        vi.advanceTimersByTime(50); // well inside the hold time
        const move = touch('touchmove', 100, 130); // far past the 8px threshold
        document.dispatchEvent(move);
        expect(started).not.toHaveBeenCalled();
        expect(move.defaultPrevented).toBe(false); // the browser keeps the scroll
      } finally {
        vi.useRealTimers();
      }
    },
  );

  it.each(bodyTargets)(
    'starts a touch drag after a long press on the card (%s)',
    async (selector) => {
      vi.useFakeTimers();
      try {
        const { target, started } = await renderCard();
        const el = target(selector);
        el.dispatchEvent(touch('touchstart', 100, 100));
        vi.advanceTimersByTime(ITEM_TOUCH_DRAG_DELAY_MS + 50);
        const move = touch('touchmove', 100, 130);
        document.dispatchEvent(move);
        expect(started).toHaveBeenCalledTimes(1);
        expect(move.defaultPrevented).toBe(true);
        document.dispatchEvent(touch('touchend', 100, 130));
      } finally {
        vi.useRealTimers();
      }
    },
  );

  it.each(bodyTargets)('starts a mouse drag at once from the card (%s)', async (selector) => {
    const { target, started } = await renderCard();
    press(target(selector));
    moveTo(100, 130);
    expect(started).toHaveBeenCalledTimes(1);
    releaseAt(100, 130);
  });

  it.each(neverDragTargets)(
    'never starts a mouse drag from the card border or its buttons (%s)',
    async (selector) => {
      const { target, started } = await renderCard();
      press(target(selector));
      moveTo(100, 130);
      expect(started).not.toHaveBeenCalled();
      releaseAt(100, 130);
    },
  );

  it('never starts a drag from the open command menu', async () => {
    const { f, target, started } = await renderCard();
    await openCommandMenu(f, target('.copy-command-button'));
    press(target('app-command-menu-list'));
    moveTo(100, 130);
    expect(started).not.toHaveBeenCalled();
    releaseAt(100, 130);
  });

  // A long press makes Android show the link menu; a mouse right click must keep it (open in a new tab).
  it.each([
    ['touch', false, true],
    ['pen', false, true],
    ['mouse', false, false],
    ['touch', true, false],
  ] as const)('contextmenu by %s (cards locked: %s) is prevented: %s', async (pointerType, locked, prevented) => {
    const { f, target } = await renderCard();
    if (locked) {
      f.componentInstance.managingLabels.set(true);
      f.detectChanges();
    }
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
    Object.defineProperty(event, 'pointerType', { value: pointerType });
    target('.task-card-body h3').dispatchEvent(event);
    expect(event.defaultPrevented).toBe(prevented);
  });

  // On macOS Ctrl-click opens the context menu, and the mouseup may never come.
  it('does not start a mouse drag from the body while Ctrl is held', async () => {
    const { target, started } = await renderCard();
    press(target('.task-card-body'), { ctrlKey: true });
    moveTo(100, 130);
    expect(started).not.toHaveBeenCalled();
    releaseAt(100, 130);
  });

  // The link moves the card by the arrow keys while focused: a mouse press must not focus it, or a later arrow key
  // meant to scroll would reorder the shared board.
  it.each(bodyTargets)('does not let a mouse press focus the card link (%s)', async (selector) => {
    const { target } = await renderCard();
    expect(press(target(selector)).defaultPrevented).toBe(true);
    releaseAt(100, 100);
  });

  // preventDefault also keeps the focus where it was: a press must drop it, as it does without preventDefault, or
  // the arrow keys would go on moving the card (or column) focused before.
  it('drops the focus held elsewhere when the card link is pressed', async () => {
    const { target } = await renderCard();
    const other = target('.copy-card-link');
    other.focus();
    expect(document.activeElement).toBe(other);
    press(target('.task-card-body h3'));
    expect(document.activeElement).toBe(document.body);
    releaseAt(100, 100);
  });

  it('leaves the body a plain link while cards cannot be moved', async () => {
    const { f, target, started } = await renderCard();
    f.componentInstance.managingLabels.set(true);
    f.detectChanges();
    expect(f.componentInstance.canReorderItems()).toBe(false);
    expect(press(target('.task-card-body')).defaultPrevented).toBe(false);
    moveTo(100, 130);
    expect(started).not.toHaveBeenCalled();
    releaseAt(100, 130);
  });

  it.each(neverDragTargets)(
    'never starts a touch drag even after holding on the card border or its buttons (%s)',
    async (selector) => {
      vi.useFakeTimers();
      try {
        const { target, started } = await renderCard();
        const el = target(selector);
        el.dispatchEvent(touch('touchstart', 100, 100));
        vi.advanceTimersByTime(ITEM_TOUCH_DRAG_DELAY_MS + 50);
        const move = touch('touchmove', 100, 130);
        document.dispatchEvent(move);
        expect(started).not.toHaveBeenCalled();
        expect(move.defaultPrevented).toBe(false);
        document.dispatchEvent(touch('touchend', 100, 130));
      } finally {
        vi.useRealTimers();
      }
    },
  );

  // A click that wobbles a little must not start a drag until the pointer has travelled 8px.
  it.each(bodyTargets)(
    'starts a mouse drag only once the pointer has travelled the 8px threshold (%s)',
    async (selector) => {
      const { target, started, config } = await renderCard();
      expect(config.dragStartThreshold).toBe(8);
      press(target(selector));
      moveTo(107, 100);
      expect(started).not.toHaveBeenCalled();
      moveTo(100, 107);
      expect(started).not.toHaveBeenCalled();
      moveTo(108, 100);
      expect(started).toHaveBeenCalledTimes(1);
      releaseAt(108, 100);
    },
  );
});
