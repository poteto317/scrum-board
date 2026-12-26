import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Board } from './board';
import { normalizeBoardData } from './board-data';
import { BoardData, Item } from './models';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';
import { ANSWER_MS, fakeProjectServer } from './test/fake-project-server';
import { stubDialog } from './test/dialog-stub';
import { itemFixture } from './test/item-fixture';

const POLL_MS = 5000;

function card(id: number, title: string, projectId: number): Item {
  return itemFixture({
    id,
    projectId,
    columnId: 1,
    title,
    position: id - 1,
    backlogPosition: id - 1,
  });
}

function boardFor(projectId: number, title: string): BoardData {
  return {
    columns: [
      { id: 1, name: 'Todo', position: 0 },
      { id: 2, name: 'Doing', position: 1 },
    ],
    items: [card(1, title, projectId), card(2, title + '2', projectId)],
    settings: { cardLayout: 'pack', activeProjectId: projectId },
  };
}

describe('Board project switch', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('blocks reorder and live refresh until the post-switch reload finishes', async () => {
    vi.useFakeTimers();
    const initial = boardFor(1, 'A');
    const next = boardFor(2, 'B');
    const held = new Subject<BoardData>();
    let phase: 'init' | 'held' | 'after' = 'init';
    const board = vi.fn(() => {
      if (phase === 'init') return of(initial);
      if (phase === 'held') return held.asObservable();
      return of(next);
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            reorderItems: vi.fn(),
            reorderColumns: vi.fn(),
            listCommandTemplates: () => of({ templates: [] }),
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
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    expect(f.componentInstance.canReorderItems()).toBe(true);
    expect(board).toHaveBeenCalledTimes(1);

    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    expect(session.switching()).toBe(true);
    expect(session.activeId()).toBe(2);
    expect(f.componentInstance.canReorderItems()).toBe(false);

    await vi.advanceTimersByTimeAsync(POLL_MS);
    expect(board).toHaveBeenCalledTimes(1);

    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    expect(board).toHaveBeenCalledTimes(2);
    expect(session.switching()).toBe(true);
    expect(f.componentInstance.canReorderItems()).toBe(false);

    await vi.advanceTimersByTimeAsync(POLL_MS);
    expect(board).toHaveBeenCalledTimes(2);

    held.next(next);
    held.complete();
    expect(session.switching()).toBe(false);
    expect(f.componentInstance.data().items.map((item) => item.title)).toEqual(['B', 'B2']);
    expect(f.componentInstance.canReorderItems()).toBe(true);

    phase = 'after';
    await vi.advanceTimersByTimeAsync(POLL_MS);
    expect(board).toHaveBeenCalledTimes(3);
    f.destroy();
  });

  it('does not reload or keep switching when the settings PATCH fails', async () => {
    vi.useFakeTimers();
    const initial = boardFor(1, 'A');
    const board = vi.fn(() => of(initial));
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board,
            patchBoardSettings: vi.fn(() =>
              new Subject<{ settings: { activeProjectId: number } }>().asObservable(),
            ),
            reorderItems: vi.fn(),
            reorderColumns: vi.fn(),
            listCommandTemplates: () => of({ templates: [] }),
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
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    const failed = new Subject<never>();
    const api = TestBed.inject(Api);
    vi.mocked(api.patchBoardSettings).mockReturnValue(failed.asObservable());

    session.switchTo(2).subscribe({ error: () => undefined });
    failed.error({ error: { message: '切替失敗' } });
    expect(session.activeId()).toBe(1);
    expect(session.switching()).toBe(false);
    expect(board).toHaveBeenCalledTimes(1);
    expect(f.componentInstance.data().items.map((item) => item.title)).toEqual(['A', 'A2']);
    expect(normalizeBoardData(initial).settings.activeProjectId).toBe(1);
    f.destroy();
  });

  it('ignores a stale board response that arrives after the switched project loads', async () => {
    const first = new Subject<BoardData>();
    const second = new Subject<BoardData>();
    const calls: Array<Subject<BoardData>> = [];
    const board = vi.fn(() => {
      const subject = calls.length === 0 ? first : second;
      calls.push(subject);
      return subject.asObservable();
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            reorderItems: vi.fn(),
            reorderColumns: vi.fn(),
            listCommandTemplates: () => of({ templates: [] }),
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
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    second.next(boardFor(2, 'B'));
    second.complete();
    expect(f.componentInstance.data().items[0].title).toBe('B');
    expect(session.switching()).toBe(false);

    first.next(boardFor(1, 'A'));
    first.complete();
    expect(f.componentInstance.data().items[0].title).toBe('B');
    f.destroy();
  });

  it('hides previous-project cards while activeId has switched and reload is in flight', async () => {
    const held = new Subject<BoardData>();
    const initial = boardFor(1, 'A');
    let phase: 'init' | 'held' = 'init';
    const board = vi.fn(() => {
      if (phase === 'init') return of(initial);
      return held.asObservable();
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            reorderItems: vi.fn(),
            reorderColumns: vi.fn(),
            listCommandTemplates: () => of({ templates: [] }),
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
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    expect([...f.componentInstance.grouped().values()].flat().map((c) => c.title)).toEqual([
      'A',
      'A2',
    ]);

    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    expect(session.activeId()).toBe(2);
    expect(f.componentInstance.data().items.map((c) => c.projectId)).toEqual([1, 1]);
    expect([...f.componentInstance.grouped().values()].flat()).toEqual([]);

    held.next(boardFor(2, 'B'));
    held.complete();
    expect([...f.componentInstance.grouped().values()].flat().map((c) => c.title)).toEqual([
      'B',
      'B2',
    ]);
    f.destroy();
  });

  it('keeps previous-project cards hidden after post-switch reload fails', async () => {
    const held = new Subject<BoardData>();
    const initial = boardFor(1, 'A');
    let phase: 'init' | 'held' = 'init';
    const board = vi.fn(() => {
      if (phase === 'init') return of(initial);
      return held.asObservable();
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            reorderItems: vi.fn(),
            reorderColumns: vi.fn(),
            listCommandTemplates: () => of({ templates: [] }),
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
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    held.error({ error: { message: '再取得失敗' } });
    expect(session.activeId()).toBe(2);
    expect(session.switching()).toBe(false);
    expect(f.componentInstance.data().items.map((c) => c.projectId)).toEqual([1, 1]);
    expect([...f.componentInstance.grouped().values()].flat()).toEqual([]);
    f.destroy();
  });

  it('shows cached items for the new project before post-switch GET settles', async () => {
    const held = new Subject<BoardData>();
    const initial = boardFor(1, 'A');
    const cachedB = boardFor(2, 'B');
    let phase: 'init' | 'held' = 'init';
    const board = vi.fn(() => {
      if (phase === 'init') return of(initial);
      return held.asObservable();
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            reorderItems: vi.fn(),
            reorderColumns: vi.fn(),
            listCommandTemplates: () => of({ templates: [] }),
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
    const session = TestBed.inject(ProjectSession);
    const cache = TestBed.inject(ProjectBoardCache);
    session.activeId.set(1);
    cache.putBoard(2, cachedB.items, cachedB.columns);
    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    expect(session.activeId()).toBe(2);
    expect([...f.componentInstance.grouped().values()].flat().map((c) => c.title)).toEqual([
      'B',
      'B2',
    ]);
    held.error({ error: { message: '再取得失敗' } });
    expect(session.switching()).toBe(false);
    expect([...f.componentInstance.grouped().values()].flat().map((c) => c.title)).toEqual([
      'B',
      'B2',
    ]);
    f.destroy();
  });

  it.each([
    [2, [2, 'B']],
    [0, [null, 'A']],
  ])('follows a poll that names project %d', async (polled, expected) => {
    vi.useFakeTimers();
    let answer = boardFor(1, 'A');
    const board = vi.fn(() => of(answer));
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            board,
            listProjects: () => of({ projects: [{ id: 2, name: '次', position: 1 }] }),
            listCommandTemplates: () => of({ templates: [] }),
            listItemCommandTemplatesByNumber: () => of({ templates: [] }),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
          },
        },
      ],
    });
    const session = TestBed.inject(ProjectSession);
    session.projects.set([{ id: 1, name: 'メイン', position: 0 }]);
    session.bootstrapped.set(true);
    const f = TestBed.createComponent(Board);
    f.detectChanges();
    await f.whenStable();
    const cache = TestBed.inject(ProjectBoardCache);

    answer = { ...boardFor(2, 'B'), settings: { cardLayout: 'pack', activeProjectId: polled } };
    await vi.advanceTimersByTimeAsync(POLL_MS);
    expect([session.activeId(), f.componentInstance.data().items[0].title]).toEqual(expected);
    expect(session.switching()).toBe(false);
    expect(cache.getBoard(1)).toBeUndefined();
  });

  describe('with answers that take time', () => {
    async function open() {
      vi.useFakeTimers();
      const { server, api } = fakeProjectServer();
      TestBed.configureTestingModule({
        imports: [Board],
        providers: [provideRouter([]), { provide: Api, useValue: api }],
      });
      const session = TestBed.inject(ProjectSession);
      session.projects.set([1, 2, 3].map((id) => ({ id, name: `P${id}`, position: id })));
      session.activeId.set(1);
      session.bootstrapped.set(true);
      const f = TestBed.createComponent(Board);
      f.detectChanges();
      await vi.advanceTimersByTimeAsync(ANSWER_MS);
      const shown = () => [session.activeId(), f.componentInstance.data().items[0]?.title];
      expect(shown()).toEqual([1, 'P1']);
      api.boardConditional.mockClear();
      const board = f.componentInstance;
      const columns = () => board.columns().map((c) => c.name);
      const settle = () => vi.advanceTimersByTimeAsync(4 * ANSWER_MS);
      return { server, api, session, shown, board, columns, settle };
    }

    it.each([
      ['its cached columns and settings', true, ['Todo', 'Cached'], 'free'],
      ['no columns and the default settings without a cache', false, [], 'pack'],
    ])('starts a switch with %s', async (_, cached, names, layout) => {
      const { session, board, columns, settle } = await open();
      board.data.update((d) => ({
        ...d,
        settings: { ...d.settings, cardLayout: cached ? 'pack' : 'free' },
      }));
      expect(columns()).toEqual(['Todo', 'Only P1']);
      const cols = [
        { id: 1, name: 'Todo', position: 0 },
        { id: 50, name: 'Cached', position: 1 },
      ];
      if (cached)
        TestBed.inject(ProjectBoardCache).putBoard(2, [], cols, {
          cardLayout: 'free',
          activeProjectId: 3, // stale
        });
      session.switchTo(2).subscribe();
      await vi.advanceTimersByTimeAsync(ANSWER_MS); // saved; the reload is on its way
      expect(columns()).toEqual(names);
      expect(board.data().settings).toEqual({
        cardLayout: layout,
        activeProjectId: 1,
      });
      await settle();
      expect(columns()).toEqual(['Todo', 'Only P2']);
      expect(board.cardLayout()).toBe('pack');
    });

    it('gets the columns with a later poll when the reload after a switch failed', async () => {
      const { api, session, columns, settle } = await open();
      api.boardConditional.mockReturnValueOnce(throwError(() => new Error('offline')) as never);
      session.switchTo(2).subscribe();
      await settle();
      expect(columns()).toEqual([]);
      await vi.advanceTimersByTimeAsync(POLL_MS + ANSWER_MS);
      expect(columns()).toEqual(['Todo', 'Only P2']);
    });

    it('loads the project of a deep link when the screen is opened again', async () => {
      const { api, session, settle, board } = await open();
      session.viewFromDeepLink(2);
      await settle();
      api.boardConditional.mockClear();
      board.load({ useCache: true });
      await settle();
      expect(api.boardConditional.mock.calls[0][0]).toBe(2);
      expect(TestBed.inject(ProjectBoardCache).getBoard(2)?.map((i) => i.title)).toEqual(['P2']);
      await vi.advanceTimersByTimeAsync(POLL_MS);
      expect(api.boardConditional).toHaveBeenLastCalledWith(2, '"1-1"'); // the ETag of that answer
    });

    describe('while a column is being added', () => {
      const added = { id: 60, name: 'Added', position: 9 };
      let restoreDialog: () => void;
      beforeEach(() => (restoreDialog = stubDialog()));
      afterEach(() => {
        TestBed.resetTestingModule(); // closes the dialog, so before it is restored
        restoreDialog();
      });

      async function add() {
        const opened = await open();
        const answer = new Subject<typeof added>();
        const createColumn = vi.fn(() => answer);
        Object.assign(opened.api, { createColumn });
        opened.board.openColumn();
        opened.board.columnForm.setValue({ name: 'Added' });
        opened.board.addColumn();
        expect(createColumn).toHaveBeenCalledExactlyOnceWith('Added', 1);
        const reply = () => (answer.next(added), answer.complete());
        const cached = (id: number) =>
          TestBed.inject(ProjectBoardCache)
            .getBoardSnapshot(id)
            ?.columns.map((c) => c.name);
        return { ...opened, reply, cached };
      }

      it('shows it in the project it was added to', async () => {
        const { reply, columns, cached, board } = await add();
        reply();
        expect(columns()).toEqual(['Todo', 'Only P1', 'Added']);
        expect(cached(1)).toEqual(['Todo', 'Only P1', 'Added']);
        expect(board.modal()).toBeNull();
      });

      it('does not show it in the project switched to', async () => {
        const { reply, columns, cached, board, session, settle } = await add();
        session.switchTo(2).subscribe();
        await settle();
        const { columns: p2 } = board.data();
        board.listFilter.setStatusShown('board', p2.map((c) => c.id), p2[0].id, false);
        const chosen = board.listFilter.filter('board').statusIds;
        expect(chosen).toEqual([p2[1].id]);
        reply();
        expect(board.listFilter.filter('board').statusIds).toEqual(chosen);
        board.listFilter.clear('board');
        await settle();
        expect(columns()).toEqual(['Todo', 'Only P2']);
        expect(cached(2)).toEqual(['Todo', 'Only P2']);
        expect(board.modal()).toBeNull();
      });

      it('leaves it to the reload while switching back', async () => {
        const { reply, cached, session, settle } = await add();
        const before = cached(1);
        session.switchTo(2).subscribe();
        await settle();
        session.switchTo(1).subscribe(); // the board of project 2 is still on screen
        reply();
        expect(cached(1)).toEqual(before);
      });

      it('does not show it twice when a reload was faster', async () => {
        const { reply, columns, board } = await add();
        board.data.update((d) => ({ ...d, columns: [...d.columns, added] }));
        reply();
        expect(columns()).toEqual(['Todo', 'Only P1', 'Added']);
      });
    });

    it('moves with a later poll when the list could not be loaded', async () => {
      const { server, api, shown } = await open();
      server.active = 2;
      server.listFails = true;
      await vi.advanceTimersByTimeAsync(POLL_MS);
      expect(api.listProjects).toHaveBeenCalledTimes(1);
      expect(shown()).toEqual([1, 'P1']);

      server.listFails = false;
      await vi.advanceTimersByTimeAsync(POLL_MS + 3 * ANSWER_MS);
      expect(shown()).toEqual([2, 'P2']);
    });

    it('drops a reload that already belongs to another project', async () => {
      const { server, session, shown } = await open();
      session.switchTo(2).subscribe();
      await vi.advanceTimersByTimeAsync(ANSWER_MS); // saved; the reload is on its way
      server.active = 3; // switched in another tab
      await vi.advanceTimersByTimeAsync(ANSWER_MS);
      expect(shown()).toEqual([2, 'P1']);
      expect(TestBed.inject(ProjectBoardCache).getBoard(2)).toBeUndefined();

      await vi.advanceTimersByTimeAsync(5 * ANSWER_MS);
      expect(shown()).toEqual([3, 'P3']);
      expect(session.switching()).toBe(false);
    });

    it('ignores a poll answered while the user is switching', async () => {
      const { server, api, session, shown } = await open();
      server.revision++; // someone changed an item, so the poll gets a body and not a 304
      while (!api.boardConditional.mock.calls.length) await vi.advanceTimersByTimeAsync(ANSWER_MS);
      session.switchTo(2).subscribe(); // the poll, still for project 1, is answered first
      await vi.advanceTimersByTimeAsync(3 * ANSWER_MS);
      expect(api.listProjects).not.toHaveBeenCalled();
      expect(shown()).toEqual([2, 'P2']);
    });
  });
});
