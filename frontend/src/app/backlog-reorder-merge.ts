import { Item } from './models';

/**
 * Applies a reorder response to the list the client already shows. PUT /api/backlog/order returns only the
 * cards whose position changed, so the response is never the whole list: each returned card replaces the card
 * with the same id, the current order is kept, and ids the list does not hold are ignored (a card removed or
 * moved to another project while the request was in flight must not reappear). A response that happens to carry
 * every card works the same way, so the client does not depend on the deploy order of backend and frontend.
 */
export function mergeReorderedCards(current: readonly Item[], changed: readonly Item[]): Item[] {
  if (changed.length === 0) return [...current];
  const byId = new Map(changed.map((c) => [c.id, c]));
  // Keep the position the list already holds: moveItem renumbered every card by index, while the server's
  // positions count slots of cards this user cannot see. Mixing the two bases would misorder later reads.
  return current.map((c) => {
    const incoming = byId.get(c.id);
    return incoming ? { ...incoming, backlogPosition: c.backlogPosition } : c;
  });
}
