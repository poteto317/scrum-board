import { describe, expect, it } from 'vitest';
import { mergeReorderedCards } from './backlog-reorder-merge';
import { Item } from './models';

const card = (id: number, backlogPosition: number, title = `c${id}`): Item =>
  ({ id, number: id, columnId: 1, title, backlogPosition }) as Item;

describe('mergeReorderedCards (PUT /api/backlog/order returns only the changed cards)', () => {
  const current = [card(2, 0), card(1, 1), card(3, 2)];

  it('keeps the list as it is for an empty response', () => {
    const merged = mergeReorderedCards(current, []);
    expect(merged).toEqual(current);
    expect(merged).not.toBe(current);
  });

  it('replaces only the returned cards and keeps the current order', () => {
    const merged = mergeReorderedCards(current, [card(2, 0, 'server-2'), card(1, 1, 'server-1')]);
    expect(merged.map((c) => c.id)).toEqual([2, 1, 3]);
    expect(merged.map((c) => c.title)).toEqual(['server-2', 'server-1', 'c3']);
  });

  it('merges into the list as it is at response time, not the list sent with the request', () => {
    const changedWhileWaiting = [card(2, 0), card(1, 1), card(3, 2), card(9, 3, 'added meanwhile')];
    const merged = mergeReorderedCards(changedWhileWaiting, [card(1, 1, 'server-1')]);
    expect(merged.map((c) => c.id)).toEqual([2, 1, 3, 9]);
    expect(merged[3].title).toBe('added meanwhile');
  });

  it('keeps the list\'s own backlogPosition (client index base) for replaced cards', () => {
    const merged = mergeReorderedCards(current, [card(1, 7, 'server-1')]);
    expect(merged[1].title).toBe('server-1');
    expect(merged[1].backlogPosition).toBe(1);
  });

  it('ignores returned ids the list does not hold', () => {
    const merged = mergeReorderedCards(current, [card(77, 0, 'gone')]);
    expect(merged).toEqual(current);
  });

  it('also works when the response carries every card (staged deploy)', () => {
    const all = [card(2, 0, 's2'), card(1, 1, 's1'), card(3, 2, 's3')];
    expect(mergeReorderedCards(current, all).map((c) => c.title)).toEqual(['s2', 's1', 's3']);
  });
});
