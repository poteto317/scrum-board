import { describe, expect, it } from 'vitest';
import type { UserPublic } from './auth';
import { Item, SPRINT_GOAL_MAX_SCALARS, Sprint } from './models';
import {
  buildSprintMemberCandidates,
  buildSprintMetaPatch,
  carryOverSprintMetaDraft,
  hasUnsavedSprintMeta,
  sprintMetaDraftFromSprint,
  parseOptionalSprintVelocityInput,
  validateSprintCompleteVelocity,
  validateSprintGoalScalars,
  SPRINT_VELOCITY_INPUT_ERROR,
} from './sprint-detail-helpers';
import { itemFixture } from './test/item-fixture';

const admin: UserPublic = {
  id: 1,
  loginName: 'admin',
  displayName: 'Admin',
  role: 'admin',
  disabled: false,
};

function sprint(partial: Partial<Sprint> & Pick<Sprint, 'id' | 'name' | 'status'>): Sprint {
  return {
    projectId: 1,
    goal: '',
    startDate: '2026-11-21',
    endDate: '2026-12-04',
    velocity: null,
    suggestedVelocity: 0,
    itemCount: 0,
    items: [],
    createdAt: '',
    updatedAt: '',
    ...partial,
  };
}

function item(partial: Partial<Item> & Pick<Item, 'id' | 'number' | 'title'>): Item {
  return itemFixture({ columnId: 1, position: 0, canEdit: true, ...partial });
}

describe('sprint-detail-helpers', () => {
  it('sprintMetaDraftFromSprint maps velocity null to empty', () => {
    const s = sprint({ id: 1, name: 'S', status: 'planned', velocity: null });
    expect(sprintMetaDraftFromSprint(s).velocity).toBe('');
    expect(sprintMetaDraftFromSprint({ ...s, velocity: 5 }).velocity).toBe('5');
  });

  it('validateSprintGoalScalars matches scalar limit', () => {
    expect(validateSprintGoalScalars('あ'.repeat(SPRINT_GOAL_MAX_SCALARS))).toBe(true);
    expect(validateSprintGoalScalars('あ'.repeat(SPRINT_GOAL_MAX_SCALARS + 1))).toBe(false);
  });

  it('parseOptionalSprintVelocityInput allows empty and rejects bad integers', () => {
    expect(parseOptionalSprintVelocityInput('')).toEqual({ ok: true, velocity: null });
    expect(parseOptionalSprintVelocityInput('  3 ')).toEqual({ ok: true, velocity: 3 });
    const bad = parseOptionalSprintVelocityInput('-1');
    expect(bad.ok).toBe(false);
    if (!bad.ok) expect(bad.error).toBe(SPRINT_VELOCITY_INPUT_ERROR);
    const frac = parseOptionalSprintVelocityInput('1.2');
    expect(frac.ok).toBe(false);
    if (!frac.ok) expect(frac.error).toBe(SPRINT_VELOCITY_INPUT_ERROR);
  });

  it('validateSprintCompleteVelocity requires non-negative integer', () => {
    expect(validateSprintCompleteVelocity(0)).toEqual({ ok: true, velocity: 0 });
    expect(validateSprintCompleteVelocity('5')).toEqual({ ok: true, velocity: 5 });
    const badComplete = validateSprintCompleteVelocity(-1);
    expect(badComplete.ok).toBe(false);
    if (!badComplete.ok) expect(badComplete.error).toBe(SPRINT_VELOCITY_INPUT_ERROR);
  });

  it('buildSprintMetaPatch only includes changed fields', () => {
    const s = sprint({
      id: 1,
      name: 'S',
      status: 'planned',
      goal: 'old',
      startDate: '2026-01-01',
      endDate: '2026-01-14',
    });
    const draft = sprintMetaDraftFromSprint(s);
    expect(buildSprintMetaPatch(s, draft)).toBeNull();
    expect(buildSprintMetaPatch(s, { ...draft, goal: 'new' })).toEqual({ goal: 'new' });
  });

  describe('unsaved input across a reload', () => {
    const before = sprint({
      id: 1,
      name: 'S',
      status: 'completed',
      goal: 'old',
      startDate: '2026-01-01',
      endDate: '2026-01-14',
      velocity: 3,
    });
    const after: Sprint = {
      ...before,
      name: 'server',
      goal: 'server',
      startDate: '2026-02-01',
      endDate: '2026-02-14',
      velocity: 5,
    };
    const typed = {
      name: 'typed',
      goal: 'typed',
      startDate: '2026-03-01',
      endDate: '2026-03-14',
      velocity: '9',
    };
    const untouched = sprintMetaDraftFromSprint(before);
    const loaded = sprintMetaDraftFromSprint(after);

    it('follows the server when nothing was typed', () => {
      expect(carryOverSprintMetaDraft(before, after, untouched)).toEqual(loaded);
    });

    it.each(['name', 'goal', 'startDate', 'endDate', 'velocity'] as const)(
      'keeps only the typed %s',
      (field) => {
        const draft = { ...untouched, [field]: typed[field] };

        const kept = carryOverSprintMetaDraft(before, after, draft);

        expect(kept).toEqual({ ...loaded, [field]: typed[field] });
        expect(hasUnsavedSprintMeta(after, kept)).toBe(true);
        expect(hasUnsavedSprintMeta(after, loaded)).toBe(false);
      },
    );

    it('keeps input that is not valid yet', () => {
      const draft = { ...untouched, name: '', velocity: '-1' };

      expect(carryOverSprintMetaDraft(before, after, draft)).toEqual({
        ...loaded,
        name: '',
        velocity: '-1',
      });
    });

    it('shows a saved field the way the server stored it', () => {
      const draft = { ...untouched, name: ' server ', velocity: '05' };

      expect(carryOverSprintMetaDraft(before, after, draft)).toEqual(loaded);
    });

    it('follows the server for an emptied end date, which is never sent', () => {
      const draft = { ...untouched, endDate: '' };

      expect(carryOverSprintMetaDraft(before, after, draft)).toEqual(loaded);
    });

    it('treats a missing velocity as an empty one', () => {
      const none = { ...before, velocity: undefined as unknown as null };

      expect(hasUnsavedSprintMeta(none, sprintMetaDraftFromSprint(none))).toBe(false);
      expect(hasUnsavedSprintMeta(before, { ...untouched, velocity: '' })).toBe(true);
    });
  });

  it('buildSprintMemberCandidates filters project + edit and retains members', () => {
    const s = sprint({
      id: 1,
      name: 'S',
      status: 'planned',
      items: [{ id: 99, number: 99, title: 'Ghost', columnId: 2 }],
    });
    const board = [
      item({ id: 10, number: 10, title: 'In project', canEdit: true }),
      item({ id: 11, number: 11, title: 'Other project', projectId: 2 }),
      item({ id: 12, number: 12, title: 'No edit', canEdit: false }),
    ];
    const candidates = buildSprintMemberCandidates(board, 1, s, admin);
    const ids = candidates.map((c) => c.id);
    expect(ids).toContain(10);
    expect(ids).toContain(99);
    expect(ids).not.toContain(11);
    expect(ids).not.toContain(12);
    expect(candidates.map((c) => c.number)).toEqual([...candidates.map((c) => c.number)].sort((a, b) => a - b));
  });
});