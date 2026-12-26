import { describe, expect, it } from 'vitest';
import { BOARD_MOBILE_MAX_PX, boardMobileMediaQuery } from './board-mobile';

describe('board-mobile', () => {
  it('exposes 700px media query', () => {
    expect(BOARD_MOBILE_MAX_PX).toBe(700);
    expect(boardMobileMediaQuery()).toBe('(max-width: 700px)');
  });
});
