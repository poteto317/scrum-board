import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AuthSession } from './auth-session';
import { HeaderMenuSession } from './header-menu-session';
import { Login } from './login';
import { ProjectSession } from './project-session';

describe('Trying without an account, on the login page', () => {
  let http: HttpTestingController;

  function setup(config: Record<string, unknown> | null, query: Record<string, string> = {}) {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: { get: (k: string) => query[k] ?? null } } },
        },
      ],
    });
    http = TestBed.inject(HttpTestingController);
    const loadProjects = vi
      .spyOn(TestBed.inject(ProjectSession), 'load')
      .mockReturnValue(undefined);
    vi.spyOn(TestBed.inject(HeaderMenuSession), 'load').mockReturnValue(undefined);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const f = TestBed.createComponent(Login);
    f.detectChanges();
    const request = http.expectOne('/api/public-config');
    if (config) request.flush({ publicOrigin: '', ...config });
    else request.flush(null, { status: 500, statusText: '' });
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    const button = () => el.querySelector<HTMLButtonElement>('app-trial-start button');
    const start = () => {
      button()!.click();
      f.detectChanges();
      return http.expectOne('/api/auth/trial');
    };
    const status = () => el.querySelector('app-trial-start [role="status"]')?.textContent;
    const alert = () => el.querySelector('[role="alert"]')?.textContent?.trim();
    return { f, el, button, start, status, alert, navigate, loadProjects };
  }
  afterEach(() => http.verify());

  it.each([[{}], [{ signup: true }], [null]])('is not offered with %o', (config) => {
    expect(setup(config).button()).toBeNull();
  });

  it('starts, and goes to the board whatever page was asked for', () => {
    const { f, el, button, start, status, navigate, loadProjects } = setup(
      { trial: true, githubLogin: true },
      { returnUrl: '/items/1' },
    );
    expect(status()).toBe('');
    const request = start();
    expect(request.request.body).toEqual({});
    expect(status()).toBe('見本を準備しています…');
    expect([...el.querySelectorAll('button')].map((b) => b.disabled)).toEqual([true, true, true]);
    f.componentInstance.submit();
    button()!.click();
    const user = { id: 9, displayName: 'お試し', trialEndsAt: '2026-12-26T05:05:00Z' };
    request.flush(user);
    expect(TestBed.inject(AuthSession).user()).toEqual(user);
    expect(loadProjects).toHaveBeenCalled();
    expect(navigate).toHaveBeenCalledExactlyOnceWith('/');
  });

  it.each([
    [429, { code: 'trial_daily_limit', message: '本日の受け付けは終了しました。' }, '本日の'],
    [429, '<html>', '混み合っています。少し待ってから'],
    [502, '<html>', '通信に失敗しました'],
  ])('shows why it was refused: %s %o', (statusCode, body, message) => {
    const { f, button, start, status, alert } = setup({ trial: true });
    start().flush(body, { status: statusCode, statusText: '' });
    f.detectChanges();
    expect(alert()).toContain(message);
    expect(status()).toBe('');
    expect(button()!.disabled).toBe(false);
    start().flush({ id: 9 });
    f.detectChanges();
    expect(alert()).toBeUndefined();
  });

  it('tells that a trial ended', () => {
    expect(setup({ trial: true }, { trial: 'ended' }).alert()).toBe('お試しの期限が切れました。');
  });
});
