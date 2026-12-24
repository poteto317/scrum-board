import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, UrlSerializer } from '@angular/router';
import { Api } from './api';
import { urlProjects } from './project-url-names';
import { ProjectUrlSerializer } from './project-url-serializer';
import { firstValueFrom, of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { authGuard, guestGuard } from './auth.guard';
import { AuthSession } from './auth-session';

describe('authGuard', () => {
  it('redirects to /login only on 401', async () => {
    const ensureMe = vi.fn().mockReturnValue(throwError(() => ({ status: 401 })));
    TestBed.configureTestingModule({
      providers: [provideRouter([]), { provide: AuthSession, useValue: { ensureMe, user: () => null } }],
    });
    const result = TestBed.runInInjectionContext(() =>
      authGuard({} as never, { url: '/backlog' } as never),
    );
    const got = await firstValueFrom(result as import('rxjs').Observable<unknown>);
    expect(String(got)).toContain('login');
  });

  it('tells that a trial ended, without a way back to the page', async () => {
    const user = signal<unknown>({ id: 1, trialEndsAt: '2026-12-26T05:05:00Z' });
    // Like the real one, it forgets the user first.
    const ensureMe = () => throwError(() => (user.set(null), { status: 401 }));
    TestBed.configureTestingModule({
      providers: [provideRouter([]), { provide: AuthSession, useValue: { ensureMe, user } }],
    });
    const result = TestBed.runInInjectionContext(() =>
      authGuard({} as never, { url: '/backlog' } as never),
    );
    const got = await firstValueFrom(result as import('rxjs').Observable<unknown>);
    expect(String(got)).toBe('/login?trial=ended');
  });

  it('redirects expired passwords to /settings', async () => {
    const ensureMe = vi.fn().mockReturnValue(
      of({
        id: 1,
        loginName: 'a',
        displayName: 'a',
        role: 'member',
        disabled: false,
        passwordExpired: true,
      }),
    );
    TestBed.configureTestingModule({
      providers: [provideRouter([]), { provide: AuthSession, useValue: { ensureMe, user: () => null } }],
    });
    const result = TestBed.runInInjectionContext(() =>
      authGuard({} as never, { url: '/backlog' } as never),
    );
    const got = await firstValueFrom(result as import('rxjs').Observable<unknown>);
    expect(String(got)).toContain('settings');
  });

  it('does not redirect on 5xx', async () => {
    const ensureMe = vi.fn().mockReturnValue(throwError(() => ({ status: 500 })));
    TestBed.configureTestingModule({
      providers: [provideRouter([]), { provide: AuthSession, useValue: { ensureMe, user: () => null } }],
    });
    const result = TestBed.runInInjectionContext(() =>
      authGuard({} as never, { url: '/' } as never),
    );
    const got = await firstValueFrom(result as import('rxjs').Observable<unknown>);
    expect(got).toBe(false);
  });
});

describe('authGuard with a project name in the URL', () => {
  const listProjects = vi.fn(() => of({ projects: [{ id: 1, name: 'board' }] }));
  const user = { id: 1, loginName: 'a', displayName: 'a', role: 'member', disabled: false };

  function run(ensureMe: unknown, url: string) {
    listProjects.mockClear();
    urlProjects.set([]);
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: UrlSerializer, useClass: ProjectUrlSerializer },
        { provide: AuthSession, useValue: { ensureMe, user: () => null } },
        { provide: Api, useValue: { listProjects } },
      ],
    });
    const result = TestBed.runInInjectionContext(() => authGuard({} as never, { url } as never));
    return firstValueFrom(result as import('rxjs').Observable<unknown>);
  }

  afterEach(() => urlProjects.set([]));

  it('moves a signed-in user to the resolved URL', async () => {
    const got = await run(() => of(user), '/backlog?project=board');
    expect((got as import('@angular/router').UrlTree).queryParams['project']).toBe('1');
  });

  it('keeps the name in returnUrl for a guest', async () => {
    const got = await run(() => throwError(() => ({ status: 401 })), '/backlog?project=board');
    expect((got as import('@angular/router').UrlTree).queryParams['returnUrl']).toBe('/backlog?project=board');
    expect(listProjects).not.toHaveBeenCalled();
  });

  it('sends an expired password to /settings without reading projects', async () => {
    const got = await run(() => of({ ...user, passwordExpired: true }), '/backlog?project=board');
    expect(String(got)).toContain('settings');
    expect(listProjects).not.toHaveBeenCalled();
  });
});

describe('guestGuard', () => {
  it('sends authenticated users away from /login', async () => {
    const ensureMe = vi
      .fn()
      .mockReturnValue(
        of({ id: 1, loginName: 'a', displayName: 'a', role: 'admin', disabled: false }),
      );
    TestBed.configureTestingModule({
      providers: [provideRouter([]), { provide: AuthSession, useValue: { ensureMe, user: () => null } }],
    });
    const result = TestBed.runInInjectionContext(() =>
      guestGuard({ queryParamMap: { get: () => '/roadmap?project=3' } } as never, {} as never),
    );
    const got = await firstValueFrom(result as import('rxjs').Observable<unknown>);
    expect(String(got)).toBe('/roadmap?project=3');
    expect(ensureMe).toHaveBeenCalledWith({ force: true });
  });
});
