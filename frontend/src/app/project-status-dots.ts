export type StatusKind = 'doing' | 'review' | 'todo';

/** Counts the items in the column with the given name (0 when no such column exists). */
function countInColumn(
  columns: { id: number; name: string }[],
  items: { columnId: number }[],
  columnName: string,
): number {
  const id = columns.find((c) => c.name === columnName)?.id;
  if (id == null) return 0;
  return items.reduce((n, it) => n + (it.columnId === id ? 1 : 0), 0);
}

/** Number of items in the column named "Todo" (0 when the project has no such column). */
export function projectTodoCount(
  columns: { id: number; name: string }[],
  items: { columnId: number }[],
): number {
  return countInColumn(columns, items, 'Todo');
}

/** Presence dots for a project select option. Empty columns → [] (L-002). */
export function projectStatusDots(
  columns: { id: number; name: string }[],
  items: { columnId: number }[],
): StatusKind[] {
  if (!columns.length) return [];
  const count = (name: string) => countInColumn(columns, items, name);
  const doing = count('Doing');
  const review = count('Review');
  const todo = count('Todo');
  if (doing > 0 || review > 0) {
    const out: StatusKind[] = [];
    if (doing > 0) out.push('doing');
    if (review > 0) out.push('review');
    return out;
  }
  if (todo > 0) return ['todo'];
  return [];
}

const STATUS_LABEL: Record<StatusKind, string> = { doing: 'Doing', review: 'Review', todo: 'Todo' };

/** The dot names joined with " と " (e.g. "Doing と Review"); '' when there are none. */
function statusLabel(dots: StatusKind[]): string {
  return dots.map((d) => STATUS_LABEL[d]).join(' と ');
}

/**
 * Accessible name of a project option. With a Todo count the count replaces the todo dot's "Todo",
 * so the word is never repeated; without one the wording is unchanged.
 */
export function projectStatusAriaLabel(
  name: string,
  dots: StatusKind[],
  todoCount?: number,
): string {
  if (todoCount === undefined) return [name, statusLabel(dots)].filter(Boolean).join(', ');
  const shown = dots.filter((d) => d !== 'todo');
  return [name, statusLabel(shown), `Todo ${todoCount} 件`].filter(Boolean).join(', ');
}
