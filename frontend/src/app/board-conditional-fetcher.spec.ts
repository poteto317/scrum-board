import { TestBed } from '@angular/core/testing';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { Observable, Subject, of } from 'rxjs';
import { Api } from './api';
import { BoardConditionalFetcher, FetchedBoard } from './board-conditional-fetcher';
import { ConditionalGetResult } from './conditional-get';
import { BoardData } from './models';

function boardOf(tag: string): BoardData {
  return { columns: [], items: [], settings: { cardLayout: 'pack' }, tag } as unknown as BoardData;
}

function ok(etag: string, tag: string): ConditionalGetResult<BoardData> {
  return { status: 'ok', etag, body: boardOf(tag) };
}

function notModified(etag: string): ConditionalGetResult<BoardData> {
  return { status: 'notModified', etag };
}

type ConditionalMock = ReturnType<typeof conditionalMock>;

function conditionalMock() {
  return vi.fn<(projectId?: number, etag?: string | null) => Observable<ConditionalGetResult<BoardData>>>();
}

function tagOf(board: Readonly<BoardData>): string {
  return (board as unknown as { tag: string }).tag;
}

function apiWith(boardConditional: ConditionalMock): Api {
  return { board: vi.fn(), boardConditional } as unknown as Api;
}

function run(fetcher: BoardConditionalFetcher, api: Api, projectId?: number): FetchedBoard {
  let out: FetchedBoard | undefined;
  fetcher.fetch(api, projectId).subscribe((v) => (out = v));
  if (!out) throw new Error('fetch did not emit synchronously');
  return out;
}

describe('BoardConditionalFetcher', () => {
  let fetcher: BoardConditionalFetcher;

  beforeEach(() => {
    TestBed.resetTestingModule();
    fetcher = TestBed.inject(BoardConditionalFetcher);
  });

  it('sends no ETag the first time and the stored ETag the second time', () => {
    const bc = conditionalMock();
    bc.mockReturnValueOnce(of(ok('"e1"', 'a'))).mockReturnValueOnce(of(notModified('"e1"')));
    const api = apiWith(bc);
    const first = run(fetcher, api, 2);
    expect(first.notModified).toBe(false);
    expect(bc).toHaveBeenNthCalledWith(1, 2, undefined);
    const second = run(fetcher, api, 2);
    expect(bc).toHaveBeenNthCalledWith(2, 2, '"e1"');
    expect(second.notModified).toBe(true);
    expect(second.board).toBe(first.board);
  });

  it('keeps one pair per project key and treats undefined as its own key', () => {
    const bc = conditionalMock();
    bc.mockImplementation((_p, e) => of(e ? notModified(e) : ok('"x"', 'a')));
    const api = apiWith(bc);
    run(fetcher, api, 1);
    run(fetcher, api, undefined);
    run(fetcher, api, 1);
    run(fetcher, api, undefined);
    expect(bc.mock.calls.map((c) => [c[0], c[1] ?? null])).toEqual([
      [1, null],
      [undefined, null],
      [1, '"x"'],
      [undefined, '"x"'],
    ]);
  });

  it('does not keep a pair when the response has no ETag', () => {
    const bc = conditionalMock();
    bc.mockImplementation(() => of(ok('', 'a')));
    const api = apiWith(bc);
    run(fetcher, api, 1);
    run(fetcher, api, 1);
    expect(bc).toHaveBeenNthCalledWith(2, 1, undefined);
  });

  it('falls back to board() for an Api without boardConditional (no ETag, so always unconditional)', () => {
    const board = vi.fn(() => of(boardOf('plain')));
    const api = { board } as unknown as Api;
    const a = run(fetcher, api, 1);
    const b = run(fetcher, api, 1);
    expect(board).toHaveBeenCalledTimes(2);
    expect(a.notModified).toBe(false);
    expect(b.notModified).toBe(false);
  });

  it('clear() drops the pair so the next request carries no ETag (user A -> clear -> user B -> clear -> A)', () => {
    const bc = conditionalMock();
    bc.mockImplementation((_p, e) => of(ok(e ? '"never"' : '"a"', 'a')));
    const api = apiWith(bc);
    run(fetcher, api, 1);
    fetcher.clear();
    run(fetcher, api, 1);
    fetcher.clear();
    run(fetcher, api, 1);
    expect(bc.mock.calls.map((c) => c[1] ?? null)).toEqual([null, null, null]);
  });

  it('does not store a response that started before clear()', () => {
    const slow = new Subject<ConditionalGetResult<BoardData>>();
    const bc = conditionalMock();
    bc.mockReturnValueOnce(slow).mockReturnValueOnce(of(ok('"b"', 'b')));
    const api = apiWith(bc);
    const got: FetchedBoard[] = [];
    fetcher.fetch(api, 1).subscribe((v) => got.push(v));
    fetcher.clear();
    slow.next(ok('"old"', 'old'));
    slow.complete();
    expect(got).toHaveLength(1);
    run(fetcher, api, 1);
    expect(bc).toHaveBeenNthCalledWith(2, 1, undefined);
  });

  it('reads the ETag when subscribed, not when fetch() is called', () => {
    const bc = conditionalMock();
    bc.mockReturnValueOnce(of(ok('"e1"', 'a'))).mockReturnValueOnce(of(ok('"e2"', 'b')));
    const api = apiWith(bc);
    run(fetcher, api, 1);
    const lazy = fetcher.fetch(api, 1);
    fetcher.clear();
    lazy.subscribe();
    expect(bc).toHaveBeenNthCalledWith(2, 1, undefined);
  });

  it('refetches unconditionally when a 304 arrives and the pair is gone (clear() during the request)', () => {
    const slow = new Subject<ConditionalGetResult<BoardData>>();
    const bc = conditionalMock();
    bc.mockReturnValueOnce(of(ok('"e1"', 'a'))).mockReturnValueOnce(slow).mockReturnValueOnce(of(ok('"e2"', 'fresh')));
    const api = apiWith(bc);
    run(fetcher, api, 1);
    const got: FetchedBoard[] = [];
    fetcher.fetch(api, 1).subscribe((v) => got.push(v));
    fetcher.clear();
    slow.next(notModified('"e1"'));
    slow.complete();
    expect(bc).toHaveBeenNthCalledWith(3, 1, undefined);
    expect(got).toHaveLength(1);
    expect(tagOf(got[0].board)).toBe('fresh');
    expect(got[0].notModified).toBe(false);
  });

  it('refetches when a 304 arrives for an ETag whose pair was replaced by a newer one meanwhile', () => {
    const slow = new Subject<ConditionalGetResult<BoardData>>();
    const bc = conditionalMock();
    bc.mockReturnValueOnce(of(ok('"e1"', 'a')))
      .mockReturnValueOnce(slow)
      .mockReturnValueOnce(of(ok('"e2"', 'b')))
      .mockReturnValueOnce(of(ok('"e3"', 'c')));
    const api = apiWith(bc);
    run(fetcher, api, 1);
    const got: FetchedBoard[] = [];
    fetcher.fetch(api, 1).subscribe((v) => got.push(v));
    run(fetcher, api, 1);
    slow.next(notModified('"e1"'));
    slow.complete();
    expect(bc).toHaveBeenNthCalledWith(4, 1, undefined);
    expect(got).toHaveLength(1);
    expect(got[0].notModified).toBe(false);
    expect(tagOf(got[0].board)).toBe('c');
  });

  it('matches the pair by the ETag it sent when the 304 carries the ETag in another spelling', () => {
    const bc = conditionalMock();
    bc.mockReturnValueOnce(of(ok('"e1"', 'a'))).mockReturnValueOnce(of(notModified('W/"e1"')));
    const api = apiWith(bc);
    const first = run(fetcher, api, 1);
    const second = run(fetcher, api, 1);
    expect(bc).toHaveBeenCalledTimes(2);
    expect(second.notModified).toBe(true);
    expect(second.board).toBe(first.board);
  });

  it('errors instead of looping when an unconditional request gets a 304', () => {
    const bc = conditionalMock();
    bc.mockReturnValue(of(notModified('"e1"')));
    const api = apiWith(bc);
    let error: unknown;
    fetcher.fetch(api, 1).subscribe({ error: (e) => (error = e) });
    expect(error).toBeInstanceOf(Error);
    expect(bc).toHaveBeenCalledTimes(1);
  });

  it('heals when an older response is stored late: the next request sends the old ETag and gets a 200', () => {
    const bc = conditionalMock();
    const older = new Subject<ConditionalGetResult<BoardData>>();
    bc.mockReturnValueOnce(older)
      .mockReturnValueOnce(of(ok('"new"', 'new')))
      .mockImplementationOnce((_p, e) => of(e === '"old"' ? ok('"new"', 'new') : notModified('"new"')));
    const api = apiWith(bc);
    fetcher.fetch(api, 1).subscribe();
    run(fetcher, api, 1);
    older.next(ok('"old"', 'old'));
    older.complete();
    const healed = run(fetcher, api, 1);
    expect(bc).toHaveBeenNthCalledWith(3, 1, '"old"');
    expect(healed.notModified).toBe(false);
    expect(tagOf(healed.board)).toBe('new');
  });
});
