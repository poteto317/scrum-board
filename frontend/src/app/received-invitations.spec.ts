import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Observable, Subject, of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { ReceivedInvitation } from './models';
import { ProjectInvitations } from './project-invitations';
import { ProjectSession } from './project-session';
import { ReceivedInvitations } from './received-invitations';

const invitation = (id: number, projectName: string): ReceivedInvitation => ({
  id,
  projectName,
  invitedBy: { loginName: 'taro', displayName: '太郎' },
  expiresAt: '2027-01-07T03:00:00Z',
});
const both = [invitation(1, '甲'), invitation(2, '乙')];

describe('ReceivedInvitations', () => {
  afterEach(() => {
    document.body.replaceChildren();
    vi.restoreAllMocks();
  });

  async function setup(lists: ReceivedInvitation[][], extra: Record<string, unknown> = {}) {
    let reads = 0;
    const user = signal<{ id: number } | null>(null);
    const api = {
      listReceivedInvitations: vi.fn((): Observable<unknown> =>
        of({ invitations: lists[Math.min(reads++, lists.length - 1)] }),
      ),
      acceptInvitation: vi.fn((): Observable<unknown> => of({ projectId: 7 })),
      declineInvitation: vi.fn((): Observable<unknown> => of(undefined)),
      ...extra,
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: Api, useValue: api },
        { provide: AuthSession, useValue: { user } },
      ],
    });
    const session = TestBed.inject(ProjectSession);
    const load = vi.spyOn(session, 'load').mockReturnValue();
    const recheck = vi.spyOn(session, 'recheck').mockReturnValue();
    TestBed.inject(ProjectInvitations); // App uses it before any page is open
    TestBed.tick();
    const f = TestBed.createComponent(ReceivedInvitations);
    let emptied = 0;
    f.componentInstance.emptied.subscribe(() => emptied++);
    const el = f.nativeElement as HTMLElement;
    document.body.append(el);
    await f.whenStable();
    const button = (label: string) =>
      el.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!;
    const press = async (label: string, detail = 1) => {
      button(label).focus();
      button(label).dispatchEvent(new MouseEvent('click', { detail, bubbles: true }));
      await f.whenStable();
    };
    const status = () => el.querySelector('[role="status"]')?.textContent;
    const alert = () => el.querySelector('[role="alert"]')?.textContent?.trim();
    const names = () => [...el.querySelectorAll('li strong')].map((s) => s.textContent);
    return {
      f,
      el,
      api,
      user,
      load,
      recheck,
      button,
      press,
      status,
      alert,
      names,
      emptied: () => emptied,
    };
  }

  it('shows who invites to what and until when', async () => {
    const s = await setup([[both[0]]]);
    expect(s.el.querySelector('h2')?.textContent).toBe('届いた招待');
    const text = s.el.querySelector('li')!.textContent!.replace(/\s+/g, ' ');
    expect(text).toContain('甲');
    expect(text).toContain('招待した人: 太郎（taro）');
    expect(text).toContain('期限: 1月7日 12:00（日本時間）');
  });

  it('shows nothing but an empty status without invitations', async () => {
    const s = await setup([[]]);
    expect(s.el.querySelector('h2, li, button')).toBeNull();
    expect(s.status()).toBe('');
  });

  it('joins, says so and reads the projects again', async () => {
    const s = await setup([both, [both[1]]]);
    await s.press('「甲」に参加する');
    expect(s.api.acceptInvitation).toHaveBeenCalledWith(1);
    expect(s.names()).toEqual(['乙']);
    expect(s.status()).toBe('「甲」に参加しました。');
    expect(s.load).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(s.el.querySelector('h2'));
    expect(s.emptied()).toBe(0);
  });

  it('still says so after the last one, and hands the focus over', async () => {
    const s = await setup([[both[0]], []]);
    await s.press('「甲」に参加する');
    expect(s.el.querySelector('h2')).toBeNull();
    expect(s.status()).toBe('「甲」に参加しました。');
    expect(s.emptied()).toBe(1);
  });

  it('leaves the focus where the user moved it meanwhile', async () => {
    const answer = new Subject<unknown>();
    const s = await setup([both, [both[1]]], { acceptInvitation: () => answer });
    await s.press('「甲」に参加する');
    const elsewhere = document.body.appendChild(document.createElement('button'));
    elsewhere.focus();
    answer.next({ projectId: 7 });
    answer.complete();
    await s.f.whenStable();
    expect(document.activeElement).toBe(elsewhere);
  });

  it('declines only after a confirmation', async () => {
    const confirm = vi
      .spyOn(window, 'confirm')
      .mockReturnValueOnce(false)
      .mockReturnValueOnce(true);
    const s = await setup([both, [both[1]]]);
    await s.press('「甲」への招待を断る');
    expect(s.api.declineInvitation).not.toHaveBeenCalled();
    expect(confirm).toHaveBeenCalledWith(
      '「甲」への招待を断りますか？断ったことは、招待した人には伝わりません。後で参加したくなったら、招待を取り消して、もう一度招待してもらってください。',
    );
    await s.press('「甲」への招待を断る');
    expect(s.api.declineInvitation).toHaveBeenCalledWith(1);
    expect(s.names()).toEqual(['乙']);
    expect(s.status()).toBe('「甲」への招待を断りました。');
    expect(s.load).not.toHaveBeenCalled();
  });

  it('ignores the second half of a double click and a held key', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    const s = await setup([both]);
    await s.press('「甲」に参加する', 2);
    await s.press('「甲」への招待を断る', 2);
    expect(s.api.acceptInvitation).not.toHaveBeenCalled();
    expect(s.api.declineInvitation).not.toHaveBeenCalled();
    for (const label of ['「甲」に参加する', '「甲」への招待を断る']) {
      for (const [repeat, key, stopped] of [
        [true, 'Enter', true],
        [true, ' ', true],
        [false, 'Enter', false],
        [true, 'Tab', false],
      ] as const) {
        const event = new KeyboardEvent('keydown', { key, repeat, cancelable: true });
        s.button(label).dispatchEvent(event);
        expect(event.defaultPrevented).toBe(stopped);
      }
    }
  });

  it('disables every button while one answer is on its way', async () => {
    const answer = new Subject<unknown>();
    const acceptInvitation = vi.fn(() => answer);
    const s = await setup([both, [both[1]]], { acceptInvitation });
    await s.press('「甲」に参加する');
    const disabled = () => [...s.el.querySelectorAll('button')].map((b) => b.disabled);
    expect(disabled()).toEqual([true, true, true, true]);
    TestBed.inject(ProjectInvitations).decline(both[1], () => {});
    expect(s.api.declineInvitation).not.toHaveBeenCalled();
    answer.next({ projectId: 7 });
    answer.complete();
    await s.f.whenStable();
    expect(disabled()).toEqual([false, false]);
  });

  it('takes an invitation away that is gone, and reads both lists again', async () => {
    const gone = { status: 404, error: { message: '招待が見つかりません。' } };
    const s = await setup([both, [both[1]]], { acceptInvitation: () => throwError(() => gone) });
    await s.press('「甲」に参加する');
    expect(s.alert()).toBe('招待が見つかりません。');
    expect(s.names()).toEqual(['乙']);
    expect(s.recheck).toHaveBeenCalledTimes(1);
    expect(s.api.listReceivedInvitations).toHaveBeenCalledTimes(2);
  });

  it('keeps the invitation when the answer fails otherwise', async () => {
    const failed = { status: 500, error: { message: '失敗' } };
    const s = await setup([both], { acceptInvitation: () => throwError(() => failed) });
    await s.press('「甲」に参加する');
    expect(s.alert()).toBe('失敗');
    expect(s.names()).toEqual(['甲', '乙']);
    expect(s.button('「甲」に参加する').disabled).toBe(false);
    expect(s.api.listReceivedInvitations).toHaveBeenCalledTimes(1);
  });

  it('can read again after a failed read', async () => {
    const listReceivedInvitations = vi
      .fn()
      .mockReturnValueOnce(throwError(() => ({ error: { message: '失敗' } })))
      .mockReturnValue(of({ invitations: both }));
    const s = await setup([], { listReceivedInvitations });
    expect(s.alert()).toBe('届いた招待を読み込めませんでした。失敗');
    s.el.querySelector('button')!.click();
    await s.f.whenStable();
    expect(s.alert()).toBeUndefined();
    expect(s.names()).toEqual(['甲', '乙']);
  });

  it('forgets the result of the last visit', async () => {
    const s = await setup([[both[0]], []]);
    await s.press('「甲」に参加する');
    s.f.destroy();
    const again = TestBed.createComponent(ReceivedInvitations);
    await again.whenStable();
    expect(again.nativeElement.querySelector('[role="status"]').textContent).toBe('');
  });

  it('does not show the next user what the previous one joined', async () => {
    const s = await setup([[both[0]], []]);
    s.user.set({ id: 1 });
    await s.f.whenStable();
    TestBed.inject(ProjectInvitations).accept(both[0], () => {});
    await s.f.whenStable();
    expect(s.status()).toBe('「甲」に参加しました。');
    s.user.set({ id: 2 });
    await s.f.whenStable();
    expect(s.status()).toBe('');
  });

  describe('answers that arrive late', () => {
    it('does not keep the invitations of a session that ended', async () => {
      const list = new Subject<unknown>();
      const s = await setup([], { listReceivedInvitations: () => list });
      s.user.set({ id: 1 });
      TestBed.tick();
      s.user.set(null);
      TestBed.tick();
      list.next({ invitations: both });
      expect(TestBed.inject(ProjectInvitations).received()).toEqual([]);
    });

    it('leaves the focus alone when the page was closed meanwhile', async () => {
      const answer = new Subject<unknown>();
      const s = await setup([both, []], { acceptInvitation: () => answer });
      await s.press('「甲」に参加する');
      s.f.destroy();
      answer.next({ projectId: 7 });
      expect(s.load).toHaveBeenCalledTimes(1);
      expect(s.emptied()).toBe(0);
    });

    it('does not bring back an invitation that was answered', async () => {
      const old = new Subject<unknown>();
      const listReceivedInvitations = vi
        .fn()
        .mockReturnValueOnce(of({ invitations: both }))
        .mockReturnValueOnce(old)
        .mockReturnValue(of({ invitations: [both[1]] }));
      const s = await setup([], { listReceivedInvitations });
      TestBed.inject(ProjectInvitations).refresh();
      await s.press('「甲」に参加する');
      old.next({ invitations: both });
      await s.f.whenStable();
      expect(s.names()).toEqual(['乙']);
    });

    it('does not show those of the previous user', async () => {
      const list = new Subject<unknown>();
      const answer = new Subject<unknown>();
      const listReceivedInvitations = vi
        .fn()
        .mockReturnValueOnce(of({ invitations: both }))
        .mockReturnValueOnce(list)
        .mockReturnValue(of({ invitations: [] }));
      const s = await setup([], { listReceivedInvitations, acceptInvitation: () => answer });
      const invitations = TestBed.inject(ProjectInvitations);
      await s.press('「甲」に参加する');
      invitations.refresh();
      s.user.set({ id: 2 });
      TestBed.tick();
      answer.next({ projectId: 7 });
      list.next({ invitations: both });
      await s.f.whenStable();
      expect(s.names()).toEqual([]);
      expect(s.status()).toBe('');
      expect(s.load).not.toHaveBeenCalled();
      expect(invitations.answering()).toBe(false);
    });
  });
});
