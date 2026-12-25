import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthSession } from './auth-session';
import { apiWriteInterceptor } from './api-write.interceptor';
import { TodoCount } from './todo-count';

describe('TodoCount', () => {
  const url = '/api/todo-count';
  const auth = { user: signal({ id: 1 }), status: signal('authenticated') };
  let fixture: ComponentFixture<TodoCount>;
  let http: HttpTestingController;

  function display() {
    fixture.detectChanges();
    return fixture.nativeElement.textContent.trim();
  }

  const names = () =>
    ['aria-label', 'title'].map((name) => fixture.nativeElement.getAttribute(name));

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    auth.status.set('authenticated');
    auth.user.set({ id: 1 });
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([apiWriteInterceptor])),
        provideHttpClientTesting(),
        { provide: AuthSession, useValue: auth },
      ],
    });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(TodoCount);
    fixture.detectChanges();
  });

  afterEach(() => {
    fixture.destroy();
    vi.restoreAllMocks();
    vi.useRealTimers();
    http.verify();
  });

  it('distinguishes loading and errors from zero and recovers on the next poll', () => {
    expect(display()).toBe('—');
    expect(names()).toEqual(Array(2).fill('全プロジェクトのTodo件数 —'));
    http.expectOne({ method: 'GET', url }).flush(null, { status: 500, statusText: 'Error' });
    expect(display()).toBe('—');
    expect(names()).toEqual(Array(2).fill('全プロジェクトのTodo件数 —'));
    vi.advanceTimersByTime(30000);
    http.expectOne(url).flush({ count: 0 });
    expect(display()).toBe('');
    expect(fixture.nativeElement.hidden).toBe(true);
    expect(fixture.nativeElement.hasAttribute('aria-label')).toBe(false);
    vi.advanceTimersByTime(30000);
    http.expectOne(url).flush({ count: 2 });
    expect(display()).toContain('Todo 2');
    expect(fixture.nativeElement.hidden).toBe(false);
  });

  it('shows only the Todo count for all projects', () => {
    http.expectOne(url).flush({ count: 2, doing: 3, review: 1 });
    fixture.detectChanges();
    expect(names()).toEqual(Array(2).fill('全プロジェクトのTodo 2件'));
    const parts = Array.from(fixture.nativeElement.children, (el: Element) => el.textContent);
    expect(parts).toEqual(['全プロジェクト', 'Todo 2']);
    expect(display()).not.toMatch(/合計|Doing|Review/);
  });

  it('stays hidden without Todo even when Doing or Review has items', () => {
    http.expectOne(url).flush({ count: 0, doing: 3, review: 2 });
    expect(display()).toBe('');
    expect(fixture.nativeElement.hidden).toBe(true);
    expect(fixture.nativeElement.hasAttribute('aria-label')).toBe(false);
    expect(fixture.nativeElement.hasAttribute('title')).toBe(false);
  });

  it.each(['/api/item-search', '/api/items/proofread'])('does not refetch after %s', (path) => {
    http.expectOne(url).flush({ count: 3 });
    TestBed.inject(HttpClient).post(path, {}).subscribe();
    http.expectOne(path).flush({});
    http.expectNone(url);
    expect(display()).toContain('Todo 3');
  });

  it('supersedes an in-flight read only after a successful API write', () => {
    const pending = http.expectOne(url);
    const client = TestBed.inject(HttpClient);
    client.post('/api/items', {}).subscribe({ error: () => {} });
    http.expectOne('/api/items').flush(null, { status: 400, statusText: 'Invalid' });
    expect(pending.cancelled).toBe(false);
    http.expectNone(url);
    client.patch('/api/items/1', {}).subscribe();
    http.expectOne('/api/items/1').flush({});
    expect(pending.cancelled).toBe(true);
    http.expectOne(url).flush({ count: 12 });
    expect(display()).toContain('Todo 12');
  });

  it('clears the previous count on subject change and cancels reads on logout', () => {
    http.expectOne(url).flush({ count: 3 });
    expect(display()).toContain('Todo 3');
    auth.user.set({ id: 2 });
    expect(display()).toBe('—');
    const pending = http.expectOne(url);
    auth.status.set('anonymous');
    fixture.detectChanges();
    expect(pending.cancelled).toBe(true);
    vi.advanceTimersByTime(30000);
    http.expectNone(url);
  });

  it('pauses polling while hidden, refreshes on return and stops on destroy', () => {
    http.expectOne(url).flush({ count: 1 });
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    document.dispatchEvent(new Event('visibilitychange'));
    vi.advanceTimersByTime(60000);
    http.expectNone(url);
    hidden.mockReturnValue(false);
    document.dispatchEvent(new Event('visibilitychange'));
    const pending = http.expectOne(url);
    fixture.destroy();
    expect(pending.cancelled).toBe(true);
    vi.advanceTimersByTime(30000);
    http.expectNone(url);
  });
});
