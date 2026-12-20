import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Column, Item } from './models';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import { LabelsSession } from './labels-session';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';

const cols: Column[] = [{ id: 1, name: 'Todo', position: 0 }];

function item(id: number): Item {
  return {
    id,
    number: id,
    projectId: 1,
    columnId: 1,
    title: `t${id}`,
    description: '',
    position: 0,
    backlogPosition: 0,
    offsetY: 0,
    prUrls: [],
    relatedItems: [],
    assignee: '',
    closeReason: '',
    solution: '',
    favorite: false,
    dueAt: null,
    createdAt: '',
    updatedAt: '',
  };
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
});