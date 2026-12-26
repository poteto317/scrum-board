import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Observable, Subject, of, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api, PublicConfig } from './api';
import { AuthSession } from './auth-session';
import { NAVIGATE_OUT } from './navigate-out';
import { TrialBanner } from './trial-banner';
import { TrialExpiry } from './trial-expiry';

describe('TrialBanner', () => {
  let resized: () => void;
  const disconnect = vi.fn();

  beforeEach(() => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(callback: () => void) {
          resized = callback;
        }
        observe = () => resized();
        disconnect = disconnect;
      },
    );
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  const settle = () => new Promise((resolve) => setTimeout(resolve));

  async function setup(
    config: Observable<PublicConfig> = of({ publicOrigin: '' }),
    logout: () => Observable<void> = () => of(undefined),
  ) {
    const user = signal<{ trialEndsAt?: string } | null>({ trialEndsAt: '2026-12-26T05:05:00Z' });
    const ended = new Subject<void>();
    const watchEnd = vi.fn((_end: string) => ended);
    const navigateOut = vi.fn();
    const auth = { user, logout: vi.fn(logout) };
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: Api, useValue: { publicConfig: () => config } },
        { provide: AuthSession, useValue: auth },
        { provide: TrialExpiry, useValue: { ended: watchEnd } },
        { provide: NAVIGATE_OUT, useValue: navigateOut },
      ],
    });
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
    const f = TestBed.createComponent(TrialBanner);
    await f.whenStable();
    const el = f.nativeElement as HTMLElement;
    const labels = () => [...el.querySelectorAll('button')].map((b) => b.textContent?.trim());
    const press = (label: string) =>
      [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === label)!.click();
    return { f, el, labels, press, confirm, navigate, navigateOut, auth, ended, watchEnd };
  }

  it('tells the end in Japanese time, however the server writes it', async () => {
    const { el } = await setup();
    expect(el.textContent).toContain('お試し中: 12月26日 14:05（日本時間）に消えます');
    expect(el.getAttribute('role')).toBe('region');
  });

  it('offers an account only while sign-up is open', async () => {
    expect((await setup()).labels()).toEqual(['お試しを終える']);
    TestBed.resetTestingModule();
    expect((await setup(throwError(() => ({ status: 500 })))).labels()).toEqual(['お試しを終える']);
    TestBed.resetTestingModule();
    const open = await setup(of({ publicOrigin: '', signup: true }));
    expect(open.labels()).toEqual(['アカウントを作る', 'お試しを終える']);
  });

  it.each([
    ['お試しを終える', '/login'],
    ['アカウントを作る', '/signup'],
  ])('%s logs out after a confirmation and goes to %s', async (label, destination) => {
    const { press, confirm, auth, navigate } = await setup(of({ publicOrigin: '', signup: true }));
    confirm.mockReturnValue(false);
    press(label);
    expect(confirm.mock.calls[0][0]).toContain(
      'この環境には戻れません。お試しのデータは引き継がれません。',
    );
    expect(auth.logout).not.toHaveBeenCalled();
    confirm.mockReturnValue(true);
    press(label);
    await settle();
    expect(auth.logout).toHaveBeenCalledTimes(1);
    expect(navigate.mock.calls).toEqual([['/settings'], [destination]]);
    expect(navigate.mock.invocationCallOrder[0]).toBeLessThan(
      auth.logout.mock.invocationCallOrder[0],
    );
  });

  it('keeps the trial when the page asks to stay, for example with unsaved changes', async () => {
    const { press, auth, navigate } = await setup();
    navigate.mockResolvedValueOnce(false);
    press('お試しを終える');
    await settle();
    expect(auth.logout).not.toHaveBeenCalled();
    navigate.mockResolvedValueOnce(null as never); // on the settings page already
    press('お試しを終える');
    await settle();
    expect(auth.logout).toHaveBeenCalledTimes(1);
  });

  it('keeps the trial and can be pressed again when the settings page cannot be loaded (#426)', async () => {
    const { f, el, press, navigate, auth } = await setup();
    navigate.mockRejectedValueOnce(new TypeError('Failed to fetch dynamically imported module'));
    press('お試しを終える');
    await settle();
    await f.whenStable();
    expect(auth.logout).not.toHaveBeenCalled();
    expect(el.querySelector('button')!.disabled).toBe(false);
  });

  it('leaves once, also when the logout fails after the banner is gone', async () => {
    const pending = new Subject<void>();
    const { f, press, auth, navigate } = await setup(undefined, () => pending);
    press('お試しを終える');
    f.componentInstance.end('/login');
    await settle();
    expect(auth.logout).toHaveBeenCalledTimes(1);
    f.destroy();
    pending.error({ status: 500 });
    expect(navigate.mock.calls).toEqual([['/settings'], ['/login']]);
  });

  it('goes to the login page when the trial ended', async () => {
    const { ended, watchEnd, navigateOut } = await setup();
    expect(watchEnd).toHaveBeenCalledExactlyOnceWith('2026-12-26T05:05:00Z');
    expect(navigateOut).not.toHaveBeenCalled();
    ended.next();
    expect(navigateOut).toHaveBeenCalledExactlyOnceWith('/login?trial=ended');
  });

  it('adds its height to the header, and takes it away again', async () => {
    const { f, el } = await setup();
    const height = () => document.documentElement.style.getPropertyValue('--app-header-height');
    Object.defineProperty(el, 'offsetHeight', { value: 41 });
    resized();
    expect(height()).toBe('calc(var(--app-bar-height) + 41px)');
    f.destroy();
    expect(height()).toBe('');
    expect(disconnect).toHaveBeenCalled();
  });
});
