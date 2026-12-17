import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { of, Subject } from 'rxjs';
import { Api } from './api';
import {
  FavoritesSession,
  displayFavoriteTitle,
  favoritesFromBoard,
  sortFavorites,
} from './favorites-session';
import { ProjectSession } from './project-session';

describe('favoritesFromBoard', () => {
  it('filters favorites and sorts without mutating inputs', () => {
    const board = {
      columns: [],
      items: [
        { id: 2, number: 2, title: 'び', projectId: 1, favorite: true, columnId: 1 },
        { id: 1, number: 1, title: 'あ', projectId: 1, favorite: false, columnId: 1 },
        { id: 3, number: 3, title: 'あ', projectId: 1, favorite: true, columnId: 1 },
      ],
      settings: { cardLayout: 'pack' as const, activeProjectId: 1 },
    };
    expect(favoritesFromBoard(board as never).map((i) => i.number)).toEqual([3, 2]);
  });
});

describe('sortFavorites', () => {
  it('sorts by trimmed title then number', () => {
    const sorted = sortFavorites([
      { id: 2, number: 2, title: 'び', projectId: 1, favorite: true },
      { id: 1, number: 1, title: 'あ', projectId: 1, favorite: true },
      { id: 3, number: 3, title: ' あ', projectId: 1, favorite: true },
    ]);
    expect(sorted.map((i) => i.number)).toEqual([1, 3, 2]);
  });
});

describe('displayFavoriteTitle', () => {
  it('uses （無題） for empty or whitespace titles', () => {
    expect(displayFavoriteTitle('')).toBe('（無題）');
    expect(displayFavoriteTitle('  ')).toBe('（無題）');
    expect(displayFavoriteTitle('メモ')).toBe('メモ');
  });
});

describe('FavoritesSession', () => {
  let api: { board: ReturnType<typeof vi.fn> };
  let projectSession: {
    switching: ReturnType<typeof vi.fn>;
    activeId: ReturnType<typeof vi.fn>;
  };
  let session: FavoritesSession;

  beforeEach(() => {
    api = { board: vi.fn() };
    projectSession = {
      switching: vi.fn(() => false),
      activeId: vi.fn(() => 1),
    };
    TestBed.configureTestingModule({
      providers: [
        FavoritesSession,
        { provide: Api, useValue: api },
        { provide: ProjectSession, useValue: projectSession },
      ],
    });
    session = TestBed.inject(FavoritesSession);
  });

  it('filters favorite items and ignores stale responses', () => {
    const slow = new Subject<unknown>();
    const fast = of({
      columns: [],
      items: [
        { id: 1, number: 1, title: 'keep', projectId: 1, favorite: true, columnId: 1 },
        { id: 2, number: 2, title: 'skip', projectId: 1, favorite: false, columnId: 1 },
      ],
      settings: { cardLayout: 'pack', activeProjectId: 1 },
    });
    api.board.mockReturnValueOnce(slow).mockReturnValueOnce(fast);
    session.loadForActiveProject();
    session.loadForActiveProject();
    slow.next({
      columns: [],
      items: [{ id: 9, number: 9, title: 'stale', projectId: 1, favorite: true, columnId: 1 }],
      settings: { cardLayout: 'pack', activeProjectId: 1 },
    });
    slow.complete();
    expect(session.items().map((i) => i.number)).toEqual([1]);
  });

  it('asks with the stored ETag the second time, without a projectId, and keeps the favorites on a 304', () => {
    const board = {
      columns: [],
      items: [{ id: 1, number: 1, title: 'keep', projectId: 1, favorite: true, columnId: 1 }],
      settings: { cardLayout: 'pack', activeProjectId: 1 },
    };
    const boardConditional = vi
      .fn()
      .mockReturnValueOnce(of({ status: 'ok', etag: '"e1"', body: board }))
      .mockReturnValueOnce(of({ status: 'notModified', etag: '"e1"' }));
    (api as unknown as { boardConditional: unknown }).boardConditional = boardConditional;
    session.loadForActiveProject();
    session.items.set([]);
    session.loadForActiveProject();
    expect(boardConditional).toHaveBeenNthCalledWith(1, undefined, undefined);
    expect(boardConditional).toHaveBeenNthCalledWith(2, undefined, '"e1"');
    expect(session.items().map((i) => i.number)).toEqual([1]);
    expect(api.board).not.toHaveBeenCalled();
  });

  it('applyToggle adds and removes; revertToggle restores', () => {
    session.items.set([{ id: 1, number: 1, title: 'a', projectId: 1, favorite: true }]);
    const snap = session.items().map((i) => ({ ...i }));
    session.applyToggle({ id: 2, number: 2, title: 'b', projectId: 1, favorite: true });
    expect(session.items().map((i) => i.number)).toEqual([1, 2]);
    session.applyToggle({ id: 2, number: 2, title: 'b', projectId: 1, favorite: false });
    expect(session.items().map((i) => i.number)).toEqual([1]);
    session.revertToggle(snap);
    expect(session.items().map((i) => i.number)).toEqual([1]);
  });

  it('skips load when active project is unknown', () => {
    projectSession.activeId.mockReturnValue(null);
    session.loadForActiveProject();
    expect(api.board).not.toHaveBeenCalled();
  });

  it('skips load while project is switching (L-040)', () => {
    projectSession.switching.mockReturnValue(true);
    session.loadForActiveProject();
    expect(api.board).not.toHaveBeenCalled();
  });

  it('clears items when switching becomes true', async () => {
    const { TestBed } = await import('@angular/core/testing');
    session.items.set([{ id: 1, number: 1, title: 'a', projectId: 1, favorite: true }]);
    projectSession.switching.mockReturnValue(true);
    // Re-create so constructor effect re-reads switching.
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        FavoritesSession,
        { provide: Api, useValue: api },
        { provide: ProjectSession, useValue: projectSession },
      ],
    });
    const next = TestBed.inject(FavoritesSession);
    expect(next.items()).toEqual([]);
  });
});

describe('FavoritesSession over real HTTP', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
  });

  it('sends If-None-Match on the second load and keeps the favorites on a 304', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const projectSession = TestBed.inject(ProjectSession);
    projectSession.activeId.set(1);
    const http = TestBed.inject(HttpTestingController);
    const session = TestBed.inject(FavoritesSession);
    const board = {
      columns: [],
      items: [{ id: 1, number: 1, title: 'keep', projectId: 1, favorite: true, columnId: 1 }],
      settings: { cardLayout: 'pack', activeProjectId: 1 },
    };
    session.loadForActiveProject();
    const first = http.expectOne((r) => r.url === '/api/board');
    expect(first.request.headers.has('If-None-Match')).toBe(false);
    expect(first.request.params.has('projectId')).toBe(false);
    first.flush(board, { headers: { ETag: '"e1"' } });
    session.items.set([]);
    session.loadForActiveProject();
    const second = http.expectOne((r) => r.url === '/api/board');
    expect(second.request.headers.get('If-None-Match')).toBe('"e1"');
    second.flush(null, { status: 304, statusText: 'Not Modified', headers: { ETag: '"e1"' } });
    http.verify();
    expect(session.items().map((i) => i.number)).toEqual([1]);
  });
});
