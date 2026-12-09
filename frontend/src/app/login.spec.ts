import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Login } from './login';
import { AuthSession } from './auth-session';
import { ProjectSession } from './project-session';
import { HeaderMenuSession } from './header-menu-session';
import { Api } from './api';

describe('Login page', () => {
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
    f.componentInstance.submit();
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
});
