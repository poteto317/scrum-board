import { describe, expect, it } from 'vitest';
import { BOARD_MOBILE_MAX_PX, boardMobileMediaQuery, visibleBoardColumns } from './board-mobile';

describe('board-mobile', () => {
  const cols = [{ id: 1 }, { id: 2 }, { id: 3 }];

  it('exposes 700px media query', () => {
    expect(BOARD_MOBILE_MAX_PX).toBe(700);
    expect(boardMobileMediaQuery()).toBe('(max-width: 700px)');
  });

  it.each([
    ['desktop, some chosen', false, [2], [1, 2, 3]],
    ['mobile, none chosen', true, [], [1, 2, 3]],
    ['mobile, one chosen', true, [2], [2]],
    ['mobile, chosen in another order', true, [3, 1], [1, 3]],
    ['mobile, all chosen', true, [1, 2, 3], [1, 2, 3]],
  ])('draws the columns: %s', (_, isMobile, statusIds, expected) => {
    expect(visibleBoardColumns(cols, isMobile, statusIds).map((c) => c.id)).toEqual(expected);
  });
});
