import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Subject, of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { ProjectMember } from './models';
import { ProjectMembers } from './project-members';
import { ProjectSession } from './project-session';
import { hostCss } from './test/component-css';

const creator = { id: 2, loginName: 'creator', displayName: '作成', isCreator: true };
const member = { id: 3, loginName: 'member', displayName: '参加', isCreator: false };
const third = { id: 4, loginName: 'third', displayName: '三人目', isCreator: false };

describe('ProjectMembers', () => {
  afterEach(() => vi.restoreAllMocks());

  async function setup(
    options: {
      me?: number;
      admin?: boolean;
      canManage?: boolean;
      trialEndsAt?: string;
      api?: Record<string, unknown>;
    } = {},
  ) {
    const api = {
      listProjectMembers: vi.fn(() => of({ members: [creator, member, third] })),
      addProjectMember: vi.fn(() => of({ ...third, id: 5, displayName: '新人' })),
      removeProjectMember: vi.fn(() => of(undefined)),
      listProjectInvitations: vi.fn(() => of({ invitations: [] })),
      ...options.api,
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: Api, useValue: api },
        {
          provide: AuthSession,
          useValue: {
            user: signal({ id: options.me ?? 2, trialEndsAt: options.trialEndsAt }),
            isAdmin: () => options.admin === true,
          },
        },
      ],
    });
    const session = TestBed.inject(ProjectSession);
    const load = vi.spyOn(session, 'load').mockReturnValue();
    const f = TestBed.createComponent(ProjectMembers);
    f.componentRef.setInput('project', {
      id: 12,
      name: '共有',
      position: 0,
      canManage: options.canManage ?? true,
    });
    await f.whenStable();
    const el = f.nativeElement as HTMLElement;
    const click = async (label: string) => {
      const button = [...el.querySelectorAll('button')].find(
        (b) => (b.getAttribute('aria-label') ?? b.textContent?.trim()) === label,
      );
      if (!button) throw new Error(`no button ${label}`);
      button.click();
      await f.whenStable();
    };
    const buttons = () =>
      [...el.querySelectorAll('button')].map(
        (b) => b.getAttribute('aria-label') ?? b.textContent?.trim(),
      );
    const alert = () => el.querySelector('[role="alert"]')?.textContent;
    const notice = () => el.querySelector('[role="status"]')?.textContent;
    return { f, el, api, load, click, buttons, alert, notice };
  }

  it('offers no adding or inviting during a trial, and does not ask for invitations', async () => {
    const { el, buttons, api } = await setup({ trialEndsAt: '2026-12-26T05:05:00Z' });
    expect(el.querySelector('form')).toBeNull();
    expect(buttons()).not.toContain('招待');
    expect(api.listProjectInvitations).not.toHaveBeenCalled();
  });

  it.each([
    [false, '招待'],
    [true, '追加'],
  ])('lets the creator invite, and an admin add (admin: %s)', async (admin, action) => {
    const { buttons, el } = await setup({ admin });
    expect(buttons()).toEqual(['参加 を参加者から外す', '三人目 を参加者から外す', action]);
    expect(el.querySelector('li')?.textContent).toContain('作成者');
  });

  it('lets another member only leave', async () => {
    const { buttons, el, api } = await setup({ me: 3, canManage: false });
    expect(buttons()).toEqual(['このプロジェクトから抜ける']);
    expect(api.listProjectInvitations).not.toHaveBeenCalled();
    expect(el.querySelector('form')).toBeNull();
  });

  async function type(s: Awaited<ReturnType<typeof setup>>, value: string) {
    const input = s.el.querySelector('input')!;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    await s.click('追加');
    return input;
  }

  it('adds by login name and reads the lists again', async () => {
    const s = await setup({ admin: true });
    const input = await type(s, ' new ');
    expect(s.api.addProjectMember).toHaveBeenCalledWith(12, 'new');
    expect(s.api.listProjectMembers).toHaveBeenCalledTimes(2);
    expect(s.api.listProjectInvitations).toHaveBeenCalledTimes(2);
    expect(s.notice()).toBe('新人 を追加しました。');
    expect(input.value).toBe('');
  });

  it('says so when the person already is a member', async () => {
    const s = await setup({ admin: true, api: { addProjectMember: () => of(member) } });
    await type(s, 'member');
    expect(s.notice()).toBe('参加 は、既に参加者です。');
  });

  it('asks for a login name without a request', async () => {
    const s = await setup({ admin: true });
    await type(s, ' ');
    expect(s.api.addProjectMember).not.toHaveBeenCalled();
    expect(s.alert()).toBe('追加する人のログイン名を入力してください。');
  });

  it('keeps the input and the list when adding fails', async () => {
    const s = await setup({
      admin: true,
      api: { addProjectMember: () => throwError(() => ({ error: { message: 'いません' } })) },
    });
    const input = await type(s, 'nobody');
    expect(s.alert()).toBe('いません');
    expect(input.value).toBe('nobody');
    expect(s.el.querySelectorAll('li')).toHaveLength(3);
    expect(s.f.componentInstance.busy()).toBe(false);
  });

  it('sends one request while the answer is still on its way', async () => {
    const answer = new Subject<ProjectMember>();
    const addProjectMember = vi.fn(() => answer);
    const s = await setup({ admin: true, api: { addProjectMember } });
    await type(s, 'new');
    expect(s.el.querySelector<HTMLButtonElement>('form button')?.disabled).toBe(true);
    s.f.componentInstance.add(); // Enter in the input does not go through the button
    expect(addProjectMember).toHaveBeenCalledTimes(1);
    answer.next(member);
    answer.complete();
    await s.f.whenStable();
    expect(s.el.querySelector<HTMLButtonElement>('form button')?.disabled).toBe(false);
  });

  it('reads the list again when the member is already gone, and keeps the message', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    const listProjectMembers = vi
      .fn()
      .mockReturnValueOnce(of({ members: [creator, member] }))
      .mockReturnValue(of({ members: [creator] }));
    const gone = { status: 404, error: { message: '参加者が見つかりません' } };
    const s = await setup({
      api: { listProjectMembers, removeProjectMember: () => throwError(() => gone) },
    });
    const recheck = vi.spyOn(TestBed.inject(ProjectSession), 'recheck');
    await s.click('参加 を参加者から外す');
    expect(s.el.querySelectorAll('li')).toHaveLength(1);
    expect(s.alert()).toBe('参加者が見つかりません');
    expect(recheck).toHaveBeenCalledTimes(1);
    expect(s.api.listProjectInvitations).toHaveBeenCalledTimes(2);
    expect(document.activeElement).toBe(s.el.querySelector('ul'));
  });

  it.each([true, false])(
    'moves the focus when the user had been removed before leaving (admin: %s)',
    async (admin) => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const gone = { status: 404, error: { message: '参加者が見つかりません' } };
      const s = await setup({
        me: 3,
        admin,
        canManage: admin,
        api: { removeProjectMember: () => throwError(() => gone) },
      });
      vi.spyOn(TestBed.inject(ProjectSession), 'recheck').mockReturnValue();
      let left = 0;
      s.f.componentInstance.left.subscribe(() => left++);
      await s.click('このプロジェクトから抜ける');
      expect(left).toBe(admin ? 0 : 1);
      expect(document.activeElement === s.el.querySelector('ul')).toBe(admin);
    },
  );

  it('leaves the focus in the input when the project is gone while adding', async () => {
    const gone = { status: 404, error: { message: 'プロジェクトが見つかりません' } };
    const s = await setup({
      admin: true,
      api: { addProjectMember: () => throwError(() => gone) },
    });
    vi.spyOn(TestBed.inject(ProjectSession), 'recheck').mockReturnValue();
    s.el.querySelector('input')!.focus();
    const input = await type(s, 'new');
    expect(document.activeElement).toBe(input);
  });

  it('removes only after a confirmation', async () => {
    const confirm = vi
      .spyOn(window, 'confirm')
      .mockReturnValueOnce(false)
      .mockReturnValueOnce(true);
    const s = await setup();
    await s.click('参加 を参加者から外す');
    expect(s.api.removeProjectMember).not.toHaveBeenCalled();
    await s.click('参加 を参加者から外す');
    expect(confirm).toHaveBeenCalledTimes(2);
    expect(s.api.removeProjectMember).toHaveBeenCalledWith(12, 3);
    expect(s.load).not.toHaveBeenCalled();
    expect(s.api.listProjectInvitations).toHaveBeenCalledTimes(2);
    expect(s.notice()).toBe('参加 を外しました。');
    expect(document.activeElement).toBe(s.el.querySelector('ul'));
  });

  it.each([
    [false, 1],
    [true, 2],
  ])('leaves after a confirmation (admin: %s)', async (admin, reads) => {
    const confirm = vi
      .spyOn(window, 'confirm')
      .mockReturnValueOnce(false)
      .mockReturnValueOnce(true);
    const s = await setup({ me: 3, canManage: admin, admin });
    let left = 0;
    s.f.componentInstance.left.subscribe(() => left++);
    await s.click('このプロジェクトから抜ける');
    expect(s.api.removeProjectMember).not.toHaveBeenCalled();
    await s.click('このプロジェクトから抜ける');
    expect(s.api.removeProjectMember).toHaveBeenCalledWith(12, 3);
    expect(s.load).toHaveBeenCalledTimes(1);
    expect(s.api.listProjectMembers).toHaveBeenCalledTimes(reads);
    expect(left).toBe(admin ? 0 : 1);
    expect(confirm).toHaveBeenCalledWith(
      `「共有」から抜けますか？${admin ? '' : 'このプロジェクトは開けなくなり、戻るには、もう一度招待してもらう必要があります。'}`,
    );
    expect(s.notice()).toBe(admin ? '「共有」から抜けました。' : '');
  });

  it('moves the focus to the members when an admin cancels the last invitation', async () => {
    const invitation = { id: 1, loginName: 'taro', expiresAt: '2027-01-07T03:00:00Z' };
    const listProjectInvitations = vi
      .fn()
      .mockReturnValueOnce(of({ invitations: [invitation] }))
      .mockReturnValue(of({ invitations: [] }));
    const cancelProjectInvitation = vi.fn(() => of(undefined));
    const s = await setup({
      admin: true,
      api: { listProjectInvitations, cancelProjectInvitation },
    });
    await s.click('taro への招待を取り消す');
    expect(document.activeElement).toBe(s.el.querySelector('ul'));
  });

  it('reads the members again when an invited person was faster', async () => {
    const taken = { status: 409, error: { message: '既に参加者です。' } };
    const s = await setup({ api: { inviteToProject: () => throwError(() => taken) } });
    const input = s.el.querySelector('input')!;
    input.value = 'third';
    input.dispatchEvent(new Event('input'));
    await s.click('招待');
    expect(s.api.listProjectMembers).toHaveBeenCalledTimes(2);
    expect(s.alert()).toBe('既に参加者です。');
  });

  it('can read again after a failed read', async () => {
    const listProjectMembers = vi
      .fn()
      .mockReturnValueOnce(throwError(() => ({ error: { message: '失敗' } })))
      .mockReturnValue(of({ members: [creator] }));
    const s = await setup({ canManage: false, api: { listProjectMembers } });
    expect(s.alert()).toBe('失敗');
    await s.click('再読み込み');
    expect(s.alert()).toBeUndefined();
    expect(s.el.querySelectorAll('li')).toHaveLength(1);
  });

  it('does not assume parent flex layout or handle indent on :host (#450)', async () => {
    const s = await setup({ canManage: false });
    const host = hostCss(s.el);
    expect(host('display')).toBe('grid');
    expect(host('padding-left')).toBe('');
    expect(host('flex')).toBe('');
    expect(host('flex-basis')).toBe('');
    expect(host('flex-grow')).toBe('');
    expect(host('flex-shrink')).toBe('');
  });
});
