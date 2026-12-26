import { isGuestPage } from './guest-page';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { routes } from './app.routes';
import { AuthSession } from './auth-session';
import { RecentPages } from './recent-pages';
import { urlProjects } from './project-url-names';

function setup() {
  const user = signal<{ id: number } | null>({ id: 7 });
  TestBed.configureTestingModule({ providers: [{ provide: AuthSession, useValue: { user } }] });
  return { user, pages: TestBed.inject(RecentPages) };
}

describe('RecentPages', () => {
  afterEach(() => {
    urlProjects.set([]);
    vi.restoreAllMocks();
    localStorage.removeItem('scrumboard:recent-pages:7');
    TestBed.resetTestingModule();
  });

  it('recognizes all authenticated page routes without saving query strings or fragments', () => {
    const { pages } = setup();
    for (const route of routes) {
      if (route.redirectTo != null || isGuestPage('/' + route.path)) continue;
      const path = '/' + route.path!.replace(/:\w+/, '54');
      pages.record(path + '?project=1&conversation=9#part', 1);
      expect(pages.forProject(1)[0]).toMatchObject({ path, projectId: 1 });
    }
  });

  it('records a URL that carries the project name', () => {
    const { pages } = setup();
    urlProjects.set([{ id: 1, name: 'scrum-board' }]);
    pages.record('/backlog?project=scrum-board', 1);
    expect(pages.forProject(1)[0]).toMatchObject({ path: '/backlog' });
  });

  it('keeps five distinct paths per project in most recent order, even while hidden', () => {
    const { pages, user } = setup();
    pages.setEnabled(false);
    for (const n of [1, 2, 3, 4, 5, 6, 3]) pages.record('/items/' + n, 1);
    pages.record('/settings', 2);
    user.set({ id: 7 });
    expect(pages.forProject(1).map((p) => p.path)).toEqual([3, 6, 5, 4, 2].map(n => '/items/' + n));
    expect(pages.forProject(2)).toEqual([{ path: '/settings', label: '設定', projectId: 2 }]);
    expect(pages.forProject(null)).toEqual([]);
    expect(pages.enabled()).toBe(false);
  });

  it('names the tech page of a project by its id', () => {
    const { pages } = setup();
    pages.record('/projects/12/tech', 1);
    expect(pages.forProject(1)[0].label).toBe('プロジェクト #12 の技術情報');
  });

  it('rejects other projects, invalid identifiers and unsupported pages', () => {
    const { pages } = setup();
    for (const path of ['/login', '/signup', '//evil.test', '/projects/0/tech', '/unknown', '/items/-1', '/sprints/0',
      '/items/99999999999999999999', '/?project=2', '/?project=1&project=1']) {
      pages.record(path, 1);
    }
    expect(pages.forProject(1)).toEqual([]);
  });

  it('resets history across users and logout while restoring only the visibility preference', () => {
    const { pages, user } = setup();
    expect(pages.enabled()).toBe(true);
    pages.setEnabled(false);
    pages.record('/', 1);
    user.set({ id: 8 });
    expect(pages.enabled()).toBe(true);
    expect(pages.forProject(1)).toEqual([]);
    pages.record('/settings', 1);
    user.set(null);
    expect(pages.forProject(1)).toEqual([]);
    user.set({ id: 7 });
    expect(pages.enabled()).toBe(false);
    expect(pages.forProject(1)).toEqual([]);
  });

  it('drops the history even if the sidebar is absent during logout', () => {
    const { pages, user } = setup();
    pages.record('/settings', 1);
    pages.setEnabled(false);
    TestBed.tick();
    user.set(null);
    TestBed.tick();
    user.set({ id: 7 });
    expect(pages.enabled()).toBe(false);
    expect(pages.forProject(1)).toEqual([]);
  });

  it('works in memory when browser storage fails', () => {
    const blocked = () => { throw new Error('denied'); };
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked);
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked);
    const { pages } = setup();
    expect(pages.enabled()).toBe(true);
    pages.setEnabled(false);
    expect(pages.enabled()).toBe(false);
  });
});
