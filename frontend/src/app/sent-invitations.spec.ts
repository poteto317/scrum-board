import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Observable, Subject, of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { ProjectInvitation } from './models';
import { ProjectSession } from './project-session';
import { SentInvitations } from './sent-invitations';

const invitation = (id: number, loginName: string): ProjectInvitation => ({
  id,
  loginName,
  expiresAt: '2027-01-07T03:00:00Z',
});
const both = [invitation(1, 'taro'), invitation(2, 'jiro')];

describe('SentInvitations', () => {
  afterEach(() => {
    document.body.replaceChildren();
    vi.restoreAllMocks();
  });

  async function setup(
    lists: ProjectInvitation[][],
    { admin = false, ...extra }: { admin?: boolean } & Record<string, unknown> = {},
  ) {
    let reads = 0;
    const api = {
      listProjectInvitations: vi.fn((): Observable<unknown> =>
        of({ invitations: lists[Math.min(reads++, lists.length - 1)] }),
      ),
      inviteToProject: vi.fn((): Observable<unknown> => of({ invitation: both[0], created: true })),
      cancelProjectInvitation: vi.fn((): Observable<unknown> => of(undefined)),
      ...extra,
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: Api, useValue: api },
        { provide: AuthSession, useValue: { user: signal({ id: 2 }), isAdmin: () => admin } },
      ],
    });
    const recheck = vi.spyOn(TestBed.inject(ProjectSession), 'recheck').mockReturnValue();
    const f = TestBed.createComponent(SentInvitations);
    f.componentRef.setInput('project', { id: 12, name: '共有', position: 0, canManage: true });
    const events: string[] = [];
    f.componentInstance.changed.subscribe(() => events.push('changed'));
    f.componentInstance.emptied.subscribe(() => events.push('emptied'));
    const el = f.nativeElement as HTMLElement;
    document.body.append(el);
    await f.whenStable();
    const cancelButton = (name: string) =>
      el.querySelector<HTMLButtonElement>(`button[aria-label="${name} への招待を取り消す"]`)!;
    const cancel = async (name: string, detail = 1) => {
      cancelButton(name).dispatchEvent(new MouseEvent('click', { detail, bubbles: true }));
      await f.whenStable();
    };
    const invite = async (value: string) => {
      const input = el.querySelector('input')!;
      input.value = value;
      input.dispatchEvent(new Event('input'));
      el.querySelector<HTMLButtonElement>('form button')!.click();
      await f.whenStable();
      return input;
    };
    const status = () => el.querySelector('[role="status"]')?.textContent;
    const alert = () => el.querySelector('[role="alert"]')?.textContent;
    const names = () => [...el.querySelectorAll('li .name')].map((s) => s.textContent);
    return { f, el, api, recheck, events, cancelButton, cancel, invite, status, alert, names };
  }

  const NOTE =
    'ログイン名が正しいかは、ここでは分かりません。相手に確かめてください。承認されると参加者になります。';
  const PENDING_NOTE =
    '断られた場合も、期限までは招待中と出ます。届いていないようなら、ログイン名を確かめ、取り消してから招待し直してください。';
  const notes = (el: HTMLElement) =>
    [...el.querySelectorAll('p.note')].map((p) => p.textContent?.replace(/\s+/g, ''));

  it('always says that it does not know whether the name is right', async () => {
    const s = await setup([[]]);
    expect(notes(s.el)).toContain(NOTE);
    expect(s.el.querySelector('input')!.getAttribute('aria-describedby')).toBe(
      s.el.querySelector('form p')!.id,
    );
    expect(s.el.querySelector('h2')).toBeNull();
  });

  it('invites by login name and reads the list again', async () => {
    const s = await setup([[], [both[0]]]);
    const input = await s.invite(' taro ');
    expect(s.api.inviteToProject).toHaveBeenCalledWith(12, 'taro');
    expect(s.status()).toBe('taro を招待しました。');
    expect(input.value).toBe('');
    expect(s.names()).toEqual(['taro']);
    expect(s.el.querySelector('li')!.textContent).toContain('1月7日 12:00（日本時間）まで');
    expect(notes(s.el)).toContain(PENDING_NOTE);
  });

  it('says so when the name is invited already', async () => {
    const s = await setup([[both[0]]], {
      inviteToProject: () => of({ invitation: both[0], created: false }),
    });
    await s.invite('taro');
    expect(s.status()).toBe('taro は招待中です。');
  });

  it('asks for a login name without a request', async () => {
    const s = await setup([[]]);
    await s.invite(' ');
    expect(s.api.inviteToProject).not.toHaveBeenCalled();
    expect(s.alert()).toBe('招待する人のログイン名を入力してください。');
  });

  it.each([
    [409, true],
    [404, true],
    [429, false],
  ])('keeps the input when inviting fails with %d', async (status, reads) => {
    const failed = { status, error: { message: '断り' } };
    const s = await setup([[]], { inviteToProject: () => throwError(() => failed) });
    const input = await s.invite('taro');
    expect(s.alert()).toBe('断り');
    expect(input.value).toBe('taro');
    expect(s.events).toEqual(reads ? ['changed'] : []);
    expect(s.api.listProjectInvitations).toHaveBeenCalledTimes(reads ? 2 : 1);
    expect(s.recheck).toHaveBeenCalledTimes(status === 404 ? 1 : 0);
  });

  it('sends one request while the answer is still on its way', async () => {
    const answer = new Subject<unknown>();
    const inviteToProject = vi.fn(() => answer);
    const s = await setup([both], { inviteToProject });
    await s.invite('new');
    expect([...s.el.querySelectorAll('button')].map((b) => b.disabled)).toEqual([true, true, true]);
    s.el.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    expect(inviteToProject).toHaveBeenCalledTimes(1);
  });

  it('cancels, and moves the focus away from the next button', async () => {
    const s = await setup([both, [both[1]]]);
    await s.cancel('taro');
    expect(s.api.cancelProjectInvitation).toHaveBeenCalledWith(12, 1);
    expect(s.names()).toEqual(['jiro']);
    expect(s.status()).toBe('taro への招待を取り消しました。');
    expect(document.activeElement).toBe(s.el.querySelector('h2'));
  });

  it('ignores the second half of a double click and a held key', async () => {
    const s = await setup([both]);
    await s.cancel('taro', 2);
    expect(s.api.cancelProjectInvitation).not.toHaveBeenCalled();
    const event = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, cancelable: true });
    s.cancelButton('taro').dispatchEvent(event);
    expect(event.defaultPrevented).toBe(true);
  });

  it('takes the row away when the invitation is gone already', async () => {
    const gone = { status: 404, error: { message: '招待が見つかりません。' } };
    const s = await setup([[both[0]], []], {
      cancelProjectInvitation: () => throwError(() => gone),
    });
    await s.cancel('taro');
    expect(s.names()).toEqual([]);
    expect(s.alert()).toBe('招待が見つかりません。');
    expect(s.events).toEqual(['changed']);
    expect(document.activeElement).toBe(s.el.querySelector('input'));
  });

  it('leaves the focus alone when the page was closed meanwhile', async () => {
    const answer = new Subject<unknown>();
    const s = await setup([both, []], { cancelProjectInvitation: () => answer });
    await s.cancel('taro');
    s.f.destroy();
    answer.next(undefined);
    expect(s.events).toEqual([]);
  });

  it('gives an admin the list without the form', async () => {
    const s = await setup([[both[0]], []], { admin: true });
    expect(s.el.querySelector('form')).toBeNull();
    expect(notes(s.el)).toContain('断られた場合も、期限までは招待中と出ます。');
    await s.cancel('taro');
    expect(s.events).toEqual(['emptied']);
  });

  it('can read the list again after a failure', async () => {
    const listProjectInvitations = vi
      .fn()
      .mockReturnValueOnce(throwError(() => ({ error: { message: '失敗' } })))
      .mockReturnValue(of({ invitations: both }));
    const s = await setup([], { listProjectInvitations });
    expect(s.alert()?.trim()).toBe('招待中の一覧を読み込めませんでした。失敗');
    [...s.el.querySelectorAll('button')].find((b) => b.textContent === '再読み込み')!.click();
    await s.f.whenStable();
    expect(s.alert()).toBeUndefined();
    expect(s.names()).toEqual(['taro', 'jiro']);
  });

  it('leaves the focus where the user moved it meanwhile', async () => {
    const answer = new Subject<unknown>();
    const s = await setup([both, [both[1]]], { cancelProjectInvitation: () => answer });
    await s.cancel('taro');
    const input = s.el.querySelector('input')!;
    input.focus();
    answer.next(undefined);
    answer.complete();
    await s.f.whenStable();
    expect(document.activeElement).toBe(input);
  });

  it('moves the focus also when cancelling fails', async () => {
    const failed = { status: 500, error: { message: '失敗' } };
    const s = await setup([both], { cancelProjectInvitation: () => throwError(() => failed) });
    s.cancelButton('taro').focus(); // as with the keyboard
    await s.cancel('taro');
    expect(s.alert()).toBe('失敗');
    expect(s.names()).toEqual(['taro', 'jiro']);
    expect(document.activeElement).toBe(s.el.querySelector('h2'));
  });
});
