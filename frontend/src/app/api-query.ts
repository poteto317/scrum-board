/** A project id worth sending: positive, or undefined. */
export function scopedProjectId(projectId?: number): number | undefined {
  return projectId && projectId > 0 ? projectId : undefined;
}

/** The one place that writes a project id into a query. */
export function projectParams(projectId: number): { projectId: string } {
  return { projectId: String(projectId) };
}

/** Request options that scope by project when there is a project to scope by. */
export function projectQuery(projectId?: number): { params?: { projectId: string } } {
  const id = scopedProjectId(projectId);
  return id === undefined ? {} : { params: projectParams(id) };
}
