import { TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { WorkspaceListFilters } from './list-filter';
import { ListFilterSession } from './list-filter-session';
import { ProjectSession } from './project-session';

type Request = { projectId: number; body?: WorkspaceListFilters; res: Subject<WorkspaceListFilters> };

const saved = (query: string, backlog = '', labelIds: number[] = []): WorkspaceListFilters => ({
  board: { query, statusIds: [], labelIds },
  backlog: { query: backlog, statusIds: [], labelIds },
});

// The list filter stands for the header menu too: both only hand their setting to ProjectSettingSync.
describe('ProjectSettingSync', () => {
  // One Subject for each request, so that a test can answer them in any order.
  let gets: Request[];
  let puts: Request[];
  let projects: ProjectSession;
  let session: ListFilterSession;

  beforeEach(() => {
    vi.useFakeTimers();
    gets = [];
    puts = [];
    const send = (list: Request[], projectId: number, body?: WorkspaceListFilters) => {
      const res = new Subject<WorkspaceListFilters>();
      list.push({ projectId, body, res });
      return res;
    };
    TestBed.configureTestingModule({
      providers: [
        {
          provide: Api,
          useValue: {
            listFilter: (id: number) => send(gets, id),
            putListFilter: (id: number, body: WorkspaceListFilters) => send(puts, id, body),
          },
        },
      ],
    });
    projects = TestBed.inject(ProjectSession);
    session = TestBed.inject(ListFilterSession);
  });

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.useRealTimers();
  });

  const wait = (ms = 300) => vi.advanceTimersByTimeAsync(ms);
  const query = () => session.filter('board').query;
  const ids = (requests: Request[]) => requests.map((r) => r.projectId);

  function show(id: number | null) {
    projects.activeId.set(id);
    TestBed.tick();
  }

  function answer(request: Request, value: WorkspaceListFilters) {
    request.res.next(value);
    request.res.complete();
  }

  /** Shows a project for the first time and answers its GET. */
  function open(id: number, value: WorkspaceListFilters) {
    show(id);
    answer(gets[gets.length - 1], value);
  }

  it('loads each project when it comes on screen, and never shows the value of another', () => {
    session.load();
    open(1, saved('one'));
    show(2);
    expect(ids(gets)).toEqual([1, 2]);
    expect(query()).toBe('');
    answer(gets[1], saved('two'));
    expect(query()).toBe('two');
    show(1);
    expect(query()).toBe('one');
    expect(ids(gets)).toEqual([1, 2, 1]);
  });

  it('sends one GET when load() is called for the project on screen', () => {
    projects.activeId.set(1);
    session.load();
    TestBed.tick();
    expect(ids(gets)).toEqual([1]);
  });

  it('does not load before the first load()', () => {
    show(1);
    show(2);
    expect(gets).toEqual([]);
  });

  it('saves a waiting edit to the project it was made in', async () => {
    session.load();
    open(1, saved('one', 'kept'));
    session.setQuery('board', 'edited');
    open(2, saved('two'));
    await wait();
    expect(ids(puts)).toEqual([1]);
    expect(puts[0].body).toEqual(saved('edited', 'kept'));
    answer(puts[0], saved('edited', 'kept'));
    expect(query()).toBe('two');
    show(1);
    expect(query()).toBe('edited');
  });

  it('shows the failure of a save when its project comes back, and keeps it', async () => {
    session.load();
    open(1, saved('one'));
    session.setQuery('board', 'edited');
    await wait();
    open(2, saved('two'));
    puts[0].res.error({ error: { message: 'refused' } });
    expect(session.saveError()).toBe('');
    expect(query()).toBe('two');
    show(1);
    expect(session.saveError()).toBe('refused');
    expect(query()).toBe('one');
    expect(ids(gets)).toEqual([1, 2]);
  });

  it('does not read a project again until its save has ended', async () => {
    session.load();
    open(1, saved('one'));
    session.setQuery('board', 'edited');
    open(2, saved('two'));
    show(1);
    await wait();
    show(2);
    show(1);
    expect(ids(gets).filter((id) => id === 1)).toEqual([1]);
    expect(query()).toBe('edited');
    answer(puts[0], saved('edited'));
    show(2);
    show(1);
    expect(ids(gets).filter((id) => id === 1)).toEqual([1, 1]);
  });

  it('reads a project again when its last load failed', () => {
    session.load();
    show(1);
    gets[0].res.error({});
    expect(session.loadError()).not.toBe('');
    session.setQuery('board', 'edited');
    show(2);
    expect(session.loadError()).toBe('');
    show(1);
    answer(gets[2], saved('one', 'kept'));
    expect(session.loadError()).toBe('');
    expect(query()).toBe('edited');
    expect(session.filter('backlog').query).toBe('kept');
  });

  it('reads a project again when loading it once more failed while a save was on its way', async () => {
    session.load();
    open(1, saved('one'));
    session.setQuery('board', 'edited');
    await wait();
    session.load();
    gets[1].res.error({});
    answer(puts[0], saved('edited'));
    show(2);
    show(1);
    expect(ids(gets)).toEqual([1, 1, 2, 1]);
    answer(gets[3], saved('edited'));
    expect(session.loadError()).toBe('');
  });

  it.each([
    ['before the project is known', undefined],
    ['before the first answer', 1],
  ])('makes an edit from %s again on what is loaded', async (_name, id) => {
    if (id) show(id);
    session.load();
    TestBed.tick();
    session.setQuery('board', 'early');
    session.setStatusShown('board', [4, 5, 6], 5, true);
    session.toggleLabel('board', 7);
    expect(query()).toBe('early');
    await wait();
    expect(puts).toEqual([]);
    show(1);
    answer(gets[0], {
      board: { query: 'one', statusIds: [4, 5], labelIds: [6] },
      backlog: { query: 'kept', statusIds: [3], labelIds: [] },
    });
    const merged = {
      board: { query: 'early', statusIds: [4, 5], labelIds: [6, 7] },
      backlog: { query: 'kept', statusIds: [3], labelIds: [] },
    };
    expect(session.filters()).toEqual(merged);
    await wait();
    expect(ids(puts)).toEqual([1]);
    expect(puts[0].body).toEqual(merged);
    puts[0].res.error({});
    expect(session.filter('board')).toEqual({ query: 'one', statusIds: [4, 5], labelIds: [6] });
  });

  it('gives an early edit to one project only', () => {
    session.load();
    session.setQuery('board', 'early');
    open(1, saved('one'));
    open(2, saved('two'));
    expect(query()).toBe('two');
  });

  it('does not bring back a label deleted after an early edit', () => {
    session.load();
    session.toggleLabel('board', 7);
    session.pruneDeletedLabel(7);
    session.setQuery('board', 'early');
    open(1, saved('one'));
    expect(session.filter('board').labelIds).toEqual([]);
  });

  it('drops a deleted label from the projects that are not on screen', async () => {
    session.load();
    open(1, saved('one', '', [7, 8]));
    open(2, saved('two'));
    session.pruneDeletedLabel(7);
    show(1);
    expect(session.filter('board').labelIds).toEqual([8]);
    expect(session.filter('backlog').labelIds).toEqual([8]);
    await wait();
    expect(puts).toEqual([]);
  });

  it('keeps nothing of the previous user, even when the project stays the same', async () => {
    session.load();
    open(1, saved('one'));
    session.setQuery('board', 'sent');
    await wait();
    session.setQuery('backlog', 'waiting');
    open(2, saved('two'));
    session.setQuery('board', 'waiting');
    projects.clearSubjectState();
    projects.activeId.set(2);
    expect(query()).toBe('');
    TestBed.tick();
    expect(ids(gets)).toEqual([1, 2, 2]);
    answer(gets[2], saved('next user'));
    answer(puts[0], saved('sent'));
    await wait();
    expect(ids(puts)).toEqual([1]);
    expect(query()).toBe('next user');
    show(1);
    expect(query()).toBe('');
  });

  it('drops an edit made before the project was known when the user changes', async () => {
    session.load();
    session.setQuery('board', 'private');
    projects.clearSubjectState();
    open(1, saved('next user'));
    await wait();
    expect(query()).toBe('next user');
    expect(puts).toEqual([]);
  });

  it('does nothing without any project, and forgets the edits made before that was known', () => {
    session.load();
    session.setQuery('board', 'early');
    projects.bootstrapped.set(true);
    TestBed.tick();
    expect(projects.shownProjectId()).toBeNull();
    expect(query()).toBe('');
    session.setQuery('board', 'x');
    expect(query()).toBe('');
    expect(gets).toEqual([]);
    projects.projects.set([{ id: 1, name: 'first', position: 0 }]);
    open(1, saved('one'));
    expect(query()).toBe('one');
  });
});
