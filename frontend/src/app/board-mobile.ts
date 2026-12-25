/** Mobile board breakpoint; keep in sync with board.css `@media (max-width: 700px)`. */
export const BOARD_MOBILE_MAX_PX = 700;

export function boardMobileMediaQuery(): string {
  return `(max-width: ${BOARD_MOBILE_MAX_PX}px)`;
}

/** The columns drawn on the board: on a phone, only the ones chosen in the filter (all when none is). */
export function visibleBoardColumns<T extends { id: number }>(
  columns: T[],
  isMobile: boolean,
  filterStatusIds: readonly number[],
): T[] {
  if (!isMobile || filterStatusIds.length === 0) return columns;
  return columns.filter((c) => filterStatusIds.includes(c.id));
}
