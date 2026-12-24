import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, provideRouter } from '@angular/router';
import { NAVIGATE_OUT } from './navigate-out';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Login } from './login';
import { AuthSession } from './auth-session';
import { ProjectSession } from './project-session';
import { HeaderMenuSession } from './header-menu-session';
import { Api } from './api';
import { FIREBASE_LOGIN_FAILED } from './firebase-sign-in';

describe('Login page', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('has labeled fields and role=alert on error', async () => {
    TestBed.configureTestingModule({
      imports: [Login],
      providers: [
        provideRouter([{ path: 'login', component: Login }]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: AuthSession,
          useValue: {
            login: () => ({
              subscribe: (h: { error: (e: unknown) => void }) =>
                h.error({ error: { message: 'ログインに失敗しました。' } }),
            }),
          },
        },
        { provide: ProjectSession, useValue: { load: () => undefined } },
        { provide: HeaderMenuSession, useValue: { load: () => undefined } },
        { provide: Api, useValue: { publicConfig: () => of({ publicOrigin: '' }) } },
      ],
    });
    const f = TestBed.createComponent(Login);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    expect(el.querySelector('label[for="login-name"]')).toBeTruthy();
    expect(el.querySelector('label[for="login-password"]')).toBeTruthy();
    f.componentInstance.form.setValue({ loginName: 'a', password: 'b' });
    const submitted = el.querySelector('form')!.dispatchEvent(
      new Event('submit', { bubbles: true, cancelable: true }),
    );
    expect(submitted).toBe(false);
    f.detectChanges();
    const alert = el.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('ログインに失敗');
  });

  it('shows a message when submit is empty and syncs DOM autofill into controls', async () => {
    TestBed.configureTestingModule({
      imports: [Login],
      providers: [
        provideRouter([{ path: 'login', component: Login }]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: AuthSession,
          useValue: {
            login: () => ({
              subscribe: (h: { next: (u: unknown) => void }) =>
                h.next({
                  id: 1,
                  loginName: 'kanban',
                  displayName: 'kanban',
                  role: 'admin',
                  disabled: false,
                }),
            }),
          },
        },
        { provide: ProjectSession, useValue: { load: () => undefined } },
        { provide: HeaderMenuSession, useValue: { load: () => undefined } },
        { provide: Api, useValue: { publicConfig: () => of({ publicOrigin: '' }) } },
      ],
    });
    const f = TestBed.createComponent(Login);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    f.componentInstance.submit();
    f.detectChanges();
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('入力してください');

    const name = el.querySelector('#login-name') as HTMLInputElement;
    const pass = el.querySelector('#login-password') as HTMLInputElement;
    name.value = 'kanban';
    pass.value = 'secret-pass';
    expect(f.componentInstance.form.getRawValue()).toEqual({ loginName: '', password: '' });
    f.componentInstance.submit();
    f.detectChanges();
    expect(f.componentInstance.form.getRawValue()).toEqual({
      loginName: 'kanban',
      password: 'secret-pass',
    });
    expect(f.componentInstance.error()).toBe('');
  });

  it('uses Firebase path when public-config includes firebase', async () => {
    const loginWithFirebase = vi.fn(() =>
      of({ id: 1, loginName: 'admin', displayName: 'admin', role: 'admin', disabled: false }),
    );
    TestBed.configureTestingModule({
      imports: [Login],
      providers: [
        provideRouter([{ path: 'login', component: Login }]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: AuthSession,
          useValue: { loginWithFirebase, login: vi.fn() },
        },
        { provide: ProjectSession, useValue: { load: () => undefined } },
        { provide: HeaderMenuSession, useValue: { load: () => undefined } },
        {
          provide: Api,
          useValue: {
            publicConfig: () =>
              of({
                publicOrigin: '',
                firebase: {
                  apiKey: 'test-key',
                  authDomain: 'x.firebaseapp.com',
                  projectId: 'proj',
                },
              }),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Login);
    f.detectChanges();
    expect(f.componentInstance.useFirebase).toBe(true);
    const el = f.nativeElement as HTMLElement;
    expect(el.querySelector('label[for="login-name"]')?.textContent).toContain('メール');
  });

  it('shows mapped Firebase Error.message instead of the generic communication error', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        ok: false,
        json: async () => ({ error: { message: 'INVALID_PASSWORD' } }),
      })),
    );
    TestBed.configureTestingModule({
      imports: [Login],
      providers: [
        provideRouter([{ path: 'login', component: Login }]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: AuthSession,
          useValue: { loginWithFirebase: vi.fn(), login: vi.fn() },
        },
        { provide: ProjectSession, useValue: { load: () => undefined } },
        { provide: HeaderMenuSession, useValue: { load: () => undefined } },
        {
          provide: Api,
          useValue: {
            publicConfig: () =>
              of({
                publicOrigin: '',
                firebase: {
                  apiKey: 'test-key',
                  authDomain: 'x.firebaseapp.com',
                  projectId: 'proj',
                },
              }),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Login);
    f.detectChanges();
    f.componentInstance.form.setValue({ loginName: 'a@b.c', password: 'bad' });
    f.componentInstance.submit();
    await vi.waitFor(() => {
      expect(f.componentInstance.error()).toBe(FIREBASE_LOGIN_FAILED);
    });
    expect(f.componentInstance.error()).not.toContain('通信に失敗');
    expect(f.componentInstance.error()).not.toContain('INVALID_PASSWORD');
  });
});

describe('Login page with GitHub', () => {
  function setup(query: Record<string, string>, config: object = { githubLogin: true }) {
    const navigate = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: { get: (k: string) => query[k] ?? null } } },
        },
        { provide: NAVIGATE_OUT, useValue: navigate },
        { provide: AuthSession, useValue: {} },
        { provide: ProjectSession, useValue: { load: () => undefined } },
        { provide: HeaderMenuSession, useValue: { load: () => undefined } },
        { provide: Api, useValue: { publicConfig: () => of({ publicOrigin: '', ...config }) } },
      ],
    });
    const f = TestBed.createComponent(Login);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    return { el, navigate, button: () => el.querySelector<HTMLButtonElement>('.github-login') };
  }

  it('starts the GitHub flow with the return URL', () => {
    const { button, navigate } = setup({ returnUrl: '/items/1' });
    button()!.click();
    expect(navigate).toHaveBeenCalledWith('/api/auth/github/start?returnUrl=%2Fitems%2F1');
  });

  it('is offered together with the Firebase form and hidden when not configured', () => {
    const firebase = { apiKey: 'k', authDomain: 'd', projectId: 'p' };
    expect(setup({}, { githubLogin: true, firebase }).button()).toBeTruthy();
    TestBed.resetTestingModule();
    expect(setup({}, {}).button()).toBeNull();
  });

  it('shows why the GitHub login did not complete', () => {
    const { el } = setup({ github: 'failed' });
    expect(el.querySelector('[role="alert"]')!.textContent).toContain('GitHub ログインに失敗');
  });

  it('offers sign-up only when it is open, and passes the return URL on', () => {
    const link = (el: HTMLElement) => el.querySelector('a[href^="/signup"]')?.getAttribute('href');
    expect(link(setup({}, {}).el)).toBeUndefined();
    TestBed.resetTestingModule();
    expect(link(setup({}, { signup: true }).el)).toBe('/signup');
    TestBed.resetTestingModule();
    expect(link(setup({ returnUrl: '/items/1' }, { signup: true }).el)).toBe(
      '/signup?returnUrl=%2Fitems%2F1',
    );
  });
});
