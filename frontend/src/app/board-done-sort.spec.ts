import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Board } from './board';
import { NormalizedBoardData, normalizeBoardData, normalizeItem } from './board-data';
import { DONE_SORT_UPDATED_KEY } from './done-sort-storage';
import { ItemOrderColumn } from './item-order';
import { CardLayout, Item } from './models';
import { itemFixture } from './test/item-fixture';

const TODO = 1;
const DONE = 2;

function item(id: number, columnId: number, position: number, updatedAt: string): Item {
  return normalizeItem(itemFixture({ id, columnId, position, title: `T${id}`, updatedAt }));
}

/** Done by position: 11, 12, 13. Newest update first: 12, 13, 11. */
const initialItems = () => [
  item(1, TODO, 0, '2026-12-01T00:00:00Z'),
  item(2, TODO, 1, '2026-12-05T00:00:00Z'),
  item(11, DONE, 0, '2026-12-01T00:00:00Z'),
  item(12, DONE, 1, '2026-12-03T00:00:00.5Z'),
  item(13, DONE, 2, '2026-12-03T00:00:00Z'),
];

function boardData(cardLayout: CardLayout): NormalizedBoardData {
  return normalizeBoardData({
    columns: [
      { id: TODO, name: 'Todo', position: 0 },
      { id: DONE, name: 'Done', position: 1 },
    ],
    items: initialItems(),
    settings: { cardLayout, activeProjectId: 1 },
  });
}

async function setup(cardLayout: CardLayout = 'pack') {
  const answer = new Subject<{ items: Item[] }>();
  const reorderItems = vi.fn((_columns: ItemOrderColumn[]) => answer);
  TestBed.configureTestingModule({
    imports: [Board],
    providers: [
      provideRouter([]),
      {
        provide: Api,
        useValue: {
          board: () => of(boardData(cardLayout)),
          reorderItems,
          patchBoardSettings: () => of({ settings: { cardLayout: 'free', activeProjectId: 1 } }),
          listCommandTemplates: () => of({ templates: [] }),
          listItemTemplates: () => of({ templates: [] }),
          listLabels: () => of({ labels: [] }),
          listFilter: () =>
            of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
          putListFilter: (f: unknown) => of(f),
        },
      },
    ],
  });
  const f = TestBed.createComponent(Board);
  f.detectChanges();
  await f.whenStable();
  f.detectChanges();
  const root = f.nativeElement as HTMLElement;
  const component = f.componentInstance;
  return {
    f,
    component,
    reorderItems,
    answer,
    toggle: () => root.querySelector<HTMLButtonElement>('.done-sort-toggle'),
    shown: (columnId: number) =>
      Array.from(root.querySelectorAll(`#card-list-${columnId} > .task-card`)).map((el) =>
        Number(el.getAttribute('data-card-id')),
      ),
    drop: (from: number, to: number, id: number, currentIndex: number) => {
      const source = component.grouped().get(from)!;
      component.onItemDrop(
        {
          previousContainer: { id: `card-list-${from}` },
          container: { id: `card-list-${to}` },
          previousIndex: source.findIndex((i) => i.id === id),
          currentIndex,
          item: { data: source.find((i) => i.id === id) },
        } as never,
        to,
      );
      f.detectChanges();
    },
  };
}

describe('Board Done sorted by update time', () => {
  beforeEach(() => localStorage.removeItem(DONE_SORT_UPDATED_KEY));
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    localStorage.removeItem(DONE_SORT_UPDATED_KEY);
    TestBed.resetTestingModule();
  });

  it('switches only Done between its positions and newest update first, and remembers the choice', async () => {
    const { f, shown, toggle } = await setup();
    expect(f.nativeElement.querySelectorAll('.done-sort-toggle')).toHaveLength(1);
    expect(toggle()!.closest('.kanban-column')!.classList).toContain('done');
    expect(toggle()!.getAttribute('aria-pressed')).toBe('false');
    expect(shown(DONE)).toEqual([11, 12, 13]);

    toggle()!.click();
    f.detectChanges();
    expect(toggle()!.getAttribute('aria-pressed')).toBe('true');
    expect(shown(DONE)).toEqual([12, 13, 11]);
    expect(shown(TODO)).toEqual([1, 2]);
    expect(f.nativeElement.querySelector('#card-drag-help').textContent).toContain(
      '列内の位置は変えられません',
    );

    TestBed.resetTestingModule();
    const reopened = await setup();
    expect(reopened.shown(DONE)).toEqual([12, 13, 11]);
    reopened.toggle()!.click();
    reopened.f.detectChanges();
    expect(reopened.shown(DONE)).toEqual([11, 12, 13]);
    expect(localStorage.getItem(DONE_SORT_UPDATED_KEY)).toBe('0');
  });

  it('keeps the free layout as placed, without the button', async () => {
    localStorage.setItem(DONE_SORT_UPDATED_KEY, '1');
    const { shown, toggle } = await setup('free');
    expect(toggle()).toBeNull();
    expect(shown(DONE)).toEqual([11, 12, 13]);
  });

  describe('while sorted', () => {
    beforeEach(() => localStorage.setItem(DONE_SORT_UPDATED_KEY, '1'));

    it('puts a card dropped into Done first, even when this clock is behind', async () => {
      vi.spyOn(Date, 'now').mockReturnValue(Date.parse('2026-11-01T00:00:00Z'));
      const { f, component, drop, shown, reorderItems, answer } = await setup();
      drop(TODO, DONE, 1, 2);
      expect(reorderItems).toHaveBeenCalledExactlyOnceWith([
        { columnId: TODO, itemIds: [2] },
        { columnId: DONE, itemIds: [1, 11, 12, 13] },
      ]);
      expect(shown(DONE)).toEqual([1, 12, 13, 11]);

      const updatedAt = '2026-12-27T00:00:00Z';
      const items = component.data().items.map((i) => (i.id === 1 ? { ...i, updatedAt } : i));
      answer.next({ items });
      answer.complete();
      f.detectChanges();
      expect(component.data().items.find((i) => i.id === 1)!.updatedAt).toBe(updatedAt);
      expect(shown(DONE)).toEqual([1, 12, 13, 11]);
      expect(component.reorderAnnouncement()).toBe('T1をDoneの1番目へ移動しました');
    });

    it('puts Done back when the move cannot be saved', async () => {
      const { f, component, drop, shown, answer } = await setup();
      drop(TODO, DONE, 1, 2);
      answer.error({ status: 500 });
      f.detectChanges();
      expect(shown(TODO)).toEqual([1, 2]);
      expect(shown(DONE)).toEqual([12, 13, 11]);
      expect(component.data().items.find((i) => i.id === 1)!.updatedAt).toBe('2026-12-01T00:00:00Z');
    });

    it('also sorts a free project on a phone, where it is drawn packed', async () => {
      vi.stubGlobal(
        'matchMedia',
        vi.fn(() => ({ matches: true, addEventListener: vi.fn(), removeEventListener: vi.fn() })),
      );
      const { drop, shown, toggle, reorderItems } = await setup('free');
      expect(toggle()!.getAttribute('aria-pressed')).toBe('true');
      expect(shown(DONE)).toEqual([12, 13, 11]);
      drop(TODO, DONE, 1, 2);
      expect(reorderItems).toHaveBeenCalledExactlyOnceWith([
        { columnId: TODO, itemIds: [2], offsetYs: [0] },
        { columnId: DONE, itemIds: [1, 11, 12, 13], offsetYs: [160, 0, 0, 0] },
      ]);
    });

    it('moves the dragged card out of Done, not the one at that position', async () => {
      const { drop, reorderItems } = await setup();
      drop(DONE, TODO, 12, 1);
      expect(reorderItems).toHaveBeenCalledExactlyOnceWith([
        { columnId: DONE, itemIds: [11, 13] },
        { columnId: TODO, itemIds: [1, 12, 2] },
      ]);
    });

    it('does not move a card within Done, by drag or by key', async () => {
      const { component, drop, shown, reorderItems } = await setup();
      drop(DONE, DONE, 12, 2);
      expect(component.reorderAnnouncement()).toContain('位置は変えられません');
      component.reorderAnnouncement.set('');
      const key = new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true });
      component.onItemKeydown(key, DONE, 0);
      expect(component.reorderAnnouncement()).toContain('位置は変えられません');
      expect(reorderItems).not.toHaveBeenCalled();
      expect(shown(DONE)).toEqual([12, 13, 11]);
    });

    it('still moves cards by key in the other columns', async () => {
      const { component, reorderItems } = await setup();
      component.onItemKeydown(new KeyboardEvent('keydown', { key: 'ArrowDown' }), TODO, 0);
      expect(reorderItems).toHaveBeenCalledExactlyOnceWith([{ columnId: TODO, itemIds: [2, 1] }]);
    });

    it('cannot be switched during a drag or while a move is saved', async () => {
      const { f, component, drop, toggle } = await setup();
      component.draggingItemId.set(12);
      f.detectChanges();
      expect(toggle()!.disabled).toBe(true);
      component.draggingItemId.set(null);
      f.detectChanges();
      expect(toggle()!.disabled).toBe(false);
      drop(DONE, TODO, 12, 0);
      expect(toggle()!.disabled).toBe(true);
      component.toggleDoneSort();
      expect(component.doneSortUpdated()).toBe(true);
    });

    it('measures the free layout with Done drawn by position', async () => {
      const { component, shown } = await setup();
      const measured: number[][] = [];
      const measure = Element.prototype.getBoundingClientRect;
      vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
        if (this.id === `card-list-${DONE}`) measured.push(shown(DONE));
        return measure.call(this);
      });
      component.onCardLayoutToggle(true);
      expect(measured[0]).toEqual([11, 12, 13]);
    });
  });

  it('sends the dropped place as it is while not sorted', async () => {
    const { drop, reorderItems } = await setup();
    drop(TODO, DONE, 1, 2);
    expect(reorderItems).toHaveBeenCalledExactlyOnceWith([
      { columnId: TODO, itemIds: [2] },
      { columnId: DONE, itemIds: [11, 12, 1, 13] },
    ]);
  });
});
