import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { App } from './app';
import { AuthSession } from './auth-session';
import { ProjectSession } from './project-session';
import { HeaderMenu } from './header-menu.component';

@Component({ standalone: true, template: '' })
class BlankRoute {}

const menuPrefs = {
  board: { hiddenIds: [] as string[] },
  backlog: { hiddenIds: [] as string[] },
  itemDetail: { hiddenIds: [] as string[] },
};

describe('HeaderMenu component', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup() {
    const api = {
      me: vi.fn(() =>
        of({ id: 1, loginName: 'admin', displayName: 'admin', role: 'admin', disabled: false }),
      ),
      listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
      listProjects: vi.fn(() => of({ projects: [{ id: 1, name: 'P', position: 0 }] })),
      board: vi.fn(() =>
        of({ columns: [], items: [], settings: { cardLayout: 'pack', activeProjectId: 1 } }),
      ),
      patchBoardSettings: vi.fn(),
      headerMenu: vi.fn(() => of(menuPrefs)),
      listUsers: vi.fn(() => of([])),
    };
    TestBed.configureTestingModule({
      imports: [App],
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([]), { provide: Api, useValue: api }],
    });
    const f = TestBed.createComponent(App);
    f.detectChanges();
    return { f, api };
  }

  function trigger(f: ReturnType<typeof setup>['f']) {
    return f.nativeElement.querySelector('#header-menu-trigger') as HTMLButtonElement;
  }

  it('places the hamburger inside .header-trailing at the end of .app-header', () => {
    const { f } = setup();
    const header = f.nativeElement.querySelector('.app-header') as HTMLElement;
    const trailing = header.querySelector('.header-trailing') as HTMLElement;
    const end = trailing.querySelector('.header-end') as HTMLElement;
    const menu = trailing.querySelector('app-header-menu') as HTMLElement;
    expect(trailing).toBeTruthy();
    expect(end).toBeTruthy();
    expect(menu).toBeTruthy();
    expect(header.lastElementChild).toBe(trailing);
    expect(trailing.lastElementChild).toBe(menu);
    expect(end.compareDocumentPosition(menu) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(getComputedStyle(menu).flexShrink).toBe('0');
  });

  it('does not render a project add button in the header', () => {
    const { f } = setup();
    expect(f.nativeElement.querySelector('#project-add')).toBeNull();
  });

  describe('repository link (#292, #437)', () => {
    const first = { id: 1, name: 'P', position: 0, repositoryUrl: ' https://github.com/org/repo ' };
    const second = { id: 2, name: 'Q', position: 1, repositoryUrl: 'https://example.org/second' };

    function setupRepository() {
      const { f } = setup();
      const projects = TestBed.inject(ProjectSession);
      projects.projects.set([first, second]);
      projects.activeId.set(first.id);
      projects.bootstrapped.set(true);
      f.detectChanges();
      const header = f.nativeElement.querySelector('.app-header') as HTMLElement;
      const link = () => header.querySelector<HTMLAnchorElement>('[role="menu"] a[role="menuitem"]');
      return { f, projects, header, link };
    }

    it('places the external link at the end of the open action list only', () => {
      const { f, header, link } = setupRepository();
      expect(header.querySelector('a[target="_blank"]')).toBeNull();
      trigger(f).click();
      f.detectChanges();
      const anchor = link()!;
      expect(anchor.getAttribute('href')).toBe(first.repositoryUrl.trim());
      expect(anchor.textContent).toContain('リポジトリ');
      expect(anchor.getAttribute('aria-label')).toBe('リポジトリを開く');
      expect(anchor.target).toBe('_blank');
      expect(anchor.rel).toBe('noopener noreferrer');
      expect(anchor.closest('li')?.nextElementSibling?.classList).toContain('header-menu-divider');
    });

    it.each(['click', 'Escape'])('closes and restores focus on %s from the link', (action) => {
      const { f, header, link } = setupRepository();
      const button = trigger(f);
      button.click();
      f.detectChanges();
      const anchor = link()!;
      anchor.focus();
      if (action === 'click') anchor.click();
      else anchor.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      f.detectChanges();
      expect(header.querySelector('[role="menu"]')).toBeNull();
      expect(document.activeElement).toBe(button);
    });

    it('follows a project switch and a saved URL change without reopening the menu', () => {
      const { f, projects, link } = setupRepository();
      trigger(f).click();
      f.detectChanges();
      expect(link()?.href).toBe(first.repositoryUrl.trim());
      projects.switching.set(true);
      f.detectChanges();
      expect(link()).toBeNull();
      projects.activeId.set(second.id);
      projects.switching.set(false);
      f.detectChanges();
      expect(link()?.href).toBe(second.repositoryUrl);
      projects.projects.set([first, { ...second, repositoryUrl: 'https://example.org/updated' }]);
      f.detectChanges();
      expect(link()?.href).toBe('https://example.org/updated');
    });

    it.each([null, ' ', 'http://example.org', 'https://user@example.org'])(
      'removes the link when the repository URL becomes %j',
      (repositoryUrl) => {
        const { f, projects, link } = setupRepository();
        trigger(f).click();
        f.detectChanges();
        expect(link()?.href).toBe(first.repositoryUrl.trim());
        projects.projects.set([{ ...first, repositoryUrl }, second]);
        f.detectChanges();
        expect(link()).toBeNull();
      },
    );

    it('hides the link until a project is loaded and selected', () => {
      const { f, projects, link } = setupRepository();
      projects.activeId.set(null);
      trigger(f).click();
      f.detectChanges();
      expect(link()).toBeNull();
      projects.activeId.set(first.id);
      projects.bootstrapped.set(false);
      f.detectChanges();
      expect(link()).toBeNull();
    });

    it('keeps the external link out of menu preferences', () => {
      const { f, header, link } = setupRepository();
      trigger(f).click();
      f.detectChanges();
      expect(link()).toBeTruthy();
      const settings = [...header.querySelectorAll('button[role="menuitem"]')].find(
        (el) => el.textContent?.trim() === 'メニュー設定',
      ) as HTMLButtonElement;
      settings.click();
      f.detectChanges();
      expect(header.querySelector('.header-menu-settings input')).toBeTruthy();
      expect(header.textContent).not.toContain('リポジトリ');
    });
  });

  it('hides header-end in the mobile stylesheet while keeping the menu trigger', () => {
    const { f } = setup();
    const css = [...document.styleSheets]
      .flatMap((sheet) => {
        try {
          return [...sheet.cssRules].map((r) => r.cssText);
        } catch {
          return [];
        }
      })
      .join('\n');
    expect(css).toMatch(/@media \(max-width: 680px\)[\s\S]*\.header-end[^\{]*\{[^}]*display:\s*none/);
    expect(trigger(f)).toBeTruthy();
  });

  it('toggles menu with aria attributes and closes on Esc', () => {
    const { f } = setup();
    const btn = trigger(f);
    expect(btn.getAttribute('aria-haspopup')).toBe('menu');
    expect(btn.getAttribute('aria-expanded')).toBe('false');
    btn.click();
    f.detectChanges();
    expect(btn.getAttribute('aria-expanded')).toBe('true');
    expect(f.nativeElement.querySelector('[role="menu"]')).toBeTruthy();
    btn.click();
    f.detectChanges();
    expect(btn.getAttribute('aria-expanded')).toBe('false');
    btn.click();
    f.detectChanges();
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    f.detectChanges();
    expect(btn.getAttribute('aria-expanded')).toBe('false');
  });

  it('shows settings group with checkboxes', () => {
    const { f } = setup();
    trigger(f).click();
    f.detectChanges();
    const settingsBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el) => el.textContent?.trim() === 'メニュー設定',
    ) as HTMLButtonElement;
    settingsBtn.click();
    f.detectChanges();
    const group = f.nativeElement.querySelector('[aria-label="メニュー設定"]');
    expect(group?.getAttribute('role')).toBe('group');
    expect(group?.querySelector('input[type="checkbox"]')).toBeTruthy();
  });

  it('cannot change the settings while there is no project to save them for', () => {
    const { f } = setup();
    trigger(f).click();
    f.detectChanges();
    const settingsBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el: Element) => el.textContent?.includes('メニュー設定'),
    ) as HTMLButtonElement;
    settingsBtn.click();
    const box = () => f.nativeElement.querySelector('input[type="checkbox"]') as HTMLInputElement;
    const projects = TestBed.inject(ProjectSession);
    projects.activeId.set(1);
    f.detectChanges();
    expect(box().disabled).toBe(false);
    projects.clearSubjectState();
    f.detectChanges();
    expect(box().disabled).toBe(true);
  });

  it('settings list CSS resets global form styles on labels and checkboxes (card143)', () => {
    const { f } = setup();
    trigger(f).click();
    f.detectChanges();
    const settingsBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el) => el.textContent?.trim() === 'メニュー設定',
    ) as HTMLButtonElement;
    settingsBtn.click();
    f.detectChanges();

    const firstLabel = f.nativeElement.querySelector(
      '.header-menu-settings-list label',
    ) as HTMLLabelElement;
    expect(firstLabel?.textContent ?? '').toContain('プロジェクト');

    const css = [...document.styleSheets]
      .flatMap((sheet) => {
        try {
          return [...sheet.cssRules].map((r) => r.cssText);
        } catch {
          return [];
        }
      })
      .join('\n')
      .replace(/\s+/g, ' ');

    // Emulated encapsulation inserts [_ngcontent-…] between selectors.
    const labelRule = css.match(
      /\.header-menu-settings-list[^{]*\blabel[^{]*\{[^}]*\}/,
    )?.[0];
    expect(labelRule).toBeTruthy();
    // CSSOM may serialize unitless 0 as 0px; border:none often becomes border:medium;
    // background:transparent (all initial values) becomes background:none in jsdom 31+.
    expect(labelRule).toMatch(/margin:\s*0(px)?/);

    // Exclude :focus-visible — only the base checkbox reset rule.
    const checkboxRule = css.match(
      /\.header-menu-settings-list(?:\[[^\]]*\])?\s+input\[type=(['"]?)checkbox\1\](?:\[[^\]]*\])?\s*\{[^}]*\}/,
    )?.[0];
    expect(checkboxRule).toBeTruthy();
    expect(checkboxRule).not.toMatch(/:focus-visible/);
    for (const prop of [
      /width:\s*auto/,
      /height:\s*auto/,
      /padding:\s*0(px)?/,
      /margin:\s*0(px)?/,
      /flex-shrink:\s*0/,
      /border:\s*(none|medium)/,
      /background:\s*(transparent|none)/,
      /box-shadow:\s*none/,
      /border-radius:\s*0(px)?/,
    ]) {
      expect(checkboxRule).toMatch(prop);
    }

    const focusRule = css.match(
      /\.header-menu-settings-list(?:\[[^\]]*\])?\s+input\[type=(['"]?)checkbox\1\](?:\[[^\]]*\])?:focus-visible(?:\[[^\]]*\])?\s*\{[^}]*\}/,
    )?.[0];
    expect(focusRule).toBeTruthy();
    expect(focusRule).toMatch(/outline:\s*2px/);
    expect(focusRule).toMatch(/outline-offset:\s*2px/);
  });

  it('on /trash shows board open_* items and settings select defaults to board (card142)', async () => {
    const api = {
      headerMenu: vi.fn(() => of(menuPrefs)),
    };
    TestBed.configureTestingModule({
      imports: [HeaderMenu],
      providers: [
        provideRouter([{ path: 'trash', component: BlankRoute }]),
        { provide: Api, useValue: api },
      ],
    });
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/trash');
    const f = TestBed.createComponent(HeaderMenu);
    f.detectChanges();
    expect(f.componentInstance.pageKind()).toBe('board');

    const btn = f.nativeElement.querySelector('#header-menu-trigger') as HTMLButtonElement;
    btn.click();
    f.detectChanges();
    const projects = f.nativeElement.querySelector(
      '#header-menu-item-open_projects',
    ) as HTMLButtonElement;
    expect(projects).toBeTruthy();
    expect(projects.textContent?.trim()).toBe('プロジェクト');

    const settingsBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el) => el.textContent?.trim() === 'メニュー設定',
    ) as HTMLButtonElement;
    settingsBtn.click();
    f.detectChanges();
    const select = f.nativeElement.querySelector('#header-menu-page-kind') as HTMLSelectElement;
    expect(select?.value).toBe('board');
  });

  it('shows template manage and navigates for admin', async () => {
    const api = { headerMenu: vi.fn(() => of(menuPrefs)) };
    TestBed.configureTestingModule({
      imports: [HeaderMenu],
      providers: [
        provideRouter([
          { path: '', component: BlankRoute },
          { path: 'item-templates', component: BlankRoute },
        ]),
        { provide: Api, useValue: api },
        { provide: AuthSession, useValue: { isAdmin: () => true } },
      ],
    });
    const router = TestBed.inject(Router);
    const nav = vi.spyOn(router, 'navigate');
    const f = TestBed.createComponent(HeaderMenu);
    f.detectChanges();
    const btn = f.nativeElement.querySelector('#header-menu-trigger') as HTMLButtonElement;
    btn.click();
    f.detectChanges();
    const item = f.nativeElement.querySelector(
      '#header-menu-item-open_item_templates',
    ) as HTMLButtonElement;
    expect(item).toBeTruthy();
    expect(item.textContent?.trim()).toBe('テンプレート管理');
    item.click();
    f.detectChanges();
    expect(nav).toHaveBeenCalledWith(['/item-templates']);
  });

  it('hides template manage from actions and settings for non-admin', async () => {
    const api = { headerMenu: vi.fn(() => of(menuPrefs)) };
    TestBed.configureTestingModule({
      imports: [HeaderMenu],
      providers: [
        provideRouter([{ path: '', component: BlankRoute }]),
        { provide: Api, useValue: api },
        { provide: AuthSession, useValue: { isAdmin: () => false } },
      ],
    });
    const f = TestBed.createComponent(HeaderMenu);
    f.detectChanges();
    const btn = f.nativeElement.querySelector('#header-menu-trigger') as HTMLButtonElement;
    btn.click();
    f.detectChanges();
    expect(f.nativeElement.textContent).not.toContain('テンプレート管理');
    const settingsBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el) => el.textContent?.trim() === 'メニュー設定',
    ) as HTMLButtonElement;
    settingsBtn.click();
    f.detectChanges();
    expect(f.nativeElement.textContent).not.toContain('テンプレート管理');
  });
});
