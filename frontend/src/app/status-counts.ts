export type StatusCounts = { todo: number; doing: number; review: number };

export function visibleCounts(counts: StatusCounts) {
  return [
    { label: 'Todo', count: counts.todo },
    { label: 'Doing', count: counts.doing },
    { label: 'Review', count: counts.review },
  ].filter(({ count }) => count > 0);
}
