import { TestBed } from '@angular/core/testing';
import { Observable, of, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthSession } from './auth-session';
import { TrialExpiry } from './trial-expiry';

const NOW = new Date('2026-12-26T05:00:00Z');
const END = '2026-12-26T05:05:00Z';
const refused = (status: number) => () => throwError(() => ({ status }));

describe('TrialExpiry', () => {
  let answer: () => Observable<unknown>;
  const ensureMe = vi.fn(() => answer());
  const ended = vi.fn();

  beforeEach(() => {
    vi.useFakeTimers({ now: NOW });
    ensureMe.mockClear();
    ended.mockClear();
    answer = refused(401);
    TestBed.configureTestingModule({
      providers: [{ provide: AuthSession, useValue: { ensureMe } }],
    });
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const watch = () => TestBed.inject(TrialExpiry).ended(END).subscribe(ended);
  const comeBack = () => document.dispatchEvent(new Event('visibilitychange'));

  it('asks the server at the end, and tells it once', () => {
    watch();
    comeBack();
    vi.advanceTimersByTime(5 * 60_000 - 1);
    expect(ensureMe).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(ensureMe).toHaveBeenCalledWith({ force: true });
    expect(ended).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(10 * 60_000);
    comeBack();
    expect(ended).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['the server still lets it in', () => of({ id: 1 })],
    ['the server cannot answer', refused(503)],
  ])('waits and asks again while %s', (_name, first) => {
    answer = first;
    watch();
    vi.advanceTimersByTime(5 * 60_000 + 59_999);
    expect(ensureMe).toHaveBeenCalledTimes(1);
    expect(ended).not.toHaveBeenCalled();
    answer = refused(401);
    vi.advanceTimersByTime(1);
    expect(ended).toHaveBeenCalledTimes(1);
  });

  it('asks when the tab is shown again after the end', () => {
    watch();
    vi.setSystemTime(new Date('2026-12-26T09:00:00Z')); // the timer slept with the machine
    const visible = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    comeBack();
    expect(ensureMe).not.toHaveBeenCalled();
    visible.mockReturnValue('visible');
    comeBack();
    expect(ended).toHaveBeenCalledTimes(1);
  });

  it('is told at once when the end is already past', () => {
    vi.setSystemTime(new Date('2026-12-26T09:00:00Z'));
    watch();
    vi.advanceTimersByTime(0);
    expect(ended).toHaveBeenCalledTimes(1);
  });
});
