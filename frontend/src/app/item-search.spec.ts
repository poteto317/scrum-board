import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AuthSession } from './auth-session';
import { ItemSearch } from './item-search';
import { ProjectSession } from './project-session';

const endpoint = '/api/item-search';
const result = {
  items: [{ projectId: 2, number: 9, title: '調査', archived: true }],
  hasMore: true,
};

function setup() {
  vi.useFakeTimers();
  const activeId = signal(2);
  const user = signal({ id: 1, role: 'member' });
  TestBed.configureTestingModule({
    providers: [
      provideHttpClient(),
      provideHttpClientTesting(),
      provideRouter([]),
      { provide: AuthSession, useValue: { user, status: signal('authenticated') } },
      {
        provide: ProjectSession,
        useValue: {
          activeId,
          switching: signal(false),
          projects: signal([
            { id: 2, name: '開発' },
            { id: 3, name: '次' },
          ]),
        },
      },
    ],
  });
  const http = TestBed.inject(HttpTestingController);
  const fixture = TestBed.createComponent(ItemSearch);
  const render = () => fixture.detectChanges();
  render();
  const root: HTMLElement = fixture.nativeElement;
  const trigger = root.querySelector<HTMLButtonElement>('button[aria-label="チケットを検索"]')!;
  const dialog = root.querySelector('dialog')!;
  dialog.showModal = () => (dialog.open = true);
  dialog.close = () => (dialog.open = false);
  trigger.click();
  render();
  const input = dialog.querySelector('input')!;
  function type(value: string, delay = 250) {
    input.value = value;
    input.dispatchEvent(new Event('input'));
    vi.advanceTimersByTime(delay);
    render();
  }
  return { activeId, user, http, render, trigger, dialog, input, type };
}

afterEach(() => {
  vi.useRealTimers();
  TestBed.inject(HttpTestingController).verify();
});

describe('ItemSearch', () => {
  it('waits for composition and 250ms of idle time, links by project and number', () => {
    const { dialog, input, type, http, render } = setup();
    expect(document.activeElement).toBe(input);
    expect(dialog.textContent).toContain('開発');
    type('　 ');
    input.dispatchEvent(new Event('compositionstart'));
    type('調');
    input.dispatchEvent(new Event('compositionend'));
    vi.advanceTimersByTime(100);
    type(' 調査 ', 249);
    http.expectNone(endpoint);
    vi.advanceTimersByTime(1);
    const request = http.expectOne(endpoint);
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ projectId: 2, query: '調査' });
    request.flush(result);
    render();
    expect(dialog.textContent).toContain('アーカイブ');
    expect(dialog.textContent).toContain('絞り込');
    const link = dialog.querySelector('a')!;
    expect(link.getAttribute('href')).toBe('/items/9?project=2');
    vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    link.click();
    expect(dialog.open).toBe(false);
  });

  it('cancels immediately on edits, distinguishes loading, failure and no matches', () => {
    const { type, http, dialog, render } = setup();
    type('a');
    expect(dialog.textContent).toContain('検索中');
    const first = http.expectOne(endpoint);
    type('b', 0);
    expect(first.cancelled).toBe(true);
    vi.advanceTimersByTime(250);
    http.expectOne(endpoint).flush({}, { status: 500, statusText: 'error' });
    render();
    expect(dialog.textContent).toContain('失敗');
    type('c');
    http.expectOne(endpoint).flush({ items: [], hasMore: false });
    render();
    expect(dialog.textContent).toContain('見つかりません');
    type('d');
    http.expectOne(endpoint).flush(result);
    render();
    type('');
    expect(dialog.querySelector('a')).toBeNull();
  });

  it('cancels the debounce on close and rejects oversized searches locally', () => {
    const { type, http, dialog, trigger, render } = setup();
    type('a', 249);
    dialog.querySelector('button')!.click();
    trigger.click();
    render();
    type('あ'.repeat(201));
    expect(dialog.textContent).toContain('200文字');
    type('語　'.repeat(21));
    expect(dialog.textContent).toContain('20語');
    http.expectNone(endpoint);
  });

  it('closes and cancels on navigation within the same project', async () => {
    const { type, http, dialog } = setup();
    type('検索');
    const request = http.expectOne(endpoint);
    vi.useRealTimers();
    await TestBed.inject(Router).navigateByUrl('/?project=2');
    expect(dialog.open).toBe(false);
    expect(request.cancelled).toBe(true);
  });

  it.each(['project', 'user', 'cancel'])('clears and cancels on %s', (change) => {
    const { activeId, user, type, http, dialog, input, trigger, render } = setup();
    type('a');
    const request = http.expectOne(endpoint);
    if (change === 'project') activeId.set(3);
    if (change === 'user') user.set({ id: 2, role: 'member' });
    if (change === 'cancel') dialog.dispatchEvent(new Event('cancel'));
    render();
    expect(request.cancelled).toBe(true);
    expect(dialog.open).toBe(false);
    expect(document.activeElement).toBe(trigger);
    trigger.click();
    render();
    expect(input.value).toBe('');
    expect(dialog.querySelector('a')).toBeNull();
  });
});
