import { HttpClient, HttpRequest, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { appConfig } from './app.config';
import { projectAccessInterceptor, requestedProjectId } from './project-access.interceptor';
import { ProjectSession } from './project-session';

describe('projectAccessInterceptor', () => {
  const recheckIfRefused = vi.fn();

  beforeEach(() => {
    recheckIfRefused.mockClear();
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([projectAccessInterceptor])),
        provideHttpClientTesting(),
        { provide: ProjectSession, useValue: { recheckIfRefused } },
      ],
    });
  });

  it.each([
    ['/api/projects/7/roadmap', 404, 7],
    ['/api/projects/70', 404, 70],
    ['/api/sprints?projectId=7', 400, 7],
    ['/api/board/meta?projectId=7', 400, 7],
    ['/api/projects/7/roadmap', 500, 7],
    ['/api/items/7', 404, null],
    ['/api/projects', 404, null],
  ])('%s answered %d: tells the session about project %s', (path, status, project) => {
    const [url, query] = path.split('?');
    const params = Object.fromEntries(new URLSearchParams(query));
    let failed = 0;
    TestBed.inject(HttpClient)
      .get(url, { params })
      .subscribe({ error: (e) => (failed = e.status) });
    TestBed.inject(HttpTestingController).expectOne(path).flush(null, { status, statusText: 'x' });
    expect(failed).toBe(status);
    expect(recheckIfRefused.mock.calls).toEqual([[project, status]]);
  });

  it('finds a project written into the URL', () => {
    const url = '/api/item-titles?projectId=7&numbers=1';
    expect(requestedProjectId(new HttpRequest('GET', url))).toBe(7);
  });

  it('is part of the app', () => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        ...appConfig.providers,
        provideHttpClientTesting(),
        { provide: ProjectSession, useValue: { recheckIfRefused } },
      ],
    });
    TestBed.inject(HttpClient)
      .get('/api/projects/7/roadmap')
      .subscribe({ error: () => undefined });
    TestBed.inject(HttpTestingController)
      .expectOne('/api/projects/7/roadmap')
      .flush(null, { status: 404, statusText: 'x' });
    expect(recheckIfRefused.mock.calls).toEqual([[7, 404]]);
  });
});
