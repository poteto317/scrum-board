import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './app';
import { AuthSession } from './auth-session';
import { UserPublic } from './auth';
import { ProjectInvitations } from './project-invitations';
import { ProjectSession } from './project-session';

@Component({ template: '' })
class Screen {}

const user = (id: number, trialEndsAt?: string) =>
  ({ id, loginName: `u${id}`, displayName: `U${id}`, role: 'member', trialEndsAt }) as UserPublic;
const invitations = [
  {
    id: 1,
    projectName: '甲',
    invitedBy: { loginName: 'taro', displayName: '太郎' },
    expiresAt: '2027-01-07T03:00:00Z',
  },
];

describe('the notice of invitations', () => {
  let http: HttpTestingController;
  let auth: AuthSession;
  let f: ReturnType<typeof TestBed.createComponent<App>>;

  const disconnect = vi.fn();

  beforeEach(() => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(private readonly resized: () => void) {}
        observe = () => this.resized();
        disconnect = disconnect;
      },
    );
    TestBed.configureTestingModule({
      imports: [App],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          { path: '', component: Screen },
          { path: 'backlog', component: Screen },
          { path: 'projects', component: Screen },
        ]),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    auth = TestBed.inject(AuthSession);
    vi.spyOn(TestBed.inject(ProjectSession), 'load').mockReturnValue();
    f = TestBed.createComponent(App);
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.unstubAllGlobals();
  });

  function login(as: UserPublic) {
    auth.user.set(as);
    auth.status.set('authenticated');
    f.detectChanges();
  }
  const requests = () => http.match('/api/invitations');
  const notice = () =>
    f.nativeElement.querySelector('app-invitation-notice')?.textContent.replace(/\s+/g, ' ').trim();

  it('is shown on every page but the one with the invitations, also without a project', async () => {
    login(user(1));
    expect(notice()).toBeUndefined();
    requests()[0].flush({ invitations });
    const session = TestBed.inject(ProjectSession);
    session.bootstrapped.set(true);
    f.detectChanges();
    expect(session.hasNoProjects()).toBe(true);
    expect(notice()).toBe('プロジェクトへの招待が 1 件あります。確認する');
    expect(f.nativeElement.querySelector('app-invitation-notice a').getAttribute('href')).toBe(
      '/projects',
    );
    const height = () => document.documentElement.style.getPropertyValue('--app-header-height');
    expect(height()).toBe('calc(var(--app-bar-height) + 0px)'); // what is below starts below the notice
    const router = TestBed.inject(Router);
    for (const [url, shown] of [
      ['/projects', false],
      ['/backlog', true],
      ['/projects?x=1', false],
    ] as const) {
      await router.navigateByUrl(url);
      f.detectChanges();
      expect(notice() !== undefined, url).toBe(shown);
      expect(height() !== '', url).toBe(shown);
    }
  });

  it('reads once for each user, not on every page', () => {
    login(user(1));
    requests()[0].flush({ invitations });
    login(user(1)); // the guard sets a new object on every navigation
    expect(requests()).toHaveLength(0);
    f.detectChanges();
    expect(notice()).toBeDefined();

    login(user(2));
    expect(notice()).toBeUndefined();
    const [second] = requests();
    second.flush({ invitations });
    f.detectChanges();
    expect(notice()).toBeDefined();

    auth.user.set(null); // the session ended
    f.detectChanges();
    expect(notice()).toBeUndefined();
    expect(requests()).toHaveLength(0);
  });

  it('goes away when the invitations could not be read again', () => {
    login(user(1));
    requests()[0].flush({ invitations });
    f.detectChanges();
    expect(notice()).toBeDefined();
    TestBed.inject(ProjectInvitations).refresh();
    requests()[0].flush('', { status: 500, statusText: 'x' });
    f.detectChanges();
    expect(notice()).toBeUndefined();
  });

  it('is not asked for during a trial', () => {
    login(user(1, '2026-12-26T05:05:00Z'));
    expect(requests()).toHaveLength(0);
  });
});
