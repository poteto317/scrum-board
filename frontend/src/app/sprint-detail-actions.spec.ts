import { TestBed } from '@angular/core/testing';
import { ActivatedRoute } from '@angular/router';
import { BehaviorSubject, map, of, Subject, throwError } from 'rxjs';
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
function settle(
  response: Subject<Sprint>,
  outcome: (typeof OUTCOMES)[number],
  value: Sprint,
  message = '捨てられる失敗',
) {
  if (outcome === 'success') {
    response.next(value);
    response.complete();
  } else {
    response.error({ error: { message } });
  }
}

/** What the user can see of the five actions. */
function state(c: SprintDetail) {
  return {
    busy: FLAGS.filter((flag) => c[flag]()),
    saveError: c.saveError(),
    completeError: c.completeError(),
    reloadError: c.reloadError(),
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
    const paramMap = new BehaviorSubject(new Map([['id', '8']]));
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
          useValue: { paramMap },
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
    return { f, c: component, api, session, seed, responses, atRequest, paramMap };
  }

  /** Puts an old message in every error and returns the state to compare with. */
  function withOldErrors(c: SprintDetail) {
    c.saveError.set('古い保存の失敗');
    c.completeError.set('古い完了の失敗');
    c.reloadError.set('古い読み直しの失敗');
    return state(c);
  }

  /** A page where `op` is ready to be called and every error holds an old message. */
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
      expect(c.reloadError()).toBe('');
    });

    it('shows a reload failure in reloadError until a reload succeeds', () => {
      const { c, api, seed, responses } = ready(op);
      c[op.name]();
      const { saveError, completeError } = c;
      const before = [saveError(), completeError()];
      api.getSprint.mockReturnValueOnce(
        throwError(() => ({ error: { message: '読み直しの失敗' } })),
      );

      responses[0].next(seed);

      expect(c.reloadError()).toBe('読み直しの失敗');
      expect([saveError(), completeError()]).toEqual(before);

      responses[0].next(seed);

      expect(c.reloadError()).toBe('');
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
    describe.each([
      ['the earlier', 0],
      ['the later', 1],
    ] as const)('when %s one settles first', (_which, firstIndex) => {
      it.each([
        ['success', 'success'],
        ['success', 'failure'],
        ['failure', 'success'],
        ['failure', 'failure'],
      ] as const)('settles each on its own: %s, then %s', (...outcomes) => {
        const { c, api, seed, responses } = setup(status);
        const ops = [operation(earlier), operation(later)];
        for (const op of ops) {
          op.prepare(c);
          c[op.name]();
        }
        expect(responses).toHaveLength(2);
        expect(api[ops[1].api].mock.lastCall).toEqual(ops[1].args);
        expect(state(c).busy).toHaveLength(2);
        api.getSprint.mockClear();

        const errors = { saveError: '', completeError: '' };
        let reloads = 0;
        [firstIndex, 1 - firstIndex].forEach((index, step) => {
          const message = `失敗${step}`;
          settle(responses[index], outcomes[step], seed, message);

          if (outcomes[step] === 'success') reloads++;
          else {
            const name = ops[index].errorName;
            errors[name] = [errors[name], message].filter(Boolean).join(' ');
          }
          expect(state(c)).toMatchObject({
            ...errors,
            busy: step === 0 ? [ops[1 - index].flag] : [],
          });
          expect(api.getSprint).toHaveBeenCalledTimes(reloads);
        });
      });
    });
  });

  it('shows the same message once when overlapping actions fail alike', () => {
    const { c, seed, responses } = setup('planned');
    c.onGoalInput('更新ゴール');
    c.saveMeta();
    c.saveMembers();

    settle(responses[0], 'failure', seed, '同じ失敗');
    settle(responses[1], 'failure', seed, '同じ失敗');

    expect(c.saveError()).toBe('同じ失敗');
  });

  it('applies only the newest reload when two overlap', () => {
    const { c, api, seed, responses } = setup('planned');
    const reloads = [new Subject<Sprint>(), new Subject<Sprint>()];
    api.getSprint.mockReturnValueOnce(reloads[0]).mockReturnValueOnce(reloads[1]);
    c.onGoalInput('更新ゴール');
    c.saveMeta();
    c.saveMembers();
    settle(responses[0], 'success', seed);
    settle(responses[1], 'success', seed);

    settle(reloads[1], 'success', { ...seed, name: '新しい読み直し' });
    settle(reloads[0], 'success', { ...seed, name: '古い読み直し' });

    expect(c.sprint()?.name).toBe('新しい読み直し');
  });

  it.each(OUTCOMES)('ignores an old reload %s after the page is destroyed', (outcome) => {
    const { f, c, api, seed, responses } = setup('planned');
    const reload = new Subject<Sprint>();
    api.getSprint.mockReturnValueOnce(reload);
    c.activate();
    settle(responses[0], 'success', seed);
    f.destroy();

    settle(reload, outcome, { ...seed, name: '古い読み直し' });

    expect(c.sprint()?.name).toBe('Sprint 8');
    expect(c.reloadError()).toBe('');
  });

  it.each(['load', 'reloadForProjectSwitch'] as const)('%s clears old failures at once', (name) => {
    const { c, api } = setup('planned');
    api.getSprint.mockReturnValue(new Subject<Sprint>());
    c.saveError.set('保存の失敗');
    c.reloadError.set('読み直しの失敗');

    c[name]();

    expect(c.saveError()).toBe('');
    expect(c.reloadError()).toBe('');
  });

  it('clears a reload failure that came before the page finished loading', () => {
    const { c, api, seed, responses, paramMap } = setup('planned');
    c.activate();
    const load = new Subject<Sprint>();
    api.getSprint
      .mockReturnValueOnce(load)
      .mockReturnValueOnce(throwError(() => ({ error: { message: '読み直しの失敗' } })));
    paramMap.next(new Map([['id', '9']]));
    settle(responses[0], 'success', seed);
    expect(c.reloadError()).toBe('読み直しの失敗');

    settle(load, 'success', { ...seed, id: 9 });

    expect(c.sprint()?.id).toBe(9);
    expect(c.reloadError()).toBe('');
  });

  it('clears an action failure that came before another sprint finished loading', () => {
    const { c, api, seed, responses, paramMap } = setup('planned');
    c.activate();
    const load = new Subject<Sprint>();
    api.getSprint.mockReturnValueOnce(load);
    paramMap.next(new Map([['id', '9']]));
    settle(responses[0], 'failure', seed, '前のスプリントの失敗');
    expect(c.saveError()).toBe('前のスプリントの失敗');

    settle(load, 'success', { ...seed, id: 9 });

    expect(c.sprint()?.id).toBe(9);
    expect(c.saveError()).toBe('');
  });

  it('lets the page be used again after overlapping actions', () => {
    const { f, c, api, seed, responses } = setup('planned');
    const el = f.nativeElement as HTMLElement;
    const buttons = () => {
      f.detectChanges();
      return [...el.querySelectorAll('button')].map((b) => [b.textContent?.trim(), b.disabled]);
    };
    c.toggleMember(11, true);
    c.saveMembers();
    c.onGoalInput('更新ゴール');
    c.saveMeta();
    expect(buttons()).toEqual([
      ['開始', true],
      ['保存中…', true],
    ]);

    settle(responses[0], 'success', seed);
    api.getSprint.mockReturnValueOnce(throwError(() => ({ error: { message: '読み直しの失敗' } })));
    settle(responses[1], 'success', seed);

    expect(buttons()).toEqual([
      ['開始', false],
      ['メンバーを保存', true],
    ]);
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('読み直しの失敗');
  });

  describe('unsaved input across a reload', () => {
    it('keeps the input and the message of a failed saveMeta', () => {
      const { c, seed, responses } = setup('planned');
      c.toggleMember(11, true);
      c.saveMembers();
      c.onGoalInput('更新ゴール');
      c.saveMeta();

      settle(responses[1], 'failure', seed, '基本情報の失敗');
      settle(responses[0], 'success', { ...seed });

      expect(c.draftGoal()).toBe('更新ゴール');
      expect(c.metaDirty()).toBe(true);
      expect(c.membersDirty()).toBe(false);
      expect(c.saveError()).toBe('基本情報の失敗');
    });

    it('keeps the selection of a failed saveMembers', () => {
      const { c, api, seed, responses } = setup('planned');
      c.toggleMember(11, true);
      c.saveMembers();
      c.onGoalInput('更新ゴール');
      c.saveMeta();
      api.getSprint.mockReturnValue(of({ ...seed, goal: '更新ゴール' }));

      settle(responses[0], 'failure', seed, 'メンバーの失敗');
      settle(responses[1], 'success', seed);

      expect(c.selectedIds()).toEqual([10, 11]);
      expect(c.membersDirty()).toBe(true);
      expect(c.metaDirty()).toBe(false);
    });

    it('follows the server for saved input', () => {
      const { c, api, seed, responses } = setup('planned');
      c.toggleMember(11, true);
      c.saveMembers();
      c.onNameInput(' 新しい名前 ');
      c.saveMeta();
      const items = [{ id: 12, number: 12, title: 'Member C', columnId: 1 }];
      api.getSprint.mockReturnValue(of({ ...seed, name: '新しい名前', items }));

      settle(responses[0], 'success', seed);
      settle(responses[1], 'success', seed);

      expect(c.draftName()).toBe('新しい名前');
      expect(c.selectedIds()).toEqual([12]);
      expect(c.isDirty()).toBe(false);
    });

    it('keeps a selection changed while the reload is pending', () => {
      const { c, api, seed, responses } = setup('planned');
      const reload = new Subject<Sprint>();
      api.getSprint.mockReturnValueOnce(reload);
      c.toggleMember(11, true);
      c.saveMembers();
      settle(responses[0], 'success', seed);

      c.toggleMember(10, false);
      settle(reload, 'success', seed);

      expect(c.selectedIds()).toEqual([11]);
      expect(c.membersDirty()).toBe(true);
    });

    it('drops a selected item that is no longer a candidate', () => {
      const { c, api, seed, responses } = setup('planned');
      c.toggleMember(11, true);
      c.toggleMember(10, false);
      c.activate();
      const board = api.board();
      api.board.mockReturnValue(
        board.pipe(map((b) => ({ ...b, items: b.items.filter((i) => i.id !== 11) }))),
      );

      settle(responses[0], 'success', seed);

      expect(c.candidates().map((i) => i.id)).toEqual([10]);
      expect(c.selectedIds()).toEqual([]);
      expect(c.membersDirty()).toBe(true);
    });

    it('drops an unsaved selection once the sprint is completed', () => {
      const { c, api, seed, responses } = setup('active');
      c.toggleMember(11, true);
      c.openComplete();
      c.confirmComplete();
      api.getSprint.mockReturnValue(of({ ...seed, status: 'completed' as const }));

      settle(responses[0], 'success', seed);

      expect(c.selectedIds()).toEqual([10]);
      expect(c.membersDirty()).toBe(false);
    });

    it.each(['load', 'reloadForProjectSwitch'] as const)('is discarded by %s', (name) => {
      const { c } = setup('planned');
      c.onGoalInput('更新ゴール');
      c.toggleMember(11, true);

      c[name]();

      expect(c.draftGoal()).toBe('初期ゴール');
      expect(c.selectedIds()).toEqual([10]);
      expect(c.isDirty()).toBe(false);
    });

    it('is not carried over to another sprint', () => {
      const { c, api, seed, responses, paramMap } = setup('planned');
      c.onGoalInput('更新ゴール');
      c.toggleMember(11, true);
      c.activate();
      const other = { ...seed, id: 9, goal: '別のゴール' };
      api.getSprint.mockReturnValueOnce(new Subject<Sprint>()).mockReturnValue(of(other));
      paramMap.next(new Map([['id', '9']]));

      settle(responses[0], 'success', seed);

      expect(c.sprint()?.id).toBe(9);
      expect(c.draftGoal()).toBe('別のゴール');
      expect(c.selectedIds()).toEqual([10]);
      expect(c.isDirty()).toBe(false);
    });

    it('ignores an old reload after another sprint is opened', () => {
      const { c, api, seed, responses, paramMap } = setup('planned');
      const reload = new Subject<Sprint>();
      api.getSprint.mockReturnValueOnce(reload).mockReturnValue(of({ ...seed, id: 9 }));
      c.activate();
      settle(responses[0], 'success', seed);
      paramMap.next(new Map([['id', '9']]));

      settle(reload, 'success', seed);

      expect(c.sprint()?.id).toBe(9);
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
