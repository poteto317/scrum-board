import { StatusCounts, visibleCounts } from './status-counts';

type StatusKind = keyof StatusCounts;
type Column = { id: number; name: string; position?: number };

/** Resolve duplicates like the API, preserving snapshot order when positions are absent. */
export function projectStatus(columns: Column[], items: { columnId: number }[]) {
  const ordered = columns.every(c => c.position !== undefined)
    ? [...columns].sort((a, b) => a.position! - b.position! || a.id - b.id)
    : columns;
  const totals: StatusCounts = { todo: 0, doing: 0, review: 0 };
  const kinds = new Map<number, StatusKind>();
  for (const kind of ['todo', 'doing', 'review'] as const) {
    const column = ordered.find(c => c.name.trim().toLowerCase() === kind);
    if (column) kinds.set(column.id, kind);
  }
  for (const item of items) {
    const kind = kinds.get(item.columnId);
    if (kind) totals[kind]++;
  }

  // Preserve the existing dot priority independently of the counts.
  const dots: StatusKind[] = [];
  if (totals.doing) dots.push('doing');
  if (totals.review) dots.push('review');
  if (!dots.length && totals.todo) dots.push('todo');
  return { dots, counts: visibleCounts(totals) };
}
