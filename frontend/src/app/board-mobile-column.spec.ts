import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Board } from './board';
import { normalizeBoardData } from './board-data';
import { Column } from './models';
import { ProjectSession } from './project-session';
import { itemFixture } from './test/item-fixture';

function columns(): Column[] {
  return [
    { id: 1, name: 'Todo', position: 0 },
    { id: 2, name: 'Doing', position: 1 },
    { id: 3, name: 'Done', position: 2 },
  ];
}

function freeBoard() {
  return normalizeBoardData({
    columns: columns(),
    items: [
      itemFixture({ id: 1, columnId: 1, title: 'A', position: 0, offsetY: 40 }),
    ],
    settings: { cardLayout: 'free' },
  });
}

function withCardsInSecondColumn(board: Board, cardLayout: 'pack' | 'free') {
  board.data.update((d) => ({
    ...d,
    settings: { ...d.settings, cardLayout },
    items: [
      ...d.items,
      itemFixture({ id: 2, columnId: 2, title: 'B', position: 0, offsetY: 0 }),
      itemFixture({ id: 3, columnId: 2, title: 'C', position: 1, offsetY: 150 }),
    ],
  }));
}

/** What CDK sends when item 1, the only card of column 1, is dropped at `currentIndex` of column 2. */
function dropOnSecondColumn(board: Board, currentIndex: number) {
  board.onItemDrop(
    {
      previousContainer: { id: board.dropListId(1) },
      container: { id: board.dropListId(2) },
      previousIndex: 0,
      currentIndex,
      item: { data: board.data().items[0] },
    } as never,
    2,
  );
}

describe('Board mobile columns', () => {
  const reorderItems = vi.fn(() => of({ items: [] }));
  let matchMediaMatches = false;
  let listeners: Array<(ev: MediaQueryListEvent) => void> = [];

  // matchMedia の差し替えを戻す。戻さないと、同じワーカーで後に走るボードのテストがモバイル表示になる。
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  beforeEach(() => {
    reorderItems.mockClear();
    matchMediaMatches = false;
    listeners = [];
    vi.stubGlobal(
      'matchMedia',
      vi.fn((query: string) => ({
        get matches() {
          return matchMediaMatches;
        },
        media: query,
        addEventListener: (_: string, cb: (ev: MediaQueryListEvent) => void) => {
          listeners.push(cb);
        },
        removeEventListener: (_: string, cb: (ev: MediaQueryListEvent) => void) => {
          listeners = listeners.filter((l) => l !== cb);
        },
        dispatchEvent: () => false,
        onchange: null,
        addListener: () => undefined,
        removeListener: () => undefined,
      })),
    );
  });

  function mount(filter: { query?: string; statusIds?: number[]; labelIds?: number[] } = {}) {
    const board = { query: '', statusIds: [], labelIds: [], ...filter };
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board: () => of(freeBoard()),
            listCommandTemplates: () => of({ templates: [] }),
            listItemCommandTemplatesByNumber: () => of({ templates: [] }),
            listLabels: () => of({ labels: [{ id: 7, name: 'API', color: '#3B82F6' }] }),
            listFilter: () => of({ board, backlog: { query: '', statusIds: [] } }),
            reorderItems,
            putListFilter: (f: unknown) => of(f),
          },
        },
      ],
    });
    TestBed.inject(ProjectSession).activeId.set(1);
    const f = TestBed.createComponent(Board);
    f.detectChanges();
    return f;
  }

  async function open(isMobile: boolean, filter?: Parameters<typeof mount>[0]) {
    matchMediaMatches = isMobile;
    const f = mount(filter);
    await f.whenStable();
    f.detectChanges();
    const el: HTMLElement = f.nativeElement;
    const drawn = () =>
      [...el.querySelectorAll<HTMLElement>('.kanban-column')].map((c) => Number(c.dataset['columnId']));
    const toggle = (name: string) => {
      const label = [...el.querySelectorAll('.list-filter-status')].find((l) => l.textContent?.trim() === name);
      label!.querySelector('input')!.click();
      f.detectChanges();
    };
    const board = f.componentInstance;
    const ticked = () =>
      board.data().columns.filter((_, i) =>
        el.querySelectorAll<HTMLInputElement>('.list-filter-status input')[i].checked,
      ).map((c) => c.id);
    const help = () => el.querySelector('#card-drag-help')!.textContent!.trim();
    return { f, board, el, drawn, toggle, ticked, help };
  }

  it('desktop: all columns even when a status is chosen, free layout honored', async () => {
    const { board, el, drawn } = await open(false, { statusIds: [2] });
    expect(board.filterActive()).toBe(true);
    expect(drawn()).toEqual([1, 2, 3]);
    expect(board.isFreeLayout()).toBe(true);
    expect(el.querySelector('.layout-toggle')).toBeTruthy();
  });

  it('mobile: all columns without a filter, no select, effective pack', async () => {
    const { board, el, drawn } = await open(true);
    expect(el.querySelector('select')).toBeNull();
    expect(drawn()).toEqual([1, 2, 3]);
    expect(el.querySelector('.layout-toggle')).toBeNull();
    expect(board.isFreeLayout()).toBe(false);
    expect(el.querySelector('.card-list-free')).toBeNull();
    expect(board.canReorder()).toBe(false);
  });

  it.each([
    ['mobile', true],
  ])('%s: the ticked statuses are the columns drawn', async (_, isMobile) => {
    const { drawn, ticked, toggle } = await open(isMobile);
    const both = () => [ticked(), drawn()];
    expect(both()).toEqual([[1, 2, 3], [1, 2, 3]]);
    toggle('Done');
    expect(both()).toEqual([[1, 2], [1, 2]]);
    toggle('Doing');
    expect(both()).toEqual([[1], [1]]);
    toggle('Done');
    expect(both()).toEqual([[1, 3], [1, 3]]);
    toggle('Done');
    toggle('Todo');
    expect(both()).toEqual([[1, 2, 3], [1, 2, 3]]);
  });

  it('mobile: ignores a chosen status that is not a column of the board', async () => {
    const { drawn } = await open(true, { statusIds: [99] });
    expect(drawn()).toEqual([1, 2, 3]);
  });

  it.each([
    ['the search word', { query: 'none' }],
    ['a label', { labelIds: [7] }],
  ])('mobile: %s does not hide a column', async (_, filter) => {
    const { board, drawn } = await open(true, filter);
    expect(board.filterActive()).toBe(true);
    expect(board.filteredItemCount()).toBe(0);
    expect(drawn()).toEqual([1, 2, 3]);
  });

  it.each([
    ['no status', [], true],
    ['some statuses', [1], false],
    ['every status', [1, 2, 3], true],
  ])('mobile: with %s chosen, tells whether the items can move', async (_, statusIds, movable) => {
    const { board, help } = await open(true, { statusIds });
    expect(board.canReorderItems()).toBe(movable);
    expect(help()).toBe(
      movable
        ? '左端のハンドルをドラッグして別の位置やステータスへ移動できます。ハンドルで上下矢印キーを押すと列内を移動できます。キーボードだけで別ステータスへ移す場合は、アイテムを開いてステータスを変更してください。'
        : '保存中や絞り込み中などのため、いまはアイテムを移動できません。',
    );
  });

  it('mobile: an item can be dropped on another column', async () => {
    const { board } = await open(true);
    // Without the link, letting go over another column would save a new place in the old one.
    expect(board.connectedLists(1)).toEqual([2, 3].map((id) => board.dropListId(id)));
    dropOnSecondColumn(board, 0);
    expect(reorderItems).toHaveBeenCalledWith([
      { columnId: 1, itemIds: [], offsetYs: [] },
      { columnId: 2, itemIds: [1], offsetYs: [0] },
    ]);
  });

  it('mobile: an item moved in a free project goes below the cards of the new column', async () => {
    const { board } = await open(true);
    withCardsInSecondColumn(board, 'free');
    dropOnSecondColumn(board, 2);
    expect(reorderItems).toHaveBeenCalledWith([
      { columnId: 1, itemIds: [], offsetYs: [] },
      { columnId: 2, itemIds: [2, 3, 1], offsetYs: [0, 150, 310] },
    ]);
  });

  it('mobile: an item moved in a packed project sends no heights', async () => {
    const { board } = await open(true);
    withCardsInSecondColumn(board, 'pack');
    dropOnSecondColumn(board, 1);
    expect(reorderItems).toHaveBeenCalledWith([
      { columnId: 1, itemIds: [] },
      { columnId: 2, itemIds: [2, 1, 3] },
    ]);
  });

  it('mobile: the board region says how to choose the columns', async () => {
    const { el } = await open(true);
    expect(el.querySelector('.board-scroll')!.getAttribute('aria-label')).toBe(
      'かんばんボード。ステータスのチェックボックスで表示する列を絞り込めます。',
    );
  });

  it('switches between the two views when the width of the screen changes', async () => {
    const { f, drawn } = await open(false, { statusIds: [2] });
    const resize = (isMobile: boolean) => {
      matchMediaMatches = isMobile;
      listeners.forEach((l) => l({ matches: isMobile } as MediaQueryListEvent));
      f.detectChanges();
    };
    resize(true);
    expect(drawn()).toEqual([2]);
    resize(false);
    expect(drawn()).toEqual([1, 2, 3]);
  });

  it('keeps persisted free cardLayout while mobile forces pack UI', async () => {
    matchMediaMatches = true;
    const f = mount();
    await f.whenStable();
    f.detectChanges();
    expect(f.componentInstance.data().settings.cardLayout).toBe('free');
    expect(f.componentInstance.isFreeLayout()).toBe(false);
  });
});
