import { Project } from './models';

/** Resolve highlighted id while filtering: keep if still visible, else first match, or null if empty (L-035). */
export function resolveFilteredHighlightId(
  filtered: readonly Project[],
  currentHighlight: number | null,
): number | null {
  if (filtered.length === 0) return null;
  if (currentHighlight != null && filtered.some((p) => p.id === currentHighlight)) {
    return currentHighlight;
  }
  return filtered[0].id;
}

/** Next highlight after ArrowDown / ArrowUp. `list` must already be display-ordered. */
export function moveProjectHighlight(
  list: Project[],
  currentId: number | null,
  direction: 'down' | 'up',
): number | null {
  if (!list.length) return null;
  const idx = list.findIndex((p) => p.id === currentId);
  if (direction === 'down') {
    return (list[(idx < 0 ? -1 : idx) + 1] ?? list[0]).id;
  }
  return (list[(idx < 0 ? list.length : idx) - 1] ?? list[list.length - 1]).id;
}

export function canOpenProjectMenu(input: {
  switching: boolean;
  modalOpen: boolean;
  saving: boolean;
  activeId: number | null;
  projectCount: number;
}): boolean {
  return (
    !input.switching &&
    !input.modalOpen &&
    !input.saving &&
    input.activeId != null &&
    input.projectCount > 0
  );
}
