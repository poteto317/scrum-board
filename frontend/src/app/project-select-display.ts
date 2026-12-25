import { Project } from './models';

/** Same order as ProjectSession.sortProjects; kept local so this module stays Angular-free for unit tests. */
function sortByPosition(list: Project[]): Project[] {
  return [...list].sort((a, b) => a.position - b.position || a.id - b.id);
}

/**
 * What the header project listbox shows: the active project first, then the others in position order
 * without the hidden ones. The active project is listed even when it is hidden.
 */
export function projectsForSelectDisplay(
  projects: Project[],
  activeId: number | null,
  hiddenIds: ReadonlySet<number>,
): Project[] {
  const sorted = sortByPosition(projects).filter((p) => p.id === activeId || !hiddenIds.has(p.id));
  if (activeId == null) return sorted;
  const current = sorted.find((p) => p.id === activeId);
  if (!current) return sorted;
  return [current, ...sorted.filter((p) => p.id !== activeId)];
}
