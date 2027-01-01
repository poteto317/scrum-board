import { describe, expect, it } from 'vitest';
import {
  CARD_LIST_MIN_HEIGHT_PX,
  freeListMinHeightPx,
  measureCardOffsetY,
} from './board-layout-y';
import { Item } from './models';
import { itemFixture } from './test/item-fixture';

function card(id: number, columnId: number, position: number, offsetY = 0): Item {
  return itemFixture({
    id,
    columnId,
    title: `c${id}`,
    position,
    backlogPosition: position,
    offsetY,
  });
}

describe('measureCardOffsetY', () => {
  it('measures pack layout tops relative to the list', () => {
    expect(measureCardOffsetY(80, 120, 0)).toBe(40);
    expect(measureCardOffsetY(80, 120, 10)).toBe(50);
  });

  it('clamps below the list top to 0', () => {
    expect(measureCardOffsetY(100, 90, 0)).toBe(0);
  });
});

describe('freeListMinHeightPx', () => {
  it('computes free list min-height from bottoms and the 72px floor', () => {
    const heights = new Map<number, number>([
      [1, 50],
      [2, 40],
    ]);
    expect(freeListMinHeightPx([card(1, 1, 0, 10), card(2, 1, 1, 100)], heights)).toBe(140);
    expect(freeListMinHeightPx([], heights)).toBe(CARD_LIST_MIN_HEIGHT_PX);
  });
});
