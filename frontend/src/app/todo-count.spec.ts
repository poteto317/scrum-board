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
    http.expectOne({ method: 'GET', url }).flush(null, { status: 500, statusText: 'Error' });
    expect(display()).toBe('—');
    vi.advanceTimersByTime(30000);
    http.expectOne(url).flush({ count: 0 });
    expect(display()).toBe('');
    expect(fixture.nativeElement.hidden).toBe(true);
    expect(fixture.nativeElement.hasAttribute('aria-label')).toBe(false);
    vi.advanceTimersByTime(30000);
    http.expectOne(url).flush({ count: 2, doing: 0, review: 1 });
    fixture.detectChanges();
    expect(fixture.nativeElement.hidden).toBe(false);
    expect(fixture.nativeElement.getAttribute('aria-label')).toBe('全プロジェクトのTodo 2件、Review 1件');
    expect(display()).toContain('Todo 2');
    expect(display()).toContain('Review 1');
    expect(display()).not.toContain('Doing');
  });

  it('shows Doing and Review even without Todo', () => {
    http.expectOne(url).flush({ count: 0, doing: 3, review: 2 });
    fixture.detectChanges();
    const labels = Array.from(fixture.nativeElement.children, (el: Element) => el.textContent);
    expect(labels).toEqual(['全プロジェクト合計', 'Doing 3', 'Review 2']);
    expect(display()).not.toContain('Todo');
    expect(fixture.nativeElement.getAttribute('title')).toBe('全プロジェクトのDoing 3件、Review 2件');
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
