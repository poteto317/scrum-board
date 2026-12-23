import { TestBed } from '@angular/core/testing';
import { ActivatedRoute } from '@angular/router';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { Sprint, SprintStatus } from './models';
import { ProjectSession } from './project-session';
import { SprintDetail } from './sprint-detail';
import { SPRINT_VELOCITY_INPUT_ERROR } from './sprint-detail-helpers';
import { stubDialog } from './test/dialog-stub';
import { itemFixture } from './test/item-fixture';

const FLAGS = [
  'savingMeta',
  'savingMembers',
  'savingVelocity',
  'activating',
  'completing',
] as const;
type Flag = (typeof FLAGS)[number];

type Operation = {
  name: 'saveMeta' | 'saveVelocity' | 'saveMembers' | 'activate' | 'confirmComplete';
  api: 'patchSprint' | 'replaceSprintItems' | 'activateSprint' | 'completeSprint';
  status: SprintStatus;
  flag: Flag;
  errorName: 'saveError' | 'completeError';
  args: unknown[];
  prepare: (c: SprintDetail) => void;
};

const OPERATIONS: Operation[] = [
  {
    name: 'saveMeta',
    api: 'patchSprint',
    status: 'planned',
    flag: 'savingMeta',
    errorName: 'saveError',
    args: [8, { goal: '更新ゴール' }, 1],
    prepare: (c) => c.onGoalInput('更新ゴール'),
  },
  {
    name: 'saveVelocity',
    api: 'patchSprint',
    status: 'completed',
    flag: 'savingVelocity',
    errorName: 'saveError',
    args: [8, { velocity: 9 }, 1],
    prepare: (c) => c.onVelocityInput('9'),
  },
  {
    name: 'saveMembers',
    api: 'replaceSprintItems',
    status: 'planned',
    flag: 'savingMembers',
    errorName: 'saveError',
    args: [8, [10, 11], 1],
    prepare: (c) => c.toggleMember(11, true),
  },
  {
    name: 'activate',
    api: 'activateSprint',
    status: 'planned',
    flag: 'activating',
    errorName: 'saveError',
    args: [8, 1],
    prepare: () => undefined,
  },
  {
    name: 'confirmComplete',
    api: 'completeSprint',
    status: 'active',
    flag: 'completing',
    errorName: 'completeError',
    args: [8, 4, 1],
    prepare: (c) => c.openComplete(),
  },
];

function operation(name: Operation['name']): Operation {
  return OPERATIONS.find((op) => op.name === name)!;
}

function sprintSeed(status: SprintStatus, fields: Partial<Sprint> = {}): Sprint {
  return {
    id: 8,
    projectId: 1,
    name: 'Sprint 8',
    goal: '初期ゴール',
    startDate: '2026-11-21',
    endDate: '2026-12-04',
    status,
    velocity: 3,
    suggestedVelocity: 4,
    itemCount: 1,
    items: [{ id: 10, number: 10, title: 'Member A', columnId: 1 }],
    createdAt: '',
    updatedAt: '',
    ...fields,
  };
}

const OUTCOMES = ['success', 'failure'] as const;

/** Ends a pending response with `value` or with an error. */
function settle(response: Subject<Sprint>, outcome: (typeof OUTCOMES)[number], value: Sprint) {
  if (outcome === 'success') {
    response.next(value);
    response.complete();
  } else {
    response.error({ error: { message: '捨てられる失敗' } });
  }
}

/** What the user can see of the five actions. */
function state(c: SprintDetail) {
  return {
    busy: FLAGS.filter((flag) => c[flag]()),
    saveError: c.saveError(),
    completeError: c.completeError(),
    completeOpen: c.completeOpen(),
  };
}

describe('SprintDetail actions', () => {
  let restoreDialog: () => void;

  beforeEach(() => {
    restoreDialog = stubDialog();
  });

  afterEach(() => {
    restoreDialog();
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(status: SprintStatus, fields: Partial<Sprint> = {}) {
    const seed = sprintSeed(status, fields);
    const responses: Subject<Sprint>[] = [];
    const atRequest: ReturnType<typeof state>[] = [];
    let component: SprintDetail;
    const request = () =>
      vi.fn((..._args: unknown[]) => {
        atRequest.push(state(component));
        const response = new Subject<Sprint>();
        responses.push(response);
        return response;
      });
    const api = {
      getSprint: vi.fn(() => of(seed)),
      board: vi.fn(() =>
        of({
          columns: [{ id: 1, name: 'Todo', position: 0 }],
          items: [
            itemFixture({ id: 10, title: 'Member A', columnId: 1, position: 0, canEdit: true }),
            itemFixture({ id: 11, title: 'Candidate B', columnId: 1, position: 1, canEdit: true }),
          ],
          settings: { cardLayout: 'pack', activeProjectId: 1 },
        }),
      ),
      patchSprint: request(),
      replaceSprintItems: request(),
      activateSprint: request(),
      completeSprint: request(),
    };
    TestBed.configureTestingModule({
      imports: [SprintDetail],
      providers: [
        { provide: Api, useValue: api },
        {
          provide: ActivatedRoute,
          useValue: { paramMap: new BehaviorSubject(new Map([['id', '8']])) },
        },
      ],
    });
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    TestBed.inject(AuthSession).user.set({
      id: 1,
      loginName: 'admin',
      displayName: 'Admin',
      role: 'admin',
      disabled: false,
    });
    const f = TestBed.createComponent(SprintDetail);
    f.detectChanges();
    component = f.componentInstance;
    return { f, c: component, api, session, seed, responses, atRequest };
  }

  /** Puts an old message in both errors and returns the state to compare with. */
  function withOldErrors(c: SprintDetail) {
    c.saveError.set('古い保存の失敗');
    c.completeError.set('古い完了の失敗');
    return state(c);
  }

  /** A page where `op` is ready to be called and both errors hold an old message. */
  function ready(op: Operation) {
    const page = setup(op.status);
    op.prepare(page.c);
    withOldErrors(page.c);
    return page;
  }

  describe.each(OPERATIONS)('$name', (op) => {
    const otherError = op.errorName === 'saveError' ? 'completeError' : 'saveError';

    it('has only its own flag on and only its own error cleared when the API is called', () => {
      const { c, api, atRequest } = ready(op);
      const before = state(c);

      c[op.name]();

      const expected = { ...before, busy: [op.flag], [op.errorName]: '' };
      expect(atRequest).toEqual([expected]);
      expect(state(c)).toEqual(expected);
      expect(api[op.api].mock.calls).toEqual([op.args]);
    });

    it('does not call the API again while the first call is in flight', () => {
      const { c, api } = ready(op);

      c[op.name]();
      c.saveError.set('実行中の保存の文言');
      c.completeError.set('実行中の完了の文言');
      const before = state(c);
      c[op.name]();

      expect(api[op.api]).toHaveBeenCalledTimes(1);
      expect(state(c)).toEqual(before);
    });

    it('does not call the API without a sprint', () => {
      const { c, api } = ready(op);
      c.sprint.set(null);
      const before = state(c);

      c[op.name]();

      expect(api[op.api]).not.toHaveBeenCalled();
      expect(state(c)).toEqual(before);
    });

    it('does not call the API during a project switch', () => {
      const { c, api, session } = ready(op);
      session.switching.set(true);
      const before = state(c);

      c[op.name]();

      expect(api[op.api]).not.toHaveBeenCalled();
      expect(state(c)).toEqual(before);
    });

    it('reloads after a success with the flag on, and turns it off on completion', () => {
      const { c, api, seed, responses } = ready(op);
      c.completeOpen.set(true);
      c[op.name]();
      let atReload: ReturnType<typeof state> | undefined;
      api.getSprint.mockClear();
      api.getSprint.mockImplementation(() => {
        atReload = state(c);
        return of({ ...seed, name: '読み直し後' });
      });

      responses[0].next(seed);

      expect(api.getSprint).toHaveBeenCalledTimes(1);
      expect(atReload?.busy).toEqual([op.flag]);
      expect(atReload?.completeOpen).toBe(op.name !== 'confirmComplete');
      expect(c.sprint()?.name).toBe('読み直し後');
      expect(state(c).busy).toEqual([op.flag]);

      responses[0].complete();

      expect(state(c).busy).toEqual([]);
    });

    it('shows a failure in its own error only, without reloading', () => {
      const { c, api, responses } = ready(op);
      c.completeOpen.set(true);
      const before = state(c);
      c[op.name]();
      api.getSprint.mockClear();

      responses[0].error({ error: { message: '失敗した' } });

      expect(state(c)).toEqual({ ...before, busy: [], [op.errorName]: '失敗した' });
      expect(state(c)[otherError]).not.toBe('');
      expect(api.getSprint).not.toHaveBeenCalled();
    });

    it('turns the flag off when the response completes without a value', () => {
      const { c, api, responses } = ready(op);
      c.completeOpen.set(true);
      const before = state(c);
      c[op.name]();
      api.getSprint.mockClear();

      responses[0].complete();

      expect(state(c)).toEqual({ ...before, busy: [], [op.errorName]: '' });
      expect(api.getSprint).not.toHaveBeenCalled();
    });

    it.each(OUTCOMES)('ignores an old %s after a project switch', (outcome) => {
      const { c, api, seed, responses } = ready(op);
      c[op.name]();
      c.reloadForProjectSwitch();
      op.prepare(c);
      c[op.name]();
      expect(api[op.api]).toHaveBeenCalledTimes(2);
      c.completeOpen.set(true);
      const before = state(c);
      api.getSprint.mockClear();

      settle(responses[0], outcome, seed);

      expect(before.busy).toEqual([op.flag]);
      expect(state(c)).toEqual(before);
      expect(api.getSprint).not.toHaveBeenCalled();
    });

    it.each(OUTCOMES)('ignores an old reload %s after a project switch', (outcome) => {
      const { c, api, seed, responses } = ready(op);
      c[op.name]();
      const reload = new Subject<Sprint>();
      api.getSprint.mockReturnValueOnce(reload);
      responses[0].next(seed);
      c.reloadForProjectSwitch();

      settle(reload, outcome, { ...seed, name: '古い読み直し' });

      expect(c.sprint()?.name).toBe('Sprint 8');
      expect(c.saveError()).toBe('');
    });

    it('shows a reload failure in saveError', () => {
      const { c, api, seed, responses } = ready(op);
      c[op.name]();
      const completeError = c.completeError();
      api.getSprint.mockReturnValueOnce(
        throwError(() => ({ error: { message: '読み直しの失敗' } })),
      );

      responses[0].next(seed);

      expect(c.saveError()).toBe('読み直しの失敗');
      expect(c.completeError()).toBe(completeError);
    });

    it.each(OUTCOMES)('ignores a %s after the page is destroyed', (outcome) => {
      const { f, c, api, seed, responses } = ready(op);
      c[op.name]();
      const before = state(c);
      api.getSprint.mockClear();
      f.destroy();

      settle(responses[0], outcome, seed);

      expect(state(c)).toEqual(before);
      expect(api.getSprint).not.toHaveBeenCalled();
    });
  });

  /** Each action at least once as the earlier one and at least once as the later one. */
  const OVERLAPS = [
    ['saveMeta', 'saveMembers', 'planned'],
    ['saveMembers', 'activate', 'planned'],
    ['activate', 'saveMeta', 'planned'],
    ['saveVelocity', 'saveMeta', 'completed'],
    ['saveMeta', 'saveVelocity', 'completed'],
    ['confirmComplete', 'saveMeta', 'active'],
    ['saveMeta', 'confirmComplete', 'active'],
  ] as const;

  describe.each(OVERLAPS)('%s then %s on a %s sprint', (earlier, later, status) => {
    it.each(OUTCOMES)('discards the earlier %s', (outcome) => {
      const first = operation(earlier);
      const second = operation(later);
      const { c, api, seed, responses } = setup(status);
      first.prepare(c);
      c[first.name]();
      second.prepare(c);
      c[second.name]();
      expect(responses).toHaveLength(2);
      expect(api[second.api].mock.lastCall).toEqual(second.args);
      const before = state(c);
      api.getSprint.mockClear();

      settle(responses[0], outcome, seed);

      expect(state(c)).toEqual(before);
      expect(api.getSprint).not.toHaveBeenCalled();

      responses[1].next(seed);
      responses[1].complete();

      expect(api.getSprint).toHaveBeenCalledTimes(1);
      // Known defect kept by the refactoring: the earlier flag stays on because the five actions
      // share one generation. Change this expectation when that is fixed.
      expect(state(c).busy).toEqual([first.flag]);
    });
  });

  it.each([
    ['saveVelocity', 'planned'],
    ['saveVelocity', 'active'],
    ['saveMembers', 'completed'],
    ['activate', 'active'],
    ['activate', 'completed'],
  ] as const)('%s does not call the API on a %s sprint', (name, status) => {
    const op = operation(name);
    const { c, api } = setup(status);
    op.prepare(c);
    const before = withOldErrors(c);

    c[name]();

    expect(api[op.api]).not.toHaveBeenCalled();
    expect(state(c)).toEqual(before);
  });

  it('confirmComplete does not call the API while the dialog is closed', () => {
    const { c, api } = setup('active');
    const before = withOldErrors(c);

    c.confirmComplete();

    expect(api.completeSprint).not.toHaveBeenCalled();
    expect(state(c)).toEqual(before);
  });

  describe('input checks', () => {
    it('saveMeta shows the validation error and does not call the API', () => {
      const { c, api } = setup('planned');
      c.onNameInput('');
      c.completeOpen.set(true);
      const before = withOldErrors(c);

      c.saveMeta();

      expect(state(c)).toEqual({ ...before, saveError: '名称を1〜120文字で入力してください。' });
      expect(c.metaDirty()).toBe(true);
      expect(api.patchSprint).not.toHaveBeenCalled();
    });

    it('saveMeta only clears the dirty mark when nothing changed', () => {
      const { c, api } = setup('planned');
      c.metaDirty.set(true);
      c.completeOpen.set(true);
      const before = withOldErrors(c);

      c.saveMeta();

      expect(c.metaDirty()).toBe(false);
      expect(state(c)).toEqual(before);
      expect(api.patchSprint).not.toHaveBeenCalled();
    });

    it('saveVelocity shows the parse error and does not call the API', () => {
      const { c, api } = setup('completed');
      c.onVelocityInput('-1');
      c.completeOpen.set(true);
      const before = withOldErrors(c);

      c.saveVelocity();

      expect(state(c)).toEqual({ ...before, saveError: SPRINT_VELOCITY_INPUT_ERROR });
      expect(c.metaDirty()).toBe(true);
      expect(api.patchSprint).not.toHaveBeenCalled();
    });

    it.each([
      [3, '3'],
      [null, ''],
      [undefined, ''],
    ])('saveVelocity only clears the dirty mark when %s stays "%s"', (velocity, draft) => {
      const { c, api } = setup('completed', { velocity: velocity as number | null });
      c.onVelocityInput(draft);
      c.completeOpen.set(true);
      const before = withOldErrors(c);

      c.saveVelocity();

      expect(c.metaDirty()).toBe(false);
      expect(state(c)).toEqual(before);
      expect(api.patchSprint).not.toHaveBeenCalled();
    });

    it('saveVelocity sends null when a set velocity is emptied', () => {
      const { c, api } = setup('completed');
      c.onVelocityInput('');

      c.saveVelocity();

      expect(api.patchSprint.mock.calls).toEqual([[8, { velocity: null }, 1]]);
    });

    it('confirmComplete shows the validation error in the dialog', () => {
      const { c, api } = setup('active');
      c.openComplete();
      c.completeForm.setValue({ velocity: -1 });
      const before = withOldErrors(c);

      c.confirmComplete();

      expect(before.completeOpen).toBe(true);
      expect(state(c)).toEqual({ ...before, completeError: SPRINT_VELOCITY_INPUT_ERROR });
      expect(api.completeSprint).not.toHaveBeenCalled();
    });
  });

  describe('leaving the page', () => {
    const SAVING = '保存中です。移動すると保存が中断される可能性があります。移動しますか？';
    const UNSAVED = '未保存の変更があります。変更を破棄して移動しますか？';

    function unloadPrevented(c: SprintDetail): boolean {
      const event = new Event('beforeunload', { cancelable: true }) as BeforeUnloadEvent;
      c.beforeUnload(event);
      return event.defaultPrevented;
    }

    it.each(FLAGS)('is guarded while %s alone is on, and not after it is off', async (flag) => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
      const { c } = setup('planned');

      c[flag].set(true);

      expect(await c.canLeave()).toBe(false);
      expect(confirm.mock.calls).toEqual([[SAVING]]);
      confirm.mockReturnValue(true);
      expect(await c.canLeave()).toBe(true);
      expect(unloadPrevented(c)).toBe(true);

      c[flag].set(false);
      confirm.mockClear();

      expect(await c.canLeave()).toBe(true);
      expect(confirm).not.toHaveBeenCalled();
      expect(unloadPrevented(c)).toBe(false);
    });

    it('asks about saving, not about unsaved changes, when both apply', async () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
      const { c } = setup('planned');
      c.onGoalInput('dirty');
      c.savingMeta.set(true);

      await c.canLeave();

      expect(confirm.mock.calls).toEqual([[SAVING]]);
    });

    it('asks about unsaved changes when only a draft is dirty', async () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
      const { c } = setup('planned');
      c.onGoalInput('dirty');

      expect(await c.canLeave()).toBe(false);
      expect(confirm.mock.calls).toEqual([[UNSAVED]]);
      expect(unloadPrevented(c)).toBe(true);
    });
  });
});
