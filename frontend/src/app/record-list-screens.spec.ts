import { Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Subject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, CoverageRecord, PerfRecord } from './api';
import { errorMessage } from './api-error';
import { CoveragePage } from './coverage';
import { PerfPage } from './perf';
import { ProjectSession } from './project-session';

/**
 * #387: the list, the project-switch reload and the delete of the two record screens, fixed before
 * they share one implementation. The numbers are those of the design's 「変えないこと」.
 * Every request gets its own Subject, so an old response can be sent after a newer one (L-1849).
 */
type Row = { id: number };
type Page = CoveragePage | PerfPage;
type ListResponse = { items: Row[] };

const base = {
  projectId: 1,
  createdByUserId: 1,
  createdByName: 'admin',
  createdAt: '2026-12-01T09:00:00.000Z',
};

/** `packageCount` above 0 makes the screen fetch the breakdown. */
function coverageRow(id: number, packageCount = 0): CoverageRecord {
  return {
    ...base,
    id,
    percent: 80,
    branch: 'main',
    commitSha: '',
    note: '',
    packages: [],
    packageCount,
  };
}

/** `samples: []` with a count above 0 makes the screen fetch the samples. */
function perfRow(id: number, sampleCount = 0): PerfRecord {
  return {
    ...base,
    id,
    label: `run-${id}`,
    note: null,
    source: null,
    samples: [],
    sampleCount,
    medianMsAvg: 100,
  };
}

const screens = [
  {
    name: 'Coverage',
    component: CoveragePage as Type<Page>,
    listName: 'listCoverageRecords',
    deleteName: 'deleteCoverageRecord',
    detailName: 'getCoverageRecord',
    row: (id: number): Row => coverageRow(id),
  },
  {
    name: 'Perf',
    component: PerfPage as Type<Page>,
    listName: 'listPerfRecords',
    deleteName: 'deletePerfRecord',
    detailName: 'getPerfRecord',
    row: (id: number): Row => perfRow(id),
  },
];

type Screen = (typeof screens)[number];

function mount(screen: Screen) {
  const lists: Subject<ListResponse>[] = [];
  const deletes: Subject<void>[] = [];
  const details: Subject<unknown>[] = [];
  const next = <T>(into: Subject<T>[]) => {
    const request = new Subject<T>();
    into.push(request);
    return request;
  };
  const list = vi.fn((_projectId: number) => next(lists));
  const remove = vi.fn((_id: number, _projectId: number) => next(deletes));
  const detail = vi.fn((_id: number, _projectId: number) => next(details));
  TestBed.configureTestingModule({
    imports: [screen.component],
    providers: [
      provideRouter([]),
      {
        provide: Api,
        useValue: {
          [screen.listName]: list,
          [screen.deleteName]: remove,
          [screen.detailName]: detail,
        },
      },
    ],
  });
  const f = TestBed.createComponent(screen.component);
  const session = TestBed.inject(ProjectSession);
  session.activeId.set(1);
  session.bootstrapped.set(true);
  f.detectChanges();
  return { f, c: f.componentInstance, session, list, remove, detail, lists, deletes, details };
}

/** An HttpClient response: one value, then completion. */
function respond<T>(request: Subject<T>, value: T) {
  request.next(value);
  request.complete();
}

const items = (c: Page) => c.items() as Row[];
const ids = (c: Page) => items(c).map((r) => r.id);
/** `remove` takes the screen's own record type; only the id is read. */
const removeRow = (c: Page, row: Row) => (c.remove as (r: Row) => void).call(c, row);
const failure = () => new Error('boom');

describe.each(screens)('$name record list (#387)', (screen) => {
  const rows = (...rowIds: number[]) => ({ items: rowIds.map(screen.row) });

  /** The screen with its first list answered. */
  function ready(...rowIds: number[]) {
    const m = mount(screen);
    respond(m.lists[0], rows(...rowIds));
    return m;
  }

  /** Records `loading()` at each `endSwitch()`. */
  function watchEndSwitch({ c, session }: ReturnType<typeof mount>) {
    const loadingAtEnd: boolean[] = [];
    vi.spyOn(session, 'endSwitch').mockImplementation(() => {
      loadingAtEnd.push(c.loading());
      session.switching.set(false);
    });
    return loadingAtEnd;
  }

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('1: load raises loading and clears both messages', () => {
    const { c } = ready(1);
    c.error.set('old error');
    c.actionError.set('old action error');
    c.load();
    expect(c.loading()).toBe(true);
    expect(c.error()).toBe('');
    expect(c.actionError()).toBe('');
  });

  it('1: a delete in flight still applies after load', () => {
    const { c, lists, deletes } = ready(1, 2);
    removeRow(c, screen.row(1));
    c.load();
    expect(c.busyId()).toBe(1);
    respond(lists[1], rows(1, 2));
    respond(deletes[0], undefined);
    expect(ids(c)).toEqual([2]);
    expect(c.busyId()).toBeNull();
  });

  it('2: load without a project starts clean, empties the list and leaves the switch open', () => {
    const { c, session, list } = ready(1);
    c.error.set('old error');
    c.actionError.set('old action error');
    session.switching.set(true);
    session.activeId.set(null);
    c.load();
    expect(list).toHaveBeenCalledTimes(1);
    expect(c.error()).toBe('');
    expect(c.actionError()).toBe('');
    expect(ids(c)).toEqual([]);
    expect(c.loading()).toBe(false);
    expect(session.switching()).toBe(true);
  });

  it('3: load ends the switch before it lowers loading', () => {
    const m = ready(1);
    const loadingAtEnd = watchEndSwitch(m);
    m.c.load();
    respond(m.lists[1], rows(9));
    expect(loadingAtEnd).toEqual([true]);
    expect(ids(m.c)).toEqual([9]);
    expect(m.c.loading()).toBe(false);
  });

  it('3: a failed load empties the list and ends the switch while still loading', () => {
    const m = ready(1);
    const loadingAtEnd = watchEndSwitch(m);
    m.c.load();
    m.lists[1].error(failure());
    expect(loadingAtEnd).toEqual([true]);
    expect(ids(m.c)).toEqual([]);
    expect(m.c.error()).toBe(errorMessage(failure()));
    expect(m.c.loading()).toBe(false);
  });

  it('3: a load that completes without a value lowers loading', () => {
    const { c, lists } = ready(1);
    c.load();
    lists[1].complete();
    expect(c.loading()).toBe(false);
  });

  it.each([
    ['success', (request: Subject<ListResponse>) => respond(request, rows(9))],
    ['failure', (request: Subject<ListResponse>) => request.error(failure())],
  ])('4: the %s of a superseded load changes nothing', (_name, answer) => {
    const { c, session, lists } = ready(1);
    c.load();
    session.switching.set(true);
    c.reloadForProjectSwitch();
    answer(lists[1]);
    expect(ids(c)).toEqual([1]);
    expect(c.error()).toBe('');
    expect(c.loading()).toBe(true);
    expect(session.switching()).toBe(true);
  });

  it('5: a reload cancels the previous reload but not a load', () => {
    const { c, lists } = ready(1);
    c.load();
    c.reloadForProjectSwitch();
    expect(lists[1].observed).toBe(true);
    c.reloadForProjectSwitch();
    expect(lists[2].observed).toBe(false);
    expect(lists[3].observed).toBe(true);
  });

  it('6: a reload resets messages and the delete, and keeps the rows', () => {
    const { c, lists, remove } = ready(1, 2);
    removeRow(c, screen.row(1));
    c.error.set('old error');
    c.actionError.set('old action error');
    c.reloadForProjectSwitch();
    expect(c.error()).toBe('');
    expect(c.actionError()).toBe('');
    expect(c.busyId()).toBeNull();
    expect(c.loading()).toBe(true);
    expect(ids(c)).toEqual([1, 2]);
    respond(lists[1], rows(3));
    removeRow(c, screen.row(3));
    expect(remove).toHaveBeenLastCalledWith(3, 1);
  });

  it('7: a reload without a project starts clean, empties the list and ends the switch', () => {
    const { c, session, list, lists, deletes } = ready(1);
    c.reloadForProjectSwitch();
    removeRow(c, screen.row(1));
    c.error.set('old error');
    c.actionError.set('old action error');
    session.switching.set(true);
    session.activeId.set(null);
    c.reloadForProjectSwitch();
    expect(list).toHaveBeenCalledTimes(2);
    expect(lists[1].observed).toBe(false);
    expect(c.error()).toBe('');
    expect(c.actionError()).toBe('');
    expect(c.busyId()).toBeNull();
    expect(ids(c)).toEqual([]);
    expect(c.loading()).toBe(false);
    expect(session.switching()).toBe(false);
    deletes[0].error(failure());
    expect(c.actionError()).toBe('');
  });

  it('8: a reload lowers loading before it ends the switch', () => {
    const m = ready(1);
    const loadingAtEnd = watchEndSwitch(m);
    m.c.reloadForProjectSwitch();
    respond(m.lists[1], rows(9));
    expect(loadingAtEnd).toEqual([false]);
    expect(ids(m.c)).toEqual([9]);
    expect(m.c.loading()).toBe(false);
  });

  it('8: a failed reload empties the list and ends the switch after loading', () => {
    const m = ready(1);
    const loadingAtEnd = watchEndSwitch(m);
    m.c.reloadForProjectSwitch();
    m.lists[1].error(failure());
    expect(loadingAtEnd).toEqual([false]);
    expect(ids(m.c)).toEqual([]);
    expect(m.c.error()).toBe(errorMessage(failure()));
    expect(m.c.loading()).toBe(false);
  });

  it('8: a reload that completes without a value stays loading', () => {
    const { c, lists } = ready(1);
    c.reloadForProjectSwitch();
    lists[1].complete();
    expect(c.loading()).toBe(true);
  });

  it.each([
    ['success', (request: Subject<ListResponse>) => respond(request, rows(9))],
    ['failure', (request: Subject<ListResponse>) => request.error(failure())],
  ])('9: the %s of a reload superseded by load changes nothing', (_name, answer) => {
    const { c, session, lists } = ready(1);
    session.switching.set(true);
    c.reloadForProjectSwitch();
    c.load();
    answer(lists[1]);
    expect(ids(c)).toEqual([1]);
    expect(c.error()).toBe('');
    expect(c.loading()).toBe(true);
    expect(session.switching()).toBe(true);
  });

  it('10: does not delete while another row is busy', () => {
    const { c, remove } = ready(1);
    c.busyId.set(99);
    removeRow(c, screen.row(1));
    expect(remove).not.toHaveBeenCalled();
    expect(c.busyId()).toBe(99);
  });

  it('10: does not delete during a project switch', () => {
    const { c, session, remove } = ready(1);
    session.switching.set(true);
    removeRow(c, screen.row(1));
    expect(remove).not.toHaveBeenCalled();
    expect(c.busyId()).toBeNull();
  });

  it('10: does not delete without a project', () => {
    const { c, session, remove } = ready(1);
    session.activeId.set(null);
    removeRow(c, screen.row(1));
    expect(remove).not.toHaveBeenCalled();
    expect(c.busyId()).toBeNull();
  });

  it('11: marks the row busy, then drops it and accepts the next delete', () => {
    const { c, remove, deletes } = ready(1, 2);
    c.actionError.set('old action error');
    removeRow(c, screen.row(1));
    expect(c.busyId()).toBe(1);
    expect(c.actionError()).toBe('');
    respond(deletes[0], undefined);
    expect(ids(c)).toEqual([2]);
    expect(c.busyId()).toBeNull();
    removeRow(c, screen.row(2));
    expect(remove).toHaveBeenLastCalledWith(2, 1);
  });

  it('12: a failed delete keeps the rows, says why and accepts the next delete', () => {
    const { c, remove, deletes } = ready(1, 2);
    removeRow(c, screen.row(1));
    deletes[0].error(failure());
    expect(ids(c)).toEqual([1, 2]);
    expect(c.actionError()).toBe(errorMessage(failure()));
    expect(c.busyId()).toBeNull();
    removeRow(c, screen.row(1));
    expect(remove).toHaveBeenCalledTimes(2);
  });

  const deleteAnswers: [string, (request: Subject<void>) => void][] = [
    ['success', (request) => respond(request, undefined)],
    ['failure', (request) => request.error(failure())],
  ];

  it.each(deleteAnswers)(
    '13: the %s of a delete from before the switch changes nothing',
    (_name, answer) => {
      const { c, lists, deletes } = ready(1, 2);
      removeRow(c, screen.row(1));
      c.reloadForProjectSwitch();
      respond(lists[1], rows(1, 2));
      answer(deletes[0]);
      expect(ids(c)).toEqual([1, 2]);
      expect(c.actionError()).toBe('');
    },
  );

  it.each(deleteAnswers)('13: that %s leaves a newer delete busy', (_name, answer) => {
    const { c, lists, deletes } = ready(1, 2);
    removeRow(c, screen.row(1));
    c.reloadForProjectSwitch();
    respond(lists[1], rows(1, 2));
    removeRow(c, screen.row(2));
    answer(deletes[0]);
    expect(ids(c)).toEqual([1, 2]);
    expect(c.actionError()).toBe('');
    expect(c.busyId()).toBe(2);
  });

  it('14: destroy cancels a reload', () => {
    const { f, c, lists } = ready(1);
    c.reloadForProjectSwitch();
    f.destroy();
    expect(lists[1].observed).toBe(false);
  });

  it.each([
    ['success', (request: Subject<ListResponse>) => respond(request, rows(9))],
    ['failure', (request: Subject<ListResponse>) => request.error(failure())],
  ])('14: the %s of a load after destroy changes nothing', (_name, answer) => {
    const { f, c, session, lists } = ready(1);
    c.load();
    session.switching.set(true);
    f.destroy();
    expect(lists[1].observed).toBe(true);
    answer(lists[1]);
    expect(ids(c)).toEqual([1]);
    expect(c.error()).toBe('');
    expect(c.loading()).toBe(true);
    expect(session.switching()).toBe(true);
  });

  it.each(deleteAnswers)(
    '14: the %s of a delete after destroy changes nothing',
    (_name, answer) => {
      const { f, c, deletes } = ready(1);
      removeRow(c, screen.row(1));
      f.destroy();
      expect(deletes[0].observed).toBe(true);
      answer(deletes[0]);
      expect(ids(c)).toEqual([1]);
      expect(c.actionError()).toBe('');
      expect(c.busyId()).toBe(1);
    },
  );

  it('14: ignores project switches after destroy', () => {
    const { f, session, list } = ready(1);
    f.destroy();
    session.viewFromDeepLink(2);
    expect(list).toHaveBeenCalledTimes(1);
  });

  it('15: reloads when the project session announces a switch', () => {
    const { c, session, list, lists } = ready(1);
    session.viewFromDeepLink(2);
    expect(list).toHaveBeenLastCalledWith(2);
    expect(session.switching()).toBe(true);
    respond(lists[1], rows(9));
    expect(ids(c)).toEqual([9]);
    expect(session.switching()).toBe(false);
  });
});

const starts: [string, (c: Page) => void][] = [
  ['load', (c) => c.load()],
  ['reload', (c) => c.reloadForProjectSwitch()],
];

/** What a load or a reload drops as it starts, it drops with or without a project. */
const projects: [string, number | null][] = [
  ['with a project', 1],
  ['without a project', null],
];
const startsByProject = projects.flatMap(([where, projectId]) =>
  starts.map(([name, start]) => [`${name} ${where}`, projectId, start] as const),
);

describe('Coverage breakdown around the record list (#387)', () => {
  /** Two records with a breakdown; the first one's fetch is left pending. */
  function ready() {
    const m = mount(screens[0]);
    respond(m.lists[0], { items: [coverageRow(1, 1), coverageRow(2, 1)] });
    return { ...m, c: m.c as CoveragePage };
  }

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it.each(startsByProject)(
    '16: %s cancels the breakdown fetch as it starts',
    (_name, id, start) => {
      const { c, session, details } = ready();
      expect(c.breakdownLoading()).toBe(true);
      session.activeId.set(id);
      start(c);
      expect(details[0].observed).toBe(false);
      expect(c.breakdownLoading()).toBe(false);
    },
  );

  it.each(starts)('16: %s picks the breakdown after it ends the switch', (_name, start) => {
    const { c, session, detail, lists } = ready();
    const end = vi.spyOn(session, 'endSwitch');
    detail.mockClear();
    start(c);
    respond(lists[1], { items: [coverageRow(3, 1)] });
    expect(detail).toHaveBeenCalledWith(3, 1);
    expect(end.mock.invocationCallOrder[0]).toBeLessThan(detail.mock.invocationCallOrder[0]);
  });

  it('16: destroy cancels the breakdown fetch', () => {
    const { f, details } = ready();
    f.destroy();
    expect(details[0].observed).toBe(false);
  });

  it('11: picks the next breakdown after the row is gone and while it is still busy', () => {
    const { c, detail, deletes } = ready();
    const busyAtPick: (number | null)[] = [];
    detail.mockImplementation(() => {
      busyAtPick.push(c.busyId());
      return new Subject<unknown>();
    });
    c.remove(coverageRow(1, 1));
    respond(deletes[0], undefined);
    expect(detail).toHaveBeenLastCalledWith(2, 1);
    expect(busyAtPick).toEqual([1]);
  });
});

describe('Perf rows around the record list (#387)', () => {
  /** Row 1 expanded and row 2 selected, both waiting for their samples. */
  function ready() {
    const m = mount(screens[1]);
    respond(m.lists[0], { items: [perfRow(1, 1), perfRow(2, 1)] });
    const c = m.c as PerfPage;
    c.toggleExpand(1);
    c.toggleSelect(2);
    return { ...m, c };
  }

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it.each(projects)('17: load %s keeps the expanded row and the samples', (_name, id) => {
    const { c, session, details } = ready();
    session.activeId.set(id);
    c.load();
    expect(c.expandedId()).toBe(1);
    expect(c.selectedIds()).toEqual([2]);
    expect(c.samplesLoadingIds()).toEqual([1, 2]);
    expect(details.map((d) => d.observed)).toEqual([true, true]);
  });

  it.each(projects)('17: a reload %s drops all three', (_name, id) => {
    const { c, session, details } = ready();
    session.activeId.set(id);
    c.reloadForProjectSwitch();
    expect(c.expandedId()).toBeNull();
    expect(c.selectedIds()).toEqual([]);
    expect(c.samplesLoadingIds()).toEqual([]);
    expect(details.map((d) => d.observed)).toEqual([false, false]);
  });

  it('17: destroy cancels the sample fetches', () => {
    const { f, details } = ready();
    f.destroy();
    expect(details.map((d) => d.observed)).toEqual([false, false]);
  });

  it('17: a delete closes and unselects only the deleted row', () => {
    const { c, deletes } = ready();
    c.toggleSelect(1);
    c.remove(perfRow(2));
    respond(deletes[0], undefined);
    expect(c.expandedId()).toBe(1);
    expect(c.selectedIds()).toEqual([1]);
    c.remove(perfRow(1));
    respond(deletes[1], undefined);
    expect(c.expandedId()).toBeNull();
    expect(c.selectedIds()).toEqual([]);
  });

  it('11: closes the deleted row after it is gone and while it is still busy', () => {
    const { c, deletes } = ready();
    const seen: unknown[] = [];
    const set = c.expandedId.set.bind(c.expandedId);
    vi.spyOn(c.expandedId, 'set').mockImplementation((value) => {
      seen.push([c.busyId(), c.items().map((r) => r.id)]);
      set(value);
    });
    c.remove(perfRow(1));
    respond(deletes[0], undefined);
    expect(seen).toEqual([[1, [2]]]);
  });

  it('12: a failed delete keeps the expanded row and the selection', () => {
    const { c, deletes } = ready();
    c.toggleSelect(1);
    c.remove(perfRow(1));
    deletes[0].error(failure());
    expect(c.expandedId()).toBe(1);
    expect(c.selectedIds()).toEqual([2, 1]);
  });

  it('13: a delete from before the switch keeps the new expanded row and selection', () => {
    const { c, lists, deletes } = ready();
    c.remove(perfRow(1));
    c.reloadForProjectSwitch();
    respond(lists[1], { items: [perfRow(1, 1), perfRow(2, 1)] });
    c.toggleExpand(1);
    c.toggleSelect(1);
    respond(deletes[0], undefined);
    expect(c.expandedId()).toBe(1);
    expect(c.selectedIds()).toEqual([1]);
  });
});
