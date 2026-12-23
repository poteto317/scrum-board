import { TestBed } from '@angular/core/testing';
import { Observable, of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { HeaderMenuItemId, PageKind, WorkspaceHeaderMenu } from './header-menu';
import { HEADER_MENU_LOAD_FAILURE, HeaderMenuSession } from './header-menu-session';
import { ListFilter, ListFilterView, WorkspaceListFilters } from './list-filter';
import { LIST_FILTER_LOAD_FAILURE, ListFilterSession } from './list-filter-session';

/**
 * #388: the loading and saving that the header menu and the list filter share, fixed through the
 * public operations of both sessions. The number at the start of a name is the item of the design's
 * "変えないこと".
 */
const GENERIC = '通信に失敗しました。接続を確認して再試行してください。';
// Valid header menu ids, used as search words too so that both sessions run the same tests.
const A = 'open_projects';
const B = 'open_trash';
const C = 'open_users';
const D = 'open_weekly_report';

type Mark = typeof A | typeof B | typeof C | typeof D;
type Part = 'board' | 'backlog';
type Draft = WorkspaceHeaderMenu | WorkspaceListFilters;

/** One session, seen the same way whatever its value looks like. */
type Screen = {
  load: () => void;
  retryLoad: () => void;
  loadError: () => string;
  saveError: () => string;
  draft: () => Draft;
  setDraft: (draft: Draft) => void;
  read: (part: Part) => string;
  edit: (part: Part, mark: Mark) => void;
  undo: (part: Part, mark: Mark) => void;
};

type Case = {
  name: string;
  loadFailure: string;
  make: () => Screen;
  response: (board?: Mark | '', backlog?: Mark | '') => Draft;
  /** Changes an array inside a response that was already delivered. */
  mutate: (response: Draft) => void;
};

// One Subject for each request, so that a test can answer them in any order.
let gets: Subject<unknown>[];
let puts: { body: Draft; res: Subject<unknown> }[];
let getSource: () => Observable<unknown>;
let putSource: (body: Draft) => Observable<unknown>;

function setUp() {
  gets = [];
  puts = [];
  getSource = () => {
    const res = new Subject<unknown>();
    gets.push(res);
    return res;
  };
  putSource = (body) => {
    const res = new Subject<unknown>();
    puts.push({ body, res });
    return res;
  };
  const get = () => getSource();
  const put = (body: Draft) => putSource(body);
  vi.useFakeTimers();
  TestBed.configureTestingModule({
    providers: [
      {
        provide: Api,
        useValue: { headerMenu: get, putHeaderMenu: put, listFilter: get, putListFilter: put },
      },
    ],
  });
}

function tearDown() {
  TestBed.resetTestingModule();
  vi.useRealTimers();
}

const wait = (ms = 300) => vi.advanceTimersByTimeAsync(ms);

function succeed(res: Subject<unknown>, value: unknown) {
  res.next(value);
  res.complete();
}

/** Fails a request, with the server's message when one is given. */
function fail(res: Subject<unknown>, message?: string) {
  res.error(message ? { error: { message } } : {});
}

function menu(board: Mark | '' = '', backlog: Mark | '' = ''): WorkspaceHeaderMenu {
  const page = (mark: Mark | '') => ({ hiddenIds: mark ? [mark] : [] });
  return { board: page(board), backlog: page(backlog), itemDetail: page('') };
}

function filters(board: Mark | '' = '', backlog: Mark | '' = ''): WorkspaceListFilters {
  const view = (query: string) => ({ query, statusIds: [], labelIds: [] });
  return { board: view(board), backlog: view(backlog) };
}

const headerCase: Case = {
  name: 'HeaderMenuSession',
  loadFailure: HEADER_MENU_LOAD_FAILURE,
  make() {
    const session = TestBed.inject(HeaderMenuSession);
    const setHidden = (part: PageKind, id: HeaderMenuItemId, hidden: boolean) =>
      session.setHidden(part, id, hidden);
    return {
      load: () => session.load(),
      retryLoad: () => session.retryLoad(),
      loadError: () => session.loadError(),
      saveError: () => session.saveError(),
      draft: () => session.prefs(),
      setDraft: (draft) => session.prefs.set(draft as WorkspaceHeaderMenu),
      read: (part) => session.pagePrefs(part).hiddenIds.join(','),
      edit: (part, mark) => setHidden(part, mark, true),
      undo: (part, mark) => setHidden(part, mark, false),
    };
  },
  response: menu,
  mutate: (response) => (response as WorkspaceHeaderMenu).board.hiddenIds.push(D),
};

const listCase: Case = {
  name: 'ListFilterSession',
  loadFailure: LIST_FILTER_LOAD_FAILURE,
  make() {
    const session = TestBed.inject(ListFilterSession);
    const setQuery = (view: ListFilterView, query: string) => session.setQuery(view, query);
    return {
      load: () => session.load(),
      retryLoad: () => session.retryLoad(),
      loadError: () => session.loadError(),
      saveError: () => session.saveError(),
      draft: () => session.filters(),
      setDraft: (draft) => session.filters.set(draft as WorkspaceListFilters),
      read: (part) => session.filter(part).query,
      edit: (part, mark) => setQuery(part, mark),
      undo: (part) => setQuery(part, ''),
    };
  },
  response: filters,
  mutate: (response) => (response as WorkspaceListFilters).board.statusIds.push(9),
};

/** The mark a PUT body holds for one part. */
function sent(body: Draft, part: Part): string {
  const value = body[part];
  return 'query' in value ? value.query : value.hiddenIds.join(',');
}

describe.each([headerCase, listCase])('workspace setting sync: $name', (c) => {
  let s: Screen;

  beforeEach(() => {
    setUp();
    s = c.make();
  });
  afterEach(tearDown);

  function hydrate(board: Mark | '' = '', backlog: Mark | '' = '') {
    s.load();
    succeed(gets[gets.length - 1], c.response(board, backlog));
  }

  /** Leaves a save queued while the value is back to what it was. */
  function editAndUndo() {
    s.edit('board', A);
    s.undo('board', A);
  }

  it.each(['success', 'failure'])('1: load invalidates an in-flight PUT (%s)', async (how) => {
    hydrate();
    s.edit('board', A);
    await wait();
    s.load();
    const draft = s.draft();
    if (how === 'success') succeed(puts[0].res, c.response(B));
    else fail(puts[0].res, 'x');
    expect(s.draft()).toBe(draft);
    expect(s.saveError()).toBe('');
  });

  it('1/4: retryLoad during an in-flight PUT invalidates it and saves again', async () => {
    hydrate();
    s.edit('board', A);
    await wait();
    s.retryLoad();
    const draft = s.draft();
    succeed(puts[0].res, c.response(C));
    expect(s.draft()).toBe(draft);
    succeed(gets[1], c.response(B));
    await wait();
    expect(puts.length).toBe(2);
  });

  it('2: starting a load changes neither the value nor the messages', async () => {
    hydrate();
    s.edit('board', A);
    await wait();
    fail(puts[0].res, 'save');
    s.load();
    fail(gets[1]);
    const draft = s.draft();
    s.load();
    expect(s.draft()).toBe(draft);
    expect(s.saveError()).toBe('save');
    expect(s.loadError()).toBe(c.loadFailure);
  });

  it('3: a non-forced load keeps the pending timer and still accepts the GET', async () => {
    hydrate();
    s.edit('board', A);
    await wait(100);
    s.load();
    await wait(200);
    expect(puts.length).toBe(1);
    succeed(gets[1], c.response('', C));
    expect(s.read('board')).toBe(A);
    expect(s.read('backlog')).toBe(C);
  });

  it.each(['loaded', 'not loaded'])(
    '4/10: retryLoad with a queued save PUTs the server value after the response (%s)',
    async (state) => {
      if (state === 'loaded') hydrate();
      s.edit('board', A);
      if (state === 'not loaded') await wait();
      s.retryLoad();
      await wait();
      expect(puts.length).toBe(0);
      succeed(gets[gets.length - 1], c.response(B));
      expect(s.read('board')).toBe(B);
      await wait(299);
      expect(puts.length).toBe(0);
      await wait(1);
      expect(puts.length).toBe(1);
      expect(sent(puts[0].body, 'board')).toBe(B);
    },
  );

  it('4: a failed retryLoad drops the queued mark', async () => {
    editAndUndo();
    await wait();
    s.retryLoad();
    fail(gets[0]);
    s.load();
    succeed(gets[1], c.response(B));
    await wait();
    expect(puts.length).toBe(0);
  });

  it.each(['success', 'failure'])('5: an older GET is ignored (%s)', (how) => {
    s.load();
    s.load();
    succeed(gets[1], c.response(B));
    if (how === 'success') succeed(gets[0], c.response(C));
    else fail(gets[0]);
    expect(s.read('board')).toBe(B);
    expect(s.loadError()).toBe('');
  });

  it.each(['success', 'failure'])('6: an edit after hydration drops the GET (%s)', (how) => {
    hydrate();
    s.load();
    s.edit('board', A);
    if (how === 'success') succeed(gets[1], c.response('', C));
    else fail(gets[1]);
    expect(s.read('backlog')).toBe('');
    expect(s.loadError()).toBe('');
  });

  it('7: an edit before hydration keeps the GET', () => {
    s.load();
    s.edit('board', A);
    succeed(gets[0], c.response('', C));
    expect(s.read('board')).toBe(A);
    expect(s.read('backlog')).toBe(C);
  });

  it('8: a dirty part keeps its confirmed value', async () => {
    hydrate(B);
    s.edit('board', A);
    s.load();
    succeed(gets[1], c.response(C, D));
    await wait();
    fail(puts[puts.length - 1].res, 'x');
    expect(s.read('board')).toBe(B);
    expect(s.read('backlog')).toBe(D);
  });

  it('9: a successful GET clears the messages and copies the response', async () => {
    hydrate();
    s.edit('board', A);
    await wait();
    fail(puts[0].res, 'save');
    s.load();
    fail(gets[1]);
    s.load();
    const response = c.response(B);
    succeed(gets[2], response);
    expect(s.saveError()).toBe('');
    expect(s.loadError()).toBe('');
    const before = JSON.stringify(s.draft());
    c.mutate(response);
    expect(JSON.stringify(s.draft())).toBe(before);
  });

  // 10: each reason to PUT after a GET, alone. The mark that is queued when the load starts is the
  // "not loaded" case of 4/10 above.
  it('10: a dirty part alone PUTs', async () => {
    hydrate();
    s.edit('board', A);
    s.retryLoad();
    fail(gets[1]);
    await wait();
    expect(puts.length).toBe(0);
    s.load();
    succeed(gets[2], c.response('', C));
    await wait();
    expect(puts.length).toBe(1);
    expect(sent(puts[0].body, 'board')).toBe(A);
  });

  it('10: a mark queued while loading alone PUTs', async () => {
    s.load();
    editAndUndo();
    await wait();
    succeed(gets[0], c.response(B));
    await wait();
    expect(puts.length).toBe(1);
    expect(sent(puts[0].body, 'board')).toBe(B);
  });

  it('10: a timer pending when the load starts alone PUTs', async () => {
    hydrate();
    s.edit('board', A);
    s.load();
    await wait(); // PUT 1
    succeed(gets[1], c.response()); // dirty, so a timer is set
    succeed(puts[0].res, c.response(A)); // clears the queued mark, not the timer
    s.load();
    await wait(); // PUT 2
    succeed(puts[1].res, c.response(A));
    succeed(gets[2], c.response(A));
    await wait();
    expect(puts.length).toBe(3);
  });

  it('11: a failed GET only sets loadError', async () => {
    hydrate();
    s.edit('board', A);
    await wait();
    fail(puts[0].res, 'save');
    const draft = s.draft();
    s.load();
    fail(gets[1]);
    expect(s.draft()).toBe(draft);
    expect(s.saveError()).toBe('save');
    expect(s.loadError()).toBe(c.loadFailure);
    await wait();
    expect(puts.length).toBe(1);
  });

  it('11: a failed load keeps the queued mark', async () => {
    editAndUndo();
    await wait();
    s.load();
    fail(gets[0]);
    s.load();
    succeed(gets[1], c.response(B));
    await wait();
    expect(puts.length).toBe(1);
  });

  it('11: a failed GET keeps the confirmed value', async () => {
    hydrate(B);
    s.load();
    fail(gets[1]);
    s.edit('board', A);
    await wait();
    fail(puts[0].res, 'x');
    expect(s.read('board')).toBe(B);
  });

  it('12: a save queued before hydration is sent after the next load', async () => {
    s.edit('board', A);
    await wait();
    expect(puts.length).toBe(0);
    hydrate();
    await wait();
    expect(puts.length).toBe(1);
    expect(sent(puts[0].body, 'board')).toBe(A);
  });

  it('13: the debounce restarts on every edit', async () => {
    hydrate();
    s.edit('board', A);
    await wait(200);
    s.edit('backlog', B);
    await wait(299);
    expect(puts.length).toBe(0);
    await wait(1);
    expect(puts.length).toBe(1);
  });

  it.each(['success', 'failure'])('14: an edit invalidates the in-flight PUT (%s)', async (how) => {
    hydrate();
    s.edit('board', A);
    await wait();
    s.edit('backlog', C);
    const draft = s.draft();
    if (how === 'success') succeed(puts[0].res, c.response(B));
    else fail(puts[0].res, 'x');
    expect(s.draft()).toBe(draft);
    expect(s.saveError()).toBe('');
  });

  it('15: a newer PUT invalidates the older one without an edit between', async () => {
    hydrate();
    s.edit('board', A);
    s.load();
    await wait();
    succeed(gets[1], c.response());
    await wait();
    expect(puts.length).toBe(2);
    const draft = s.draft();
    succeed(puts[0].res, c.response(B));
    expect(s.draft()).toBe(draft);
  });

  it('16: the PUT body is a copy of the value', async () => {
    hydrate();
    s.edit('board', A);
    await wait();
    expect(puts[0].body).toEqual(s.draft());
    expect(puts[0].body).not.toBe(s.draft());
    expect(puts[0].body.board).not.toBe(s.draft().board);
  });

  it('17/19: a successful PUT confirms the response and clears the queue', async () => {
    hydrate();
    s.edit('board', A);
    await wait();
    succeed(puts[0].res, c.response(B));
    expect(s.read('board')).toBe(B);
    s.load();
    succeed(gets[1], c.response(B));
    await wait();
    expect(puts.length).toBe(1);
    s.edit('board', C);
    await wait();
    fail(puts[1].res, 'x');
    expect(s.read('board')).toBe(B);
  });

  it('17: a successful PUT clears saveError', async () => {
    hydrate();
    s.edit('board', A);
    await wait();
    fail(puts[0].res, 'x');
    s.edit('board', B);
    await wait();
    succeed(puts[1].res, c.response(B));
    expect(s.saveError()).toBe('');
  });

  it.each([
    ['server', 'server'],
    [undefined, GENERIC],
  ])('18: a failed PUT reverts and shows a message (%s)', async (message, shown) => {
    hydrate(B);
    s.edit('board', A);
    await wait();
    fail(puts[0].res, message);
    expect(s.read('board')).toBe(B);
    expect(s.saveError()).toBe(shown);
    s.load();
    succeed(gets[1], c.response(B));
    await wait();
    expect(puts.length).toBe(1);
  });

  it('18: a failed PUT leaves a pending timer', async () => {
    hydrate(B);
    s.edit('board', A);
    s.load();
    await wait(); // PUT 1
    succeed(gets[1], c.response(B)); // dirty, so a timer is set
    fail(puts[0].res, 'x');
    expect(s.read('board')).toBe(B);
    await wait();
    expect(puts.length).toBe(2);
    expect(sent(puts[1].body, 'board')).toBe(B);
  });

  it.each(['success', 'failure'])('20: a synchronous GET (%s)', async (how) => {
    getSource = () => (how === 'success' ? of(c.response(B)) : throwError(() => ({})));
    s.load();
    expect(s.read('board')).toBe(how === 'success' ? B : '');
    expect(s.loadError()).toBe(how === 'success' ? '' : c.loadFailure);
    await wait();
    expect(puts.length).toBe(0);
  });

  it.each(['success', 'failure'])('20: a synchronous PUT (%s)', async (how) => {
    hydrate();
    let count = 0;
    putSource = () => {
      count++;
      return how === 'success' ? of(c.response(B)) : throwError(() => ({}));
    };
    s.edit('board', A);
    await wait();
    expect(s.read('board')).toBe(how === 'success' ? B : '');
    expect(s.saveError()).toBe(how === 'success' ? '' : GENERIC);
    s.load();
    succeed(gets[1], c.response(how === 'success' ? B : ''));
    await wait();
    expect(count).toBe(1);
  });

  it('21: destroy cancels the pending timer', async () => {
    hydrate();
    s.edit('board', A);
    TestBed.resetTestingModule();
    await wait();
    expect(puts.length).toBe(0);
  });

  it.each(['success', 'failure'])(
    '21: destroy ignores in-flight requests without unsubscribing (%s)',
    async (how) => {
      hydrate();
      s.edit('board', A);
      s.load(); // keeps the timer; the PUT it sends stays valid while this GET is pending
      await wait();
      const draft = s.draft();
      TestBed.resetTestingModule();
      expect(gets[1].observed).toBe(true);
      expect(puts[0].res.observed).toBe(true);
      if (how === 'success') {
        succeed(gets[1], c.response(C, C));
        succeed(puts[0].res, c.response(D));
      } else {
        fail(gets[1]);
        fail(puts[0].res, 'x');
      }
      expect(s.draft()).toBe(draft);
      expect(s.loadError()).toBe('');
      expect(s.saveError()).toBe('');
    },
  );

  it('26: an outside set of the value signal is what gets saved', async () => {
    hydrate();
    s.setDraft(c.response('', D));
    s.edit('board', A);
    await wait();
    expect(sent(puts[0].body, 'backlog')).toBe(D);
  });
});

describe('workspace setting sync: header menu only', () => {
  beforeEach(setUp);
  afterEach(tearDown);

  it('8: itemDetail is kept and reverts to its old confirmed value', async () => {
    const session = TestBed.inject(HeaderMenuSession);
    const response = (...hiddenIds: string[]) => ({ ...menu(), itemDetail: { hiddenIds } });
    session.load();
    succeed(gets[0], response('item_favorite'));
    session.setHidden('itemDetail', 'item_history', true);
    session.load();
    succeed(gets[1], response('item_solution'));
    expect(session.pagePrefs('itemDetail').hiddenIds).toEqual(['item_favorite', 'item_history']);
    await wait();
    fail(puts[0].res);
    expect(session.pagePrefs('itemDetail').hiddenIds).toEqual(['item_favorite']);
  });

  it.each<[string, HeaderMenuItemId[], boolean, HeaderMenuItemId[]]>([
    ['hiding', [], true, ['open_trash']],
    ['showing', ['open_trash'], false, []],
  ])('13: %s an item saves the value', async (_name, before, hidden, after) => {
    const session = TestBed.inject(HeaderMenuSession);
    session.load();
    succeed(gets[0], { ...menu(), board: { hiddenIds: before } });
    session.setHidden('board', 'open_trash', hidden);
    await wait();
    expect(puts.length).toBe(1);
    expect((puts[0].body as WorkspaceHeaderMenu).board.hiddenIds).toEqual(after);
  });

  it('23: an unknown id does nothing', async () => {
    const session = TestBed.inject(HeaderMenuSession);
    session.load();
    succeed(gets[0], menu());
    session.load();
    const draft = session.prefs();
    session.setHidden('board', 'unknown' as HeaderMenuItemId, true);
    expect(session.prefs()).toBe(draft);
    succeed(gets[1], menu(B));
    expect(session.pagePrefs('board').hiddenIds).toEqual([B]);
    await wait();
    expect(puts.length).toBe(0);
  });
});

describe('workspace setting sync: list filter only', () => {
  beforeEach(setUp);
  afterEach(tearDown);

  const labelled = (query: string): WorkspaceListFilters => ({
    board: { query, statusIds: [], labelIds: [5, 7] },
    backlog: { query: '', statusIds: [], labelIds: [5] },
  });

  it.each<[string, (session: ListFilterSession) => void, ListFilter]>([
    [
      'setQuery',
      (session) => session.setQuery('board', 'b'),
      { query: 'b', statusIds: [1], labelIds: [3] },
    ],
    [
      'toggleStatus',
      (session) => session.toggleStatus('board', 2),
      { query: 'a', statusIds: [1, 2], labelIds: [3] },
    ],
    [
      'toggleLabel',
      (session) => session.toggleLabel('board', 4),
      { query: 'a', statusIds: [1], labelIds: [3, 4] },
    ],
    ['clear', (session) => session.clear('board'), { query: '', statusIds: [], labelIds: [] }],
  ])('13: %s saves the value', async (_name, operate, after) => {
    const session = TestBed.inject(ListFilterSession);
    session.load();
    succeed(gets[0], { ...filters(), board: { query: 'a', statusIds: [1], labelIds: [3] } });
    operate(session);
    await wait();
    expect(puts.length).toBe(1);
    expect((puts[0].body as WorkspaceListFilters).board).toEqual(after);
  });

  it('24: pruning does not invalidate an in-flight PUT', async () => {
    const session = TestBed.inject(ListFilterSession);
    session.load();
    succeed(gets[0], labelled(''));
    session.setQuery('board', 'a');
    await wait();
    session.pruneDeletedLabel(5);
    fail(puts[0].res, 'x');
    expect(session.saveError()).toBe('x');
    expect(session.filter('board')).toEqual({ query: '', statusIds: [], labelIds: [7] });
    expect(session.filter('backlog').labelIds).toEqual([]);
  });

  it('24: pruning does not invalidate an in-flight GET', () => {
    const session = TestBed.inject(ListFilterSession);
    session.load();
    succeed(gets[0], labelled(''));
    session.load();
    session.pruneDeletedLabel(5);
    succeed(gets[1], labelled('new'));
    expect(session.filter('board')).toEqual({ query: 'new', statusIds: [], labelIds: [7] });
  });
});
