import { TestBed } from '@angular/core/testing';
import { ActivatedRoute } from '@angular/router';
import { Observable, of, Subject, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { NAVIGATE_OUT } from './navigate-out';
import { OAuthLink } from './oauth-link';
import { apple, github, type OAuthProvider, x } from './oauth-provider';

function setup(
  opts: {
    provider?: OAuthProvider;
    status?: Observable<{ linked: boolean }>;
    start?: () => Observable<{ url: string }>;
    query?: Record<string, string>;
  } = {},
) {
  const oauthStatus = vi.fn(() => opts.status ?? of({ linked: false }));
  const oauthLinkStart = vi.fn(opts.start ?? (() => of({ url: 'https://github.com/x' })));
  const navigate = vi.fn();
  TestBed.configureTestingModule({
    providers: [
      { provide: Api, useValue: { oauthStatus, oauthLinkStart } },
      { provide: NAVIGATE_OUT, useValue: navigate },
      {
        provide: ActivatedRoute,
        useValue: { snapshot: { queryParamMap: { get: (k: string) => opts.query?.[k] ?? null } } },
      },
    ],
  });
  const fixture = TestBed.createComponent(OAuthLink);
  fixture.componentRef.setInput('provider', opts.provider ?? github);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const button = () => el.querySelector('button');
  return { fixture, el, button, oauthStatus, oauthLinkStart, navigate };
}

describe('OAuthLink', () => {
  it('shows loading until the status arrives', () => {
    const status = new Subject<{ linked: boolean }>();
    const { fixture, el, button } = setup({ status });
    expect(el.textContent).toContain('読み込み中');
    expect(button()).toBeNull();
    status.next({ linked: true });
    fixture.detectChanges();
    expect(el.textContent).toContain('連携済み');
    expect(button()).toBeNull();
  });

  it('goes to GitHub once when linking', () => {
    const start = new Subject<{ url: string }>();
    const { fixture, button, oauthLinkStart, navigate } = setup({ start: () => start });
    button()!.click();
    fixture.detectChanges();
    expect(button()!.disabled).toBe(true);
    fixture.componentInstance.link();
    expect(oauthLinkStart).toHaveBeenCalledTimes(1);
    start.next({ url: 'https://github.com/x' });
    expect(navigate).toHaveBeenCalledWith('https://github.com/x');
  });

  it('can be used again when the page is restored from the history cache', () => {
    const { fixture, button } = setup();
    button()!.click();
    window.dispatchEvent(new Event('pageshow'));
    fixture.detectChanges();
    expect(button()!.disabled).toBe(false);
  });

  it('reports a failed start and allows a retry', () => {
    const { fixture, el, button, navigate } = setup({
      start: () => throwError(() => new Error('x')),
    });
    button()!.click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')).toBeTruthy();
    expect(button()!.disabled).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('reloads the status after a failure', () => {
    const { fixture, el, button, oauthStatus } = setup({
      status: throwError(() => new Error('x')),
    });
    expect(el.querySelector('[role="alert"]')).toBeTruthy();
    oauthStatus.mockReturnValue(of({ linked: true }));
    button()!.click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')).toBeNull();
    expect(el.textContent).toContain('連携済み');
  });

  it.each([
    [
      github,
      'github',
      'GitHub と連携',
      '下のボタンからご本人の GitHub アカウントを選択してください',
    ],
    [
      apple,
      'apple',
      'Apple と連携',
      'Apple の画面に出るアカウントが、ご本人のものか確かめてください',
    ],
    [
      x,
      'x',
      'X と連携',
      '違うときは許可せず、X でアカウントを切り替えてからやり直してください。ポストを見る権限も求められますが、読み取りません。',
    ],
  ])('asks about and starts with its own provider ($name)', (provider, key, label, hint) => {
    const { el, button, oauthStatus, oauthLinkStart } = setup({ provider });
    expect(oauthStatus).toHaveBeenCalledExactlyOnceWith(key);
    expect(button()!.textContent!.trim()).toBe(label);
    expect(el.textContent).toContain(hint);
    button()!.click();
    expect(oauthLinkStart).toHaveBeenCalledExactlyOnceWith(key);
  });

  it('names the linked account', () => {
    const { el } = setup({ provider: apple, status: of({ linked: true }) });
    expect(el.textContent).toContain('Apple アカウント連携済み');
  });

  it('shows the callback result of its own provider only', () => {
    const query = { apple: 'conflict' };
    expect(setup({ provider: github, query }).el.querySelector('[role="alert"]')).toBeNull();
    TestBed.resetTestingModule();
    const { el } = setup({ provider: apple, query });
    expect(el.querySelector('[role="alert"]')!.textContent).toContain('すでに連携済み');
  });
});
