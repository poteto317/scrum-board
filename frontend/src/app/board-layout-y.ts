import { Item } from './models';

/** Empty / free-layout floor for `.card-list` min-height (matches CSS). */
export const CARD_LIST_MIN_HEIGHT_PX = 72;

/** pack→free 切替時: カード上端の list 相対 Y（整数、`< 0` → 0）。 */
export function measureCardOffsetY(listRectTop: number, cardRectTop: number, scrollTop: number): number {
  const raw = Math.round(cardRectTop - listRectTop + scrollTop);
  return raw < 0 ? 0 : raw;
}

/** When a card's measured height is unknown (jsdom / first paint), estimate with this px. */
export const FREE_CARD_FALLBACK_HEIGHT_PX = 120;

/** free 列の min-height: max(72, 各カード offsetY + 高さ)。ドラッグ preview は含めない想定。 */
export function freeListMinHeightPx(
  cards: readonly Item[],
  heightById: ReadonlyMap<number, number>,
  fallbackHeight = FREE_CARD_FALLBACK_HEIGHT_PX,
): number {
  let maxBottom = 0;
  for (const card of cards) {
    const h = heightById.get(card.id) ?? fallbackHeight;
    maxBottom = Math.max(maxBottom, card.offsetY + h);
  }
  return Math.max(CARD_LIST_MIN_HEIGHT_PX, maxBottom);
}
