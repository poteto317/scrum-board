import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter, Router } from '@angular/router';
import { afterEach, expect, it, vi } from 'vitest';
import { of, Subject, throwError } from 'rxjs';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { HeaderMenuSession } from './header-menu-session';
import { ProjectSession } from './project-session';
import { Login } from './login';
import { GoogleButton } from './google-button';

afterEach(() => vi.unstubAllGlobals());

function setup() {
  const initialize = vi.fn();
  const renderButton = vi.fn();
  const sdk = { accounts: { id: { initialize, renderButton } } };
  vi.stubGlobal('google', sdk);
  const api = {
    publicConfig: () => of({ googleClientId: 'web', firebase: {} }),
    googleChallenge: vi.fn(() => of({ nonce: 'challenge' })),
    googleStatus: vi.fn(() => of({ linked: false, nonce: 'link' })),
    linkGoogle: vi.fn(() => of({ linked: true })),
  };
  const loginWithGoogle = vi.fn();
  const load = vi.fn();
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      {
        provide: ActivatedRoute,
        useValue: { snapshot: { queryParamMap: { get: () => '//evil.example' } } },
      },
      { provide: Api, useValue: api },
      { provide: AuthSession, useValue: { loginWithGoogle } },
      { provide: HeaderMenuSession, useValue: { load } },
      { provide: ProjectSession, useValue: { load } },
    ],
  });
  const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
  return { api, initialize, renderButton, loginWithGoogle, load, navigate, sdk };
}

it('keeps email login, retries unlinked Google login and ignores duplicate and stale callbacks', async () => {
  const { initialize, loginWithGoogle, load, navigate, api } = setup();
  const pending = new Subject();
  loginWithGoogle.mockReturnValueOnce(throwError(() => ({ status: 401 }))).mockReturnValue(pending);
  const f = TestBed.createComponent(Login);
  f.detectChanges();
  await f.whenStable();
  expect(f.componentInstance.useFirebase).toBe(true);
  expect(initialize.mock.calls[0][0]).toMatchObject({ nonce: 'challenge', auto_select: false });
  expect(loginWithGoogle).not.toHaveBeenCalled();
  const old = initialize.mock.calls[0][0].callback;
  old({ credential: 'token' });
  f.detectChanges();
  expect(f.nativeElement.textContent).toContain('連携');
  f.nativeElement.querySelector('app-google-button button').click();
  await f.whenStable();
  expect(api.googleChallenge).toHaveBeenCalledTimes(2);
  old({ credential: 'old' });
  const current = initialize.mock.calls[1][0].callback;
  current({ credential: 'fresh' });
  current({ credential: 'duplicate' });
  expect(loginWithGoogle).toHaveBeenCalledTimes(2);
  expect(loginWithGoogle).toHaveBeenLastCalledWith('fresh');
  pending.next({});
  expect(load).toHaveBeenCalledTimes(2);
  expect(navigate).toHaveBeenCalledWith('/');
});

it('retries SDK failure and link conflicts, then displays linked status', async () => {
  const { sdk, initialize, api } = setup();
  vi.stubGlobal('google', undefined);
  api.linkGoogle
    .mockReturnValueOnce(throwError(() => ({ status: 400 })))
    .mockReturnValueOnce(throwError(() => ({ status: 409 })));
  const f = TestBed.createComponent(GoogleButton);
  f.componentRef.setInput('clientId', 'web');
  f.componentRef.setInput('link', true);
  f.detectChanges();
  await vi.waitFor(() =>
    expect(document.querySelector('script[src*="accounts.google.com"]')).toBeTruthy(),
  );
  document.querySelector('script[src*="accounts.google.com"]')!.dispatchEvent(new Event('error'));
  await f.whenStable();
  vi.stubGlobal('google', sdk);
  for (let i = 0; i < 3; i++) {
    f.detectChanges();
    f.nativeElement.querySelector('button').click();
    await f.whenStable();
    initialize.mock.calls[i][0].callback({ credential: 'token' });
  }
  f.detectChanges();
  expect(f.nativeElement.textContent).toContain('連携済み');
  expect(api.linkGoogle).toHaveBeenCalledWith('token');
});

it('ignores credentials after destroy', async () => {
  const { initialize, loginWithGoogle } = setup();
  const f = TestBed.createComponent(Login);
  f.detectChanges();
  await f.whenStable();
  f.destroy();
  initialize.mock.calls[0][0].callback({ credential: 'token' });
  expect(loginWithGoogle).not.toHaveBeenCalled();
});

it('skips SDK initialization when already linked', () => {
  const { initialize, api } = setup();
  api.googleStatus.mockReturnValue(of({ linked: true, nonce: '' }));
  const f = TestBed.createComponent(GoogleButton);
  f.componentRef.setInput('clientId', 'web');
  f.componentRef.setInput('link', true);
  f.detectChanges();
  expect(f.nativeElement.textContent).toContain('連携済み');
  expect(initialize).not.toHaveBeenCalled();
});
