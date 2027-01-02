import { Location } from '@angular/common';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Component, inject } from '@angular/core';
import { DeferBlockBehavior, TestBed } from '@angular/core/testing';
import { provideRouter, Router, Routes, UrlSerializer } from '@angular/router';
import { urlProjects } from './project-url-names';
import { resolveProjectUrl } from './project-url-resolve';
import { ProjectUrlSerializer } from './project-url-serializer';
import { of, Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AI_CHAT_DOCK_MOBILE_MEDIA_QUERY } from './ai-chat-dock-width-prefs';
import { Api } from './api';
import { App } from './app';
import { FavoritesSession } from './favorites-session';
import { ProjectSession } from './project-session';
import { PROJECT_QUERY_NOT_FOUND } from './project-query';
import { SIDEBAR_COLLAPSED_KEY } from './sidebar-collapse-storage';
import {
  SIDEBAR_WIDTH_CSS_VAR,
  SIDEBAR_WIDTH_PX_KEY,
} from './sidebar-width-prefs';
import { componentCss } from './test/component-css';

@Component({ standalone: true, template: '' })
class SpecStubPage {}

const chromeToggleRoutes: Routes = [
  { path: 'login', component: SpecStubPage },
  { path: '', component: SpecStubPage },
];

const projects = [
  { id: 1, name: 'メイン', position: 0 },
  { id: 2, name: '次', position: 1 },
];

const headerMenuPrefs = {
  board: { hiddenIds: [] as string[] },
  backlog: { hiddenIds: [] as string[] },
  itemDetail: { hiddenIds: [] as string[] },
};

function openHeaderMenu(f: { detectChanges: () => void; nativeElement: HTMLElement }) {
  (f.nativeElement.querySelector('#header-menu-trigger') as HTMLButtonElement).click();
  f.detectChanges();
}

function headerMenuItem(
  f: { nativeElement: HTMLElement },
  id: string,
): HTMLButtonElement | null {
  return f.nativeElement.querySelector(`#header-menu-item-${id}`) as HTMLButtonElement | null;
}

function clickHeaderMenuItem(
  f: { detectChanges: () => void; nativeElement: HTMLElement },
  id: string,
) {
  openHeaderMenu(f);
  headerMenuItem(f, id)?.click();
  f.detectChanges();
}

function setupApp(
  extra: Record<string, unknown> = {},
  routerRoutes: Routes = [],
  beforeCreate = () => {},
) {
  const api = {
    me: vi.fn(() =>
      of({ id: 1, loginName: 'admin', displayName: 'admin', role: 'admin', disabled: false }),
    ),
    listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
    listProjects: vi.fn(() => of({ projects })),
    board: vi.fn(() =>
      of({
        columns: [],
        items: [],
        settings: { cardLayout: 'pack', activeProjectId: 1 },
      }),
    ),
    patchBoardSettings: vi.fn((body: { activeProjectId: number }) =>
      of({ settings: { cardLayout: 'pack', activeProjectId: body.activeProjectId } }),
    ),
    createProject: vi.fn(() => of({ id: 3, name: '新規', position: 2 })),
    patchProject: vi.fn(() => of({ id: 1, name: '改名', position: 0 })),
    deleteProject: vi.fn(() => of(undefined)),
    headerMenu: vi.fn(() => of(headerMenuPrefs)),
    listUsers: vi.fn(() => of([])),
    ...extra,
  };
  TestBed.configureTestingModule({
    // ドックのチャット（@defer）は描画しない。読み込み済みかで結果が変わり、このモックではチャットが動かない。
    deferBlockBehavior: DeferBlockBehavior.Manual,
    imports: [App],
    providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter(routerRoutes), { provide: Api, useValue: api }],
  });
  beforeCreate();
  const f = TestBed.createComponent(App);
  f.detectChanges();
  return { f, api, session: TestBed.inject(ProjectSession) };
}

describe('App header and sidebar', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(extra: Record<string, unknown> = {}, routerRoutes: Routes = []) {
    return setupApp(extra, routerRoutes);
  }

  it('mounts a single back-to-top button host inside the app chrome', () => {
    const { f } = setup();
    expect(f.nativeElement.querySelectorAll('app-back-to-top').length).toBe(1);
  });

  it('marks the body only while the AI chat dock is open', async () => {
    const { f } = setup();
    await f.whenStable();
    f.detectChanges();
    const body = f.nativeElement.querySelector('.app-body') as HTMLElement;
    const click = (selector: string) => {
      (f.nativeElement.querySelector(selector) as HTMLButtonElement).click();
      f.detectChanges();
    };
    expect(body.classList).not.toContain('ai-chat-dock-open');
    click('.ai-chat-fab-entry');
    expect(body.classList).toContain('ai-chat-dock-open');
    // @defer を置く場所まで描画されても、チャットは描画されない（setupApp の Manual 指定）。
    await f.whenStable();
    f.detectChanges();
    expect(f.nativeElement.querySelector('.ai-chat-fab-body')).not.toBeNull();
    expect(f.nativeElement.querySelector('app-project-ai-chat')).toBeNull();
    click('.ai-chat-fab-close');
    expect(body.classList).not.toContain('ai-chat-dock-open');
  });

  it('makes room for the open AI chat dock only on wide screens', () => {
    const { f } = setup();
    const cascadedValue = componentCss(f.nativeElement.querySelector('.app-body')!);
    const body = '.app-body.ai-chat-dock-open';
    const main = `${body} .app-main`;
    expect(cascadedValue(main, 'padding-right')).toBe('var(--ai-chat-dock-width)');
    expect(cascadedValue(body, 'overflow-x')).toBe('');

    // The dock takes up to the full width here: a wider page would push it off the right edge.
    const narrow = AI_CHAT_DOCK_MOBILE_MEDIA_QUERY;
    expect(cascadedValue(main, 'padding-right', narrow)).toBe('0px');
    expect(cascadedValue(body, 'overflow-x', narrow)).toBe('clip');
  });

  it('shows one shared Todo count immediately before the user info outside login', async () => {
    const { f } = setup({}, chromeToggleRoutes);
    const headerCount = () => f.nativeElement.querySelector('.app-header app-todo-count');
    expect(f.nativeElement.querySelectorAll('.app-header app-todo-count')).toHaveLength(1);
    expect(headerCount()?.nextElementSibling?.matches('.header-trailing > .header-end')).toBe(true);
    await TestBed.inject(Router).navigateByUrl('/login');
    f.detectChanges();
    expect(headerCount()).toBeNull();
  });

  it('places ticket search beside the menu only while the app header is visible', async () => {
    const { f } = setup({}, chromeToggleRoutes);
    const search = () => f.nativeElement.querySelector('.header-trailing app-item-search');
    expect(search()?.nextElementSibling?.localName).toBe('app-header-menu');
    await TestBed.inject(Router).navigateByUrl('/login');
    f.detectChanges();
    expect(search()).toBeNull();
  });

  it('shows the trial banner below the header only during a trial', () => {
    vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} });
    const publicConfig = () => of({ publicOrigin: '' });
    expect(setup().f.nativeElement.querySelector('app-trial-banner')).toBeNull();
    TestBed.resetTestingModule();
    const trialEndsAt = new Date(Date.now() + 3600_000).toISOString();
    const me = () => of({ id: 1, loginName: 'trial-1', displayName: 'お試し', disabled: false, trialEndsAt });
    const { f } = setup({ me, publicConfig });
    const banner = f.nativeElement.querySelector('app-trial-banner');
    expect(banner.previousElementSibling.matches('.app-header')).toBe(true);
    vi.unstubAllGlobals();
  });

  it('only shows saved platforms for the active project, and drops the row when cleared', () => {
    const { f, session } = setup();
    const header = f.nativeElement.querySelector('.app-header') as HTMLElement;
    const row = () => header.querySelector('[aria-label="対象環境"]');
    const names = () => Array.from(row()!.querySelectorAll('li'), (li) => li.textContent.trim());
    expect(row()).toBeNull();
    session.projects.set([
      { ...projects[0], platforms: ['Web', 'Android', 'iOS', 'iPadOS', 'Windows', 'Mac', 'Linux'] },
      { ...projects[1], platforms: ['iOS'] },
    ]);
    f.detectChanges();
    expect(names()).toEqual(['Web', 'Android', 'iOS', 'iPadOS', 'Windows', 'Mac', 'Linux']);
    session.activeId.set(2);
    f.detectChanges();
    expect(names()).toEqual(['iOS']);
    session.projects.set([projects[0], { ...projects[1], platforms: [] }]);
    f.detectChanges();
    expect(row()).toBeNull();
    session.activeId.set(null);
    f.detectChanges();
    expect(row()).toBeNull();
  });

  it('tracks the sticky header height when rows wrap or disappear and cleans up', () => {
    let resize!: () => void;
    const disconnected = vi.fn();
    vi.stubGlobal('ResizeObserver', class {
      constructor(private readonly notify: () => void) {}
      observe(el: HTMLElement) {
        if (el.matches('.app-header')) resize = this.notify;
      }
      disconnect = disconnected;
    });
    try {
      const { f } = setup();
      const header = f.nativeElement.querySelector('.app-header') as HTMLElement;
      const height = () => document.documentElement.style.getPropertyValue('--app-bar-height');
      for (const px of [98, 67]) {
        Object.defineProperty(header, 'offsetHeight', { value: px, configurable: true });
        resize();
        expect(height()).toBe(`${px}px`);
      }
      f.destroy();
      expect(disconnected).toHaveBeenCalled();
      expect(height()).toBe('');
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('renders the project switcher centered in the header', () => {
    const { f } = setup();
    const header = f.nativeElement.querySelector('.app-header') as HTMLElement;
    const switcher = header.querySelector('app-project-switcher') as HTMLElement;
    expect(switcher).toBeTruthy();
    expect(header.querySelectorAll('app-project-switcher').length).toBe(1);
    expect(f.nativeElement.querySelector('#project-select-trigger')).toBeTruthy();
    const style = getComputedStyle(switcher);
    expect(style.gridColumn).toMatch(/^2\b/);
    expect(style.justifySelf).toBe('center');
  });

  it('keeps a single header project switcher after navigating to board and sprints', async () => {
    const { f } = setup({}, [
      { path: '', component: SpecStubPage },
      { path: 'sprints', component: SpecStubPage },
    ]);
    const router = TestBed.inject(Router);
    const headerSwitcherCount = () =>
      (f.nativeElement.querySelector('.app-header') as HTMLElement).querySelectorAll(
        'app-project-switcher',
      ).length;

    await router.navigateByUrl('/');
    f.detectChanges();
    expect(headerSwitcherCount()).toBe(1);

    await router.navigateByUrl('/sprints');
    f.detectChanges();
    expect(headerSwitcherCount()).toBe(1);
  });

  it('hides the sidebar on the dedicated AI chat page and brings it back elsewhere (#374)', async () => {
    const { f } = setup({}, [...chromeToggleRoutes, { path: 'ai-chat', component: SpecStubPage }]);
    const has = (selector: string) => f.nativeElement.querySelector(selector) !== null;
    for (const [url, sidebar] of [
      ['/ai-chat?project=1', false],
      ['/', true],
    ] as const) {
      await TestBed.inject(Router).navigateByUrl(url);
      f.detectChanges();
      expect(has('.app-sidebar'), url).toBe(sidebar);
      expect(has('.app-main'), url).toBe(true);
    }
  });

  it('does not flash the sidebar before the first navigation to the AI chat page (#374)', () => {
    const { f } = setupApp({}, [], () => TestBed.inject(Location).go('/ai-chat?project=1'));
    expect(f.nativeElement.querySelector('.app-header')).not.toBeNull();
    expect(f.nativeElement.querySelector('.app-sidebar')).toBeNull();
    expect(f.nativeElement.querySelector('app-ai-chat-fab')).toBeNull();
  });

  it('keeps both header lists matching the lift selectors (#372)', () => {
    const { f } = setup();
    const header = f.nativeElement.querySelector('.app-header') as HTMLElement;
    openHeaderMenu(f);
    expect(header.querySelector('.header-menu-popover')).toBeTruthy();
    (header.querySelector('#project-select-trigger') as HTMLButtonElement).click();
    f.detectChanges();
    expect(header.querySelector('.project-select-list')).toBeTruthy();
  });

  it('keeps the app header sticky above content but below dialogs', () => {
    const { f } = setup();
    const header = f.nativeElement.querySelector('.app-header') as HTMLElement;
    expect(header).toBeTruthy();
    const style = getComputedStyle(header);
    expect(style.position).toBe('sticky');
    expect(style.top).toBe('0px');
    expect(style.zIndex).toBe('5');
  });

  it('offers open_projects in the header menu with label プロジェクト', () => {
    const { f } = setup();
    openHeaderMenu(f);
    const btn = headerMenuItem(f, 'open_projects');
    expect(btn).toBeTruthy();
    expect(btn?.textContent?.trim()).toBe('プロジェクト');
    expect(headerMenuItem(f, 'project_add')).toBeNull();
    expect(headerMenuItem(f, 'project_rename')).toBeNull();
    expect(headerMenuItem(f, 'project_delete')).toBeNull();
  });

  it('navigates to /projects from the header menu', async () => {
    const { f } = setup({}, [{ path: 'projects', component: SpecStubPage }]);
    const router = TestBed.inject(Router);
    clickHeaderMenuItem(f, 'open_projects');
    await f.whenStable();
    expect(router.url).toBe('/projects');
  });

  it('lists every nav link in the sidebar and shows empty favorites', () => {
    const { f } = setup();
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    expect(sidebar).toBeTruthy();
    const links = [...sidebar.querySelectorAll('.app-nav a')].map((a) => ({
      href: a.getAttribute('href'),
      text: a.querySelector('.nav-label')?.textContent?.trim() ?? a.textContent?.trim(),
    }));
    expect(links).toEqual([
      { href: '/', text: 'ボード' },
      { href: '/backlog', text: 'バックログ' },
      { href: '/sprints', text: 'スプリント' },
      { href: '/roadmap', text: 'ロードマップ' },
      { href: '/archive', text: 'アーカイブ' },
      { href: '/coverage', text: 'カバレッジ' },
      { href: '/perf', text: '計測' },
      { href: '/code-lines', text: 'コード行数' },
      { href: '/recurring', text: '繰り返し' },
    ]);
    expect(f.nativeElement.querySelector('header .app-nav')).toBeNull();
    expect(sidebar.querySelector('.sidebar-empty')?.textContent?.trim()).toBe('なし');
  });

  it('no longer offers archive and recurring in the hamburger menu or its settings', () => {
    const { f } = setup();
    openHeaderMenu(f);
    expect(headerMenuItem(f, 'open_projects')).toBeTruthy(); // the menu did open
    expect(headerMenuItem(f, 'open_archive')).toBeNull();
    expect(headerMenuItem(f, 'open_recurring')).toBeNull();
    const text =
      (f.nativeElement.querySelector('.header-menu-popover') as HTMLElement).textContent ?? '';
    expect(text).not.toContain('アーカイブ');
    expect(text).not.toContain('繰り返し');
    const settings = [
      ...f.nativeElement.querySelectorAll('.header-menu-popover [role="menuitem"]'),
    ].find((b) => b.textContent?.trim() === 'メニュー設定') as HTMLButtonElement;
    expect(settings).toBeTruthy();
    settings.click();
    f.detectChanges();
    const labels = [...f.nativeElement.querySelectorAll('.header-menu-settings-list label')].map(
      (l) => l.textContent?.trim(),
    );
    expect(labels).toContain('プロジェクト'); // the settings list did open
    expect(labels).not.toContain('アーカイブ');
    expect(labels).not.toContain('繰り返し');
  });

  it('goes to archive and recurring from the sidebar and marks only that link as the current page', async () => {
    const { f } = setup({}, [
      { path: '', component: SpecStubPage },
      { path: 'archive', component: SpecStubPage },
      { path: 'coverage', component: SpecStubPage },
      { path: 'perf', component: SpecStubPage },
      { path: 'code-lines', component: SpecStubPage },
      { path: 'recurring', component: SpecStubPage },
    ]);
    const router = TestBed.inject(Router);
    const current = () =>
      [...f.nativeElement.querySelectorAll('.app-nav a[aria-current="page"]')].map((a) =>
        a.getAttribute('href'),
      );
    for (const path of ['/archive', '/coverage', '/perf', '/code-lines', '/recurring']) {
      await router.navigateByUrl('/');
      f.detectChanges();
      expect(current()).toEqual(['/']);
      (f.nativeElement.querySelector(`.app-nav a[href="${path}"]`) as HTMLAnchorElement).click();
      await f.whenStable();
      f.detectChanges();
      expect(router.url).toBe(path);
      expect(current()).toEqual([path]);
      expect(f.nativeElement.querySelectorAll('.app-nav a.active').length).toBe(1);
    }
  });

  it('lists favorite items with untitled fallback and reloads after switch', () => {
    const { f, api, session } = setup({
      board: vi.fn(() =>
        of({
          columns: [],
          items: [
            {
              id: 1,
              number: 7,
              title: '  ',
              projectId: 1,
              favorite: true,
              columnId: 1,
              description: '',
              position: 0,
              backlogPosition: 0,
              offsetY: 0,
              prUrls: [],
              relatedItems: [],
              assignee: '',
              closeReason: '',
              solution: '',
              dueAt: null,
              createdAt: '',
              updatedAt: '',
            },
          ],
          settings: { cardLayout: 'pack', activeProjectId: 1 },
        }),
      ),
    });
    f.detectChanges();
    const favLink = f.nativeElement.querySelector(
      '.sidebar-favorite-list a',
    ) as HTMLAnchorElement | null;
    expect(favLink?.textContent?.trim()).toBe('（無題）');
    expect(favLink?.getAttribute('href')).toContain('/items/7');
    const favorites = TestBed.inject(FavoritesSession);
    const loadSpy = vi.spyOn(favorites, 'loadForActiveProject');
    session.switchTo(2).subscribe();
    f.detectChanges();
    expect(session.activeId()).toBe(2);
    expect(loadSpy).toHaveBeenCalled();
    expect(api.board).toHaveBeenCalled();
  });
});

describe('App sidebar width resize', () => {
  beforeEach(() => {
    localStorage.removeItem(SIDEBAR_COLLAPSED_KEY);
    localStorage.removeItem(SIDEBAR_WIDTH_PX_KEY);
    document.documentElement.style.removeProperty(SIDEBAR_WIDTH_CSS_VAR);
  });

  afterEach(() => {
    localStorage.removeItem(SIDEBAR_COLLAPSED_KEY);
    localStorage.removeItem(SIDEBAR_WIDTH_PX_KEY);
    document.documentElement.style.removeProperty(SIDEBAR_WIDTH_CSS_VAR);
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('shows a right-edge resize handle when expanded', () => {
    const { f } = setupApp();
    const handle = f.nativeElement.querySelector('.app-sidebar-resize-handle') as HTMLElement;
    expect(handle).toBeTruthy();
    expect(handle.getAttribute('aria-label')).toBe('サイドバーの幅を変更');
  });

  it('hides the resize handle when collapsed', () => {
    const { f } = setupApp();
    const toggle = f.nativeElement.querySelector('.sidebar-toggle') as HTMLButtonElement;
    toggle.click();
    f.detectChanges();
    expect(f.nativeElement.querySelector('.app-sidebar-resize-handle')).toBeNull();
  });

  it('updates the sidebar CSS variable while dragging and persists on pointer up', () => {
    const { f } = setupApp();
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    const handle = f.nativeElement.querySelector('.app-sidebar-resize-handle') as HTMLElement;
    vi.spyOn(sidebar, 'getBoundingClientRect').mockReturnValue({
      width: 220,
      height: 800,
      top: 0,
      left: 0,
      right: 220,
      bottom: 800,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    handle.setPointerCapture = vi.fn();
    handle.releasePointerCapture = vi.fn();
    handle.hasPointerCapture = vi.fn(() => true);
    handle.dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, clientX: 220, pointerId: 1 }),
    );
    handle.dispatchEvent(
      new PointerEvent('pointermove', { bubbles: true, clientX: 300, pointerId: 1 }),
    );
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR).trim()).toBe(
      '300px',
    );
    handle.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, pointerId: 1 }));
    expect(localStorage.getItem(SIDEBAR_WIDTH_PX_KEY)).toBe('300');
  });

  it('does not persist width when pointer up without a drag', () => {
    localStorage.removeItem(SIDEBAR_WIDTH_PX_KEY);
    const { f } = setupApp();
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    const handle = f.nativeElement.querySelector('.app-sidebar-resize-handle') as HTMLElement;
    vi.spyOn(sidebar, 'getBoundingClientRect').mockReturnValue({
      width: 220,
      height: 800,
      top: 0,
      left: 0,
      right: 220,
      bottom: 800,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    handle.setPointerCapture = vi.fn();
    handle.releasePointerCapture = vi.fn();
    handle.hasPointerCapture = vi.fn(() => true);
    handle.dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, clientX: 220, pointerId: 7 }),
    );
    handle.dispatchEvent(
      new PointerEvent('pointermove', { bubbles: true, clientX: 220, pointerId: 7 }),
    );
    handle.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, pointerId: 7 }));
    expect(localStorage.getItem(SIDEBAR_WIDTH_PX_KEY)).toBeNull();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('');
  });

  it('cancels an in-progress resize when moving to the AI chat page (#374)', async () => {
    const { f } = setupApp({}, [...chromeToggleRoutes, { path: 'ai-chat', component: SpecStubPage }]);
    const handle = f.nativeElement.querySelector('.app-sidebar-resize-handle') as HTMLElement;
    handle.setPointerCapture = vi.fn();
    handle.releasePointerCapture = vi.fn();
    handle.hasPointerCapture = vi.fn(() => true);
    handle.dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, clientX: 220, pointerId: 4 }),
    );
    await TestBed.inject(Router).navigateByUrl('/ai-chat');
    f.detectChanges();
    expect(f.componentInstance['sidebarResizePointerId']).toBeNull();
  });

  it('reads the browser URL for login and ?project= before the first navigation (#374)', () => {
    const at = (url: string) => setupApp({}, [], () => TestBed.inject(Location).go(url));
    for (const url of ['/login', '/signup?returnUrl=%2Fbacklog']) {
      expect(at(url).f.nativeElement.querySelector('.app-header')).toBeNull();
      TestBed.resetTestingModule();
    }
    expect(at('/?project=2').session.activeId()).toBe(2);
  });

  it('cancels an in-progress resize when the sidebar collapses', () => {
    const { f } = setupApp();
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    const handle = f.nativeElement.querySelector('.app-sidebar-resize-handle') as HTMLElement;
    vi.spyOn(sidebar, 'getBoundingClientRect').mockReturnValue({
      width: 220,
      height: 800,
      top: 0,
      left: 0,
      right: 220,
      bottom: 800,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    handle.setPointerCapture = vi.fn();
    handle.releasePointerCapture = vi.fn();
    handle.hasPointerCapture = vi.fn(() => true);
    handle.dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, clientX: 220, pointerId: 4 }),
    );
    handle.dispatchEvent(
      new PointerEvent('pointermove', { bubbles: true, clientX: 300, pointerId: 4 }),
    );
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR).trim()).toBe(
      '300px',
    );
    const toggle = f.nativeElement.querySelector('.sidebar-toggle') as HTMLButtonElement;
    toggle.click();
    f.detectChanges();
    expect(f.componentInstance['sidebarResizePointerId']).toBeNull();
    expect(localStorage.getItem(SIDEBAR_WIDTH_PX_KEY)).toBeNull();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('');
    expect(f.nativeElement.querySelector('.app-sidebar-resize-handle')).toBeNull();
  });

  it('ignores pointerup from a different pointerId', () => {
    const { f } = setupApp();
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    const handle = f.nativeElement.querySelector('.app-sidebar-resize-handle') as HTMLElement;
    vi.spyOn(sidebar, 'getBoundingClientRect').mockReturnValue({
      width: 220,
      height: 800,
      top: 0,
      left: 0,
      right: 220,
      bottom: 800,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    handle.setPointerCapture = vi.fn();
    handle.releasePointerCapture = vi.fn();
    handle.hasPointerCapture = vi.fn(() => true);
    handle.dispatchEvent(
      new PointerEvent('pointerdown', { bubbles: true, clientX: 220, pointerId: 1 }),
    );
    handle.dispatchEvent(
      new PointerEvent('pointermove', { bubbles: true, clientX: 310, pointerId: 1 }),
    );
    handle.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, pointerId: 99 }));
    expect(f.componentInstance['sidebarResizePointerId']).toBe(1);
    expect(localStorage.getItem(SIDEBAR_WIDTH_PX_KEY)).toBeNull();
    handle.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, pointerId: 1 }));
    expect(localStorage.getItem(SIDEBAR_WIDTH_PX_KEY)).toBe('310');
  });

  it('applies saved sidebar width on construct and leaves fallback when unset', () => {
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('');
    setupApp();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('');
    TestBed.resetTestingModule();
    localStorage.setItem(SIDEBAR_WIDTH_PX_KEY, '340');
    setupApp();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR).trim()).toBe(
      '340px',
    );
  });
});

describe('App sidebar collapse', () => {
  beforeEach(() => {
    localStorage.removeItem(SIDEBAR_COLLAPSED_KEY);
    localStorage.removeItem(SIDEBAR_WIDTH_PX_KEY);
    document.documentElement.style.removeProperty(SIDEBAR_WIDTH_CSS_VAR);
  });

  afterEach(() => {
    localStorage.removeItem(SIDEBAR_COLLAPSED_KEY);
    localStorage.removeItem(SIDEBAR_WIDTH_PX_KEY);
    document.documentElement.style.removeProperty(SIDEBAR_WIDTH_CSS_VAR);
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(extra: Record<string, unknown> = {}, routerRoutes: Routes = []) {
    return setupApp(extra, routerRoutes);
  }

  it('toggles the sidebar between expanded and rail', () => {
    const { f } = setup();
    const sidebar = () => f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    const toggle = () =>
      f.nativeElement.querySelector('.sidebar-toggle') as HTMLButtonElement;
    expect(sidebar().classList.contains('is-collapsed')).toBe(false);
    expect(sidebar().querySelector('.sidebar-favorites')).toBeTruthy();
    expect(toggle().getAttribute('aria-expanded')).toBe('true');
    expect(toggle().getAttribute('aria-label')).toBe('サイドバーを閉じる');

    toggle().focus();
    toggle().click();
    f.detectChanges();
    expect(sidebar().classList.contains('is-collapsed')).toBe(true);
    expect(sidebar().querySelector('.sidebar-favorites')).toBeNull();
    expect(toggle().getAttribute('aria-expanded')).toBe('false');
    expect(toggle().getAttribute('aria-label')).toBe('サイドバーを開く');
    expect(localStorage.getItem(SIDEBAR_COLLAPSED_KEY)).toBe('1');
    expect(document.activeElement).toBe(toggle());

    const navLinks = [...sidebar().querySelectorAll('.app-nav a')] as HTMLAnchorElement[];
    expect(navLinks.map((a) => a.getAttribute('aria-label'))).toEqual([
      'ボード',
      'バックログ',
      'スプリント',
      'ロードマップ',
      'アーカイブ',
      'カバレッジ',
      '計測',
      'コード行数',
      '繰り返し',
    ]);
    expect(navLinks.every((a) => a.querySelector('.nav-label') == null)).toBe(true);
    expect(navLinks.every((a) => (a.textContent ?? '').trim() === '')).toBe(true);

    toggle().click();
    f.detectChanges();
    expect(sidebar().classList.contains('is-collapsed')).toBe(false);
    expect(sidebar().querySelector('.sidebar-favorites')).toBeTruthy();
    expect(toggle().getAttribute('aria-label')).toBe('サイドバーを閉じる');
    expect(localStorage.getItem(SIDEBAR_COLLAPSED_KEY)).toBe('0');
    expect(document.activeElement).toBe(toggle());
  });

  it('restores rail state from localStorage on construct', () => {
    localStorage.setItem(SIDEBAR_COLLAPSED_KEY, '1');
    const { f } = setup();
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    expect(sidebar.classList.contains('is-collapsed')).toBe(true);
    expect(sidebar.querySelector('.sidebar-favorites')).toBeNull();
  });

  it('keeps collapsed UI when localStorage setItem throws', () => {
    const { f } = setup();
    const original = Storage.prototype.setItem;
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
      this: Storage,
      key: string,
      value: string,
    ) {
      if (key === SIDEBAR_COLLAPSED_KEY) {
        throw new DOMException('QuotaExceededError');
      }
      return original.call(this, key, value);
    });
    const toggle = f.nativeElement.querySelector('.sidebar-toggle') as HTMLButtonElement;
    toggle.click();
    f.detectChanges();
    expect(
      (f.nativeElement.querySelector('.app-sidebar') as HTMLElement).classList.contains(
        'is-collapsed',
      ),
    ).toBe(true);
    expect(f.nativeElement.querySelector('.sidebar-favorites')).toBeNull();
  });

  it('does not re-read collapsed state when chrome hides and returns', async () => {
    const { f } = setup({}, chromeToggleRoutes);
    const toggle = f.nativeElement.querySelector('.sidebar-toggle') as HTMLButtonElement;
    toggle.click();
    f.detectChanges();
    expect(f.componentInstance.collapsed()).toBe(true);
    // Poison storage: if showChrome toggles re-read, UI would expand again.
    localStorage.setItem(SIDEBAR_COLLAPSED_KEY, '0');

    const router = TestBed.inject(Router);
    await router.navigateByUrl('/login');
    f.detectChanges();
    expect(f.nativeElement.querySelector('.app-sidebar')).toBeNull();
    expect(f.componentInstance.collapsed()).toBe(true);

    await router.navigateByUrl('/');
    f.detectChanges();
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    expect(sidebar?.classList.contains('is-collapsed')).toBe(true);
    expect(f.componentInstance.collapsed()).toBe(true);
  });

  it('prevents Enter/Space key repeat from toggling', () => {
    const { f } = setup();
    const toggle = f.nativeElement.querySelector('.sidebar-toggle') as HTMLButtonElement;
    const enterRepeat = new KeyboardEvent('keydown', {
      key: 'Enter',
      repeat: true,
      bubbles: true,
      cancelable: true,
    });
    toggle.dispatchEvent(enterRepeat);
    expect(enterRepeat.defaultPrevented).toBe(true);
    expect(f.componentInstance.collapsed()).toBe(false);

    const spaceRepeat = new KeyboardEvent('keydown', {
      key: ' ',
      repeat: true,
      bubbles: true,
      cancelable: true,
    });
    toggle.dispatchEvent(spaceRepeat);
    expect(spaceRepeat.defaultPrevented).toBe(true);
    expect(f.componentInstance.collapsed()).toBe(false);

    const enterOnce = new KeyboardEvent('keydown', {
      key: 'Enter',
      repeat: false,
      bubbles: true,
      cancelable: true,
    });
    toggle.dispatchEvent(enterOnce);
    expect(enterOnce.defaultPrevented).toBe(false);
  });
});

const deepLinkRoutes: Routes = [
  { path: '', component: SpecStubPage },
  { path: 'backlog', component: SpecStubPage },
  { path: 'items/:number', component: SpecStubPage },
  { path: 'login', component: SpecStubPage },
];

async function setupAppAtUrl(url: string, extra: Record<string, unknown> = {}) {
  const api = {
    me: vi.fn(() =>
      of({ id: 1, loginName: 'admin', displayName: 'admin', role: 'admin', disabled: false }),
    ),
    listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
    listProjects: vi.fn(() => of({ projects })),
    board: vi.fn(() =>
      of({
        columns: [],
        items: [],
        settings: { cardLayout: 'pack', activeProjectId: 1 },
      }),
    ),
    patchBoardSettings: vi.fn((body: { activeProjectId: number }) =>
      of({ settings: { cardLayout: 'pack', activeProjectId: body.activeProjectId } }),
    ),
    createProject: vi.fn(() => of({ id: 3, name: '新規', position: 2 })),
    patchProject: vi.fn(() => of({ id: 1, name: '改名', position: 0 })),
    deleteProject: vi.fn(() => of(undefined)),
    headerMenu: vi.fn(() => of(headerMenuPrefs)),
    listUsers: vi.fn(() => of([])),
    ...extra,
  };
  TestBed.configureTestingModule({
    imports: [App],
    providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter(deepLinkRoutes), { provide: Api, useValue: api }],
  });
  const router = TestBed.inject(Router);
  await router.navigateByUrl(url);
  const f = TestBed.createComponent(App);
  f.detectChanges();
  return { f, api, session: TestBed.inject(ProjectSession), router };
}

describe('App project name deep link', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    urlProjects.set([]);
  });

  it('waits for the guard that resolves the name before reading the deep link', async () => {
    const guardList = new Subject<{ projects: typeof projects }>();
    const guardApi = { listProjects: () => guardList } as unknown as Api;
    const target = projects.find((p) => p.id === 2)!;
    const url = `/?project=${encodeURIComponent(target.name)}`;
    const api = {
      me: vi.fn(() => of({ id: 1, loginName: 'a', displayName: 'a', role: 'admin', disabled: false })),
      listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
      listProjects: vi.fn(() => of({ projects })),
      board: vi.fn(() => of({ columns: [], items: [], settings: { cardLayout: 'pack', activeProjectId: 1 } })),
      headerMenu: vi.fn(() => of(headerMenuPrefs)),
      listUsers: vi.fn(() => of([])),
    };
    TestBed.configureTestingModule({
      imports: [App],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          {
            path: '',
            component: SpecStubPage,
            canActivate: [(_r, state) => resolveProjectUrl(state.url, guardApi, inject(Router))],
          },
        ]),
        { provide: UrlSerializer, useClass: ProjectUrlSerializer },
        { provide: Api, useValue: api },
      ],
    });
    const router = TestBed.inject(Router);
    TestBed.inject(Location).go(url);
    const navigation = router.navigateByUrl(url);
    const f = TestBed.createComponent(App);
    f.detectChanges();
    const session = TestBed.inject(ProjectSession);
    expect(session.error()).toBe('');
    await vi.waitFor(() => expect(guardList.observed).toBe(true));
    guardList.next({ projects });
    guardList.complete();
    await navigation;
    await f.whenStable();
    f.detectChanges();
    expect(session.error()).toBe('');
    expect(session.activeId()).toBe(2);
  });
});

describe('App project URL deep link', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('views the project from /?project= without patching activeProjectId', async () => {
    const { api, session } = await setupAppAtUrl('/?project=2');
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(session.activeId()).toBe(2);
    expect(session.ephemeralActiveView()).toBe(true);
  });

  it('does not switch when URL project matches activeId', async () => {
    const { api, session } = await setupAppAtUrl('/?project=1');
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(session.activeId()).toBe(1);
  });

  it('shows fixed error and keeps activeId for unknown project', async () => {
    const { api, session } = await setupAppAtUrl('/?project=999');
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(session.activeId()).toBe(1);
    expect(session.error()).toBe(PROJECT_QUERY_NOT_FOUND);
  });

  it('shows fixed error and keeps activeId for invalid project', async () => {
    const { api, session } = await setupAppAtUrl('/?project=abc');
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(session.activeId()).toBe(1);
    expect(session.error()).toBe(PROJECT_QUERY_NOT_FOUND);
  });

  it('does nothing when project query is absent', async () => {
    const { api, session } = await setupAppAtUrl('/');
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(session.error()).toBe('');
  });

  it('does not apply deep link on /items/:n', async () => {
    const { api, session } = await setupAppAtUrl('/items/1?project=2');
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(session.activeId()).toBe(1);
  });

  it('does not apply deep link on /backlog', async () => {
    const { api, session } = await setupAppAtUrl('/backlog?project=2');
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(session.activeId()).toBe(1);
  });

  it('applies deep link after login navigates from /login to /?project=', async () => {
    const pendingProjects = new Subject<{ projects: typeof projects }>();
    const pendingBoard = new Subject<{
      columns: [];
      items: [];
      settings: { cardLayout: 'pack'; activeProjectId: number };
    }>();
    const api = {
      me: vi.fn(() =>
        of({ id: 1, loginName: 'admin', displayName: 'admin', role: 'admin', disabled: false }),
      ),
      listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
      listProjects: vi.fn(() => pendingProjects.asObservable()),
      board: vi.fn(() => pendingBoard.asObservable()),
      patchBoardSettings: vi.fn((body: { activeProjectId: number }) =>
        of({ settings: { cardLayout: 'pack', activeProjectId: body.activeProjectId } }),
      ),
      createProject: vi.fn(() => of({ id: 3, name: '新規', position: 2 })),
      patchProject: vi.fn(() => of({ id: 1, name: '改名', position: 0 })),
      deleteProject: vi.fn(() => of(undefined)),
      headerMenu: vi.fn(() => of(headerMenuPrefs)),
      listUsers: vi.fn(() => of([])),
    };
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter(deepLinkRoutes), { provide: Api, useValue: api }],
    });
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/login');
    const f = TestBed.createComponent(App);
    f.detectChanges();
    pendingProjects.next({ projects });
    pendingBoard.next({
      columns: [],
      items: [],
      settings: { cardLayout: 'pack', activeProjectId: 1 },
    });
    pendingProjects.complete();
    pendingBoard.complete();
    f.detectChanges();
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    await router.navigateByUrl('/?project=2');
    f.detectChanges();
    await f.whenStable();
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
    expect(TestBed.inject(ProjectSession).activeId()).toBe(2);
    expect(TestBed.inject(ProjectSession).ephemeralActiveView()).toBe(true);
  });

  it('applies deep link only once after bootstrap', async () => {
    const pendingProjects = new Subject<{ projects: typeof projects }>();
    const pendingBoard = new Subject<{
      columns: [];
      items: [];
      settings: { cardLayout: 'pack'; activeProjectId: number };
    }>();
    const api = {
      me: vi.fn(() =>
        of({ id: 1, loginName: 'admin', displayName: 'admin', role: 'admin', disabled: false }),
      ),
      listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
      listProjects: vi.fn(() => pendingProjects.asObservable()),
      board: vi.fn(() => pendingBoard.asObservable()),
      patchBoardSettings: vi.fn((body: { activeProjectId: number }) =>
        of({ settings: { cardLayout: 'pack', activeProjectId: body.activeProjectId } }),
      ),
      createProject: vi.fn(() => of({ id: 3, name: '新規', position: 2 })),
      patchProject: vi.fn(() => of({ id: 1, name: '改名', position: 0 })),
      deleteProject: vi.fn(() => of(undefined)),
      headerMenu: vi.fn(() => of(headerMenuPrefs)),
      listUsers: vi.fn(() => of([])),
    };
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter(deepLinkRoutes), { provide: Api, useValue: api }],
    });
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/?project=2');
    const f = TestBed.createComponent(App);
    f.detectChanges();
    const session = TestBed.inject(ProjectSession);
    const viewSpy = vi.spyOn(session, 'viewFromDeepLink');
    expect(session.bootstrapped()).toBe(false);
    expect(viewSpy).not.toHaveBeenCalled();
    pendingProjects.next({ projects });
    pendingBoard.next({
      columns: [],
      items: [],
      settings: { cardLayout: 'pack', activeProjectId: 1 },
    });
    pendingProjects.complete();
    pendingBoard.complete();
    f.detectChanges();
    expect(viewSpy).toHaveBeenCalledTimes(1);
    expect(viewSpy).toHaveBeenCalledWith(2);
    session.bootstrapped.set(false);
    session.bootstrapped.set(true);
    f.detectChanges();
    expect(viewSpy).toHaveBeenCalledTimes(1);
  });
});

describe('App recent pages', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    localStorage.removeItem('scrumboard:recent-pages:1');
    localStorage.removeItem(SIDEBAR_COLLAPSED_KEY);
  });

  function mount() {
    const { f, session } = setupApp({}, [
      ...chromeToggleRoutes,
      { path: 'settings', component: SpecStubPage },
      { path: 'items/:number', component: SpecStubPage },
    ]);
    const sidebar = f.nativeElement.querySelector('.app-sidebar') as HTMLElement;
    const open = (target: Element = sidebar) => {
      const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true });
      target.dispatchEvent(event);
      f.detectChanges();
      return event.defaultPrevented;
    };
    const action = () => sidebar.querySelector<HTMLButtonElement>('.sidebar-history-action');
    const links = () => [...sidebar.querySelectorAll('.sidebar-recent a')].map((a) => a.getAttribute('href'));
    return { f, session, sidebar, open, action, links, router: TestBed.inject(Router) };
  }

  it('lists completed navigations under favorites in the active project only', async () => {
    const { f, session, sidebar, links, router } = mount();
    expect(links()).toEqual([]);
    await router.navigateByUrl('/items/3?project=1&scrollHistory=1');
    f.detectChanges();
    await router.navigateByUrl('/settings');
    f.detectChanges();
    expect(sidebar.querySelector('.sidebar-favorites + .sidebar-recent')).toBeTruthy();
    expect(links()).toEqual(['/settings?project=1', '/items/3?project=1']);
    session.switching.set(true);
    f.detectChanges();
    expect(links()).toEqual([]);
    session.activeId.set(2);
    session.switching.set(false);
    f.detectChanges();
    expect(links()).toEqual([]);
    f.componentInstance.toggleSidebar();
    f.detectChanges();
    expect(sidebar.querySelector('.sidebar-recent')).toBeNull();
  });

  it('toggles history even when hidden and preserves native link actions', () => {
    const { f, sidebar, open, action } = mount();
    expect(open(sidebar.querySelector('a')!)).toBe(false);
    expect(action()).toBeNull();
    expect(open(sidebar.querySelector('#favorites-heading')!)).toBe(true);
    action()!.click();
    f.detectChanges();
    expect(sidebar.querySelector('.sidebar-recent')).toBeNull();
    expect(action()).toBeNull();
    open();
    action()!.click();
    f.detectChanges();
    expect(sidebar.querySelector('.sidebar-recent')).toBeTruthy();
  });

  it('closes on Escape, outside click and navigation', async () => {
    const { f, sidebar, open, action, router } = mount();
    const toggle = sidebar.querySelector<HTMLButtonElement>('.sidebar-toggle')!;
    toggle.focus();
    open(toggle);
    expect(document.activeElement).toBe(action());
    action()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    f.detectChanges();
    expect(action()).toBeNull();
    expect(document.activeElement).toBe(toggle);
    open();
    document.body.click();
    f.detectChanges();
    expect(action()).toBeNull();
    open();
    await router.navigateByUrl('/settings');
    f.detectChanges();
    expect(action()).toBeNull();
  });
});
