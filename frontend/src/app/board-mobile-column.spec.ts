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
    const board = f.componentInstance;
    const drawn = () =>
      [...el.querySelectorAll<HTMLElement>('.kanban-column')].map((c) => Number(c.dataset['columnId']));
    const toggle = (name: string) => {
      const btn = [...el.querySelectorAll<HTMLButtonElement>('button.list-filter-status')].find(
        (b) => b.textContent?.trim() === name,
      );
      btn!.click();
      f.detectChanges();
    };
    const ticked = () =>
      board.data().columns.filter((_, i) =>
        el.querySelectorAll<HTMLButtonElement>('button.list-filter-status')[i].getAttribute(
          'aria-pressed',
        ) === 'true',
      ).map((c) => c.id);
    const footer = () => el.querySelector('.board-footer')!.textContent!;
    const help = () => el.querySelector('#card-drag-help')!.textContent!.trim();
    return { f, board, el, drawn, toggle, ticked, footer, help };
  }

  it('desktop: only the chosen columns, free layout honored', async () => {
    const { board, el, drawn } = await open(false, { statusIds: [2] });
    expect(board.filterActive()).toBe(true);
    expect(drawn()).toEqual([2]);
    expect(board.isFreeLayout()).toBe(true);
    expect(el.querySelector('.layout-toggle')).toBeTruthy();
  });

  it('desktop: the free layout says how to move an item without the arrow keys', async () => {
    const { board, help } = await open(false);
    expect(board.isFreeLayout()).toBe(true);
    expect(help()).toBe(
      'アイテムをドラッグして位置やステータスを変えられます。指で操作するときは、アイテムを長押ししてからドラッグしてください。自由配置中は上下矢印キーでの並べ替えはできません。キーボードだけで別ステータスへ移す場合は、アイテムを開いてステータスを変更してください。',
    );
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
    ['desktop', false],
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

  it.each([
    ['a status is hidden', { statusIds: [2, 3] }, false],
    ['every status is chosen', { statusIds: [1, 2, 3] }, true],
    ['only the search word filters', { query: 'none' }, true],
  ])('desktop: tells whether the columns can move when %s', async (_, filter, movable) => {
    const { board, el } = await open(false, filter);
    expect(board.canReorder()).toBe(movable);
    expect(el.querySelector('.column-drag-handle')!.getAttribute('aria-disabled')).toBe(String(!movable));
  });

  it.each([
    ['desktop', false],
    ['mobile', true],
  ])('%s: while a column is hidden, the footer offers only what can be done', async (_, isMobile) => {
    const { footer, toggle } = await open(isMobile);
    const all = '列の見出しはドラッグまたは左右矢印キー、アイテムはドラッグ（指ではアイテムを長押し）で移動できます。上詰め配置ではアイテムにフォーカスして上下矢印キーでも並べ替えられます。';
    const column = '列は、すべてのステータスを表示しているときに移動できます。';
    const item = 'アイテムは、検索・ラベルで絞り込んでいないときにドラッグで移動できます（指ではアイテムを長押し）。';
    expect(footer()).toContain(all);
    expect(footer()).not.toContain(column);
    expect(footer()).not.toContain(item);
    toggle('Done');
    expect(footer()).toContain(item);
    expect(footer().includes(column)).toBe(!isMobile);
    expect(footer()).not.toContain(all);
  });

  it('desktop: hiding the dragged column ends the drag, hiding another does not', async () => {
    const { board, toggle } = await open(false);
    board.draggingColumnId.set(2);
    board.dropSlot.set(1);
    toggle('Done');
    expect([board.draggingColumnId(), board.dropSlot()]).toEqual([2, 1]);
    toggle('Doing');
    expect([board.draggingColumnId(), board.dropSlot()]).toEqual([null, null]);
  });

  describe('desktop: a column added', () => {
    const added = { id: 4, name: 'Added', position: 3 };

    async function add(statusIds: number[], reloadWasFaster = false) {
      const opened = await open(false, { statusIds });
      const { board, f } = opened;
      const setStatusShown = vi.spyOn(board.listFilter, 'setStatusShown');
      Object.assign(TestBed.inject(Api), { createColumn: () => of(added) });
      if (reloadWasFaster) board.data.update((d) => ({ ...d, columns: [...d.columns, added] }));
      board.openColumn();
      board.columnForm.setValue({ name: 'Added' });
      board.addColumn();
      f.detectChanges();
      return { ...opened, setStatusShown };
    }

    it.each([
      ['while some statuses are chosen', false],
      ['when a reload brought it first', true],
    ])('is shown %s', async (_, reloadWasFaster) => {
      const { board, drawn, ticked } = await add([1], reloadWasFaster);
      expect(drawn()).toEqual([1, 4]);
      expect(ticked()).toEqual([1, 4]);
      expect(board.listFilter.filter('board').statusIds).toEqual([1, 4]);
      expect(board.listFilter.filter('backlog').statusIds).toEqual([]);
    });

    it('is shown while every status is listed', async () => {
      const { board, drawn } = await add([1, 2, 3]);
      expect(drawn()).toEqual([1, 2, 3, 4]);
      expect(board.listFilter.filter('board').statusIds).toEqual([]);
    });

    it('does not touch the filter when there is none', async () => {
      const { drawn, setStatusShown } = await add([]);
      expect(drawn()).toEqual([1, 2, 3, 4]);
      expect(setStatusShown).not.toHaveBeenCalled();
    });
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
    ['no status', []],
    ['some statuses', [1]],
    ['two statuses', [1, 2]],
    ['every status', [1, 2, 3]],
  ])('mobile: with %s chosen, keeps items movable', async (_, statusIds) => {
    const { board, help } = await open(true, { statusIds });
    expect(board.canReorderItems()).toBe(true);
    expect(help()).toBe(
      'アイテムをドラッグして別の位置やステータスへ移動できます。指で操作するときは、アイテムを長押ししてからドラッグしてください。アイテムにフォーカスして上下矢印キーを押すと列内を移動できます。キーボードだけで別ステータスへ移す場合は、アイテムを開いてステータスを変更してください。',
    );
  });

  it.each([
    ['search query', { query: 'none' }],
    ['known label', { labelIds: [7] }],
  ])('mobile: pauses item moving while filtering by %s', async (_, filter) => {
    const { board, help } = await open(true, filter);
    expect(board.canReorderItems()).toBe(false);
    expect(help()).toBe('保存中や検索・ラベルでの絞り込み中などのため、いまはアイテムを移動できません。');
    dropOnSecondColumn(board, 0);
    expect(reorderItems).not.toHaveBeenCalled();
  });

  it.each([
    ['desktop', false],
    ['mobile', true],
  ])('%s: allows moving items between visible columns while another status is hidden', async (_, isMobile) => {
    const { board } = await open(isMobile, { statusIds: [1, 2] });
    withCardsInSecondColumn(board, 'pack');
    expect(board.canReorderItems()).toBe(true);
    expect(board.canReorder()).toBe(false);
    dropOnSecondColumn(board, 1);
    expect(reorderItems).toHaveBeenCalledWith([
      { columnId: 1, itemIds: [] },
      { columnId: 2, itemIds: [2, 1, 3] },
    ]);
  });

  it('desktop: allows moving items between visible columns in free layout while another status is hidden', async () => {
    const { board } = await open(false, { statusIds: [1, 2] });
    withCardsInSecondColumn(board, 'free');
    expect(board.isFreeLayout()).toBe(true);
    expect(board.canReorderItems()).toBe(true);
    expect(board.canReorder()).toBe(false);
    dropOnSecondColumn(board, 0);
    expect(reorderItems).toHaveBeenCalledWith([
      { columnId: 1, itemIds: [], offsetYs: [] },
      { columnId: 2, itemIds: [2, 1, 3], offsetYs: [0, 40, 150] },
    ]);
  });

  it('ignores drops when source or target column is hidden', async () => {
    const { board } = await open(false, { statusIds: [1, 2] });
    const card1 = board.data().items[0];
    board.onItemDrop(
      {
        previousContainer: { id: 'card-list-1' },
        container: { id: 'card-list-3' },
        previousIndex: 0,
        currentIndex: 0,
        item: { data: card1 },
      } as never,
      3,
    );
    expect(reorderItems).not.toHaveBeenCalled();
    board.onItemDrop(
      {
        previousContainer: { id: 'card-list-3' },
        container: { id: 'card-list-2' },
        previousIndex: 0,
        currentIndex: 0,
        item: { data: card1 },
      } as never,
      2,
    );
    expect(reorderItems).not.toHaveBeenCalled();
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

  it.each([
    ['desktop', false, '列が多い場合は横スクロールできます。'],
    ['mobile', true, ''],
  ])('%s: the board region says how to choose the columns', async (_, isMobile, more) => {
    const { el } = await open(isMobile);
    expect(el.querySelector('.board-scroll')!.getAttribute('aria-label')).toBe(
      'かんばんボード。ステータスを選んで表示する列を絞り込めます。' + more,
    );
  });

  it('keeps the chosen columns when the width of the screen changes', async () => {
    const { f, drawn } = await open(false, { statusIds: [2] });
    const resize = (isMobile: boolean) => {
      matchMediaMatches = isMobile;
      listeners.forEach((l) => l({ matches: isMobile } as MediaQueryListEvent));
      f.detectChanges();
    };
    resize(true);
    expect(drawn()).toEqual([2]);
    resize(false);
    expect(drawn()).toEqual([2]);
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
