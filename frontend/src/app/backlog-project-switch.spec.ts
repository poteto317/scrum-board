import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Backlog } from './backlog';
import { Item } from './models';
import { projectAccessInterceptor } from './project-access.interceptor';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';
import { ANSWER_MS, fakeProjectServer } from './test/fake-project-server';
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

const columns = [
  { id: 1, name: 'Todo', position: 0 },
  { id: 2, name: 'Doing', position: 1 },
];

describe('Backlog project switch', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('blocks reorder and live refresh until the post-switch reload finishes', async () => {
    vi.useFakeTimers();
    const initialItems = [card(1, 'A', 1), card(2, 'B', 1)];
    const nextItems = [card(3, 'C', 2), card(4, 'D', 2)];
    const heldBacklog = new Subject<{ items: Item[] }>();
    const heldBoard = new Subject<{ columns: typeof columns; items: Item[] }>();
    let phase: 'init' | 'held' | 'after' = 'init';
    const backlog = vi.fn(() => {
      if (phase === 'init') return of({ items: initialItems });
      if (phase === 'held') return heldBacklog.asObservable();
      return of({ items: nextItems });
    });
    const board = vi.fn(() => {
      if (phase === 'init') return of({ columns, items: initialItems });
      if (phase === 'held') return heldBoard.asObservable();
      return of({ columns, items: nextItems });
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Backlog],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            backlog,
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
            putListFilter: (f: { board: { query: string; statusIds: number[] }; backlog: { query: string; statusIds: number[] } }) => of(f),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Backlog);
    f.detectChanges();
    await f.whenStable();
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    expect(f.componentInstance.canReorder()).toBe(true);
    expect(backlog).toHaveBeenCalledTimes(1);

    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    expect(session.switching()).toBe(true);
    expect(f.componentInstance.canReorder()).toBe(false);

    await vi.advanceTimersByTimeAsync(POLL_MS);
    expect(backlog).toHaveBeenCalledTimes(1);
    expect(board).toHaveBeenCalledTimes(1);

    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    expect(backlog).toHaveBeenCalledTimes(2);
    expect(board).toHaveBeenCalledTimes(2);
    expect(session.switching()).toBe(true);

    await vi.advanceTimersByTimeAsync(POLL_MS);
    expect(backlog).toHaveBeenCalledTimes(2);

    heldBacklog.next({ items: nextItems });
    heldBacklog.complete();
    heldBoard.next({ columns, items: nextItems });
    heldBoard.complete();
    expect(session.switching()).toBe(false);
    expect(f.componentInstance.items().map((item) => item.title)).toEqual(['C', 'D']);
    expect(f.componentInstance.canReorder()).toBe(true);

    phase = 'after';
    await vi.advanceTimersByTimeAsync(POLL_MS);
    expect(backlog).toHaveBeenCalledTimes(3);
    f.destroy();
  });

  it('restores the select id and does not reload when the switch PATCH fails', async () => {
    const backlog = vi.fn(() => of({ items: [card(1, 'A', 1), card(2, 'B', 1)] }));
    const board = vi.fn(() =>
      of({ columns, items: [card(1, 'A', 1), card(2, 'B', 1)] }),
    );
    const patch = new Subject<never>();
    TestBed.configureTestingModule({
      imports: [Backlog],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            backlog,
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
            putListFilter: (f: { board: { query: string; statusIds: number[] }; backlog: { query: string; statusIds: number[] } }) => of(f),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Backlog);
    f.detectChanges();
    await f.whenStable();
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.error({ error: { message: '切替失敗' } });
    expect(session.activeId()).toBe(1);
    expect(session.switching()).toBe(false);
    expect(session.error()).toContain('切替失敗');
    expect(backlog).toHaveBeenCalledTimes(1);
    expect(f.componentInstance.items().map((item) => item.title)).toEqual(['A', 'B']);
    f.destroy();
  });

  it('hides previous-project cards while activeId has switched and reload is in flight', async () => {
    const initialItems = [card(1, 'A', 1), card(2, 'B', 1)];
    const heldBacklog = new Subject<{ items: Item[] }>();
    const heldBoard = new Subject<{ columns: typeof columns; items: Item[] }>();
    let phase: 'init' | 'held' = 'init';
    const backlog = vi.fn(() => {
      if (phase === 'init') return of({ items: initialItems });
      return heldBacklog.asObservable();
    });
    const board = vi.fn(() => {
      if (phase === 'init') return of({ columns, items: initialItems });
      return heldBoard.asObservable();
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Backlog],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            backlog,
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
            putListFilter: (f: { board: { query: string; statusIds: number[] }; backlog: { query: string; statusIds: number[] } }) => of(f),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Backlog);
    f.detectChanges();
    await f.whenStable();
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    expect(f.componentInstance.filteredItems().map((c) => c.title)).toEqual(['A', 'B']);

    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    expect(session.activeId()).toBe(2);
    expect(f.componentInstance.items().map((c) => c.projectId)).toEqual([1, 1]);
    expect(f.componentInstance.activeItems()).toEqual([]);
    expect(f.componentInstance.filteredItems()).toEqual([]);

    heldBacklog.next({ items: [card(3, 'C', 2)] });
    heldBacklog.complete();
    heldBoard.next({ columns, items: [card(3, 'C', 2)] });
    heldBoard.complete();
    expect(f.componentInstance.filteredItems().map((c) => c.title)).toEqual(['C']);
    f.destroy();
  });

  it('keeps previous-project cards hidden after post-switch reload fails', async () => {
    const initialItems = [card(1, 'A', 1), card(2, 'B', 1)];
    const heldBacklog = new Subject<{ items: Item[] }>();
    const heldBoard = new Subject<{ columns: typeof columns; items: Item[] }>();
    let phase: 'init' | 'held' = 'init';
    const backlog = vi.fn(() => {
      if (phase === 'init') return of({ items: initialItems });
      return heldBacklog.asObservable();
    });
    const board = vi.fn(() => {
      if (phase === 'init') return of({ columns, items: initialItems });
      return heldBoard.asObservable();
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Backlog],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            backlog,
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
            putListFilter: (f: { board: { query: string; statusIds: number[] }; backlog: { query: string; statusIds: number[] } }) => of(f),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Backlog);
    f.detectChanges();
    await f.whenStable();
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    heldBacklog.error({ error: { message: '再取得失敗' } });
    heldBoard.error({ error: { message: '再取得失敗' } });
    expect(session.activeId()).toBe(2);
    expect(session.switching()).toBe(false);
    expect(f.componentInstance.items().map((c) => c.projectId)).toEqual([1, 1]);
    expect(f.componentInstance.activeItems()).toEqual([]);
    expect(f.componentInstance.filteredItems()).toEqual([]);
    f.destroy();
  });

  it('shows cached backlog items before post-switch forkJoin settles', async () => {
    const heldBacklog = new Subject<{ items: Item[] }>();
    const heldBoard = new Subject<{ columns: typeof columns; items: Item[] }>();
    const initialItems = [card(1, 'A', 1)];
    const cached = [card(3, 'C', 2), card(4, 'D', 2)];
    let phase: 'init' | 'held' = 'init';
    const backlog = vi.fn(() => {
      if (phase === 'init') return of({ items: initialItems });
      return heldBacklog.asObservable();
    });
    const board = vi.fn(() => {
      if (phase === 'init') return of({ columns, items: initialItems });
      return heldBoard.asObservable();
    });
    const patch = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    TestBed.configureTestingModule({
      imports: [Backlog],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            backlog,
            board,
            patchBoardSettings: vi.fn(() => patch.asObservable()),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
            putListFilter: (f: { board: { query: string; statusIds: number[] }; backlog: { query: string; statusIds: number[] } }) => of(f),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Backlog);
    f.detectChanges();
    await f.whenStable();
    const session = TestBed.inject(ProjectSession);
    const cache = TestBed.inject(ProjectBoardCache);
    session.activeId.set(1);
    cache.putBacklog(2, cached);
    phase = 'held';
    session.switchTo(2).subscribe({ error: () => undefined });
    patch.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    patch.complete();
    expect(f.componentInstance.activeItems().map((c) => c.title)).toEqual(['C', 'D']);
    heldBacklog.error({ error: { message: '再取得失敗' } });
    heldBoard.error({ error: { message: '再取得失敗' } });
    expect(f.componentInstance.activeItems().map((c) => c.title)).toEqual(['C', 'D']);
    f.destroy();
  });

  it('follows a poll that names another project', async () => {
    vi.useFakeTimers();
    let active = 1;
    const answer = () => ({ columns, items: [], settings: { cardLayout: 'pack', activeProjectId: active } });
    TestBed.configureTestingModule({
      imports: [Backlog],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            backlog: () => of({ items: [card(active, `P${active}`, active)] }),
            board: () => of(answer()),
            listProjects: () => of({ projects: [{ id: 2, name: '次', position: 1 }] }),
            listLabels: () => of({ labels: [] }),
            listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
          },
        },
      ],
    });
    const session = TestBed.inject(ProjectSession);
    session.projects.set([{ id: 1, name: 'メイン', position: 0 }]);
    session.bootstrapped.set(true);
    const f = TestBed.createComponent(Backlog);
    f.detectChanges();
    await f.whenStable();
    expect(f.componentInstance.items()[0].title).toBe('P1');

    active = 2;
    await vi.advanceTimersByTimeAsync(5000);
    expect(session.activeId()).toBe(2);
    expect(f.componentInstance.items()[0].title).toBe('P2');
    expect(session.switching()).toBe(false);
  });

  describe('with answers that take time', () => {
    async function open() {
      vi.useFakeTimers();
      const { server, api } = fakeProjectServer();
      TestBed.configureTestingModule({
        imports: [Backlog],
        providers: [provideRouter([]), { provide: Api, useValue: api }],
      });
      const session = TestBed.inject(ProjectSession);
      session.projects.set([1, 2, 3].map((id) => ({ id, name: `P${id}`, position: id })));
      session.activeId.set(1);
      session.bootstrapped.set(true);
      const f = TestBed.createComponent(Backlog);
      f.detectChanges();
      await vi.advanceTimersByTimeAsync(ANSWER_MS);
      const shown = () => [session.activeId(), f.componentInstance.items()[0]?.title];
      expect(shown()).toEqual([1, 'P1']);
      api.backlogConditional.mockClear();
      const columns = () => f.componentInstance.columns().map((c) => c.name);
      return { server, api, session, shown, columns };
    }

    it('asks for the project on screen, on load, on a poll and after a switch', async () => {
      const { api, session } = await open();
      const asked = () => [api.backlogConditional, api.boardMetaConditional].map((f) => f.mock.lastCall?.[0]);
      expect(api.boardMetaConditional.mock.calls).toEqual([[1, undefined]]);
      await vi.advanceTimersByTimeAsync(POLL_MS);
      expect(api.boardMetaConditional).toHaveBeenLastCalledWith(1, '"1-1"');
      expect(asked()).toEqual([1, 1]);
      session.switchTo(2).subscribe();
      await vi.advanceTimersByTimeAsync(3 * ANSWER_MS);
      expect(asked()).toEqual([2, 2]);
      session.viewFromDeepLink(3);
      await vi.advanceTimersByTimeAsync(3 * ANSWER_MS);
      expect(asked()).toEqual([3, 3]);
    });

    it.each([
      ['the columns of the cached backlog', 'backlog', ['Todo', 'Cached']],
      ['the columns of the cached board', 'board', ['Todo', 'Cached']],
      ['no columns without a cache', '', []],
    ])('starts a switch with %s, never those of the project before', async (_, cached, expected) => {
      const { session, columns } = await open();
      expect(columns()).toEqual(['Todo', 'Only P1']);
      const cache = TestBed.inject(ProjectBoardCache);
      const cols = [
        { id: 1, name: 'Todo', position: 0 },
        { id: 50, name: 'Cached', position: 1 },
      ];
      if (cached === 'backlog') cache.putBacklog(2, [], cols);
      if (cached === 'board') cache.putBoard(2, [], cols);
      if (cached === 'board') cache.putBacklogIfAbsent(2, []); // as a prefetch does, without columns
      session.switchTo(2).subscribe();
      await vi.advanceTimersByTimeAsync(ANSWER_MS); // saved; the reload is on its way
      expect(columns()).toEqual(expected);
      await vi.advanceTimersByTimeAsync(ANSWER_MS);
      expect(columns()).toEqual(['Todo', 'Only P2']);
    });

    it('goes to the project chosen in another tab before the screen was opened', async () => {
      vi.useFakeTimers();
      const { server, api } = fakeProjectServer();
      server.active = 2;
      TestBed.configureTestingModule({
        imports: [Backlog],
        providers: [provideRouter([]), { provide: Api, useValue: api }],
      });
      const session = TestBed.inject(ProjectSession);
      session.projects.set([1, 2, 3].map((id) => ({ id, name: `P${id}`, position: id })));
      session.activeId.set(1);
      session.bootstrapped.set(true);
      const f = TestBed.createComponent(Backlog);
      f.detectChanges();
      await vi.advanceTimersByTimeAsync(ANSWER_MS);
      expect(TestBed.inject(ProjectBoardCache).getBacklog(2)).toBeUndefined();
      await vi.advanceTimersByTimeAsync(5 * ANSWER_MS);
      expect(session.activeId()).toBe(2);
      expect(f.componentInstance.items().map((i) => i.title)).toEqual(['P2']);
    });

    it.each([
      ['a deep link to the active project', 2, 1, false, true],
      ['the active project to a deep link', 1, 2, true, true],
      ['one project to another, with unchanged columns', 1, 2, false, false],
    ])('drops a poll sent before a switch from %s', async (_, from, to, toDeepLink, columnsChanged) => {
      const { server, api, session, shown } = await open();
      const settle = () => vi.advanceTimersByTimeAsync(4 * ANSWER_MS);
      if (from !== 1) session.viewFromDeepLink(from);
      await settle();
      const late = new Subject<ReturnType<typeof answer>>();
      const answer = () => ({
        status: 'ok' as const,
        etag: '"late"',
        body: { items: [card(90, 'late', from)] },
      });
      api.backlogConditional.mockClear();
      api.backlogConditional.mockReturnValueOnce(late);
      if (columnsChanged) server.revision++;
      while (!api.backlogConditional.mock.calls.length) await vi.advanceTimersByTimeAsync(ANSWER_MS);
      if (toDeepLink) session.viewFromDeepLink(to);
      else session.switchTo(to).subscribe();
      await settle();
      expect(shown()).toEqual([to, `P${to}`]);
      late.next(answer());
      late.complete();
      await settle();
      expect(shown()).toEqual([to, `P${to}`]);
      expect(TestBed.inject(ProjectBoardCache).getBacklog(to)?.map((i) => i.title)).toEqual([`P${to}`]);
      await vi.advanceTimersByTimeAsync(POLL_MS);
      expect(api.backlogConditional).not.toHaveBeenLastCalledWith(to, '"late"');
    });

    it('moves to another project when the server refuses the one on screen', async () => {
      vi.useFakeTimers();
      TestBed.configureTestingModule({
        imports: [Backlog],
        providers: [
          provideRouter([]),
          provideHttpClient(withInterceptors([projectAccessInterceptor])),
          provideHttpClientTesting(),
        ],
      });
      const session = TestBed.inject(ProjectSession);
      session.projects.set([1, 2].map((id) => ({ id, name: `P${id}`, position: id })));
      session.activeId.set(1);
      session.bootstrapped.set(true);
      const http = TestBed.inject(HttpTestingController);
      const refused: string[] = [];
      const filter = { query: '', statusIds: [] };
      const bodies: Record<string, object> = {
        '/api/projects': { projects: [{ id: 2, name: 'P2', position: 2 }] },
        '/api/board/meta': { columns, settings: { cardLayout: 'pack', activeProjectId: 2 } },
        '/api/backlog': { items: [card(2, 'P2', 2)] },
        '/api/list-filter': { board: filter, backlog: filter },
        '/api/labels': { labels: [] },
      };
      const f = TestBed.createComponent(Backlog);
      for (let round = 0; round < 8; round++) {
        f.detectChanges();
        for (const req of http.match(() => true)) {
          if (req.cancelled) continue; // one refusal cancels the request sent with it
          const url = new URL(req.request.urlWithParams, 'http://localhost');
          if (url.searchParams.get('projectId') === '1') {
            refused.push(url.pathname);
            req.flush({ error: 'x' }, { status: 400, statusText: 'Bad Request' });
          } else req.flush(bodies[url.pathname] ?? {});
        }
        await vi.advanceTimersByTimeAsync(ANSWER_MS);
      }
      expect(refused).not.toEqual([]);
      expect(session.activeId()).toBe(2);
      expect(f.componentInstance.items().map((i) => i.title)).toEqual(['P2']);
      expect(f.componentInstance.error()).toBe('');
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
      expect(TestBed.inject(ProjectBoardCache).getBacklog(2)).toBeUndefined();

      await vi.advanceTimersByTimeAsync(5 * ANSWER_MS);
      expect(shown()).toEqual([3, 'P3']);
      expect(session.switching()).toBe(false);
    });

    it('ignores a poll answered while the user is switching', async () => {
      const { server, api, session, shown } = await open();
      server.revision++; // someone changed an item, so the poll gets a body and not a 304
      while (!api.backlogConditional.mock.calls.length) await vi.advanceTimersByTimeAsync(ANSWER_MS);
      session.switchTo(2).subscribe(); // the poll, still for project 1, is answered first
      await vi.advanceTimersByTimeAsync(3 * ANSWER_MS);
      expect(api.listProjects).not.toHaveBeenCalled();
      expect(shown()).toEqual([2, 'P2']);
    });
  });
});
