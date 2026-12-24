import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Column, Item } from './models';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import { LabelsSession } from './labels-session';
import { ListFilterSession } from './list-filter-session';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';
import { itemFixture } from './test/item-fixture';

const cols: Column[] = [{ id: 1, name: 'Todo', position: 0 }];

function item(id: number): Item {
  return itemFixture({ id, columnId: 1, title: `t${id}`, position: 0 });
}

describe('AuthSession', () => {
  let auth: AuthSession;
  let cache: ProjectBoardCache;
  let projectSession: ProjectSession;
  let labelsSession: LabelsSession;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    auth = TestBed.inject(AuthSession);
    cache = TestBed.inject(ProjectBoardCache);
    projectSession = TestBed.inject(ProjectSession);
    labelsSession = TestBed.inject(LabelsSession);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    TestBed.resetTestingModule();
  });

  it('posts the Google credential and starts a clean session', () => {
    const clear = vi.spyOn(auth, 'clearSubject');
    auth.loginWithGoogle('credential').subscribe();
    const request = http.expectOne({ method: 'POST', url: '/api/auth/google' });
    expect(request.request.body).toEqual({ idToken: 'credential' });
    request.flush({ id: 3 });
    expect(clear).toHaveBeenCalledOnce();
    expect(auth.user()?.id).toBe(3);
    expect(auth.status()).toBe('authenticated');
  });

  it('clearSubject drops the board ETag: the next conditional GET carries no If-None-Match', () => {
    const fetcher = TestBed.inject(BoardConditionalFetcher);
    const api = TestBed.inject(Api);
    fetcher.fetch(api, 1).subscribe();
    http
      .expectOne((r) => r.url === '/api/board')
      .flush({ columns: [], items: [] }, { headers: { ETag: '"e1"' } });
    fetcher.fetch(api, 1).subscribe();
    const second = http.expectOne((r) => r.url === '/api/board');
    expect(second.request.headers.get('If-None-Match')).toBe('"e1"');
    second.flush(null, { status: 304, statusText: 'Not Modified', headers: { ETag: '"e1"' } });
    const clearSpy = vi.spyOn(fetcher, 'clear');
    auth.clearSubject();
    expect(clearSpy).toHaveBeenCalledTimes(1);
    fetcher.fetch(api, 1).subscribe();
    const third = http.expectOne((r) => r.url === '/api/board');
    expect(third.request.headers.has('If-None-Match')).toBe(false);
    third.flush({ columns: [], items: [] });
  });

  it('clearSubject clears board cache, project session, and labels session', () => {
    cache.putBoard(1, [item(1)], cols, { cardLayout: 'pack' });
    cache.putBacklog(1, [item(1)], cols);
    projectSession.projects.set([{ id: 1, name: 'A', position: 0 }]);
    projectSession.activeId.set(1);
    projectSession.bootstrapped.set(true);
    labelsSession.labels.set([{ id: 1, name: 'Bug', color: '#ef4444' }]);
    labelsSession.loaded.set(true);
    auth.clearSubject();
    expect(cache.getBoard(1)).toBeUndefined();
    expect(cache.getBoardSnapshot(1)).toBeUndefined();
    expect(cache.getBacklogView(1)).toBeUndefined();
    expect(projectSession.projects()).toEqual([]);
    expect(projectSession.activeId()).toBeNull();
    expect(projectSession.bootstrapped()).toBe(false);
    expect(labelsSession.labels()).toEqual([]);
    expect(labelsSession.loaded()).toBe(false);
    expect(auth.user()).toBeNull();
    expect(auth.status()).toBe('anonymous');
  });

  describe('when ensureMe answers', () => {
    const answer = (id: number) => {
      auth.ensureMe().subscribe();
      http.expectOne('/api/auth/me').flush({ id });
    };

    beforeEach(() => {
      answer(3);
      projectSession.activeId.set(1);
      labelsSession.loaded.set(true);
      TestBed.inject(ListFilterSession).setQuery('board', 'private');
    });

    it('drops everything of the previous user when it is someone else, and loads the projects', () => {
      answer(4);
      expect(auth.user()?.id).toBe(4);
      expect(auth.status()).toBe('authenticated');
      expect(projectSession.activeId()).toBeNull();
      expect(labelsSession.loaded()).toBe(false);
      expect(TestBed.inject(ListFilterSession).filter('board').query).toBe('');
      http.expectOne('/api/projects');
      http.expectOne('/api/board/meta');
      // The next check of the same user asks the server again.
      answer(4);
    });

    it.each([
      [4, null, ''],
      [3, 1, 'private'],
    ])('after a 401, compares user %i with the last one', (id, project, query) => {
      auth.ensureMe().subscribe({ error: () => {} });
      http.expectOne('/api/auth/me').flush({}, { status: 401, statusText: 'Unauthorized' });
      expect(auth.user()).toBeNull();
      answer(id);
      expect(auth.user()?.id).toBe(id);
      expect(projectSession.activeId()).toBe(project);
      expect(TestBed.inject(ListFilterSession).filter('board').query).toBe(query);
      expect(http.match('/api/projects')).toHaveLength(id === 3 ? 0 : 1);
      http.match('/api/board/meta');
    });

    it.each([
      [5, 2],
      [6, null],
    ])('compares user %i with the one who logged in on the form', (id, project) => {
      auth.login('b', 'pw').subscribe();
      http.expectOne('/api/auth/login').flush({ id: 5 });
      projectSession.activeId.set(2);
      answer(id);
      expect(projectSession.activeId()).toBe(project);
      expect(http.match('/api/projects')).toHaveLength(id === 5 ? 0 : 1);
      http.match('/api/board/meta');
    });

    it('keeps everything when it is the same user', () => {
      answer(3);
      expect(projectSession.activeId()).toBe(1);
      expect(labelsSession.loaded()).toBe(true);
      expect(TestBed.inject(ListFilterSession).filter('board').query).toBe('private');
    });
  });
});
