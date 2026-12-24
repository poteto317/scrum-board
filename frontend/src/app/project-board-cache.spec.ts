import { Observable, of, Subject, throwError } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import { ConditionalGetResult } from './conditional-get';
import { BoardData, Column, Item } from './models';
import { ProjectBoardCache } from './project-board-cache';
import { itemFixture } from './test/item-fixture';

function item(id: number, projectId: number, columnId = 1): Item {
  return itemFixture({ id, projectId, columnId, title: `t${id}`, position: 0 });
}

const cols: Column[] = [
  { id: 1, name: 'Todo', position: 0 },
  { id: 2, name: 'Doing', position: 1 },
];

describe('ProjectBoardCache', () => {
  let fetcher: BoardConditionalFetcher;

  beforeEach(() => {
    fetcher = new BoardConditionalFetcher();
  });

  it('putIfAbsent does not clobber existing board cache', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    cache.putBoardIfAbsent(2, [item(9, 2)], cols);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([1]);
  });

  it('put overwrites board cache', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    cache.putBoard(2, [item(3, 2)], cols);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([3]);
  });

  it('keeps board and backlog caches separate', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    cache.putBacklog(2, [item(2, 2)]);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([1]);
    expect(cache.getBacklog(2)?.map((i) => i.id)).toEqual([2]);
  });

  it('stores columns on snapshot and bumps revision', () => {
    const cache = new ProjectBoardCache();
    const before = cache.revision();
    cache.putBoard(2, [item(1, 2, 2)], cols);
    expect(cache.revision()).toBeGreaterThan(before);
    expect(cache.getBoardSnapshot(2)?.columns.map((c) => c.name)).toEqual([
      'Todo',
      'Doing',
    ]);
  });

  it('ignores put with empty columns (not warm)', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], []);
    expect(cache.getBoard(2)).toBeUndefined();
    expect(cache.getBoardSnapshot(2)).toBeUndefined();
  });

  it('keeps warm snapshot when a later put has empty columns (no-op)', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    cache.putBoard(2, [item(9, 2)], []);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([1]);
  });

  it('dedupes same-kind prefetch and allows other kind while in flight', () => {
    const cache = new ProjectBoardCache();
    const boardHeld = new Subject<{ items: Item[]; columns: Column[] }>();
    const backlogHeld = new Subject<{ items: Item[] }>();
    const board = vi.fn(() => boardHeld.asObservable());
    const backlog = vi.fn(() => backlogHeld.asObservable());
    const api = { board, backlog } as unknown as Api;

    cache.prefetchBoard(api, 2);
    cache.prefetchBoard(api, 2);
    cache.prefetchBacklog(api, 2);

    expect(board).toHaveBeenCalledTimes(1);
    expect(backlog).toHaveBeenCalledTimes(1);

    boardHeld.next({ items: [item(1, 2)], columns: cols });
    boardHeld.complete();
    backlogHeld.next({ items: [item(2, 2)] });
    backlogHeld.complete();

    expect(cache.getBoard(2)?.[0]?.id).toBe(1);
    expect(cache.getBacklog(2)?.[0]?.id).toBe(2);
  });

  it('prefetchBoard persists columns from API response', () => {
    const cache = new ProjectBoardCache();
    const board = vi.fn(() =>
      of({ items: [item(1, 2, 2)], columns: cols, settings: { cardLayout: 'pack' as const } }),
    );
    cache.prefetchBoard({ board } as unknown as Api, 2);
    expect(cache.getBoardSnapshot(2)?.columns).toEqual(cols);
  });

  it('skips prefetch when cache already warm', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const board = vi.fn(() => of({ items: [item(9, 2)], columns: cols }));
    cache.prefetchBoard({ board } as unknown as Api, 2);
    expect(board).not.toHaveBeenCalled();
  });

  it('re-prefetches when prior response had no columns', () => {
    const cache = new ProjectBoardCache();
    const board = vi
      .fn()
      .mockReturnValueOnce(of({ items: [item(1, 2)] }))
      .mockReturnValueOnce(of({ items: [item(2, 2)], columns: cols }));
    const api = { board } as unknown as Api;
    cache.prefetchBoard(api, 2);
    expect(cache.getBoardSnapshot(2)).toBeUndefined();
    cache.prefetchBoard(api, 2);
    expect(board).toHaveBeenCalledTimes(2);
    expect(cache.getBoardSnapshot(2)?.items[0]?.id).toBe(2);
  });

  it('prefetchOthers skips active id', () => {
    const cache = new ProjectBoardCache();
    const board = vi.fn(() =>
      of({ items: [item(1, 3)], columns: cols, settings: { cardLayout: 'pack' as const } }),
    );
    cache.prefetchOthers({ board, backlog: vi.fn() } as unknown as Api, 1, [1, 3], false);
    expect(board).toHaveBeenCalledTimes(1);
    expect(board).toHaveBeenCalledWith(3);
  });

  it('releases in-flight after HTTP error so another prefetch can run', () => {
    const cache = new ProjectBoardCache();
    const board = vi
      .fn()
      .mockReturnValueOnce(throwError(() => new Error('fail')))
      .mockReturnValueOnce(of({ items: [item(1, 2)], columns: cols }));
    const api = { board } as unknown as Api;
    cache.prefetchBoard(api, 2);
    expect(board).toHaveBeenCalledTimes(1);
    cache.prefetchBoard(api, 2);
    expect(board).toHaveBeenCalledTimes(2);
    expect(cache.getBoard(2)?.[0]?.id).toBe(1);
  });

  it('does not let a late prefetch overwrite a fresher put', () => {
    const cache = new ProjectBoardCache();
    const held = new Subject<{ items: Item[]; columns: Column[] }>();
    const board = vi.fn(() => held.asObservable());
    cache.prefetchBoard({ board } as unknown as Api, 2);
    cache.putBoard(2, [item(5, 2)], cols);
    held.next({ items: [item(1, 2)], columns: cols });
    held.complete();
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([5]);
  });

  it('refreshOthers fetches warm boards and updates the snapshot', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const board = vi.fn(() => of({ items: [item(9, 2, 2)], columns: cols }));
    cache.refreshOthers({ board } as unknown as Api, fetcher, 1, [1, 2]);
    expect(board).toHaveBeenCalledTimes(1);
    expect(board).toHaveBeenCalledWith(2);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([9]);
  });

  it('refreshOthers skips active and non-positive ids', () => {
    const cache = new ProjectBoardCache();
    const board = vi.fn(() => of({ items: [item(1, 3)], columns: cols }));
    cache.refreshOthers({ board } as unknown as Api, fetcher, 1, [1, 0, -2, Number.NaN, 3]);
    expect(board).toHaveBeenCalledTimes(1);
    expect(board).toHaveBeenCalledWith(3);
  });

  it('keeps the warm snapshot while refresh is in flight', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const held = new Subject<{ items: Item[]; columns: Column[] }>();
    const board = vi.fn(() => held.asObservable());
    cache.refreshOthers({ board } as unknown as Api, fetcher, 1, [2]);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([1]);
    held.next({ items: [item(9, 2)], columns: cols });
    held.complete();
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([9]);
  });

  it('does not let a late refresh overwrite a fresher put', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const held = new Subject<{ items: Item[]; columns: Column[] }>();
    const board = vi.fn(() => held.asObservable());
    cache.refreshOthers({ board } as unknown as Api, fetcher, 1, [2]);
    cache.putBoard(2, [item(5, 2)], cols);
    held.next({ items: [item(9, 2)], columns: cols });
    held.complete();
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([5]);
  });

  it('keeps the warm snapshot when refresh fails', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const board = vi.fn(() => throwError(() => new Error('fail')));
    cache.refreshOthers({ board } as unknown as Api, fetcher, 1, [2]);
    expect(board).toHaveBeenCalledWith(2);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([1]);
  });

  it('dedupes refreshOthers while the same board key is in flight', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const held = new Subject<{ items: Item[]; columns: Column[] }>();
    const board = vi.fn(() => held.asObservable());
    const api = { board } as unknown as Api;
    cache.refreshOthers(api, fetcher, 1, [2]);
    cache.refreshOthers(api, fetcher, 1, [2]);
    expect(board).toHaveBeenCalledTimes(1);
    held.next({ items: [item(9, 2)], columns: cols });
    held.complete();
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([9]);
  });

  it('allows refreshOthers again after a failed refresh releases in-flight', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const board = vi
      .fn()
      .mockReturnValueOnce(throwError(() => new Error('fail')))
      .mockReturnValueOnce(of({ items: [item(9, 2)], columns: cols }));
    const api = { board } as unknown as Api;
    cache.refreshOthers(api, fetcher, 1, [2]);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([1]);
    cache.refreshOthers(api, fetcher, 1, [2]);
    expect(board).toHaveBeenCalledTimes(2);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([9]);
  });

  it('skips refreshOthers while soft prefetchBoard is in flight for the same id', () => {
    const cache = new ProjectBoardCache();
    const held = new Subject<{ items: Item[]; columns: Column[] }>();
    const board = vi.fn(() => held.asObservable());
    const api = { board } as unknown as Api;
    cache.prefetchBoard(api, 2);
    expect(board).toHaveBeenCalledTimes(1);
    cache.refreshOthers(api, fetcher, 1, [2]);
    expect(board).toHaveBeenCalledTimes(1);
    held.next({ items: [item(1, 2)], columns: cols });
    held.complete();
    cache.refreshOthers(api, fetcher, 1, [2]);
    expect(board).toHaveBeenCalledTimes(2);
  });

  it('keeps the warm snapshot when refresh returns empty columns', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    const before = cache.revision();
    const board = vi.fn(() => of({ items: [item(9, 2)], columns: [] }));
    cache.refreshOthers({ board } as unknown as Api, fetcher, 1, [2]);
    expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([1]);
    expect(cache.revision()).toBe(before);
  });

  it('keeps the board settings with the snapshot, as a copy', () => {
    const cache = new ProjectBoardCache();
    const settings = { cardLayout: 'free' as const, activeProjectId: 2 };
    cache.putBoard(2, [item(1, 2)], cols, settings);
    const snap = cache.getBoardSnapshot(2);
    expect(snap?.settings).toEqual(settings);
    expect(snap?.settings).not.toBe(settings);
    settings.cardLayout = 'pack' as never;
    expect(cache.getBoardSnapshot(2)?.settings?.cardLayout).toBe('free');
  });

  it('has no settings when the board was stored without them', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    expect(cache.getBoardSnapshot(2)?.settings).toBeUndefined();
  });

  it('prefetchBoard keeps the settings of the API response', () => {
    const cache = new ProjectBoardCache();
    const api = {
      board: () => of({ items: [item(1, 3)], columns: cols, settings: { cardLayout: 'free' } }),
      backlog: () => of([]),
    } as unknown as Api;
    cache.prefetchBoard(api, 3);
    expect(cache.getBoardSnapshot(3)?.settings?.cardLayout).toBe('free');
  });

  it('keeps backlog items with their columns as one view', () => {
    const cache = new ProjectBoardCache();
    cache.putBacklog(2, [item(2, 2)], cols);
    const view = cache.getBacklogView(2);
    expect(view?.items.map((i) => i.id)).toEqual([2]);
    expect(view?.columns).toEqual(cols);
    expect(view?.columns).not.toBe(cols);
  });

  it('has no backlog view without columns (items alone cannot be shown)', () => {
    const cache = new ProjectBoardCache();
    cache.putBacklog(2, [item(2, 2)]);
    expect(cache.getBacklogView(2)).toBeUndefined();
    expect(cache.getBacklog(2)?.map((i) => i.id)).toEqual([2]);
  });

  it('drops the earlier columns when the items are stored again without columns', () => {
    const cache = new ProjectBoardCache();
    cache.putBacklog(2, [item(2, 2)], cols);
    cache.putBacklog(2, [item(3, 2)]);
    expect(cache.getBacklogView(2)).toBeUndefined();
    expect(cache.getBacklog(2)?.map((i) => i.id)).toEqual([3]);
  });

  it('clear drops the backlog view', () => {
    const cache = new ProjectBoardCache();
    cache.putBacklog(2, [item(2, 2)], cols);
    cache.clear();
    expect(cache.getBacklogView(2)).toBeUndefined();
  });

  it('clear drops board and backlog snapshots', () => {
    const cache = new ProjectBoardCache();
    cache.putBoard(2, [item(1, 2)], cols);
    cache.putBacklog(2, [item(2, 2)]);
    cache.clear();
    expect(cache.getBoard(2)).toBeUndefined();
    expect(cache.getBacklog(2)).toBeUndefined();
  });

  it('clear prevents a late prefetch response from repopulating', () => {
    const cache = new ProjectBoardCache();
    const held = new Subject<{ items: Item[]; columns: Column[] }>();
    const board = vi.fn(() => held.asObservable());
    const api = { board } as unknown as Api;
    cache.prefetchBoard(api, 2);
    cache.clear();
    held.next({ items: [item(9, 2)], columns: cols });
    held.complete();
    expect(cache.getBoard(2)).toBeUndefined();
  });

  it('deep-clones labels and syncs/prunes labels across cached boards and backlogs', () => {
    const cache = new ProjectBoardCache();
    const orig = {
      ...item(1, 2),
      labels: [
        { id: 10, name: 'Bug', color: '#ef4444' },
        { id: 20, name: 'API', color: '#3b82f6' },
      ],
    };
    cache.putBoard(2, [orig], cols);
    cache.putBacklog(2, [orig], cols);

    orig.labels[0].name = 'MutatedOutside';
    expect(cache.getBoard(2)?.[0].labels?.[0].name).toBe('Bug');

    cache.syncUpdatedLabel({ id: 10, name: 'Defect', color: '#22c55e' });
    expect(cache.getBoard(2)?.[0].labels?.[0]).toEqual({ id: 10, name: 'Defect', color: '#22c55e' });
    expect(cache.getBacklog(2)?.[0].labels?.[0]).toEqual({ id: 10, name: 'Defect', color: '#22c55e' });

    cache.pruneDeletedLabel(10);
    expect(cache.getBoard(2)?.[0].labels).toEqual([{ id: 20, name: 'API', color: '#3b82f6' }]);
    expect(cache.getBacklog(2)?.[0].labels).toEqual([{ id: 20, name: 'API', color: '#3b82f6' }]);
  });

  describe('refreshOthers with a conditional GET', () => {
    type Cond = (projectId?: number, etag?: string | null) => Observable<ConditionalGetResult<BoardData>>;
    const body = (id: number): BoardData =>
      ({ items: [item(id, 2)], columns: cols, settings: { cardLayout: 'pack' } }) as unknown as BoardData;
    const okWithItem = (etag: string, id: number): ConditionalGetResult<BoardData> => ({ status: 'ok', etag, body: body(id) });
    const notModified = (etag: string): ConditionalGetResult<BoardData> => ({ status: 'notModified', etag });
    const apiOf = (boardConditional: ReturnType<typeof vi.fn<Cond>>) =>
      ({ board: vi.fn(), boardConditional }) as unknown as Api;

    it('sends the stored ETag the second time and keeps the snapshot and revision on a matching 304', () => {
      const cache = new ProjectBoardCache();
      const bc = vi.fn<Cond>().mockReturnValueOnce(of(okWithItem('"e1"', 9))).mockReturnValueOnce(of(notModified('"e1"')));
      const api = apiOf(bc);
      cache.refreshOthers(api, fetcher, 1, [2]);
      const rev = cache.revision();
      cache.refreshOthers(api, fetcher, 1, [2]);
      expect(bc).toHaveBeenNthCalledWith(2, 2, '"e1"');
      expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([9]);
      expect(cache.revision()).toBe(rev);
    });

    it('rewrites a snapshot that is older than the fetcher pair (another path advanced the pair)', () => {
      const cache = new ProjectBoardCache();
      const bc = vi.fn<Cond>().mockReturnValueOnce(of(okWithItem('"e1"', 9))).mockReturnValueOnce(of(notModified('"e2"')));
      const api = apiOf(bc);
      cache.refreshOthers(api, fetcher, 1, [2]);
      // Another caller (sprint detail, with its own Api) moves the shared fetcher pair to e2 with a newer body.
      fetcher.fetch(apiOf(vi.fn<Cond>().mockReturnValue(of(okWithItem('"e2"', 10)))), 2).subscribe();
      const rev = cache.revision();
      cache.refreshOthers(api, fetcher, 1, [2]);
      expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([10]);
      expect(cache.revision()).toBeGreaterThan(rev);
    });

    it('drops the recorded ETag when another writer replaces the snapshot, so the next 304 rewrites it', () => {
      const cache = new ProjectBoardCache();
      const bc = vi.fn<Cond>().mockReturnValueOnce(of(okWithItem('"e1"', 9))).mockReturnValueOnce(of(notModified('"e1"')));
      const api = apiOf(bc);
      cache.refreshOthers(api, fetcher, 1, [2]);
      cache.putBoard(2, [item(5, 2)], cols);
      cache.refreshOthers(api, fetcher, 1, [2]);
      expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([9]);
    });

    it('drops the recorded ETag when a label change rewrites the snapshot items', () => {
      const cache = new ProjectBoardCache();
      const label = { id: 7, name: 'old', color: '#fff' };
      const withLabel = { ...body(9), items: [{ ...item(9, 2), labels: [label] }] } as unknown as BoardData;
      const bc = vi
        .fn<Cond>()
        .mockReturnValueOnce(of({ status: 'ok', etag: '"e1"', body: withLabel }))
        .mockReturnValueOnce(of(notModified('"e1"')));
      const api = apiOf(bc);
      cache.refreshOthers(api, fetcher, 1, [2]);
      cache.syncUpdatedLabel({ ...label, name: 'new' } as never);
      expect(cache.getBoard(2)?.[0].labels?.[0].name).toBe('new');
      cache.refreshOthers(api, fetcher, 1, [2]);
      expect(cache.getBoard(2)?.[0].labels?.[0].name).toBe('old');
    });

    it('rewrites after a prefetch snapshot (no recorded ETag) on a 304', () => {
      const cache = new ProjectBoardCache();
      const bc = vi.fn<Cond>().mockReturnValueOnce(of(okWithItem('"e1"', 9))).mockReturnValueOnce(of(notModified('"e1"')));
      const api = apiOf(bc);
      cache.refreshOthers(api, fetcher, 1, [2]);
      cache.clear();
      cache.putBoardIfAbsent(2, [item(5, 2)], cols);
      cache.refreshOthers(api, fetcher, 1, [2]);
      expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([9]);
    });

    it('does not touch the snapshot or revision when a put advances the generation during a 304', () => {
      const cache = new ProjectBoardCache();
      const held = new Subject<ConditionalGetResult<BoardData>>();
      const bc = vi.fn<Cond>().mockReturnValueOnce(of(okWithItem('"e1"', 9))).mockReturnValueOnce(held);
      const api = apiOf(bc);
      cache.refreshOthers(api, fetcher, 1, [2]);
      cache.refreshOthers(api, fetcher, 1, [2]);
      cache.putBoard(2, [item(5, 2)], cols);
      const rev = cache.revision();
      held.next(notModified('"e1"'));
      held.complete();
      expect(cache.getBoard(2)?.map((i) => i.id)).toEqual([5]);
      expect(cache.revision()).toBe(rev);
    });
  });

  it('retain drops the snapshots of other projects, also from a refresh in flight', () => {
    const cache = new ProjectBoardCache();
    for (const id of [1, 2]) {
      cache.putBoard(id, [item(id, id)], cols);
      cache.putBacklog(id, [item(id, id)], cols);
    }
    const held = new Subject<{ items: Item[]; columns: Column[] }>();
    cache.refreshOthers({ board: () => held } as unknown as Api, fetcher, 2, [1]);
    cache.retain([2]);
    held.next({ items: [item(9, 1)], columns: cols });
    held.complete();
    expect([cache.getBoard(1), cache.getBacklog(1), cache.getBacklogView(1)]).toEqual([
      undefined,
      undefined,
      undefined,
    ]);
    expect(cache.getBoard(2)).toHaveLength(1);
    expect(cache.getBacklogView(2)?.items).toHaveLength(1);
  });
});
