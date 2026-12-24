import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, Router, provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { routes } from './app.routes';
import { guestGuard } from './auth.guard';
import { AuthSession } from './auth-session';
import { HeaderMenuSession } from './header-menu-session';
import { ProjectSession } from './project-session';
import { SignUp } from './sign-up';

describe('SignUp page', () => {
  let http: HttpTestingController;

  function setup(query: Record<string, string> = {}) {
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
    const loadMenu = vi.spyOn(TestBed.inject(HeaderMenuSession), 'load').mockReturnValue(undefined);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const f = TestBed.createComponent(SignUp);
    document.body.append(f.nativeElement);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    const config = () => http.expectOne('/api/public-config');
    const type = (id: string, value: string) => {
      const input = el.querySelector<HTMLInputElement>(id)!;
      input.value = value;
      input.dispatchEvent(new Event('input'));
    };
    const fill = (name = 'taro', password = 'correct horse') => {
      type('#signup-name', name);
      type('#signup-password', password);
    };
    const submit = () => {
      el.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
      f.detectChanges();
    };
    const open = () => {
      config().flush({ publicOrigin: '', signup: true });
      f.detectChanges();
    };
    const alert = () => el.querySelector('[role="alert"]')?.textContent?.trim();
    return { f, el, config, type, fill, submit, open, alert, navigate, loadProjects, loadMenu };
  }

  afterEach(() => {
    http.verify();
    document.body.replaceChildren();
  });

  it('creates the account, logs in and goes on', () => {
    const { el, open, type, fill, submit, navigate, loadProjects, loadMenu } = setup({
      returnUrl: '/items/1',
    });
    open();
    expect(el.querySelector('a')!.getAttribute('href')).toBe('/login?returnUrl=%2Fitems%2F1');
    expect(el.querySelector('#signup-name')!.getAttribute('autocomplete')).toBe('username');
    expect(el.querySelector('#signup-password')!.getAttribute('autocomplete')).toBe('new-password');
    fill();
    type('#signup-display-name', '太郎');
    submit();
    submit(); // a second click while waiting sends nothing
    const sent = http.expectOne('/api/auth/signup');
    expect(sent.request.body).toEqual({
      loginName: 'taro',
      password: 'correct horse',
      displayName: '太郎',
    });
    sent.flush({ id: 5, loginName: 'taro', displayName: '太郎', role: 'member', disabled: false });
    expect(TestBed.inject(AuthSession).user()?.id).toBe(5);
    expect(loadProjects).toHaveBeenCalled();
    expect(loadMenu).toHaveBeenCalledWith({ force: true });
    expect(navigate).toHaveBeenCalledWith('/items/1');
  });

  it('points at the field to correct without sending', () => {
    const { el, open, fill, submit, alert } = setup();
    open();
    fill('taro', 'short');
    submit();
    const password = el.querySelector('#signup-password')!;
    expect(alert()).toContain('入力内容を確認');
    expect(document.activeElement).toBe(password);
    expect(password.getAttribute('aria-invalid')).toBe('true');
    const hint = el.querySelector('#' + password.getAttribute('aria-describedby'))!;
    expect(hint.textContent).toContain('8文字以上にしてください');
    expect(el.querySelector('#signup-name')!.hasAttribute('aria-invalid')).toBe(false);
  });

  it('shows why the server refused and keeps the input', () => {
    const { f, el, open, fill, submit, alert } = setup();
    open();
    fill();
    submit();
    http
      .expectOne('/api/auth/signup')
      .flush(
        { code: 'login_name_taken', message: '使えません。' },
        { status: 409, statusText: '' },
      );
    f.detectChanges();
    expect(alert()).toBe('使えません。');
    expect(el.querySelector<HTMLInputElement>('#signup-name')!.value).toBe('taro');
    submit();
    http
      .expectOne('/api/auth/signup')
      .flush('<html>429</html>', { status: 429, statusText: 'Too Many Requests' });
    f.detectChanges();
    expect(alert()).toContain('混み合っています');
  });

  it.each([0, 500, 503])('says the account may exist after status %i', (status) => {
    const { f, open, fill, submit, alert } = setup();
    open();
    fill();
    submit();
    const sent = http.expectOne('/api/auth/signup');
    if (status === 0) sent.error(new ProgressEvent('error'));
    else sent.flush({ message: 'x' }, { status, statusText: 'x' });
    f.detectChanges();
    expect(alert()).toContain('先にログインを試してください');
  });

  it('shows the words of the server when sign-ups are busy', () => {
    const { f, open, fill, submit, alert } = setup();
    open();
    fill();
    submit();
    http
      .expectOne('/api/auth/signup')
      .flush({ code: 'signup_busy', message: '混み合い' }, { status: 503, statusText: 'x' });
    f.detectChanges();
    expect(alert()).toContain('混み合い');
  });

  it('shows the password on request', () => {
    const { f, el, open } = setup();
    open();
    const password = el.querySelector<HTMLInputElement>('#signup-password')!;
    expect(password.type).toBe('password');
    el.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    f.detectChanges();
    expect(password.type).toBe('text');
  });

  it('says when sign-up is closed, and offers to load again when that is unknown', () => {
    const { f, el, config } = setup();
    expect(el.querySelector('form, a, button')).toBeNull();
    config().flush('', { status: 500, statusText: 'x' });
    f.detectChanges();
    expect(el.textContent).toContain('読み込めませんでした。');
    el.querySelector('button')!.click();
    config().flush({ publicOrigin: '' });
    f.detectChanges();
    expect(el.textContent).toContain('会員登録は受け付けていません。');
    expect(el.querySelector('form')).toBeNull();
    expect(el.querySelector('a')!.getAttribute('href')).toBe('/login');
  });
});

it('/signup is for guests only', () => {
  expect(routes.find((r) => r.path === 'signup')?.canActivate).toEqual([guestGuard]);
});
