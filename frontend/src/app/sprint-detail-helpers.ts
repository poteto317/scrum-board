import type { UserPublic } from './auth';
import { canEditItem } from './item-acl';
import { Item, Sprint, SprintItemRef, SprintPatch } from './models';
import { itemsForActiveProject } from './project-items';

export { validateSprintGoalScalars, validateSprintMetaForSave } from './sprint-meta';

export type SprintMetaDraft = {
  name: string;
  goal: string;
  startDate: string;
  endDate: string;
  velocity: string;
};

export function sprintMetaDraftFromSprint(sprint: Sprint): SprintMetaDraft {
  return {
    name: sprint.name,
    goal: sprint.goal ?? '',
    startDate: sprint.startDate,
    endDate: sprint.endDate ?? '',
    velocity: sprint.velocity == null ? '' : String(sprint.velocity),
  };
}

/** Empty string when valid; otherwise user-facing error (matches saveMeta). */
export const SPRINT_VELOCITY_INPUT_ERROR = 'ベロシティは0以上の整数で入力してください。';

export type SprintVelocityParseResult =
  | { ok: true; velocity: number | null }
  | { ok: false; error: string };

/** Empty draft → null velocity; otherwise non-negative integer (saveVelocity). */
export function parseOptionalSprintVelocityInput(raw: string): SprintVelocityParseResult {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return { ok: true, velocity: null };
  }
  const n = Number(trimmed);
  if (!Number.isInteger(n) || n < 0) {
    return { ok: false, error: SPRINT_VELOCITY_INPUT_ERROR };
  }
  return { ok: true, velocity: n };
}

export type SprintCompleteVelocityResult =
  | { ok: true; velocity: number }
  | { ok: false; error: string };

/** Required non-negative integer (confirmComplete). */
export function validateSprintCompleteVelocity(raw: unknown): SprintCompleteVelocityResult {
  const n = Number(raw);
  if (!Number.isInteger(n) || n < 0) {
    return { ok: false, error: SPRINT_VELOCITY_INPUT_ERROR };
  }
  return { ok: true, velocity: n };
}

export function buildSprintMetaPatch(sprint: Sprint, draft: SprintMetaDraft): SprintPatch | null {
  const name = draft.name.trim();
  const patch: SprintPatch = {};
  if (name !== sprint.name) patch.name = name;
  if (draft.goal !== (sprint.goal ?? '')) patch.goal = draft.goal;
  if (draft.startDate !== sprint.startDate) patch.startDate = draft.startDate;
  // 空文字は期限なしのまま（PATCH で null 化しない。終了日を付けるときだけ送る）
  if (draft.endDate && draft.endDate !== (sprint.endDate ?? '')) {
    patch.endDate = draft.endDate;
  }
  if (Object.keys(patch).length === 0) return null;
  return patch;
}

export function isSprintVelocityChanged(sprint: Sprint, velocity: number | null): boolean {
  return velocity !== (sprint.velocity ?? null);
}

function isVelocityEdited(sprint: Sprint, raw: string): boolean {
  const parsed = parseOptionalSprintVelocityInput(raw);
  return !parsed.ok || isSprintVelocityChanged(sprint, parsed.velocity);
}

/** Whether the draft holds anything that saveMeta or saveVelocity would still have to send. */
export function hasUnsavedSprintMeta(sprint: Sprint, draft: SprintMetaDraft): boolean {
  return buildSprintMetaPatch(sprint, draft) !== null || isVelocityEdited(sprint, draft.velocity);
}

/**
 * The draft to show after a reload replaced `previous` by `next`. A field keeps the user's input only
 * while it differs from both; an untouched or saved field follows the server.
 */
export function carryOverSprintMetaDraft(
  previous: Sprint,
  next: Sprint,
  draft: SprintMetaDraft,
): SprintMetaDraft {
  const edited = buildSprintMetaPatch(previous, draft) ?? {};
  const unsaved = buildSprintMetaPatch(next, draft) ?? {};
  const kept = sprintMetaDraftFromSprint(next);
  for (const field of ['name', 'goal', 'startDate', 'endDate'] as const) {
    if (edited[field] !== undefined && unsaved[field] !== undefined) kept[field] = draft[field];
  }
  if (isVelocityEdited(previous, draft.velocity) && isVelocityEdited(next, draft.velocity)) {
    kept.velocity = draft.velocity;
  }
  return kept;
}

function memberAsCandidateItem(member: SprintItemRef, projectId: number): Item {
  return {
    id: member.id,
    number: member.number,
    title: member.title,
    projectId,
    columnId: member.columnId,
    description: '',
    solution: '',
    position: 0,
    backlogPosition: 0,
    offsetY: 0,
    prUrls: [],
    relatedItems: [],
    labels: [],
    assignee: '',
    closeReason: '',
    favorite: false,
    dueAt: null,
    createdAt: '',
    updatedAt: '',
    canEdit: true,
  };
}

export function buildSprintMemberCandidates(
  boardItems: Item[],
  activeProjectId: number | null,
  sprint: Sprint,
  user: UserPublic | null,
): Item[] {
  const inProject = itemsForActiveProject(boardItems, activeProjectId ?? sprint.projectId);
  const editable = inProject.filter((item) => canEditItem(item, user));
  const byId = new Map(editable.map((i) => [i.id, i]));
  for (const member of sprint.items ?? []) {
    if (!byId.has(member.id)) {
      byId.set(member.id, memberAsCandidateItem(member, sprint.projectId));
    }
  }
  return [...byId.values()].sort((a, b) => a.number - b.number);
}