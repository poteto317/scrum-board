import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ItemTitleLookup } from './item-title-lookup';

describe('ItemTitleLookup', () => {
  const itemTitles = vi.fn();
  let lookup: ItemTitleLookup;

  beforeEach(() => {
    vi.useFakeTimers();
    itemTitles.mockReset();
    itemTitles.mockImplementation((_project: number, numbers: number[]) =>
      of({ items: numbers.map((number) => ({ number, title: `t${number}` })) }),
    );
    TestBed.configureTestingModule({ providers: [{ provide: Api, useValue: { itemTitles } }] });
    lookup = TestBed.inject(ItemTitleLookup);
  });
  afterEach(() => {
    vi.useRealTimers();
    TestBed.resetTestingModule();
  });

  it('sends one request per project 300ms after the first call', () => {
    const got: string[][] = [];
    lookup.titles(1, [2, 1]).subscribe((m) => got.push([...m.values()]));
    vi.advanceTimersByTime(200);
    lookup.titles(1, [1, 3]).subscribe((m) => got.push([...m.values()]));
    lookup.titles(2, [9]).subscribe();
    vi.advanceTimersByTime(100);
    expect(itemTitles.mock.calls).toEqual([[1, [1, 2, 3]]]);
    expect(got.map((titles) => titles.sort())).toEqual([
      ['t1', 't2'],
      ['t1', 't3'],
    ]);
    vi.advanceTimersByTime(200);
    expect(itemTitles.mock.calls[1]).toEqual([2, [9]]);
  });

  it('drops the numbers of a cancelled caller and never sends an empty set', () => {
    lookup.titles(1, [1]).subscribe().unsubscribe();
    lookup.titles(1, []).subscribe();
    vi.advanceTimersByTime(300);
    expect(itemTitles).not.toHaveBeenCalled();
  });

  it('splits more than 100 numbers', () => {
    let size = 0;
    lookup
      .titles(
        1,
        Array.from({ length: 101 }, (_, i) => i + 1),
      )
      .subscribe((m) => (size = m.size));
    vi.advanceTimersByTime(300);
    expect(itemTitles).toHaveBeenCalledTimes(2);
    expect(size).toBe(101);
  });

  it('resolves to nothing when the request fails', () => {
    itemTitles.mockReturnValue(throwError(() => new Error('x')));
    let size: number | undefined;
    lookup.titles(1, [1]).subscribe((m) => (size = m.size));
    vi.advanceTimersByTime(300);
    expect(size).toBe(0);
  });
});
