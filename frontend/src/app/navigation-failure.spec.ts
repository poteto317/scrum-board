import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './app';
import { AuthSession } from './auth-session';
import { NAVIGATE_OUT } from './navigate-out';
import { NavigationFailure } from './navigation-failure';

@Component({ template: '' })
class Screen {}

const missing = () => Promise.reject(new TypeError('Failed to fetch dynamically imported module'));

describe('NavigationFailure', () => {
  const navigateOut = vi.fn();
  let router: Router;

  beforeEach(() => {
    navigateOut.mockReset();
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          { path: '', component: Screen },
          { path: 'login', component: Screen },
          { path: 'old', loadComponent: missing },
        ]),
        { provide: NAVIGATE_OUT, useValue: navigateOut },
      ],
    });
    router = TestBed.inject(Router);
  });

  function setup() {
    const f = TestBed.createComponent(NavigationFailure);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    const fail = async (url = '/old') => {
      await expect(router.navigateByUrl(url)).rejects.toThrow('dynamically imported');
      f.detectChanges();
    };
    const press = (label: string) => {
      [...el.querySelectorAll('button')].find((b) => b.textContent === label)!.click();
      f.detectChanges();
    };
    return { f, fail, press, alert: () => el.querySelector('[role="alert"]') };
  }

  it('says that the page could not be opened, and does not reload by itself', async () => {
    const { fail, alert } = setup();
    expect(alert()).toBeNull();
    await fail();
    expect(alert()?.textContent).toContain('画面を開けませんでした。');
    expect(alert()?.textContent).toContain('保存していない入力は消えます。');
    expect(navigateOut).not.toHaveBeenCalled();
  });

  it('opens the page that was asked for with a full page load', async () => {
    const { fail, press } = setup();
    await fail('/old?project=3#part');
    press('開き直す');
    expect(navigateOut).toHaveBeenCalledExactlyOnceWith('/old?project=3#part');
  });

  it('makes a new alert for each failure, so that it is read again', async () => {
    const { fail, alert } = setup();
    await fail();
    const first = alert();
    await fail();
    expect(alert()).not.toBeNull();
    expect(alert()).not.toBe(first);
  });

  it('goes away when the next navigation starts', async () => {
    const { f, fail, alert } = setup();
    await fail();
    const next = router.navigateByUrl('/login');
    f.detectChanges();
    expect(alert()).toBeNull();
    await next;
  });

  it('can be closed, and gives the focus back', async () => {
    const link = document.body.appendChild(document.createElement('button'));
    try {
      const { f, fail, press, alert } = setup();
      document.body.appendChild(f.nativeElement);
      link.focus();
      await fail();
      f.nativeElement.querySelector('.secondary').focus();
      const focus = vi.spyOn(link, 'focus');
      press('閉じる');
      expect(focus).toHaveBeenCalledExactlyOnceWith({ preventScroll: true });
      expect(alert()).toBeNull();
      expect(document.activeElement).toBe(link);
      expect(navigateOut).not.toHaveBeenCalled();
    } finally {
      link.remove();
    }
  });

  it.each(['anonymous', 'authenticated'] as const)('is part of the app when %s', async (status) => {
    TestBed.inject(AuthSession).status.set(status);
    const f = TestBed.createComponent(App);
    f.detectChanges();
    await expect(router.navigateByUrl('/old')).rejects.toThrow();
    f.detectChanges();
    expect(f.nativeElement.querySelector('app-navigation-failure [role="alert"]')).not.toBeNull();
  });
});
