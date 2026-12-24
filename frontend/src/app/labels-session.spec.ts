import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { signal } from '@angular/core';
import { LabelsSession, followProjectLabels } from './labels-session';
import { ListFilterSession } from './list-filter-session';
import { ProjectBoardCache } from './project-board-cache';
import { Column, Item } from './models';
import { itemFixture } from './test/item-fixture';

const cols: Column[] = [{ id: 1, name: 'Todo', position: 0 }];

function itemWithLabels(labels: { id: number; name: string; color: string }[]): Item {
  return itemFixture({ id: 1, columnId: 1, projectId: 1, title: 'A', position: 0, labels });
}

describe('LabelsSession', () => {
  let session: LabelsSession;
  let cache: ProjectBoardCache;
  let filterSession: ListFilterSession;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    session = TestBed.inject(LabelsSession);
    cache = TestBed.inject(ProjectBoardCache);
    filterSession = TestBed.inject(ListFilterSession);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    try {
      http.verify();
    } finally {
      TestBed.resetTestingModule();
    }
  });

  it('tracks loaded vs loading state and preserves existing labels when refresh fails (L-002)', () => {
    expect(session.loaded()).toBe(false);
    // Which project to read is not known yet: that is not "no labels".
    expect(session.loading()).toBe(true);
    session.load();
    http.expectNone(() => true);

    session.use(1);
    expect(session.loading()).toBe(true);
    http
      .expectOne('/api/labels?projectId=1')
      .flush({ labels: [{ id: 1, name: 'Bug', color: '#ef4444' }] });
    expect(session.loaded()).toBe(true);
    expect(session.loading()).toBe(false);
    expect(session.labels()).toEqual([{ id: 1, name: 'Bug', color: '#ef4444' }]);

    // Refresh failure must keep previous labels intact.
    session.load({ force: true });
    http
      .expectOne('/api/labels?projectId=1')
      .flush({ message: 'boom' }, { status: 500, statusText: 'Server Error' });
    expect(session.loaded()).toBe(true);
    expect(session.loading()).toBe(false);
    expect(session.loadError()).toBe('boom');
    expect(session.labels()).toEqual([{ id: 1, name: 'Bug', color: '#ef4444' }]);
  });

  it('keeps loaded false when initial GET fails', () => {
    session.use(1);
    http
      .expectOne('/api/labels?projectId=1')
      .flush({ message: 'fail' }, { status: 500, statusText: 'Server Error' });
    expect(session.loaded()).toBe(false);
    expect(session.loadError()).toBe('fail');
  });

  it('does not update labels/cache/filter on CRUD failures and propagates successes (L-001)', () => {
    session.use(1);
    http
      .expectOne('/api/labels?projectId=1')
      .flush({ labels: [{ id: 1, name: 'Bug', color: '#ef4444' }] });
    cache.putBoard(1, [itemWithLabels([{ id: 1, name: 'Bug', color: '#ef4444' }])], cols);
    filterSession.filters.set({
      board: { query: '', statusIds: [], labelIds: [1] },
      backlog: { query: '', statusIds: [], labelIds: [1] },
    });

    const events: unknown[] = [];
    session.changes$.subscribe((e) => events.push(e));

    // Update failure must leave catalog and cache untouched.
    let errored = false;
    session.update(1, { name: 'Dup' }).subscribe({ error: () => (errored = true) });
    http
      .expectOne('/api/labels/1')
      .flush({ message: 'dup' }, { status: 409, statusText: 'Conflict' });
    expect(errored).toBe(true);
    expect(session.labels()[0].name).toBe('Bug');
    expect(cache.getBoard(1)?.[0].labels?.[0].name).toBe('Bug');
    expect(events).toHaveLength(0);

    // Update success propagates to catalog, cache, and changes$.
    session.update(1, { name: 'Crash', color: '#3b82f6' }).subscribe();
    http.expectOne('/api/labels/1').flush({ id: 1, name: 'Crash', color: '#3b82f6' });
    expect(session.labels()).toEqual([{ id: 1, name: 'Crash', color: '#3b82f6' }]);
    expect(cache.getBoard(1)?.[0].labels).toEqual([{ id: 1, name: 'Crash', color: '#3b82f6' }]);
    expect(events).toEqual([{ kind: 'updated', label: { id: 1, name: 'Crash', color: '#3b82f6' } }]);

    // Delete success prunes catalog, cache, and list filter.
    session.remove(1).subscribe();
    http.expectOne('/api/labels/1').flush(null);
    expect(session.labels()).toEqual([]);
    expect(cache.getBoard(1)?.[0].labels).toEqual([]);
    expect(filterSession.filter('board').labelIds).toEqual([]);
    expect(filterSession.filter('backlog').labelIds).toEqual([]);
  });

  it('syncWithObservedItems reloads when observed items contain unknown or renamed labels', () => {
    session.use(1);
    http
      .expectOne('/api/labels?projectId=1')
      .flush({ labels: [{ id: 1, name: 'Bug', color: '#ef4444' }] });

    // Same label -> no extra GET.
    session.syncWithObservedItems([itemWithLabels([{ id: 1, name: 'Bug', color: '#ef4444' }])]);
    http.expectNone('/api/labels?projectId=1');

    // Renamed by another user -> triggers background load.
    session.syncWithObservedItems([itemWithLabels([{ id: 1, name: 'Defect', color: '#ef4444' }])]);
    http
      .expectOne('/api/labels?projectId=1')
      .flush({ labels: [{ id: 1, name: 'Defect', color: '#ef4444' }] });
    expect(session.labels()[0].name).toBe('Defect');
  });

  it('ignores in-flight GET response when create/update/remove completes first', () => {
    session.use(1);
    http
      .expectOne('/api/labels?projectId=1')
      .flush({ labels: [{ id: 1, name: 'Old', color: '#64748b' }] });

    session.load({ force: true });
    const staleGet = http.expectOne('/api/labels?projectId=1');

    // Create completes while refresh GET /api/labels is still in flight.
    session.create({ name: 'NewLabel', color: '#22c55e' }).subscribe();
    http.expectOne({ method: 'POST', url: '/api/labels?projectId=1' }).flush({
      id: 9,
      name: 'NewLabel',
      color: '#22c55e',
    });
    expect(session.labels()).toEqual([
      { id: 1, name: 'Old', color: '#64748b' },
      { id: 9, name: 'NewLabel', color: '#22c55e' },
    ]);
    expect(session.loading()).toBe(false);

    // Stale GET finishes afterward -> must NOT overwrite newly created label.
    staleGet.flush({ labels: [{ id: 1, name: 'Old', color: '#64748b' }] });
    expect(session.labels()).toEqual([
      { id: 1, name: 'Old', color: '#64748b' },
      { id: 9, name: 'NewLabel', color: '#22c55e' },
    ]);
  });

  it('drops in-flight create/update/remove results after clear() and reloads when created before initial load', () => {
    // Flight cancelled across logout clear().
    session.use(1);
    http.expectOne({ method: 'GET', url: '/api/labels?projectId=1' }).flush({ labels: [] });
    session.create({ name: 'Ghost', color: '#ef4444' }).subscribe();
    const postGhost = http.expectOne({ method: 'POST', url: '/api/labels?projectId=1' });
    session.clear();
    postGhost.flush({ id: 42, name: 'Ghost', color: '#ef4444' });
    expect(session.labels()).toEqual([]);
    expect(session.loaded()).toBe(false);

    session.use(1);
    http.expectOne({ method: 'GET', url: '/api/labels?projectId=1' });
    // Create while !loaded() keeps loaded=false and triggers GET /api/labels to hydrate full catalog.
    session.create({ name: 'First', color: '#3b82f6' }).subscribe();
    http
      .expectOne({ method: 'POST', url: '/api/labels?projectId=1' })
      .flush({ id: 1, name: 'First', color: '#3b82f6' });
    expect(session.loaded()).toBe(false);
    http.expectOne({ method: 'GET', url: '/api/labels?projectId=1' }).flush({
      labels: [
        { id: 1, name: 'First', color: '#3b82f6' },
        { id: 2, name: 'Existing', color: '#22c55e' },
      ],
    });
    expect(session.loaded()).toBe(true);
    expect(session.labels()).toHaveLength(2);
  });

  describe('with several projects', () => {
    const bug = { id: 1, name: 'Bug', color: '#ef4444' };
    const api2 = { id: 2, name: 'API', color: '#3b82f6' };
    const list = (projectId: number) =>
      http.expectOne({ method: 'GET', url: `/api/labels?projectId=${projectId}` });

    it('empties the list on a switch and ignores the late answer of the old project', () => {
      session.use(1);
      const late = list(1);
      session.use(2);
      expect(session.labels()).toEqual([]);
      late.flush({ labels: [bug] });
      expect(session.labels()).toEqual([]);
      list(2).flush({ labels: [api2] });
      expect(session.labels()).toEqual([api2]);
    });

    it('does not add a label created in the project shown before', () => {
      session.use(1);
      list(1).flush({ labels: [] });
      session.create({ name: 'Bug', color: '#ef4444' }).subscribe();
      const post = http.expectOne({ method: 'POST', url: '/api/labels?projectId=1' });
      session.use(2);
      list(2).flush({ labels: [api2] });
      post.flush(bug);
      expect(session.labels()).toEqual([api2]);
    });

    it('still spreads a rename and a delete that end after a switch, but not into the other list', () => {
      session.use(1);
      list(1).flush({ labels: [bug, api2] });
      cache.putBoard(1, [itemWithLabels([bug, api2])], cols);
      const events: string[] = [];
      session.changes$.subscribe((e) => events.push(e.kind));
      session.update(1, { name: 'Defect' }).subscribe();
      session.remove(2).subscribe();
      session.use(2);
      list(2).flush({ labels: [{ id: 5, name: 'Other', color: '#000000' }] });

      http.expectOne('/api/labels/1').flush({ ...bug, name: 'Defect' });
      http.expectOne('/api/labels/2').flush(null);
      expect(events).toEqual(['updated', 'deleted']);
      expect(cache.getBoard(1)?.[0].labels).toEqual([{ ...bug, name: 'Defect' }]);
      expect(session.labels().map((l) => l.id)).toEqual([5]);
    });

    it('reads the list again when a rename ends during the first load', () => {
      session.use(1);
      list(1).flush({ labels: [bug] });
      session.update(1, { name: 'Defect' }).subscribe();
      session.use(2);
      list(2);
      session.use(1);
      const stale = list(1);
      http.expectOne('/api/labels/1').flush({ ...bug, name: 'Defect' });
      stale.flush({ labels: [bug] });
      expect(session.loaded()).toBe(false);
      list(1).flush({ labels: [{ ...bug, name: 'Defect' }] });
      expect(session.labels()).toEqual([{ ...bug, name: 'Defect' }]);
    });

    it('does not reload for the labels of an item in another project', () => {
      session.use(1);
      list(1).flush({ labels: [bug] });
      session.syncWithObservedItems([{ ...itemWithLabels([api2]), projectId: 2 }]);
      http.expectNone(() => true);
    });

    it('keeps the saved filter ids only while a screen waits for its first list', () => {
      session.use(1, { opening: true });
      expect(session.knownLabelIds()).toBeNull();
      list(1).flush({}, { status: 500, statusText: 'Server Error' });
      expect(session.knownLabelIds()).toEqual([]);

      session.use(2);
      expect(session.knownLabelIds()).toEqual([]);
      list(2).flush({ labels: [api2] });
      expect(session.knownLabelIds()).toEqual([2]);
    });

    it('asks nothing when no project is usable', () => {
      session.use(null);
      http.expectNone(() => true);
      expect(session.loading()).toBe(false);
      expect(session.labels()).toEqual([]);
    });

    it('follows the project id of a screen, not every change of its source', () => {
      const shown = signal<{ projectId?: number; title: string }>({ title: 'a' });
      let switches = 0;
      TestBed.runInInjectionContext(() =>
        followProjectLabels(
          () => shown().projectId,
          () => switches++,
        ),
      );
      TestBed.tick();
      http.expectNone(() => true);

      shown.set({ projectId: 1, title: 'a' });
      TestBed.tick();
      const first = list(1);
      shown.set({ projectId: 1, title: 'b' });
      TestBed.tick();
      http.expectNone(() => true);
      expect(session.knownLabelIds()).toBeNull();
      first.flush({ labels: [bug] });
      expect(switches).toBe(0);

      shown.set({ projectId: 2, title: 'b' });
      TestBed.tick();
      list(2).flush({ labels: [] });
      expect(switches).toBe(1);
    });
  });
});
