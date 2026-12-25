import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { UserPublic } from './auth';
import { AuthSession } from './auth-session';
import { UsersPage } from './users';

type Operation = {
  name: string;
  run: (c: UsersPage, user: UserPublic) => void;
  /** What `window.prompt` answers, for the two operations that ask. */
  answer: string | null;
  patch: Record<string, unknown>;
  replacesRow: boolean;
};

const OPERATIONS: Operation[] = [
  {
    name: 'setDisabled',
    run: (c, user) => c.setDisabled(user, true),
    answer: null,
    patch: { disabled: true },
    replacesRow: true,
  },
  {
    name: 'setRole',
    run: (c, user) => c.setRole(user, 'admin'),
    answer: null,
    patch: { role: 'admin' },
    replacesRow: true,
  },
  {
    name: 'resetPassword',
    run: (c, user) => c.resetPassword(user),
    answer: 'secret',
    patch: { password: 'secret' },
    replacesRow: false,
  },
  {
    name: 'rename',
    run: (c, user) => c.rename(user),
    answer: ' Bobby ',
    patch: { displayName: 'Bobby' },
    replacesRow: true,
  },
];

function userFixture(id: number, loginName: string): UserPublic {
  return { id, loginName, displayName: loginName, role: 'member', disabled: false };
}

const alice = userFixture(2, 'alice');
const bob = userFixture(3, 'bob');
const updatedBob: UserPublic = { ...bob, displayName: '応答の名前' };

describe('UsersPage user updates', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(role: UserPublic['role'] = 'admin') {
    const responses: Subject<UserPublic>[] = [];
    const atRequest: { busyId: number | null; actionError: string }[] = [];
    let component: UsersPage;
    const api = {
      listUsers: vi.fn(() => of([alice, bob])),
      patchUser: vi.fn((_id: number, _patch: Record<string, unknown>) => {
        atRequest.push({ busyId: component.busyId(), actionError: component.actionError() });
        const response = new Subject<UserPublic>();
        responses.push(response);
        return response;
      }),
    };
    TestBed.configureTestingModule({
      imports: [UsersPage],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    TestBed.inject(AuthSession).user.set({ ...userFixture(1, 'me'), role });
    const f = TestBed.createComponent(UsersPage);
    f.detectChanges();
    component = f.componentInstance;
    return { f, c: component, api, responses, atRequest };
  }

  function answerPrompt(answer: string | null) {
    return vi.spyOn(window, 'prompt').mockReturnValue(answer);
  }

  describe.each(OPERATIONS)('$name', (op) => {
    /** A page where `op` has been called on bob and its response is pending. */
    function requested() {
      answerPrompt(op.answer);
      const page = setup();
      page.c.actionError.set('古い失敗');
      op.run(page.c, bob);
      return page;
    }

    it('has the row busy and the old error cleared when the API is called', () => {
      const { c, api, atRequest } = requested();

      expect(atRequest).toEqual([{ busyId: 3, actionError: '' }]);
      expect(c.busyId()).toBe(3);
      expect(c.actionError()).toBe('');
      expect(api.patchUser.mock.calls).toStrictEqual([[3, op.patch]]);
    });

    it('does nothing for a user who is not an admin', () => {
      const prompt = answerPrompt(op.answer);
      const { c, api } = setup('member');
      c.actionError.set('古い失敗');

      op.run(c, bob);

      expect(prompt).not.toHaveBeenCalled();
      expect(api.patchUser).not.toHaveBeenCalled();
      expect(c.busyId()).toBeNull();
      expect(c.actionError()).toBe('古い失敗');
    });

    it('does nothing while another row is busy', () => {
      const prompt = answerPrompt(op.answer);
      const { c, api } = setup();
      c.busyId.set(2);
      c.actionError.set('古い失敗');

      op.run(c, bob);

      expect(prompt).not.toHaveBeenCalled();
      expect(api.patchUser).not.toHaveBeenCalled();
      expect(c.busyId()).toBe(2);
      expect(c.actionError()).toBe('古い失敗');
    });

    it(op.replacesRow ? 'replaces the row on success' : 'keeps the list on success', () => {
      const { c, responses } = requested();
      const before = c.session.users();

      responses[0].next(updatedBob);

      if (op.replacesRow) {
        expect(c.session.users()).toEqual([alice, updatedBob]);
        expect(c.session.users()![0]).toBe(alice);
      } else {
        expect(c.session.users()).toBe(before);
      }
      expect(c.busyId()).toBeNull();
      expect(c.actionError()).toBe('');
    });

    it('works on the list held when the response arrives', () => {
      const { c, responses } = requested();
      const carol = userFixture(4, 'carol');
      const later = [bob, carol];
      c.session.users.set(later);

      responses[0].next(updatedBob);

      expect(c.session.users()).toEqual(op.replacesRow ? [updatedBob, carol] : later);
      expect(c.busyId()).toBeNull();
    });

    it('leaves a missing list alone', () => {
      const { c, responses } = requested();
      c.session.users.set(null);

      responses[0].next(updatedBob);

      expect(c.session.users()).toBeNull();
      expect(c.busyId()).toBeNull();
    });

    it.each([
      [{ error: { message: 'サーバーの失敗' } }, 'サーバーの失敗'],
      [{}, '通信に失敗しました。接続を確認して再試行してください。'],
    ])('shows the failure %j and releases the row', (error, message) => {
      const { c, responses } = requested();
      const before = c.session.users();

      responses[0].error(error);

      expect(c.actionError()).toBe(message);
      expect(c.busyId()).toBeNull();
      expect(c.session.users()).toBe(before);
    });

    it('keeps the row busy when the response completes without a value', () => {
      const { c, responses } = requested();

      responses[0].complete();

      expect(c.busyId()).toBe(3);
    });

    it('still applies a success after the page is destroyed', () => {
      const { f, c, responses } = requested();
      f.destroy();

      responses[0].next(updatedBob);

      expect(c.session.users()).toEqual(op.replacesRow ? [alice, updatedBob] : [alice, bob]);
      expect(c.busyId()).toBeNull();
    });
  });

  describe('prompts', () => {
    it('resetPassword asks with the login name', () => {
      const prompt = answerPrompt(null);
      const { c } = setup();

      c.resetPassword(bob);

      expect(prompt.mock.calls).toEqual([['「bob」の新しいパスワード']]);
    });

    it.each([null, ''])('resetPassword does nothing for the answer %j', (answer) => {
      answerPrompt(answer);
      const { c, api } = setup();
      c.actionError.set('古い失敗');

      c.resetPassword(bob);

      expect(api.patchUser).not.toHaveBeenCalled();
      expect(c.busyId()).toBeNull();
      expect(c.actionError()).toBe('古い失敗');
    });

    it('resetPassword sends spaces as they are', () => {
      answerPrompt('  ');
      const { c, api } = setup();

      c.resetPassword(bob);

      expect(api.patchUser.mock.calls).toStrictEqual([[3, { password: '  ' }]]);
    });

    it('rename asks with the current display name', () => {
      const prompt = answerPrompt(null);
      const { c } = setup();

      c.rename({ ...bob, displayName: 'Bob' });

      expect(prompt.mock.calls).toEqual([['表示名', 'Bob']]);
    });

    it.each([null, '', '   '])('rename does nothing for the answer %j', (answer) => {
      answerPrompt(answer);
      const { c, api } = setup();
      c.actionError.set('古い失敗');

      c.rename(bob);

      expect(api.patchUser).not.toHaveBeenCalled();
      expect(c.busyId()).toBeNull();
      expect(c.actionError()).toBe('古い失敗');
    });
  });
});

describe('UsersPage logout', () => {
  it.each([
    [undefined, 0],
    ['2026-12-26T05:05:00Z', 1],
  ])('asks first only during a trial (%s)', (trialEndsAt, asked) => {
    const logout = vi.fn(() => of(undefined));
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: Api, useValue: { listUsers: () => of([]) } },
        {
          provide: AuthSession,
          useValue: { isAdmin: () => false, user: () => ({ ...bob, trialEndsAt }), logout },
        },
      ],
    });
    TestBed.createComponent(UsersPage).componentInstance.logout();
    expect(confirm).toHaveBeenCalledTimes(asked);
    expect(logout).toHaveBeenCalledTimes(1 - asked);
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });
});
