import type { Column } from './models';

/** Missing and empty lists are shared, including before the session has loaded. */
export function columnsForProject(
  columns: Column[],
  projectId: number | null | undefined,
): Column[] {
  return columns.filter(
    (column) =>
      !column.projectIds?.length || (projectId != null && column.projectIds.includes(projectId)),
  );
}
