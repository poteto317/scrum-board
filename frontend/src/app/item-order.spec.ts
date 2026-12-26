import { describe, expect, it } from 'vitest';
import {
  affectedColumnIds,
  applyFreeItemDrop,
  applyItemDrop,
  applyItemDropWithUpdatedSort,
  buildAllColumnsOffsetPayload,
  buildItemOrderPayload,
  columnIdFromDropListId,
  dropListIdForColumn,
  updatedAtAfterAll,
  placeBelowColumn,
  sortByUpdatedDesc,
} from './item-order';
import { Item } from './models';
import { itemFixture } from './test/item-fixture';

function card(id: number, columnId: number, position: number, offsetY = 0): Item {
  return itemFixture({
    id,
    projectId: 0,
    columnId,
    title: `c${id}`,
    position,
    backlogPosition: position,
    offsetY,
  });
}

describe('card-order helpers', () => {
  it('round-trips drop list ids and affected columns', () => {
    expect(dropListIdForColumn(9)).toBe('card-list-9');
    expect(columnIdFromDropListId('card-list-9')).toBe(9);
    expect(columnIdFromDropListId('other')).toBeNull();
    expect(affectedColumnIds(1, 1)).toEqual([1]);
    expect(affectedColumnIds(1, 2)).toEqual([1, 2]);
  });

  it('reorders within a column and builds a single-column payload', () => {
    const cards = [card(1, 1, 0), card(2, 1, 1), card(3, 2, 0)];
    const next = applyItemDrop(cards, 1, 1, 0, 1);
    expect(next?.map((c) => [c.id, c.columnId, c.position])).toEqual([
      [3, 2, 0],
      [2, 1, 0],
      [1, 1, 1],
    ]);
    expect(buildItemOrderPayload(next!, [1])).toEqual([{ columnId: 1, itemIds: [2, 1] }]);
  });

  it('moves across columns and returns null for no-op / bad indexes', () => {
    const cards = [card(1, 1, 0), card(2, 1, 1), card(3, 2, 0)];
    const next = applyItemDrop(cards, 1, 2, 0, 1);
    expect(next?.filter((c) => c.columnId === 1).map((c) => c.id)).toEqual([2]);
    expect(next?.filter((c) => c.columnId === 2).map((c) => c.id)).toEqual([3, 1]);
    expect(buildItemOrderPayload(next!, [1, 2])).toEqual([
      { columnId: 1, itemIds: [2] },
      { columnId: 2, itemIds: [3, 1] },
    ]);
    expect(applyItemDrop(cards, 1, 1, 0, 0)).toBeNull();
    expect(applyItemDrop(cards, 1, 1, -1, 0)).toBeNull();
    expect(applyItemDrop(cards, 1, 2, 0, 99)).toBeNull();
  });

  // Ids are creation order and positions are the board order; they only differ once cards have been
  // moved, so a sort by id (or no sort) must not pass for the sort by position.
  it('orders a column by position, not by id, when moving within it', () => {
    const cards = [card(1, 1, 20), card(2, 1, 10), card(3, 1, 0), card(4, 2, 0)];
    // Board order of column 1 is 3, 2, 1.
    const next = applyItemDrop(cards, 1, 1, 0, 1);
    expect(next?.filter((c) => c.columnId === 1).map((c) => [c.id, c.position])).toEqual([
      [2, 0],
      [3, 1],
      [1, 2],
    ]);
    expect(buildItemOrderPayload(next!, [1])).toEqual([{ columnId: 1, itemIds: [2, 3, 1] }]);
  });

  it('orders both columns by position, not by id, when moving across them', () => {
    const cards = [
      card(1, 1, 20), // column 1 reads 3, 2, 1
      card(2, 1, 10),
      card(3, 1, 0),
      card(4, 2, 50), // column 2 reads 6, 5, 4
      card(5, 2, 30),
      card(6, 2, 7),
    ];
    // Item 3 is first in column 1; dropped second in column 2 it lands between 6 and 5.
    const next = applyItemDrop(cards, 1, 2, 0, 1);
    expect(next?.filter((c) => c.columnId === 1).map((c) => c.id)).toEqual([2, 1]);
    expect(next?.filter((c) => c.columnId === 2).map((c) => c.id)).toEqual([6, 3, 5, 4]);
    expect(buildItemOrderPayload(next!, [1, 2])).toEqual([
      { columnId: 1, itemIds: [2, 1] },
      { columnId: 2, itemIds: [6, 3, 5, 4] },
    ]);
    // The index is a place in the position order: index 1 of column 1 is card 2, not card 2 by id.
    const second = applyItemDrop(cards, 1, 2, 1, 0);
    expect(second?.filter((c) => c.columnId === 2).map((c) => c.id)).toEqual([2, 6, 5, 4]);
    expect(second?.filter((c) => c.columnId === 1).map((c) => c.id)).toEqual([3, 1]);
  });

  it('builds the payload in position order even when it differs from id order', () => {
    const cards = [card(1, 1, 9), card(2, 1, 4), card(3, 1, 6)];
    expect(buildItemOrderPayload(cards, [1])).toEqual([{ columnId: 1, itemIds: [2, 3, 1] }]);
  });

  it('includes offsetYs when requested and builds all-column free payloads', () => {
    const cards = [card(1, 1, 0, 40), card(2, 1, 1, 10), card(3, 2, 0, 5)];
    expect(buildItemOrderPayload(cards, [1], { includeOffsetYs: true })).toEqual([
      { columnId: 1, itemIds: [1, 2], offsetYs: [40, 10] },
    ]);
    expect(buildAllColumnsOffsetPayload(cards, [1, 2])).toEqual([
      { columnId: 1, itemIds: [1, 2], offsetYs: [40, 10] },
      { columnId: 2, itemIds: [3], offsetYs: [5] },
    ]);
  });

  it('keeps offsetY on cross-column free drops and updates same-column Y', () => {
    const cards = [card(1, 1, 0, 80), card(2, 1, 1, 20), card(3, 2, 0, 0)];
    const across = applyFreeItemDrop(cards, 1, 2, 1, 80);
    expect(across?.find((c) => c.id === 1)).toMatchObject({
      columnId: 2,
      offsetY: 80,
    });
    // Dest column resorted by offsetY: 3@0 then 1@80
    expect(across?.filter((c) => c.columnId === 2).map((c) => [c.id, c.position, c.offsetY])).toEqual([
      [3, 0, 0],
      [1, 1, 80],
    ]);
    expect(across?.filter((c) => c.columnId === 1).map((c) => c.id)).toEqual([2]);

    const same = applyFreeItemDrop(cards, 1, 1, 1, 5);
    expect(same?.find((c) => c.id === 1)?.offsetY).toBe(5);
    expect(same?.filter((c) => c.columnId === 1).map((c) => [c.id, c.position, c.offsetY])).toEqual([
      [1, 0, 5],
      [2, 1, 20],
    ]);
    expect(applyFreeItemDrop(cards, 1, 1, 1, 80)).toBeNull();
  });

  it('clamps free drop offsetY to MAX_OFFSET_Y', () => {
    const cards = [card(1, 1, 0, 0)];
    const next = applyFreeItemDrop(cards, 1, 1, 1, 250_000);
    expect(next?.find((c) => c.id === 1)?.offsetY).toBe(100_000);
    expect(buildItemOrderPayload(next!, [1], { includeOffsetYs: true })[0].offsetYs).toEqual([
      100_000,
    ]);
  });
});

describe('placeBelowColumn', () => {
  const at = (id: number, columnId: number, offsetY: number) => card(id, columnId, 0, offsetY);
  const heightOf1 = (...others: Item[]) =>
    placeBelowColumn([at(1, 2, 40), ...others], 1).find((c) => c.id === 1)!.offsetY;

  it('starts at the top of an empty column, whatever the other columns hold', () => {
    expect(heightOf1(at(2, 1, 500))).toBe(0);
  });

  it('goes one step below the lowest card, and leaves the others alone', () => {
    const others = [at(2, 2, 300), at(3, 2, 10)];
    expect(heightOf1(...others)).toBe(460);
    expect(placeBelowColumn([at(1, 2, 40), ...others], 1).slice(1)).toEqual(others);
  });

  it('stays within the largest height', () => {
    expect(heightOf1(at(2, 2, 100000))).toBe(100000);
  });
});

describe('applyItemDropWithUpdatedSort', () => {
  const items = [
    card(1, 1, 0),
    { ...card(11, 2, 0), updatedAt: '2026-12-01T00:00:00Z' },
    { ...card(12, 2, 1), updatedAt: '2026-12-03T00:00:00Z' },
  ];
  const order = (list: Item[], columnId: number) =>
    buildItemOrderPayload(list, [columnId])[0].itemIds;
  const base = { updatedSortColumnId: 2, now: 0 };

  it('puts a card dropped into the sorted column first, as its newest update', () => {
    const res = applyItemDropWithUpdatedSort(items, {
      ...base,
      itemId: 1,
      previousColumnId: 1,
      currentColumnId: 2,
      currentIndex: 2,
    })!;
    expect(res.index).toBe(0);
    expect(order(res.items, 2)).toEqual([1, 11, 12]);
    expect(res.items.find((i) => i.id === 1)!.updatedAt).toBe('2026-12-03T00:00:00.001Z');
  });

  it('moves the card with that id out of the sorted column, to the dropped place', () => {
    const res = applyItemDropWithUpdatedSort(items, {
      ...base,
      itemId: 12,
      previousColumnId: 2,
      currentColumnId: 1,
      currentIndex: 1,
    })!;
    expect(res.index).toBe(1);
    expect(order(res.items, 1)).toEqual([1, 12]);
    expect(order(res.items, 2)).toEqual([11]);
    expect(res.items.find((i) => i.id === 12)!.updatedAt).toBe('2026-12-03T00:00:00Z');
  });

  it('gives nothing for a card that is not in the column', () => {
    expect(
      applyItemDropWithUpdatedSort(items, {
        ...base,
        itemId: 1,
        previousColumnId: 2,
        currentColumnId: 1,
        currentIndex: 0,
      }),
    ).toBeNull();
  });
});

describe('sorting by update time', () => {
  const updated = (id: number, updatedAt: string) => ({ ...card(id, 1, id), updatedAt });

  it('puts the newest first, comparing dates and not their text, and unreadable ones last', () => {
    const items = [
      updated(1, ''),
      updated(2, '2026-12-03T00:00:00Z'),
      updated(3, '2026-12-03T00:00:00.5Z'),
      updated(4, '2026-12-04T00:00:00Z'),
      updated(5, '2026-12-03T00:00:00.000Z'),
      updated(6, ''),
    ];
    expect(sortByUpdatedDesc(items).map((i) => i.id)).toEqual([4, 3, 5, 2, 6, 1]);
    expect(items.map((i) => i.id)).toEqual([1, 2, 3, 4, 5, 6]);
  });

  it('gives a time after every update, or now when that is later', () => {
    const now = Date.parse('2026-12-03T00:00:00Z');
    expect(updatedAtAfterAll([], now)).toBe('2026-12-03T00:00:00.000Z');
    expect(updatedAtAfterAll([updated(1, ''), updated(2, '2026-12-01T00:00:00Z')], now)).toBe(
      '2026-12-03T00:00:00.000Z',
    );
    expect(updatedAtAfterAll([updated(1, '2026-12-05T00:00:00Z')], now)).toBe(
      '2026-12-05T00:00:00.001Z',
    );
  });
});
