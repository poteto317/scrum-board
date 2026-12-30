import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, Routes } from '@angular/router';
import { firstValueFrom, of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Column, Item } from './models';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';
import { ProjectSwitcher } from './project-switcher';
import { componentCss } from './test/component-css';
import { itemFixture } from './test/item-fixture';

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

function projectTrigger(f: { nativeElement: HTMLElement }): HTMLButtonElement {
  return f.nativeElement.querySelector('#project-select-trigger') as HTMLButtonElement;
}

function openProjectMenu(f: { detectChanges: () => void; nativeElement: HTMLElement }) {
  projectTrigger(f).click();
  f.detectChanges();
}

function projectOptionLabels(f: { nativeElement: HTMLElement }): string[] {
  return Array.from(
    f.nativeElement.querySelectorAll('#project-select-list [role="option"] .project-option-name'),
  ).map((el) => (el.textContent ?? '').trim());
}

function selectProjectOption(
  f: { detectChanges: () => void; nativeElement: HTMLElement },
  id: number,
) {
  openProjectMenu(f);
  (f.nativeElement.querySelector(`#project-option-${id}`) as HTMLElement | null)?.click();
  f.detectChanges();
}

function setupSwitcher(extra: Record<string, unknown> = {}, routerRoutes: Routes = []) {
  const api = {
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
    ...extra,
  };
  TestBed.configureTestingModule({
    imports: [ProjectSwitcher],
    providers: [provideRouter(routerRoutes), { provide: Api, useValue: api }],
  });
  const session = TestBed.inject(ProjectSession);
  session.load();
  const f = TestBed.createComponent(ProjectSwitcher);
  f.detectChanges();
  return { f, api, session };
}

describe('ProjectSwitcher', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  const statusColumns: Column[] = [
    { id: 1, name: 'Todo', position: 0 },
    { id: 2, name: 'Doing', position: 1 },
    { id: 9, name: 'Review', position: 2 },
  ];

  function cacheItem(id: number, projectId: number, columnId: number): Item {
    return itemFixture({ id, projectId, columnId, title: `t${id}`, position: 0 });
  }

  function setup(extra: Record<string, unknown> = {}, routerRoutes: Routes = []) {
    return setupSwitcher(extra, routerRoutes);
  }

  it('loads projects into the header select', () => {
    const { f, session } = setup();
    const trigger = projectTrigger(f);
    expect(session.activeId()).toBe(1);
    expect(session.bootstrapped()).toBe(true);
    expect(trigger.textContent?.trim()).toBe('メイン');
    openProjectMenu(f);
    expect(projectOptionLabels(f)).toEqual(['メイン', '次']);
    expect(f.nativeElement.querySelector('.workspace-name')).toBeNull();
  });

  it('shows a loading select until project session is bootstrapped', () => {
    const pendingProjects = new Subject<{ projects: typeof projects }>();
    const pendingBoard = new Subject<{
      columns: [];
      items: [];
      settings: { cardLayout: 'pack'; activeProjectId: number };
    }>();
    const { f, session } = setup({
      listProjects: () => pendingProjects.asObservable(),
      board: () => pendingBoard.asObservable(),
    });
    expect(session.bootstrapped()).toBe(false);
    const loading = projectTrigger(f);
    expect(loading.disabled).toBe(true);
    expect(loading.textContent?.trim()).toBe('…');
    pendingProjects.next({ projects });
    pendingBoard.next({
      columns: [],
      items: [],
      settings: { cardLayout: 'pack', activeProjectId: 2 },
    });
    pendingProjects.complete();
    pendingBoard.complete();
    f.detectChanges();
    expect(session.bootstrapped()).toBe(true);
    expect(session.activeId()).toBe(2);
    const trigger = projectTrigger(f);
    expect(trigger.disabled).toBe(false);
    expect(trigger.textContent?.trim()).toBe('次');
    openProjectMenu(f);
    expect(projectOptionLabels(f)).toEqual(['次', 'メイン']);
  });

  it('does not prefetch while switching or mutating', () => {
    const { f, api, session } = setup();
    const trigger = projectTrigger(f);
    api.board.mockClear();
    session.switching.set(true);
    trigger.dispatchEvent(new Event('focus'));
    trigger.dispatchEvent(new Event('pointerdown'));
    expect(api.board).not.toHaveBeenCalled();
    session.switching.set(false);
    session.mutating.set(true);
    trigger.dispatchEvent(new Event('focus'));
    trigger.dispatchEvent(new Event('pointerdown'));
    expect(api.board).not.toHaveBeenCalled();
  });

  it('disables the project trigger while mutating', () => {
    const { f, session } = setup();
    const trigger = projectTrigger(f);
    expect(trigger.disabled).toBe(false);
    session.mutating.set(true);
    f.detectChanges();
    expect(trigger.disabled).toBe(true);
  });

  it('updates the select after a successful switch when no board is mounted', async () => {
    const { f, api, session } = setup(undefined, chromeToggleRoutes);
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/');
    f.detectChanges();
    selectProjectOption(f, 2);
    expect(api.patchBoardSettings).toHaveBeenCalledWith({ activeProjectId: 2 });
    expect(session.activeId()).toBe(2);
    expect(session.switching()).toBe(false);
    expect(projectTrigger(f).textContent?.trim()).toBe('次');
    await f.whenStable();
    expect(router.url).toContain('project=2');
  });

  it.each(['items/:number', 'items/:number/solution'])(
    'opens the new board only after switching from %s (#448)',
    async (path) => {
      const pending = new Subject<{ settings: { activeProjectId: number } }>();
      const { f } = setup({ patchBoardSettings: () => pending }, [
        { path, component: SpecStubPage },
        ...chromeToggleRoutes,
      ]);
      const router = TestBed.inject(Router);
      const url = '/' + path.replace(':number', '448') + '?project=1&from=trash#note';
      await router.navigateByUrl(url);
      selectProjectOption(f, 2);
      expect(router.url).toBe(url);
      pending.next({ settings: { activeProjectId: 2 } });
      pending.complete();
      await f.whenStable();
      expect(router.url).toBe('/?project=2');
    },
  );

  it('restores the previous project if the item refuses to close', async () => {
    const { f, session, api } = setup({}, [
      { path: 'items/:number', component: SpecStubPage, canDeactivate: [() => false] },
      ...chromeToggleRoutes,
    ]);
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/items/448?project=1');
    selectProjectOption(f, 2);
    await f.whenStable();
    expect(router.url).toBe('/items/448?project=1');
    expect(session.activeId()).toBe(1);
    expect(api.patchBoardSettings).toHaveBeenLastCalledWith({ activeProjectId: 1 });
  });

  it('does not undo the switch when another navigation supersedes the board', async () => {
    const leaving = new Subject<void>();
    const { f, session, api } = setup({}, [
      {
        path: 'items/:number',
        component: SpecStubPage,
        canDeactivate: [(_component, _route, _state, next) => {
          if (next.url === '/archive') return true;
          leaving.next();
          return new Subject<boolean>();
        }],
      },
      { path: 'archive', component: SpecStubPage },
      ...chromeToggleRoutes,
    ]);
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/items/448?project=1');
    selectProjectOption(f, 2);
    await firstValueFrom(leaving);
    await router.navigateByUrl('/archive');
    expect(session.activeId()).toBe(2);
    expect(api.patchBoardSettings).toHaveBeenCalledTimes(1);
  });

  it('keeps the item when only persisting the current project', async () => {
    const { f, session, api } = setup({}, [{ path: 'items/:number', component: SpecStubPage }]);
    const router = TestBed.inject(Router);
    const url = '/items/448?project=1#note';
    await router.navigateByUrl(url);
    session.viewFromDeepLink(1);
    selectProjectOption(f, 1);
    await f.whenStable();
    expect(api.patchBoardSettings).toHaveBeenCalledWith({ activeProjectId: 1 });
    expect(router.url).toBe(url);
  });

  it('preserves the path, filters and fragment outside item pages', async () => {
    const { f } = setup({}, [{ path: 'archive', component: SpecStubPage }]);
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/archive?project=1&q=test#note');
    selectProjectOption(f, 2);
    await f.whenStable();
    expect(router.url).toBe('/archive?project=2&q=test#note');
  });

  it('does not update the URL when header switch fails', async () => {
    const { f } = setup(
      {
        patchBoardSettings: () => throwError(() => ({ error: { message: '切替失敗' } })),
      },
      chromeToggleRoutes,
    );
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/');
    const navigateSpy = vi.spyOn(router, 'navigateByUrl');
    selectProjectOption(f, 2);
    expect(navigateSpy).not.toHaveBeenCalled();
    expect(router.url).toBe('/');
  });

  it('refreshes other projects on select focus and pointerdown even when warm', () => {
    const { f, api, session } = setup();
    session.activeId.set(1);
    TestBed.inject(ProjectBoardCache).putBoard(2, [cacheItem(10, 2, 2)], statusColumns);
    const trigger = projectTrigger(f);
    api.board.mockClear();
    trigger.dispatchEvent(new Event('focus'));
    expect(api.board).toHaveBeenCalledWith(2);
    expect(api.board.mock.calls.every((c: unknown[]) => c[0] === 2)).toBe(true);
    api.board.mockClear();
    trigger.dispatchEvent(new Event('pointerdown'));
    expect(api.board).toHaveBeenCalledWith(2);
  });

  it('refreshes other projects when the project menu opens via click', () => {
    const { f, api, session } = setup();
    session.activeId.set(1);
    api.board.mockClear();
    openProjectMenu(f);
    expect(api.board).toHaveBeenCalledWith(2);
    expect(api.board.mock.calls.every((c: unknown[]) => c[0] === 2)).toBe(true);
  });

  it('refreshes other projects when the menu opens via Enter without pointerdown', () => {
    const { f, api, session } = setup();
    session.activeId.set(1);
    const trigger = projectTrigger(f);
    api.board.mockClear();
    trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeTruthy();
    expect(api.board).toHaveBeenCalledWith(2);
    expect(api.board.mock.calls.every((c: unknown[]) => c[0] === 2)).toBe(true);
  });

  it('does not refresh while switching', () => {
    const { f, api, session } = setup();
    session.switching.set(true);
    const trigger = projectTrigger(f);
    api.board.mockClear();
    trigger.dispatchEvent(new Event('focus'));
    trigger.dispatchEvent(new Event('pointerdown'));
    expect(api.board).not.toHaveBeenCalled();
  });

  it('restores the previous project when the switch PATCH fails', () => {
    const { f, session } = setup({
      patchBoardSettings: () => throwError(() => ({ error: { message: '切替失敗' } })),
    });
    selectProjectOption(f, 2);
    expect(session.activeId()).toBe(1);
    expect(session.switching()).toBe(false);
    expect(projectTrigger(f).textContent?.trim()).toBe('メイン');
    expect(f.nativeElement.querySelector('.project-error')?.textContent).toContain('切替失敗');
  });

  it('shows ProjectSession.error as an alert only while it is set', () => {
    const { f, session } = setup();
    const alert = () => f.nativeElement.querySelector('.project-error[role="alert"]');
    expect(alert()).toBeNull();
    session.error.set('プロジェクトが見つかりません');
    f.detectChanges();
    expect(alert()?.textContent).toContain('プロジェクトが見つかりません');
    session.error.set('');
    f.detectChanges();
    expect(alert()).toBeNull();
  });

  it('lists the active project first even when it is last by position', () => {
    const { f, session } = setup({
      listProjects: () =>
        of({
          projects: [
            { id: 1, name: 'メイン', position: 0 },
            { id: 2, name: '次', position: 1 },
            { id: 3, name: '三', position: 2 },
          ],
        }),
      board: () =>
        of({
          columns: [],
          items: [],
          settings: { cardLayout: 'pack', activeProjectId: 3 },
        }),
    });
    expect(session.activeId()).toBe(3);
    openProjectMenu(f);
    expect(projectOptionLabels(f)).toEqual(['三', 'メイン', '次']);
  });

  it('opens the list below the trigger', () => {
    const { f } = setup();
    openProjectMenu(f);
    const panel = f.nativeElement.querySelector('.project-dropdown') as HTMLElement;
    expect(panel.querySelector('#project-select-list')).toBeTruthy();
    expect(getComputedStyle(panel).top).toBe('100%');
    expect(getComputedStyle(panel).position).toBe('absolute');
    expect(getComputedStyle(panel).left).toBe('50%');
    expect(getComputedStyle(panel).right).toBe('auto');
    expect(getComputedStyle(panel).transform).toContain('translateX(-50%)');
  });

  it('keeps the last button in view as the header wraps or the viewport changes', () => {
    const { f } = setup({
      listProjects: () => of({
        projects: Array.from({ length: 12 }, (_, i) => ({ id: i + 1, name: String(i), position: i })),
      }),
    });
    openProjectMenu(f);
    const panel = f.nativeElement.querySelector('.project-dropdown') as HTMLElement;
    expect(panel.querySelectorAll('[role="option"]')).toHaveLength(12);
    expect(panel.querySelector('.project-visibility-open')).toBeTruthy();
    const css = componentCss(panel);
    expect(css('.project-dropdown', 'max-height')).toContain('100dvh - var(--app-bar-height)');
    expect(css('.project-dropdown', 'max-height')).toContain('400px');
    expect(panel.style.maxHeight).toBe('');
    expect(css('.project-select-list', 'overflow-y')).toBe('auto');
  });

  describe('choosing the projects to list', () => {
    const three = [...projects, { id: 3, name: '三', position: 2 }];

    function setupHidden(hiddenProjectIds: number[], extra: Record<string, unknown> = {}) {
      const made = setup({
        listProjects: vi.fn(() => of({ projects: three, hiddenProjectIds })),
        setProjectHidden: vi.fn(() => of({})),
        ...extra,
      });
      document.body.appendChild(made.f.nativeElement);
      return made;
    }
    const openButton = (f: { nativeElement: HTMLElement }) =>
      f.nativeElement.querySelector<HTMLButtonElement>('.project-visibility-open');
    const panel = (f: { nativeElement: HTMLElement }) =>
      f.nativeElement.querySelector<HTMLElement>('#project-visibility-panel');
    function openPanel(f: { detectChanges: () => void; nativeElement: HTMLElement }) {
      openProjectMenu(f);
      openButton(f)!.click();
      f.detectChanges();
    }

    it('lists neither the hidden projects nor loads their boards', () => {
      const { f } = setupHidden([2]);
      const refresh = vi.spyOn(TestBed.inject(ProjectBoardCache), 'refreshOthers');
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン', '三']);
      expect(refresh.mock.lastCall?.[3]).toEqual([1, 3]);
    });

    it('lists the open project even when it is hidden, and the button when all are', () => {
      const { f } = setupHidden([1, 2, 3]);
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン']);
      expect(openButton(f)).toBeTruthy();
    });

    it('has no button with a single project', () => {
      const { f } = setupHidden([], { listProjects: vi.fn(() => of({ projects: [three[0]] })) });
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン']);
      expect(openButton(f)).toBeNull();
    });

    it('opens the panel in place of the list, and the list shows the choice', () => {
      const { f, api } = setupHidden([]);
      openPanel(f);
      expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
      expect(projectTrigger(f).getAttribute('aria-expanded')).toBe('true');
      expect(projectTrigger(f).getAttribute('aria-controls')).toBe('project-visibility-panel');
      const boxes = panel(f)!.querySelectorAll('input');
      expect(document.activeElement).toBe(boxes[0]);
      boxes[1].click();
      expect((api as unknown as { setProjectHidden: unknown }).setProjectHidden).toHaveBeenCalledWith(
        2,
        true,
      );
      projectTrigger(f).click();
      f.detectChanges();
      expect(panel(f)).toBeNull();
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['メイン', '三']);
    });

    it.each([
      ['the button', (f: { nativeElement: HTMLElement }) => panel(f)!.querySelector('button')!.click()],
      [
        'Escape',
        () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })),
      ],
    ])('closes with %s and goes back to the trigger', async (_name, close) => {
      const { f } = setupHidden([]);
      openPanel(f);
      close(f);
      f.detectChanges();
      await Promise.resolve();
      expect(panel(f)).toBeNull();
      expect(document.activeElement).toBe(projectTrigger(f));
    });

    it('stays open for a press inside, and closes for one outside', () => {
      const { f } = setupHidden([]);
      openPanel(f);
      panel(f)!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });

    it('closes the list when the focus leaves, not when it moves to the button', () => {
      const { f } = setupHidden([]);
      const outside = document.body.appendChild(document.createElement('button'));
      projectTrigger(f).focus();
      openProjectMenu(f);
      openButton(f)!.focus();
      f.detectChanges();
      expect(openButton(f)).toBeTruthy();
      outside.focus();
      f.detectChanges();
      expect(openButton(f)).toBeNull();
      outside.remove();
    });

    it('does not prefetch the backlog of a hidden project', async () => {
      const backlog = vi.fn(() => of({ items: [], columns: [] }));
      const { f } = setupHidden([2], { backlog });
      TestBed.inject(Router).resetConfig([{ path: 'backlog', component: SpecStubPage }]);
      await TestBed.inject(Router).navigateByUrl('/backlog');
      const prefetch = vi.spyOn(TestBed.inject(ProjectBoardCache), 'prefetchBacklog');
      openProjectMenu(f);
      expect(prefetch.mock.calls.map((call) => call[1])).toEqual([3]);
    });

    it('closes when no project is open, and does not come back by itself', () => {
      const { f, session } = setupHidden([]);
      openPanel(f);
      session.activeId.set(null);
      f.detectChanges();
      session.activeId.set(1);
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });

    it('closes when the focus leaves, not when it moves inside or nowhere', () => {
      const { f } = setupHidden([]);
      const outside = document.body.appendChild(document.createElement('button'));
      openPanel(f);
      panel(f)!.querySelector('button')!.focus();
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      panel(f)!.querySelector('button')!.blur();
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      panel(f)!.querySelector('button')!.focus();
      outside.focus();
      f.detectChanges();
      expect(panel(f)).toBeNull();
      expect(document.activeElement).toBe(outside);
      outside.remove();
    });

    it('keeps repository links out of the project visibility panel (#437)', () => {
      const projects = three.map((p) => ({ ...p, repositoryUrl: 'https://github.com/org/repo' }));
      const { f, session } = setupHidden([], {
        listProjects: vi.fn(() => of({ projects, hiddenProjectIds: [] })),
      });
      expect(session.activeProject()?.repositoryUrl).toBe('https://github.com/org/repo');
      openPanel(f);
      expect(panel(f)).toBeTruthy();
      expect(f.nativeElement.querySelector('a')).toBeNull();
    });

    it('does not switch projects with Enter on the trigger while the panel is open', () => {
      const { f, api } = setupHidden([]);
      openPanel(f);
      for (const key of ['ArrowDown', 'Enter', ' ']) {
        const event = new KeyboardEvent('keydown', { key, cancelable: true });
        projectTrigger(f).dispatchEvent(event);
        // The browser turns Enter and Space into the click that closes the panel.
        expect(event.defaultPrevented).toBe(false);
      }
      f.detectChanges();
      expect(panel(f)).toBeTruthy();
      expect(api.patchBoardSettings).not.toHaveBeenCalled();
    });

    it('closes when the page changes', async () => {
      const { f } = setupHidden([]);
      openPanel(f);
      await TestBed.inject(Router).navigateByUrl('/?project=2').catch(() => undefined);
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });

    it('closes when only one project is left, and does not come back by itself', () => {
      const { f, session } = setupHidden([]);
      openPanel(f);
      session.projects.set([three[0]]);
      f.detectChanges();
      expect(panel(f)).toBeNull();
      session.projects.set(three);
      f.detectChanges();
      expect(panel(f)).toBeNull();
    });
  });

  it('uses the enlarged trigger size from the component stylesheet', () => {
    const { f } = setup();
    const trigger = projectTrigger(f);
    expect(getComputedStyle(trigger).maxWidth).toBe('360px');
    expect(getComputedStyle(trigger).fontSize).toBe('16px');
  });

  it('moves highlight with arrows and selects with Enter', () => {
    const { f, api } = setup();
    openProjectMenu(f);
    const trigger = projectTrigger(f);
    trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    f.detectChanges();
    expect(
      f.nativeElement.querySelector('#project-option-2')?.classList.contains('is-highlighted'),
    ).toBe(true);
    api.patchBoardSettings.mockClear();
    trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    f.detectChanges();
    expect(api.patchBoardSettings).toHaveBeenCalledWith({ activeProjectId: 2 });
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
  });

  it('closes when activeId becomes null while open', () => {
    const { f, session } = setup();
    openProjectMenu(f);
    expect(f.nativeElement.querySelector('#project-select-list')).toBeTruthy();
    session.activeId.set(null);
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
  });

  it('closes on Escape and restores focus to the trigger', async () => {
    const { f } = setup();
    const trigger = projectTrigger(f);
    trigger.focus();
    openProjectMenu(f);
    expect(f.nativeElement.querySelector('#project-select-list')).toBeTruthy();
    f.componentInstance.onProjectMenuEscape();
    f.detectChanges();
    await Promise.resolve();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
    expect(document.activeElement).toBe(projectTrigger(f));
  });

  it('closes the menu on NavigationStart without restoring focus', async () => {
    const { f } = setup({}, [
      { path: '', component: SpecStubPage },
      { path: 'backlog', component: SpecStubPage },
    ]);
    openProjectMenu(f);
    expect(f.nativeElement.querySelector('#project-select-list')).toBeTruthy();
    // Blur trigger first: restoreFocus=false must not pull focus back (unlike Escape).
    (document.activeElement as HTMLElement | null)?.blur?.();
    expect(document.activeElement).not.toBe(projectTrigger(f));
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/backlog');
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
    expect(document.activeElement).not.toBe(projectTrigger(f));
  });

  it('closes on outside mousedown without selecting', () => {
    const { f, api } = setup();
    openProjectMenu(f);
    api.patchBoardSettings.mockClear();
    f.componentInstance.onProjectMenuDocumentMouseDown(
      new MouseEvent('mousedown', { bubbles: true }),
    );
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
  });

  it('does not open on ArrowUp while closed', () => {
    const { f } = setup();
    const trigger = projectTrigger(f);
    trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }));
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
  });

  it('closes on Space while open without switching', () => {
    const { f, api } = setup();
    openProjectMenu(f);
    api.patchBoardSettings.mockClear();
    const trigger = projectTrigger(f);
    trigger.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
  });

  it('exposes listbox ARIA on the trigger and options', () => {
    const { f } = setup();
    const trigger = projectTrigger(f);
    expect(trigger.getAttribute('aria-haspopup')).toBe('listbox');
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    openProjectMenu(f);
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    const list = f.nativeElement.querySelector('#project-select-list');
    expect(list?.getAttribute('role')).toBe('listbox');
    expect(
      list
        ?.querySelector('[role="option"][aria-selected="true"] .project-option-name')
        ?.textContent?.trim(),
    ).toBe('メイン');
  });

  it('shows Doing and Review status dots from the board cache (L-060)', () => {
    const { f } = setup();
    const cache = TestBed.inject(ProjectBoardCache);
    cache.putBoard(2, [cacheItem(10, 2, 2), cacheItem(11, 2, 9)], statusColumns);
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    expect(option.getAttribute('aria-label')).toBe('次, Doing 1 件, Review 1 件');
    expect(option.querySelector('.doing .status-dot')).toBeTruthy();
    expect(option.querySelector('.review .status-dot')).toBeTruthy();
    const cold = f.nativeElement.querySelector('#project-option-1') as HTMLElement;
    expect(cold.getAttribute('aria-label')).toBe('メイン');
    expect(cold.querySelector('.status-dot')).toBeNull();
  });

  it('fills status dots after prefetch while the menu stays open', () => {
    const { f } = setup();
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    expect(option.querySelector('.status-dot')).toBeNull();
    TestBed.inject(ProjectBoardCache).putBoard(2, [cacheItem(10, 2, 2)], statusColumns);
    f.detectChanges();
    expect(option.getAttribute('aria-label')).toBe('次, Doing 1 件');
    expect(option.querySelector('.doing .status-dot')).toBeTruthy();
  });

  it('updates open-menu status dots when refreshOthers lands newer board data', () => {
    const { f, api, session } = setup();
    session.activeId.set(1);
    TestBed.inject(ProjectBoardCache).putBoard(2, [cacheItem(10, 2, 2)], statusColumns);
    const held = new Subject<unknown>();
    api.board.mockImplementation(() => held.asObservable() as ReturnType<typeof api.board>);
    api.board.mockClear();
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    expect(option.getAttribute('aria-label')).toBe('次, Doing 1 件');
    expect(option.querySelector('.doing .status-dot')).toBeTruthy();
    expect(api.board).toHaveBeenCalledWith(2);
    held.next({
      items: [cacheItem(11, 2, 9)],
      columns: statusColumns,
      settings: { cardLayout: 'pack', activeProjectId: 1 },
    });
    held.complete();
    f.detectChanges();
    expect(option.getAttribute('aria-label')).toBe('次, Review 1 件');
    expect(option.querySelector('.review .status-dot')).toBeTruthy();
  });

  it('shows nonzero counts for cached projects and none for cold ones', () => {
    const { f } = setup();
    TestBed.inject(ProjectBoardCache).putBoard(
      2,
      [cacheItem(10, 2, 1), cacheItem(11, 2, 1), cacheItem(12, 2, 9)],
      statusColumns,
    );
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    const badge = option.querySelector('.project-status-count') as HTMLElement;
    expect(badge.textContent?.trim()).toBe('Todo 2');
    expect(Array.from(option.querySelectorAll('.project-status-count'), el => el.textContent?.trim())).toEqual(['Todo 2', 'Review 1']);
    expect(badge.getAttribute('aria-hidden')).toBe('true');
    expect(option.getAttribute('aria-label')).toBe('次, Todo 2 件, Review 1 件');
    const cold = f.nativeElement.querySelector('#project-option-1') as HTMLElement;
    expect(cold.querySelector('.project-status-count')).toBeNull();
  });

  it('shows no badge for the active project until its board snapshot exists', () => {
    const { f, session } = setup();
    expect(session.activeId()).toBe(1);
    openProjectMenu(f);
    const active = f.nativeElement.querySelector('#project-option-1') as HTMLElement;
    expect(active.getAttribute('aria-selected')).toBe('true');
    expect(active.querySelector('.project-status-count')).toBeNull();
    expect(active.getAttribute('aria-label')).toBe('メイン');
    TestBed.inject(ProjectBoardCache).putBoard(1, [cacheItem(10, 1, 1)], statusColumns);
    f.detectChanges();
    expect(active.querySelector('.project-status-count')?.textContent?.trim()).toBe('Todo 1');
    expect(active.getAttribute('aria-label')).toBe('メイン, Todo 1 件');
  });

  it('shows only Doing for a cached project without a Todo column', () => {
    const { f } = setup();
    TestBed.inject(ProjectBoardCache).putBoard(2, [cacheItem(10, 2, 2)], statusColumns.filter((c) => c.name === 'Doing'));
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    expect(option.querySelector('.project-status-count')?.textContent?.trim()).toBe('Doing 1');
    expect(option.getAttribute('aria-label')).toBe('次, Doing 1 件');
  });

  it('omits all counts for an empty cached project', () => {
    const { f } = setup();
    TestBed.inject(ProjectBoardCache).putBoard(2, [], statusColumns);
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    expect(option.querySelector('.project-status-count')).toBeNull();
    expect(option.getAttribute('aria-label')).toBe('次');
  });

  it('updates the Todo count badge while the menu stays open', () => {
    const { f } = setup();
    const cache = TestBed.inject(ProjectBoardCache);
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    expect(option.querySelector('.project-status-count')).toBeNull();
    cache.putBoard(2, [cacheItem(10, 2, 1)], statusColumns);
    f.detectChanges();
    expect(option.querySelector('.project-status-count')?.textContent?.trim()).toBe('Todo 1');
    cache.putBoard(2, [cacheItem(10, 2, 1), cacheItem(11, 2, 1)], statusColumns);
    f.detectChanges();
    expect(option.querySelector('.project-status-count')?.textContent?.trim()).toBe('Todo 2');
  });

  it('soft-prefetches backlog for other projects on backlog route', async () => {
    const backlog = vi.fn(() => of({ items: [] }));
    const { f, api, session } = setup({ backlog }, [
      { path: '', component: SpecStubPage },
      { path: 'backlog', component: SpecStubPage },
    ]);
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/backlog');
    f.detectChanges();
    session.activeId.set(1);
    api.board.mockClear();
    backlog.mockClear();
    projectTrigger(f).dispatchEvent(new Event('focus'));
    expect(api.board).toHaveBeenCalledWith(2);
    expect(backlog).toHaveBeenCalledWith(2);
  });

  it('shows Todo fallback without .todo wrapper class', () => {
    const { f } = setup();
    TestBed.inject(ProjectBoardCache).putBoard(2, [cacheItem(10, 2, 1)], statusColumns);
    openProjectMenu(f);
    const option = f.nativeElement.querySelector('#project-option-2') as HTMLElement;
    expect(option.getAttribute('aria-label')).toBe('次, Todo 1 件');
    expect(option.querySelector('.todo')).toBeNull();
    expect(option.querySelector('.project-status-dots > .status-dot')).toBeTruthy();
  });

  it('closes on Escape from a document keydown event', async () => {
    const { f } = setup();
    projectTrigger(f).focus();
    openProjectMenu(f);
    expect(f.nativeElement.querySelector('#project-select-list')).toBeTruthy();
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    f.detectChanges();
    await Promise.resolve();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
    expect(document.activeElement).toBe(projectTrigger(f));
  });

  it('closes on a document mousedown outside the switcher', () => {
    const { f, api } = setup();
    openProjectMenu(f);
    api.patchBoardSettings.mockClear();
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeNull();
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
  });

  it('keeps the menu open on a mousedown inside the switcher', () => {
    const { f } = setup();
    openProjectMenu(f);
    projectTrigger(f).dispatchEvent(new MouseEvent('mousedown', { bubbles: true }));
    f.detectChanges();
    expect(f.nativeElement.querySelector('#project-select-list')).toBeTruthy();
  });

  it('does not rewrite ?project= when the route changed before the switch completed', async () => {
    const held = new Subject<{ settings: { cardLayout: 'pack'; activeProjectId: number } }>();
    const { f, session } = setup({ patchBoardSettings: () => held.asObservable() }, [
      { path: '', component: SpecStubPage },
      { path: 'other', component: SpecStubPage },
    ]);
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/');
    selectProjectOption(f, 2);
    await router.navigateByUrl('/other');
    const navigateSpy = vi.spyOn(router, 'navigateByUrl');
    held.next({ settings: { cardLayout: 'pack', activeProjectId: 2 } });
    held.complete();
    await f.whenStable();
    expect(session.activeId()).toBe(2);
    expect(navigateSpy).not.toHaveBeenCalled();
    expect(router.url).toBe('/other');
  });

  it('keeps repository links away from the trigger and the project list (#437)', () => {
    const withRepo = [
      { id: 1, name: 'メイン', position: 0, repositoryUrl: 'https://github.com/org/repo' },
      { id: 2, name: '次', position: 1, repositoryUrl: null },
    ];
    const { f, session } = setupSwitcher({
      listProjects: vi.fn(() => of({ projects: withRepo })),
    });
    expect(session.activeId()).toBe(1);
    expect(f.nativeElement.querySelector('a')).toBeNull();
    openProjectMenu(f);
    expect(projectOptionLabels(f)).toEqual(['メイン', '次']);
    expect(f.nativeElement.querySelector('a')).toBeNull();
  });

  describe('search input (#438)', () => {
    const many = [
      { id: 1, name: 'scrum-board', position: 0 },
      { id: 2, name: 'cloud-manager', position: 1 },
      { id: 3, name: 'meal-log', position: 2 },
    ];

    function searchInput(f: { nativeElement: HTMLElement }): HTMLInputElement | null {
      return f.nativeElement.querySelector('input.project-search-input');
    }

    function typeSearch(
      f: { detectChanges: () => void; nativeElement: HTMLElement },
      value: string,
    ) {
      const input = searchInput(f)!;
      input.value = value;
      input.dispatchEvent(new Event('input', { bubbles: true }));
      f.detectChanges();
    }

    it('filters options on every character typed and keeps empty state open without switching', () => {
      const { f, api } = setupSwitcher({
        listProjects: vi.fn(() => of({ projects: many })),
      });
      openProjectMenu(f);
      expect(projectOptionLabels(f)).toEqual(['scrum-board', 'cloud-manager', 'meal-log']);

      typeSearch(f, 'm');
      expect(projectOptionLabels(f)).toEqual(['scrum-board', 'cloud-manager', 'meal-log']);
      typeSearch(f, 'ma');
      expect(projectOptionLabels(f)).toEqual(['cloud-manager']);
      expect(f.componentInstance.highlightedProjectId()).toBe(2);

      typeSearch(f, 'zzz');
      expect(projectOptionLabels(f)).toEqual([]);
      expect(f.nativeElement.querySelector('.project-option-empty')?.textContent?.trim()).toBe(
        '該当するプロジェクトがありません',
      );
      expect(f.componentInstance.highlightedProjectId()).toBeNull();

      api.patchBoardSettings.mockClear();
      searchInput(f)!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      f.detectChanges();
      expect(api.patchBoardSettings).not.toHaveBeenCalled();

      // Clearing search restores all options and highlights the first option.
      typeSearch(f, '');
      expect(projectOptionLabels(f)).toEqual(['scrum-board', 'cloud-manager', 'meal-log']);
      expect(f.componentInstance.highlightedProjectId()).toBe(1);
    });

    it('moves highlight to first match when current highlight is filtered out, handles IME and Space', () => {
      const { f, api } = setupSwitcher({
        listProjects: vi.fn(() => of({ projects: many })),
      });
      openProjectMenu(f);
      const input = searchInput(f)!;
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
      f.detectChanges();
      expect(f.componentInstance.highlightedProjectId()).toBe(2);

      // Space inside search input must not close the menu.
      input.dispatchEvent(new KeyboardEvent('keydown', { key: ' ', bubbles: true }));
      f.detectChanges();
      expect(searchInput(f)).toBeTruthy();

      // Narrowing to meal-log removes id=2 highlight -> jumps to id=3.
      typeSearch(f, 'meal');
      expect(f.componentInstance.highlightedProjectId()).toBe(3);

      // IME composing ArrowDown / Enter / Escape (isComposing or keyCode 229) must not move, select, or close.
      api.patchBoardSettings.mockClear();
      input.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowDown', isComposing: true, bubbles: true }),
      );
      f.detectChanges();
      expect(f.componentInstance.highlightedProjectId()).toBe(3);
      input.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowDown', keyCode: 229, bubbles: true }),
      );
      f.detectChanges();
      expect(f.componentInstance.highlightedProjectId()).toBe(3);
      input.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true }),
      );
      input.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Enter', keyCode: 229, bubbles: true }),
      );
      f.detectChanges();
      expect(api.patchBoardSettings).not.toHaveBeenCalled();
      f.componentInstance.onProjectMenuEscape(
        new KeyboardEvent('keydown', { key: 'Escape', isComposing: true }),
      );
      f.componentInstance.onProjectMenuEscape(
        new KeyboardEvent('keydown', { key: 'Escape', keyCode: 229 }),
      );
      f.detectChanges();
      expect(searchInput(f)).toBeTruthy();

      // ArrowUp wraps inside filtered list, and trigger keydown respects filtered list.
      typeSearch(f, 'm');
      expect(projectOptionLabels(f)).toEqual(['scrum-board', 'cloud-manager', 'meal-log']);
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }));
      f.detectChanges();
      expect(f.componentInstance.highlightedProjectId()).toBe(2);
      typeSearch(f, 'cl');
      expect(projectOptionLabels(f)).toEqual(['cloud-manager']);
      projectTrigger(f).dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }),
      );
      f.detectChanges();
      expect(f.componentInstance.highlightedProjectId()).toBe(2);

      // Confirmed Enter selects highlighted project.
      typeSearch(f, 'meal');
      input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      f.detectChanges();
      expect(api.patchBoardSettings).toHaveBeenCalledWith({ activeProjectId: 3 });
    });

    it('resets query on close/reopen and when opening visibility panel', () => {
      const { f } = setupSwitcher({
        listProjects: vi.fn(() => of({ projects: many })),
      });
      openProjectMenu(f);
      typeSearch(f, 'cloud');
      expect(projectOptionLabels(f)).toEqual(['cloud-manager']);

      f.componentInstance.closeProjectMenu(false);
      f.detectChanges();
      openProjectMenu(f);
      expect(f.componentInstance.searchQuery()).toBe('');
      expect(projectOptionLabels(f)).toEqual(['scrum-board', 'cloud-manager', 'meal-log']);

      typeSearch(f, 'meal');
      f.componentInstance.openVisibilityPanel();
      f.detectChanges();
      expect(f.componentInstance.searchQuery()).toBe('');
    });

    it('focuses the search input when opening the menu, and skips focus if closed before render', async () => {
      const { f } = setupSwitcher({
        listProjects: vi.fn(() => of({ projects: many })),
      });
      openProjectMenu(f);
      await f.whenStable();
      expect(document.activeElement).toBe(searchInput(f));

      f.componentInstance.closeProjectMenu(false);
      f.detectChanges();

      const focusSpy = vi.spyOn(HTMLInputElement.prototype, 'focus');
      projectTrigger(f).click();
      f.componentInstance.closeProjectMenu(false);
      f.detectChanges();
      await f.whenStable();
      expect(searchInput(f)).toBeNull();
      expect(focusSpy).not.toHaveBeenCalled();
    });
  });
});
