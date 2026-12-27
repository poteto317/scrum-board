import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { ProjectSession, PROJECT_NAME_REQUIRED } from './project-session';
import type { Project } from './models';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectVisibility } from './project-visibility';

const main = { id: 1, name: 'メイン', position: 0 };
const next = { id: 2, name: '次', position: 1 };

describe('ProjectSession', () => {
  let session: ProjectSession;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    session = TestBed.inject(ProjectSession);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    TestBed.resetTestingModule();
  });

  function flushLoad(activeProjectId = 1, hiddenProjectIds?: number[]) {
    http.expectOne('/api/projects').flush({ projects: [main, next], hiddenProjectIds });
    http.expectNone('/api/board');
    http.expectOne('/api/board/meta').flush({
      columns: [],
      settings: { cardLayout: 'pack', activeProjectId, futureFlag: true },
    });
  }

  it('loads projects and keeps the resolved activeProjectId', () => {
    session.load();
    flushLoad(2);
    expect(session.projects().map((p) => p.id)).toEqual([1, 2]);
    expect(session.activeId()).toBe(2);
    expect(session.bootstrapped()).toBe(true);
    expect(session.error()).toBe('');
  });

  it('saves only the target project platforms, using the order returned by the server', () => {
    session.load();
    flushLoad();
    session.setPlatforms(2, ['Mac', 'Web']).subscribe();
    const patch = http.expectOne({ method: 'PATCH', url: '/api/projects/2' });
    expect(patch.request.body).toEqual({ platforms: ['Mac', 'Web'] });
    expect(session.mutating()).toBe(true);
    session.setPlatforms(1, []).subscribe();
    http.expectNone('/api/projects/1');
    const updated = { ...next, platforms: ['Web', 'Mac'] };
    patch.flush(updated);
    expect(session.projects()).toEqual([main, updated]);
    expect(session.activeId()).toBe(1);
    expect(session.mutating()).toBe(false);
  });

  it('cancels pending detail writes when the signed-in user changes', () => {
    session.projects.set([{ ...main, canManage: true }]);
    session.setPlatforms(1, ['Web']).subscribe();
    const old = http.expectOne('/api/projects/1');
    session.clearSubjectState();
    const member = { ...main, canManage: false };
    session.projects.set([member]);
    session.setRepositoryUrl(1, '').subscribe();
    const current = http.expectOne('/api/projects/1');
    if (!old.cancelled) old.flush({ ...main, canManage: true, platforms: ['Web'] });
    expect(session.projects()).toEqual([member]);
    expect(session.mutating()).toBe(true);
    expect(old.cancelled).toBe(true);
    current.flush(member);
    expect(session.mutating()).toBe(false);
  });

  it('skips a switch and keeps saved platforms on a rejected clear', () => {
    const saved: Project = { ...main, platforms: ['iOS'] };
    session.projects.set([saved]);
    session.switching.set(true);
    session.setPlatforms(1, []).subscribe();
    http.expectNone('/api/projects/1');
    session.switching.set(false);
    session.setPlatforms(1, []).subscribe({ error: () => {} });
    const patch = http.expectOne('/api/projects/1');
    expect(patch.request.body).toEqual({ platforms: [] });
    patch.flush({ message: '更新できません' }, { status: 403, statusText: 'Forbidden' });
    expect(session.projects()).toEqual([saved]);
    expect(session.error()).toContain('更新できません');
    expect(session.mutating()).toBe(false);
  });

  describe('hidden projects', () => {
    const visibility = () => TestBed.inject(ProjectVisibility);
    const hidden = () => [...visibility().hiddenIds()];

    it('come with the project list and go with the user', () => {
      session.load();
      flushLoad(1, [2]);
      expect(hidden()).toEqual([2]);
      session.clearSubjectState();
      expect(hidden()).toEqual([]);
    });

    it('are none when the answer does not name them', () => {
      session.load();
      flushLoad();
      expect(hidden()).toEqual([]);
    });

    it.each([
      ['before', true],
      ['after', false],
    ])('are loaded again when a change made %s the load is saved during it', (_name, first) => {
      session.load();
      flushLoad();
      if (first) visibility().setHidden(next, true);
      session.recheck();
      const old = http.expectOne('/api/projects');
      if (!first) visibility().setHidden(next, true);
      http.expectOne('/api/projects/2/hidden').flush({ hidden: true });
      old.flush({ projects: [main, next], hiddenProjectIds: [] });
      http.expectOne('/api/board/meta').flush({ columns: [], settings: { activeProjectId: 1 } });
      expect(hidden()).toEqual([2]);
      flushLoad(1, [2]);
      expect(hidden()).toEqual([2]);
    });

    it('have the list loaded again when a change fails during a load', () => {
      session.load();
      flushLoad();
      session.recheck();
      const old = http.expectOne('/api/projects');
      visibility().setHidden(next, true);
      http
        .expectOne('/api/projects/2/hidden')
        .flush({ error: 'not found' }, { status: 404, statusText: 'Not Found' });
      old.flush({ projects: [main, next], hiddenProjectIds: [] });
      http.expectOne('/api/board/meta').flush({ columns: [], settings: { activeProjectId: 1 } });
      http.expectOne('/api/projects').flush({ projects: [main], hiddenProjectIds: [] });
      http.expectOne('/api/board/meta').flush({ columns: [], settings: { activeProjectId: 1 } });
      expect(session.projects()).toEqual([main]);
    });
  });

  it('sets activeId before projects on load', () => {
    const order: string[] = [];
    const activeSet = session.activeId.set.bind(session.activeId);
    const projectsSet = session.projects.set.bind(session.projects);
    session.activeId.set = (value: number | null) => {
      order.push(`active:${value}`);
      activeSet(value);
    };
    session.projects.set = (value: Project[]) => {
      order.push(`projects:${value.map((p) => p.id).join(',')}`);
      projectsSet(value);
    };
    session.load();
    flushLoad(2);
    expect(order[0]).toBe('active:2');
    expect(order[1]).toBe('projects:1,2');
    expect(session.bootstrapped()).toBe(true);
  });

  it('does not clear a positive activeId when clearIfMissing sees a missing id', () => {
    session.activeId.set(2);
    session.syncActiveFromBoard(undefined, true);
    expect(session.activeId()).toBe(2);
  });

  it('drops every project when the server reports that none is usable', () => {
    session.load();
    flushLoad(2);
    expect(session.hasNoProjects()).toBe(false);
    session.viewFromDeepLink(1);
    session.syncActiveFromBoard(0);
    expect(session.projects()).toEqual([]);
    expect(session.activeId()).toBeNull();
    expect(session.ephemeralActiveView()).toBe(false);
    expect(session.hasNoProjects()).toBe(true);
  });

  it('ignores a late 0 while switching', () => {
    session.projects.set([main, next]);
    session.activeId.set(1);
    session.switching.set(true);
    session.syncActiveFromBoard(0);
    expect(session.activeId()).toBe(1);
    expect(session.projects()).toHaveLength(2);
  });

  it('loads an empty workspace and ends a pending switch', () => {
    expect(session.hasNoProjects()).toBe(false);
    session.activeId.set(9);
    session.switching.set(true);
    session.load();
    http.expectOne('/api/projects').flush({ projects: [] });
    http.expectOne('/api/board/meta').flush({
      columns: [],
      settings: { cardLayout: 'pack', activeProjectId: 0 },
    });
    expect(session.hasNoProjects()).toBe(true);
    expect(session.activeId()).toBeNull();
    expect(session.switching()).toBe(false);
  });

  it('trusts the project list over a 0 from the separate meta request', () => {
    session.projects.set([main, next]);
    session.viewFromDeepLink(1);
    session.load();
    flushLoad(0);
    expect(session.projects()).toHaveLength(2);
    expect(session.activeId()).toBe(1);
    expect(session.ephemeralActiveView()).toBe(true);
  });

  it('does not treat a failed load as an empty workspace', () => {
    session.load();
    http.expectOne('/api/board/meta').flush({
      columns: [],
      settings: { cardLayout: 'pack', activeProjectId: 0 },
    });
    http.expectOne('/api/projects').flush('x', { status: 500, statusText: 'error' });
    expect(session.hasNoProjects()).toBe(false);
  });

  it('clears activeId on clearIfMissing only when it was not a positive id', () => {
    session.activeId.set(null);
    session.syncActiveFromBoard(undefined, true);
    expect(session.activeId()).toBeNull();
  });

  it('ignores board active sync while switching (deep-link / late GET race)', () => {
    session.activeId.set(2);
    session.switching.set(true);
    session.syncActiveFromBoard(1, false);
    expect(session.activeId()).toBe(2);
    session.switching.set(false);
    session.syncActiveFromBoard(1, false);
    expect(session.activeId()).toBe(1);
  });

  it('does not replace the list when load fails', () => {
    session.projects.set([main]);
    session.activeId.set(1);
    session.load();
    http.expectOne('/api/projects').flush({ message: '失敗' }, { status: 500, statusText: 'Error' });
    http.expectNone('/api/board');
    const board = http.match('/api/board/meta');
    for (const req of board) {
      if (!req.cancelled) req.flush({ columns: [] });
    }
    expect(session.projects()).toEqual([main]);
    expect(session.activeId()).toBe(1);
    expect(session.bootstrapped()).toBe(false);
    expect(session.error()).not.toBe('');
  });

  it('sets switching before the optimistic active id (L-842)', () => {
    session.activeId.set(1);
    const order: string[] = [];
    const switchingSet = session.switching.set.bind(session.switching);
    const activeSet = session.activeId.set.bind(session.activeId);
    session.switching.set = (value: boolean) => {
      order.push(`switching:${value}:active:${session.activeId()}`);
      switchingSet(value);
    };
    session.activeId.set = (value: number | null) => {
      order.push(`active:${value}:switching:${session.switching()}`);
      activeSet(value);
    };

    let completedWhileBusy = false;
    session.onSwitched(() => {
      expect(session.switching()).toBe(true);
    });
    session.switchTo(2).subscribe({
      complete: () => {
        completedWhileBusy = session.switching();
      },
    });

    expect(order.slice(0, 2)).toEqual(['switching:true:active:1', 'active:2:switching:true']);
    expect(session.switching()).toBe(true);

    const req = http.expectOne('/api/board/settings');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual({ activeProjectId: 2 });
    req.flush({ settings: { cardLayout: 'pack', activeProjectId: 2 } });

    expect(completedWhileBusy).toBe(true);
    expect(session.activeId()).toBe(2);
    expect(session.switching()).toBe(true);
    session.endSwitch();
    expect(session.switching()).toBe(false);
  });

  it('restores the previous id and clears switching when the switch PATCH fails', () => {
    session.activeId.set(1);
    session.projects.set([main, next]);
    let notified = false;
    session.onSwitched(() => {
      notified = true;
    });
    let failed = false;
    session.switchTo(2).subscribe({ error: () => (failed = true) });
    http
      .expectOne('/api/board/settings')
      .flush({ message: '切替失敗' }, { status: 400, statusText: 'Bad Request' });
    expect(failed).toBe(true);
    expect(notified).toBe(false);
    expect(session.activeId()).toBe(1);
    expect(session.switching()).toBe(false);
    expect(session.error()).toContain('切替失敗');
    expect(session.projects()).toEqual([main, next]);
  });

  it('keeps the same activeProjectId after another load', () => {
    session.activeId.set(1);
    session.onSwitched(() => session.endSwitch());
    session.switchTo(2).subscribe();
    http.expectOne('/api/board/settings').flush({
      settings: { cardLayout: 'pack', activeProjectId: 2 },
    });
    expect(session.activeId()).toBe(2);

    session.load();
    flushLoad(2);
    expect(session.activeId()).toBe(2);
  });

  it('does not confirm create or rename when the request fails', () => {
    session.projects.set([main]);
    session.activeId.set(1);
    let emptyFailed = false;
    let emptyMsg = '';
    session.create('   ').subscribe({
      error: (e) => {
        emptyFailed = true;
        emptyMsg = e instanceof Error ? e.message : '';
      },
    });
    http.expectNone('/api/projects');
    expect(emptyFailed).toBe(true);
    expect(emptyMsg).toBe(PROJECT_NAME_REQUIRED);
    expect(session.projects()).toEqual([main]);

    let createFailed = false;
    session.create('次').subscribe({ error: () => (createFailed = true) });
    http
      .expectOne('/api/projects')
      .flush({ message: '作成失敗' }, { status: 500, statusText: 'Error' });
    expect(createFailed).toBe(true);
    expect(session.projects()).toEqual([main]);
    expect(session.mutating()).toBe(false);

    session.projects.set([main]);
    session.rename(1, '改名');
    http
      .expectOne('/api/projects/1')
      .flush({ message: '改名失敗' }, { status: 500, statusText: 'Error' });
    expect(session.projects()[0].name).toBe('メイン');
    expect(session.error()).toContain('改名失敗');
  });

  it('emits the project on create success and keeps mutating true', () => {
    session.projects.set([main]);
    session.activeId.set(1);
    let emitted: Project | undefined;
    session.create('次').subscribe((p) => (emitted = p));
    http.expectOne('/api/projects').flush({ id: 2, name: '次', position: 1 });
    expect(emitted).toEqual(next);
    expect(session.projects()).toEqual([main, next]);
    expect(session.activeId()).toBe(1);
    expect(session.mutating()).toBe(true);
    session.endMutating();
    expect(session.mutating()).toBe(false);
  });

  it('rejects names over 80 code points without POST', () => {
    session.projects.set([main]);
    let failed = false;
    let msg = '';
    session.create('a'.repeat(81)).subscribe({
      error: (e) => {
        failed = true;
        msg = e instanceof Error ? e.message : '';
      },
    });
    http.expectNone('/api/projects');
    expect(failed).toBe(true);
    expect(msg).toBe(PROJECT_NAME_REQUIRED);
  });

  it('returns EMPTY without POST when create is busy', () => {
    session.projects.set([main]);
    session.mutating.set(true);
    let next = false;
    let errored = false;
    let completed = false;
    session.create('次').subscribe({
      next: () => (next = true),
      error: () => (errored = true),
      complete: () => (completed = true),
    });
    http.expectNone('/api/projects');
    expect(next).toBe(false);
    expect(errored).toBe(false);
    expect(completed).toBe(true);

    session.mutating.set(false);
    session.switching.set(true);
    completed = false;
    session.create('次').subscribe({ complete: () => (completed = true) });
    http.expectNone('/api/projects');
    expect(completed).toBe(true);
  });

  it('disables delete of the last project and keeps the list on 409', () => {
    session.projects.set([main]);
    session.activeId.set(1);
    expect(session.canDelete()).toBe(false);
    session.delete(1);
    http.expectNone('/api/projects/1');

    session.projects.set([main, next]);
    session.activeId.set(1);
    expect(session.canDelete()).toBe(true);
    session.delete(1);
    http
      .expectOne('/api/projects/1')
      .flush({ message: 'アイテムがあるため削除できません' }, { status: 409, statusText: 'Conflict' });
    expect(session.projects().map((p) => p.id)).toEqual([1, 2]);
    expect(session.activeId()).toBe(1);
    expect(session.switching()).toBe(false);
    expect(session.error()).toContain('削除できません');
  });

  it('resolves a new active id after deleting the active project and stays busy until endSwitch', () => {
    session.projects.set([main, next]);
    session.activeId.set(1);
    let busyDuringReload = false;
    session.onSwitched((id) => {
      busyDuringReload = session.switching() && id === 2;
    });
    session.delete(1);
    http.expectOne({ method: 'DELETE', url: '/api/projects/1' }).flush(null);
    expect(session.switching()).toBe(true);
    expect(session.projects().map((p) => p.id)).toEqual([2]);
    http.expectNone('/api/board');
    http.expectOne('/api/board/meta').flush({
      columns: [],
      settings: { cardLayout: 'pack', activeProjectId: 2 },
    });
    expect(busyDuringReload).toBe(true);
    expect(session.activeId()).toBe(2);
    expect(session.switching()).toBe(true);
    session.endSwitch();
    expect(session.switching()).toBe(false);
  });

  it('falls back activeId when board reload fails after deleting the active project', () => {
    session.projects.set([main, next]);
    session.activeId.set(1);
    session.delete(1);
    http.expectOne({ method: 'DELETE', url: '/api/projects/1' }).flush(null);
    http.expectNone('/api/board');
    http
      .expectOne('/api/board/meta')
      .flush({ message: '読込失敗' }, { status: 500, statusText: 'Error' });
    expect(session.projects().map((p) => p.id)).toEqual([2]);
    expect(session.activeId()).toBe(2);
    expect(session.switching()).toBe(false);
    expect(session.error()).toContain('読込失敗');
  });

  it('reorders projects and updates the list only on success', () => {
    session.projects.set([main, next]);
    let got: Project[] | undefined;
    session.reorder([2, 1]).subscribe((list) => (got = list));
    expect(session.mutating()).toBe(true);
    http.expectOne({ method: 'PUT', url: '/api/projects/order' }).flush({
      projects: [
        { ...next, position: 0 },
        { ...main, position: 1 },
      ],
    });
    expect(got?.map((p) => p.id)).toEqual([2, 1]);
    expect(session.projects().map((p) => p.id)).toEqual([2, 1]);
    expect(session.mutating()).toBe(false);
  });

  it('does not change the list when reorder fails', () => {
    session.projects.set([main, next]);
    let status = 0;
    session.reorder([2, 1]).subscribe({ error: (e) => (status = e.status) });
    http
      .expectOne('/api/projects/order')
      .flush({ message: '競合' }, { status: 409, statusText: 'Conflict' });
    expect(status).toBe(409);
    expect(session.projects().map((p) => p.id)).toEqual([1, 2]);
    expect(session.mutating()).toBe(false);
    expect(session.error()).toContain('競合');
  });

  it('returns EMPTY without HTTP when reorder ids are incomplete or busy', () => {
    session.projects.set([main, next]);
    let nextCount = 0;
    session.reorder([1]).subscribe({ next: () => nextCount++ });
    session.reorder([1, 1]).subscribe({ next: () => nextCount++ });
    session.reorder([1, 99]).subscribe({ next: () => nextCount++ });
    session.mutating.set(true);
    session.reorder([2, 1]).subscribe({ next: () => nextCount++ });
    http.expectNone('/api/projects/order');
    expect(nextCount).toBe(0);
  });

  it('returns EMPTY without HTTP when reorder is called while switching', () => {
    session.projects.set([main, next]);
    session.switching.set(true);
    let nextCount = 0;
    session.reorder([2, 1]).subscribe({ next: () => nextCount++ });
    http.expectNone('/api/projects/order');
    expect(nextCount).toBe(0);
    expect(session.mutating()).toBe(false);
  });

  it('viewFromDeepLink sets ephemeral view and notifies listeners', () => {
    session.projects.set([main, next]);
    session.activeId.set(1);
    const seen: number[] = [];
    session.onSwitched((id) => {
      seen.push(id);
      session.endSwitch();
    });
    session.viewFromDeepLink(2);
    expect(session.activeId()).toBe(2);
    expect(session.ephemeralActiveView()).toBe(true);
    expect(seen).toEqual([2]);
    expect(session.switching()).toBe(false);
    session.syncActiveFromBoard(1, false);
    expect(session.activeId()).toBe(2);
  });

  it('switchTo from ephemeral view with same id persists and clears ephemeral', () => {
    session.projects.set([main, next]);
    session.activeId.set(1);
    session.viewFromDeepLink(2);
    session.onSwitched(() => session.endSwitch());
    let nextId: number | undefined;
    session.switchTo(2).subscribe({ next: (id) => (nextId = id) });
    http.expectOne('/api/board/settings').flush({
      settings: { cardLayout: 'pack', activeProjectId: 2 },
    });
    expect(nextId).toBe(2);
    expect(session.ephemeralActiveView()).toBe(false);
  });

  it('clearSubjectState resets project workspace signals', () => {
    session.projects.set([main, next]);
    session.activeId.set(2);
    session.bootstrapped.set(true);
    session.switching.set(true);
    session.mutating.set(true);
    session.error.set('x');
    session.clearSubjectState();
    expect(session.projects()).toEqual([]);
    expect(session.activeId()).toBeNull();
    expect(session.bootstrapped()).toBe(false);
    expect(session.switching()).toBe(false);
    expect(session.mutating()).toBe(false);
    expect(session.error()).toBe('');
  });

  describe('when the server moved to another project', () => {
    const other = { id: 3, name: '別', position: 2 };
    let reloaded: number[];

    beforeEach(() => {
      session.load();
      flushLoad(1);
      reloaded = [];
      session.onSwitched((id) => reloaded.push(id));
    });

    function flush(projects: Project[], activeProjectId: number) {
      http.expectOne('/api/projects').flush({ projects });
      http
        .expectOne('/api/board/meta')
        .flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId } });
    }

    it('follows it, drops the lost project and reloads the screen', () => {
      const cache = TestBed.inject(ProjectBoardCache);
      cache.putBoard(1, [], [{ id: 1, name: 'Todo', position: 0 }]);
      session.error.set('前の失敗');
      expect(session.followServer(3)).toBe(true);
      expect(session.followServer(3)).toBe(true); // the next poll: no second request
      flush([next, other], 3);
      expect(session.projects().map((p) => p.id)).toEqual([2, 3]);
      expect(session.activeId()).toBe(3);
      expect(reloaded).toEqual([3]);
      expect(session.switching()).toBe(true);
      expect(cache.getBoard(1)).toBeUndefined();
      expect(session.error()).toBe('前の失敗');
    });

    it('does nothing for the same project, a missing id or a deep-link view', () => {
      expect([session.followServer(1), session.followServer(undefined)]).toEqual([false, false]);
      session.viewFromDeepLink(2);
      session.endSwitch();
      expect(session.followServer(1)).toBe(false);
    });

    it('becomes empty at once for 0, also in a deep-link view', () => {
      session.viewFromDeepLink(2);
      expect(session.followServer(0)).toBe(true);
      expect(session.hasNoProjects()).toBe(true);
      expect(session.switching()).toBe(false);
    });

    it('leaves a deep-link view of a project that is gone', () => {
      session.viewFromDeepLink(2);
      session.endSwitch();
      session.recheck();
      flush([main], 1);
      expect(session.activeId()).toBe(1);
      expect(session.ephemeralActiveView()).toBe(false);
      expect(reloaded).toEqual([2, 1]);
    });

    it('keeps a deep-link view while its project is still there', () => {
      session.viewFromDeepLink(2);
      session.endSwitch();
      session.recheck();
      flush([main, next], 1);
      expect(session.activeId()).toBe(2);
      expect(reloaded).toEqual([2]);
    });

    it.each([
      [1, 404, true],
      [1, 400, true],
      [2, 404, false],
      [null, 404, false],
      [1, 403, false],
      [1, 500, false],
    ])('a request for project %s answered %d: looks again = %s', (project, status, again) => {
      session.recheckIfRefused(project, status);
      expect(http.match('/api/projects')).toHaveLength(again ? 1 : 0);
      http.match('/api/board/meta');
    });

    it('takes a listed project when the meta still names the lost one', () => {
      session.recheck();
      flush([next, other], 1);
      expect(session.activeId()).toBe(2);
    });

    it('tries again after a silent failure', () => {
      session.followServer(2);
      http.expectOne('/api/projects').flush({}, { status: 500, statusText: 'x' });
      http.expectOne('/api/board/meta');
      expect(session.error()).toBe('');
      expect(session.activeId()).toBe(1);
      session.followServer(2);
      flush([main, next], 2);
      expect(session.activeId()).toBe(2);
    });

    it('loads the list again when a board names a project that is not in it', () => {
      session.syncActiveFromBoard(3);
      flush([main, next, other], 3);
      expect(session.projects().map((p) => p.id)).toEqual([1, 2, 3]);
      expect(session.activeId()).toBe(3);
    });

    it('loads the list again when a board that was just opened names another project', () => {
      session.syncActiveFromBoard(2);
      flush([next, other], 2);
      expect(session.projects().map((p) => p.id)).toEqual([2, 3]);
      expect(session.activeId()).toBe(2);
      expect(reloaded).toEqual([]); // the board already shows project 2
      session.syncActiveFromBoard(2);
      http.expectNone('/api/projects');
    });

    it('does not move while the user is switching', () => {
      session.recheck();
      session.switchTo(2).subscribe();
      flush([main, next], 1);
      expect(session.activeId()).toBe(2);
      http
        .expectOne('/api/board/settings')
        .flush({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
      flush([main, next], 2);
      expect(session.activeId()).toBe(2);
      expect(reloaded).toEqual([2]);
    });

    it('does not undo a switch that ended before a slow answer', () => {
      session.recheck();
      const [list, meta] = [http.expectOne('/api/projects'), http.expectOne('/api/board/meta')];
      session.switchTo(2).subscribe();
      http
        .expectOne('/api/board/settings')
        .flush({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
      session.endSwitch();
      list.flush({ projects: [main, next] });
      meta.flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId: 1 } });
      expect(session.activeId()).toBe(2);
      flush([main, next], 2); // asked again, now for the state after the switch
      expect(session.activeId()).toBe(2);
      expect(reloaded).toEqual([2]);
    });

    it('does not drop a project created before a slow answer', () => {
      session.recheck();
      const [list, meta] = [http.expectOne('/api/projects'), http.expectOne('/api/board/meta')];
      session.create('別').subscribe();
      http.expectOne({ method: 'POST', url: '/api/projects' }).flush(other);
      list.flush({ projects: [main, next] });
      meta.flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId: 1 } });
      expect(session.projects().map((p) => p.id)).toEqual([1, 2, 3]);
      flush([main, next, other], 1);
      expect(session.projects().map((p) => p.id)).toEqual([1, 2, 3]);
    });

    it('loads everything again after leaving', () => {
      session.leave(1, 9).subscribe();
      expect(session.mutating()).toBe(true);
      http.expectOne({ method: 'DELETE', url: '/api/projects/1/members/9' }).flush(null);
      expect(session.mutating()).toBe(false);
      flush([next], 2);
      expect(session.activeId()).toBe(2);
      expect(reloaded).toEqual([2]);
    });

    it('stays when leaving fails', () => {
      let message = '';
      session.leave(1, 9).subscribe({ error: (e) => (message = e.error.message) });
      http
        .expectOne('/api/projects/1/members/9')
        .flush({ message: 'だめ' }, { status: 400, statusText: 'x' });
      expect(message).toBe('だめ');
      expect(session.mutating()).toBe(false);
      expect(session.projects()).toHaveLength(2);
    });

    it('is empty when no project is left after a delete', () => {
      session.delete(1);
      http.expectOne('/api/projects/1').flush(null);
      http
        .expectOne('/api/board/meta')
        .flush({ columns: [], settings: { cardLayout: 'pack', activeProjectId: 0 } });
      expect(session.hasNoProjects()).toBe(true);
      expect([session.mutating(), session.switching()]).toEqual([false, false]);
    });
  });

  it('whenLoaded waits for a load in progress, also one that fails', () => {
    const seen: string[] = [];
    session.whenLoaded().subscribe(() => seen.push('idle'));
    session.load();
    session.whenLoaded().subscribe(() => seen.push('loaded'));
    expect(seen).toEqual(['idle']);
    http.expectOne('/api/board/meta');
    http.expectOne('/api/projects').flush({}, { status: 500, statusText: 'x' });
    expect(seen).toEqual(['idle', 'loaded']);
  });
});
