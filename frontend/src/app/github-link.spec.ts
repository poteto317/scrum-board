import { TestBed } from '@angular/core/testing';
import { ActivatedRoute } from '@angular/router';
import { Observable, of, Subject, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { GitHubLink } from './github-link';
import { NAVIGATE_OUT } from './navigate-out';

function setup(opts: {
  status?: Observable<{ linked: boolean }>;
  start?: () => Observable<{ url: string }>;
  result?: string;
} = {}) {
  const githubStatus = vi.fn(() => opts.status ?? of({ linked: false }));
  const githubLinkStart = vi.fn(opts.start ?? (() => of({ url: 'https://github.com/x' })));
  const navigate = vi.fn();
  TestBed.configureTestingModule({
    providers: [
      { provide: Api, useValue: { githubStatus, githubLinkStart } },
      { provide: NAVIGATE_OUT, useValue: navigate },
      {
        provide: ActivatedRoute,
        useValue: { snapshot: { queryParamMap: { get: () => opts.result ?? null } } },
      },
    ],
  });
  const fixture = TestBed.createComponent(GitHubLink);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const button = () => el.querySelector('button');
  return { fixture, el, button, githubStatus, githubLinkStart, navigate };
}

describe('GitHubLink', () => {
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
    const { fixture, button, githubLinkStart, navigate } = setup({ start: () => start });
    button()!.click();
    fixture.detectChanges();
    expect(button()!.disabled).toBe(true);
    fixture.componentInstance.link();
    expect(githubLinkStart).toHaveBeenCalledTimes(1);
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
    const { fixture, el, button, githubStatus } = setup({
      status: throwError(() => new Error('x')),
    });
    expect(el.querySelector('[role="alert"]')).toBeTruthy();
    githubStatus.mockReturnValue(of({ linked: true }));
    button()!.click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')).toBeNull();
    expect(el.textContent).toContain('連携済み');
  });

  it('shows the callback result', () => {
    const { el } = setup({ result: 'conflict' });
    expect(el.querySelector('[role="alert"]')!.textContent).toContain('すでに連携済み');
  });
});
