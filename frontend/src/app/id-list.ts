/** `ids` with or without `id`. */
export function withId<T>(ids: T[], id: T, on: boolean): T[] {
  if (ids.includes(id) === on) return ids;
  return on ? [...ids, id] : ids.filter((other) => other !== id);
}
