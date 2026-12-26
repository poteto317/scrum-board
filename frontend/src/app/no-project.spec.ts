import { isGuestPage } from './guest-page';
import { Component } from '@angular/core';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Route, Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './app';
import { routes } from './app.routes';
import { AuthSession } from './auth-session';
import { ProjectSession } from './project-session';

let created = 0;
let initialized = 0;
let destroyed = 0;
let leavable = true;

@Component({ template: '<p class="screen">screen</p>' })
class Screen {
  constructor() {
    created++;
  }
  ngOnInit() {
    initialized++;
  }
  ngOnDestroy() {
    destroyed++;
  }
  canLeave() {
    return leavable;
  }
}

/** The real routes with their data and leave guards, but a stub in place of each screen. */
const stubbed: Route[] = routes.map((route) =>
  route.loadComponent
    ? { ...route, loadComponent: undefined, component: Screen, canActivate: [] }
    : route,
);

const replaced = [
  '/',
  '/backlog',
  '/sprints',
  '/sprints/3',
  '/recurring',
  '/archive',
  '/trash',
  '/roadmap',
  '/coverage',
  '/perf',
  '/code-lines',
  '/item-templates',
  '/ai-chat',
];
const kept = [
  '/projects',
  '/projects/3/tech',
  '/users',
  '/settings',
  '/weekly-report',
  '/items/5',
  '/items/5/solution',
];

const main = { id: 1, name: 'メイン', position: 0 };

describe('no project', () => {
  let session: ProjectSession;
  let router: Router;
  let f: ReturnType<typeof TestBed.createComponent<App>>;

  beforeEach(() => {
    created = initialized = destroyed = 0;
    leavable = true;
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter(stubbed)],
    });
    session = TestBed.inject(ProjectSession);
    router = TestBed.inject(Router);
    TestBed.inject(AuthSession).status.set('authenticated');
    vi.spyOn(session, 'load').mockImplementation(() => {});
    f = TestBed.createComponent(App);
    f.detectChanges();
  });

  afterEach(() => TestBed.resetTestingModule());

  async function open(url: string) {
    const moved = await router.navigateByUrl(url);
    f.detectChanges();
    return moved;
  }

  const shows = (selector: string) =>
    f.nativeElement.querySelector(`.app-main ${selector}`) != null;

  it.each(replaced)('replaces %s with a link to create one', async (url) => {
    session.bootstrapped.set(true);
    await open(url);
    expect(shows('.screen')).toBe(false);
    expect(shows('app-no-project a[href="/projects"]')).toBe(true);
    // The router builds the screen before App removes it. Screens send requests from ngOnInit on.
    expect(initialized).toBe(0);
  });

  it('has decided for every screen whether it needs a project', () => {
    const paths = routes
      .filter((r) => r.loadComponent && !isGuestPage('/' + r.path))
      .map((r) => `/${r.path}`);
    const decided = [...replaced, ...kept].map((url) =>
      url.replace('/3', '/:id').replace('/5', '/:number'),
    );
    expect(decided.sort()).toEqual(paths.sort());
  });

  it.each(kept)('keeps %s', async (url) => {
    session.bootstrapped.set(true);
    await open(url);
    expect(shows('.screen')).toBe(true);
    expect(shows('app-no-project')).toBe(false);
  });

  it('says in the header that there is no project, not that it is loading', () => {
    const trigger = () =>
      f.nativeElement.querySelector('#project-select-trigger').textContent.trim();
    expect(trigger()).toBe('…');
    session.bootstrapped.set(true);
    f.detectChanges();
    expect(trigger()).toBe('プロジェクトなし');
  });

  it('shows a project error once', async () => {
    session.bootstrapped.set(true);
    await open('/');
    session.error.set('読み込めませんでした');
    f.detectChanges();
    expect(f.nativeElement.querySelectorAll('[role="alert"]')).toHaveLength(1);
  });

  it('keeps the screen until the load has finished', async () => {
    await open('/backlog');
    expect(shows('.screen')).toBe(true);
  });

  it('removes the open screen when the last project is gone, and builds it again after a create', async () => {
    session.projects.set([main]);
    session.activeId.set(1);
    session.bootstrapped.set(true);
    await open('/backlog');
    expect([created, destroyed]).toEqual([1, 0]);

    session.syncActiveFromBoard(0);
    f.detectChanges();
    expect(shows('app-no-project')).toBe(true);
    expect([created, destroyed]).toEqual([1, 1]);

    session.projects.set([main]);
    f.detectChanges();
    expect(shows('.screen')).toBe(true);
    expect([created, destroyed]).toEqual([2, 1]);
  });

  it('takes the focus the removed screen had, but not from elsewhere', async () => {
    document.body.append(f.nativeElement);
    try {
      session.projects.set([main]);
      session.bootstrapped.set(true);
      await open('/backlog');
      session.syncActiveFromBoard(0);
      f.detectChanges();
      await f.whenStable();
      expect(document.activeElement?.textContent).toBe('プロジェクトがありません。');

      session.projects.set([main]);
      f.detectChanges();
      const trigger = f.nativeElement.querySelector('.sidebar-toggle') as HTMLElement;
      trigger.focus();
      session.syncActiveFromBoard(0);
      f.detectChanges();
      await f.whenStable();
      expect(document.activeElement).toBe(trigger);
    } finally {
      f.nativeElement.remove();
    }
  });

  it('still asks the sprint detail before leaving while its screen is there', async () => {
    session.projects.set([main]);
    session.bootstrapped.set(true);
    await open('/sprints/3');
    leavable = false;
    expect(await open('/projects')).toBe(false);
    expect(router.url).toBe('/sprints/3');
  });

  it('can leave the sprint detail after its screen was removed', async () => {
    session.projects.set([main]);
    session.bootstrapped.set(true);
    await open('/sprints/3');
    session.syncActiveFromBoard(0);
    f.detectChanges();
    expect(await open('/projects')).toBe(true);
    expect(shows('.screen')).toBe(true);
  });
});
