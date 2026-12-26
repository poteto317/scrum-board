/** Mobile board breakpoint; keep in sync with board.css `@media (max-width: 700px)`. */
export const BOARD_MOBILE_MAX_PX = 700;

export function boardMobileMediaQuery(): string {
  return `(max-width: ${BOARD_MOBILE_MAX_PX}px)`;
}
