import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Observable, of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, AICredits, APIKeyPublic } from './api';
import { RecentPages } from './recent-pages';
import { AuthSession } from './auth-session';
import {
  AI_EXHAUSTED_MEMBER_MESSAGE,
  AI_EXHAUSTED_MESSAGE,
  AI_LOW_REMAINING_MESSAGE,
  AI_UNCONFIGURED_MESSAGE,
} from './ai-unavailable-copy';
import {
  AI_CREDITS_APPROXIMATE_NOTE,
  AI_CREDITS_EXHAUSTED_ADMIN,
  AI_CREDITS_LIMIT_INVALID,
  SELF_SIGNUP_DAILY_LABEL,
  selfSignUpDailyNotice,
} from './ai-credits-settings-copy';
import { SettingsPage } from './settings';
import {
  AI_CHAT_REOPEN_MODE_KEY,
  setAiChatReopenModeReadOverrideForTests,
} from './project-ai-chat-reopen-prefs';

const okUsage = { requestCount: 2, inputTokens: 10, outputTokens: 20, configured: true };

function credits(partial: Partial<AICredits> = {}): AICredits {
  return {
    limitTokens: 1000,
    usedTokens: 100,
    remainingTokens: 900,
    unlimited: false,
    approximate: true,
    period: 'cumulative',
    configured: true,
    ...partial,
  };
}

function setup(opts: {
  isAdmin?: boolean;
  getAIUsage?: ReturnType<typeof vi.fn>;
  saveChatModels?: ReturnType<typeof vi.fn>;
  getAIKeyStatus?: ReturnType<typeof vi.fn>;
  saveAIKey?: ReturnType<typeof vi.fn>;
  getAICredits?: ReturnType<typeof vi.fn>;
  putAICredits?: ReturnType<typeof vi.fn>;
  changePassword?: ReturnType<typeof vi.fn>;
  logoutAll?: ReturnType<typeof vi.fn>;
  logout?: ReturnType<typeof vi.fn>;
  boardMeta?: ReturnType<typeof vi.fn>;
  patchBoardSettings?: ReturnType<typeof vi.fn>;
  oauth?: { githubLogin?: boolean; appleLogin?: boolean; xLogin?: boolean };
  trialEndsAt?: string;
  getSecurityAudit?: ReturnType<typeof vi.fn>;
} = {}) {
  const getAIUsage = opts.getAIUsage ?? vi.fn(() => of(okUsage));
  const getAICredits = opts.getAICredits ?? vi.fn(() => of(credits()));
  const putAICredits = opts.putAICredits ?? vi.fn(() => of(credits({ limitTokens: 5000, remainingTokens: 4900 })));
  const changePassword = opts.changePassword ?? vi.fn(() => of({ id: 1, loginName: 'u', displayName: 'U', role: 'member' }));
  const logoutAll = opts.logoutAll ?? vi.fn(() => of(undefined));
  const logout = opts.logout ?? vi.fn(() => of(undefined));
  const boardMeta =
    opts.boardMeta ??
    vi.fn(() =>
      of({
        columns: [],
        settings: { cardLayout: 'pack', passwordMaxAgeDays: 90 },
      }),
    );
  const patchBoardSettings =
    opts.patchBoardSettings ??
    vi.fn(() =>
      of({
        settings: { cardLayout: 'pack', passwordMaxAgeDays: 30 },
      }),
    );
  const getSecurityAudit = opts.getSecurityAudit ?? vi.fn(() => of({ events: [] }));
  const listAPIKeys = vi.fn((): Observable<APIKeyPublic[]> => of([]));
  const createAPIKey = vi.fn((_name: string, projectId?: number) =>
    of({
      projectId,
      id: 1,
      name: 'cli',
      keyPrefix: 'sbk_abcd1234',
      apiKey: 'sbk_' + 'ab'.repeat(32),
      createdAt: '2026-01-01T00:00:00Z',
      lastUsedAt: null,
    }),
  );
  const revokeAPIKey = vi.fn(() => of(''));
  const user = signal({
    id: 1,
    loginName: 'u',
    displayName: 'U',
    role: (opts.isAdmin ? 'admin' : 'member') as 'admin' | 'member',
    disabled: false,
    passwordExpired: false,
    trialEndsAt: opts.trialEndsAt,
  });
  TestBed.configureTestingModule({
    imports: [SettingsPage],
    providers: [
      provideRouter([]),
      {
        provide: Api,
        useValue: {
          publicConfig: () => of({ publicOrigin: '', ...opts.oauth }),
          oauthStatus: () => of({ linked: false }),
          getAIUsage,
          getAICredits,
          putAICredits,
          saveChatModels: opts.saveChatModels,
          getAIKeyStatus: opts.getAIKeyStatus ?? (() => of({ status: 'missing' })),
          saveAIKey: opts.saveAIKey,
          changePassword,
          boardMeta,
          patchBoardSettings,
          getSecurityAudit,
          listProjects: () => of({ projects: [{ id: 7, name: 'App', position: 1 }] }),
          listAPIKeys,
          createAPIKey,
          revokeAPIKey,
        },
      },
      {
        provide: AuthSession,
        useValue: {
          isAdmin: () => opts.isAdmin ?? false,
          user,
          logoutAll,
          logout,
        },
      },
    ],
  });
  const f = TestBed.createComponent(SettingsPage);
  f.detectChanges();
  return { f, getAIUsage, getAICredits, putAICredits, changePassword, logoutAll, logout, listAPIKeys };
}

describe('SettingsPage', () => {
  const models = [{ provider: 'claude' as const, model: 'c1' }, { provider: 'openai' as const, model: 'o1' }];
  const catalog = () => ({ ...credits(), availableChatModels: models, chatModels: models.slice(0, 1) });

  it('lets a member save a personal selection without exposing the shared key form', () => {
    const save = vi.fn(() => of(undefined));
    const { f } = setup({ saveChatModels: save, getAICredits: vi.fn(() => of(catalog())) });
    expect(f.nativeElement.querySelector('#openai-key')).toBeNull();
    const panel = f.nativeElement.querySelector('app-chat-model-settings');
    panel.querySelectorAll('input')[1].click();
    f.detectChanges();
    panel.querySelector('.primary').click();
    expect(save).toHaveBeenCalledExactlyOnceWith(1, models.map((m) => ({ ...m, visible: true })));
  });

  it('restores hidden models, keeps drafts across credits reloads and prevents duplicate saves', () => {
    const pending = new Subject<void>();
    const save = vi.fn(() => pending);
    const get = vi.fn(() => of(catalog()));
    const { f } = setup({ isAdmin: true, saveChatModels: save, getAICredits: get });
    const panel = f.nativeElement.querySelector('app-chat-model-settings');
    expect(f.nativeElement.textContent).toContain('設定済み');
    const boxes = () => Array.from(panel.querySelectorAll('input')) as HTMLInputElement[];
    expect(boxes().map((b) => b.checked)).toEqual([true, false]);
    boxes()[0].click();
    f.detectChanges();
    const submit = panel.querySelector('.primary');
    expect(submit.disabled).toBe(true);
    boxes()[1].click();
    f.componentInstance.draftLimit.set('5900');
    f.componentInstance.aiKeySaved();
    f.detectChanges();
    expect(boxes().map((b) => b.checked)).toEqual([false, true]);
    submit.click();
    submit.click();
    expect(save).toHaveBeenCalledExactlyOnceWith(1, models.map((m,i) => ({ ...m, visible: i === 1 })));
    get.mockReturnValue(of({ ...catalog(), chatModels: models.slice(1) }));
    pending.next();
    f.detectChanges();
    expect(f.componentInstance.draftLimit()).toBe('5900');
    expect(panel.textContent).toContain('保存しました');
    expect(boxes().map((b) => b.checked)).toEqual([false, true]);
  });

  it('keeps the saved selection if reload fails and accepts later changes from another tab', () => {
    const get = vi.fn().mockReturnValueOnce(of(catalog())).mockReturnValueOnce(throwError(() => new Error('offline')))
      .mockReturnValue(of(catalog()));
    const { f } = setup({ saveChatModels: vi.fn(() => of(undefined)), getAICredits: get });
    const panel = f.nativeElement.querySelector('app-chat-model-settings');
    panel.querySelectorAll('input')[1].click();
    f.detectChanges();
    panel.querySelector('.primary').click();
    f.detectChanges();
    expect(panel.querySelectorAll('input')[1].checked).toBe(true);
    expect(panel.querySelector('.primary').disabled).toBe(true);
    f.componentInstance.reloadCredits();
    f.detectChanges();
    expect(panel.querySelectorAll('input')[1].checked).toBe(false);
  });

  it('ignores outdated model choices in a late credit limit response', () => {
    const limit = new Subject<AICredits>();
    const get = vi.fn().mockReturnValueOnce(of(catalog())).mockReturnValue(of({ ...catalog(), chatModels: models }));
    const { f } = setup({ isAdmin: true, saveChatModels: vi.fn(() => of(undefined)), getAICredits: get,
      putAICredits: vi.fn(() => limit) });
    f.componentInstance.saveCredits();
    const panel = f.nativeElement.querySelector('app-chat-model-settings');
    panel.querySelectorAll('input')[1].click();
    f.detectChanges();
    panel.querySelector('.primary').click();
    limit.next(catalog());
    f.detectChanges();
    expect(panel.querySelectorAll('input')[1].checked).toBe(true);
  });

  it('keeps changes on save failure', () => {
    const { f } = setup({ isAdmin: true, getAICredits: vi.fn(() => of(catalog())),
      saveChatModels: vi.fn(() => throwError(() => new Error('offline'))) });
    const panel = f.nativeElement.querySelector('app-chat-model-settings');
    panel.querySelectorAll('input')[1].click();
    f.detectChanges();
    panel.querySelector('.primary').click();
    f.detectChanges();
    expect(panel.querySelectorAll('input')[1].checked).toBe(true);
    expect(panel.querySelector('[role=alert]')).not.toBeNull();
  });

  it.each(['active', 'unknown', 'disabled'])('blocks both shared keys when %s', (status) => {
    const { f } = setup({ isAdmin: true, getAIKeyStatus: vi.fn(() => of({ status })) });
    expect(f.nativeElement.querySelector('#claude-key, #openai-key')).toBeNull();
  });

  it('rechecks Claude without saving again after an uncertain response', () => {
    const pending = new Subject<void>();
    const saveAIKey = vi.fn(() => pending);
    const getAIKeyStatus = vi.fn(() => of({ status: 'invalid' }));
    const { f } = setup({ isAdmin: true, getAIKeyStatus, saveAIKey });
    const field = f.nativeElement.querySelector('#claude-key');
    field.value = 'sk-ant-not-real';
    f.nativeElement.querySelector('#save-claude-key').click();
    expect(saveAIKey).toHaveBeenCalledExactlyOnceWith('claude', 'sk-ant-not-real');
    expect(field.value).toBe('');
    pending.error({ status: 503 });
    f.detectChanges();
    expect(f.nativeElement.querySelector('#claude-key')).toBeNull();
    getAIKeyStatus.mockReturnValue(of({ status: 'active' }));
    f.nativeElement.querySelector('#claude-key-heading').parentElement.querySelector('button').click();
    f.detectChanges();
    expect(saveAIKey).toHaveBeenCalledTimes(1);
    expect(f.nativeElement.querySelector('#claude-key')).toBeNull();
    expect(f.nativeElement.textContent).toContain('有効な間は変更できません');
  });

  it('keeps OpenAI key input admin-only', () => {
    const { f } = setup();
    expect(f.nativeElement.querySelector('#openai-key')).toBeNull();
  });

  it.each([true, false])('clears a shared key and guards concurrent saves, success=%s', (ok) => {
    const pending = new Subject<void>();
    const save = vi.fn(() => pending);
    const status = vi.fn(() => of({ ...credits(), canSaveOpenAIKey: true }));
    const { f } = setup({ isAdmin: true, saveAIKey: save, getAICredits: status });
    const field = f.nativeElement.querySelector('#openai-key') as HTMLInputElement;
    expect(field.type).toBe('password');
    expect(field.value).toBe('');
    f.componentInstance.draftLimit.set('5500');
    field.value = 'sk-example-not-real';
    const button = f.nativeElement.querySelector('#save-openai-key');
    button.click();
    expect(field.value).toBe('');
    button.click();
    expect(save).toHaveBeenCalledExactlyOnceWith('openai', 'sk-example-not-real');
    if (ok) pending.next();
    else pending.error(new Error('sk-example-not-real'));
    f.detectChanges();
    expect(status).toHaveBeenCalledTimes(ok ? 2 : 1);
    expect(f.nativeElement.querySelector('#openai-key')).toBeNull();
    expect(f.nativeElement.textContent).toContain('状態を確認できない');
    expect(f.componentInstance.draftLimit()).toBe('5500');
    expect(f.nativeElement.textContent).not.toContain('sk-example-not-real');
    expect(f.nativeElement.textContent).toContain(ok ? '保存しました' : '保存を確認できません');
  });

  afterEach(() => {
    setAiChatReopenModeReadOverrideForTests(null);
    localStorage.removeItem(AI_CHAT_REOPEN_MODE_KEY);
    localStorage.removeItem('scrumboard:recent-pages:1');
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('shows a section for each configured provider', () => {
    const headings = (oauth?: Record<string, boolean>) => {
      const el = setup({ oauth }).f.nativeElement as HTMLElement;
      const found = [...el.querySelectorAll('section:has(app-oauth-link)')].map((section) => [
        section.querySelector(`#${section.getAttribute('aria-labelledby')}`)!.textContent,
        section.querySelector('button')!.textContent!.trim(),
      ]);
      TestBed.resetTestingModule();
      return found;
    };
    const github = ['GitHub アカウント連携', 'GitHub と連携'];
    const apple = ['Apple アカウント連携', 'Apple と連携'];
    const x = ['X アカウント連携', 'X と連携'];
    expect(headings()).toEqual([]);
    expect(headings({ githubLogin: true })).toEqual([github]);
    expect(headings({ appleLogin: true })).toEqual([apple]);
    expect(headings({ xLogin: true })).toEqual([x]);
    expect(headings({ githubLogin: true, appleLogin: true, xLogin: true })).toEqual([
      github,
      apple,
      x,
    ]);
  });

  it('shows the issued scope in the one-time result and key list', () => {
    const { f, listAPIKeys } = setup();
    const select = f.nativeElement.querySelector(
      'select[name="apiKeyProject"]',
    ) as HTMLSelectElement;
    select.value = '7';
    select.dispatchEvent(new Event('change'));
    listAPIKeys.mockReturnValue(
      of([
        {
          id: 1,
          projectId: 7,
          name: 'cli',
          keyPrefix: 'sbk_p_abcd',
          createdAt: '2026-01-01T00:00:00Z',
          lastUsedAt: null,
        },
      ]),
    );
    f.componentInstance.apiKeyName.set('cli');
    f.componentInstance.createAPIKey();
    f.detectChanges();
    const section = f.nativeElement.querySelector('[aria-labelledby="api-keys-heading"]');
    expect(section.querySelector('[role="status"]').textContent).toContain('App (#7)');
    expect(section.querySelector('tbody').textContent).toContain('App (#7)');
  });

  it('lets members toggle recent pages and reflects sidebar changes', () => {
    const { f } = setup();
    const history = TestBed.inject(RecentPages);
    const toggle = f.nativeElement.querySelector('#show-recent-pages') as HTMLInputElement;
    expect(toggle).toBeTruthy();
    expect(toggle.checked).toBe(true);
    toggle.click();
    f.detectChanges();
    expect(history.enabled()).toBe(false);
    history.setEnabled(true);
    f.detectChanges();
    expect(toggle.checked).toBe(true);
  });

  it('keeps chat exhausted copy aligned with settings capability', () => {
    expect(AI_EXHAUSTED_MESSAGE).toBe(
      'AI の利用上限に達しています。設定で上限を確認・変更できます。',
    );
  });

  it('guides admins with only Claude managed in settings', () => {
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of({ ...credits({ configured: false }), canSaveClaudeKey: true })),
      getAIUsage: vi.fn(() => of({ requestCount: 0, inputTokens: 0, outputTokens: 0, configured: false })),
    });
    expect(f.nativeElement.textContent).toContain('「Claude API キー」欄');
    expect(f.nativeElement.textContent).not.toContain('ANTHROPIC_API_KEY');
  });

  it('points admins to the shared key form when the secret is empty', () => {
    const { f } = setup({
      isAdmin: true,
      getAIUsage: vi.fn(() => of({ requestCount: 0, inputTokens: 0, outputTokens: 0, configured: false })),
      getAICredits: vi.fn(() => of({ ...credits({ configured: false }), canSaveOpenAIKey: true })),
    });
    expect(f.nativeElement.textContent).toContain('「OpenAI API キー」欄');
    expect(f.nativeElement.textContent).not.toContain('OPENAI_API_KEY');
  });

  it('keeps settings unconfigured copy aligned with AI_UNCONFIGURED_MESSAGE', () => {
    const { f } = setup({
      isAdmin: true,
      getAIUsage: vi.fn(() =>
        of({ requestCount: 0, inputTokens: 0, outputTokens: 0, configured: false }),
      ),
      getAICredits: vi.fn(() => of(credits({ configured: false }))),
    });
    const text = (f.nativeElement.textContent as string).replace(/\s+/g, ' ');
    const expected = AI_UNCONFIGURED_MESSAGE.replace(/\s+/g, ' ');
    expect(text).toContain(expected);
  });

  it('shows usage when configured', () => {
    const { f, getAIUsage } = setup({ isAdmin: true });
    expect(getAIUsage).toHaveBeenCalled();
    expect(f.componentInstance.usage()?.requestCount).toBe(2);
    expect(f.nativeElement.textContent).toContain('設定済み');
    expect(f.nativeElement.textContent).toContain('2');
  });

  it('loads usage and credits in parallel', () => {
    const { getAIUsage, getAICredits } = setup({ isAdmin: true });
    expect(getAIUsage).toHaveBeenCalled();
    expect(getAICredits).toHaveBeenCalled();
  });

  it('shows credit remaining used limit period and approximate note', () => {
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() =>
        of(credits({ remainingTokens: 123, usedTokens: 77, limitTokens: 200 })),
      ),
    });
    const text = f.nativeElement.textContent as string;
    expect(text).toContain('123');
    expect(text).toContain('77');
    expect(text).toContain('200');
    expect(text).toContain('累計');
    expect(text).toContain(AI_CREDITS_APPROXIMATE_NOTE);
  });

  it('shows 上限なし for unlimited remaining and limit', () => {
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() =>
        of(
          credits({
            unlimited: true,
            limitTokens: null,
            remainingTokens: null,
          }),
        ),
      ),
    });
    const text = f.nativeElement.textContent as string;
    expect(text.match(/上限なし/g)?.length).toBeGreaterThanOrEqual(2);
  });

  it('shows credits loading status while pending', () => {
    const pending = new Subject<AICredits>();
    const { f } = setup({ getAICredits: vi.fn(() => pending) });
    expect(f.nativeElement.textContent).toContain('読み込み中…');
  });

  it('shows credits error alert and reloads on retry', () => {
    const getAICredits = vi
      .fn()
      .mockReturnValueOnce(throwError(() => ({ status: 500, error: { message: 'クレジット失敗' } })))
      .mockReturnValueOnce(of(credits()));
    const { f } = setup({ getAICredits });
    expect(f.nativeElement.querySelector('[role="alert"]')?.textContent).toContain('クレジット失敗');
    const btn = Array.from(f.nativeElement.querySelectorAll('button') as NodeListOf<HTMLButtonElement>).find(
      (b) => b.textContent?.includes('再読み込み'),
    );
    expect(btn).toBeTruthy();
    btn!.click();
    f.detectChanges();
    expect(getAICredits).toHaveBeenCalledTimes(2);
  });

  it('has no setting for the projects of a status: each project has its own', () => {
    const { f } = setup({ isAdmin: true });
    expect(f.nativeElement.textContent).not.toContain('ステータスの表示対象');
  });

  it('shows low remaining status with message', () => {
    const { f } = setup({
      getAICredits: vi.fn(() => of(credits({ limitTokens: 1000, remainingTokens: 99 }))),
    });
    const status = f.nativeElement.querySelector('[role="status"]');
    expect(status?.textContent).toContain(AI_LOW_REMAINING_MESSAGE);
  });

  describe('for a member', () => {
    const daily = {
      resetAt: '2026-12-26T00:00:00+09:00',
      chat: { limit: 20, used: 3, remaining: 17 },
      format: { limit: 20, used: 0, remaining: 20 },
    };
    const hidden = { limitTokens: null, usedTokens: 0, remainingTokens: null, unlimited: true };
    const section = (partial: Partial<AICredits>) => {
      const { f, getAIUsage } = setup({ getAICredits: vi.fn(() => of(credits(partial))) });
      expect(getAIUsage).not.toHaveBeenCalled();
      const root = f.nativeElement as HTMLElement;
      expect(root.querySelector('#ai-usage-heading')).toBeNull();
      return root.querySelector('[aria-labelledby="ai-credits-heading"]') as HTMLElement;
    };
    const lines = (el: HTMLElement) =>
      [...el.querySelectorAll('.own-daily li')].map((li) => li.textContent!.trim());

    it('shows what the member has left today and nothing of the whole workspace', () => {
      const el = section({ ...hidden, daily });
      expect(el.querySelector('h2')!.textContent).toBe('AI の残り');
      expect(lines(el)).toEqual(['AIに聞く: 今日はあと17件', 'AIでの校正: 今日はあと20件']);
      expect(el.querySelector('.usage-grid, .approximate-note, .credits-edit')).toBeNull();
    });

    it('says that there is no limit when the server sends none', () => {
      expect(lines(section({ ...hidden, daily: null }))).toEqual([
        'AIに聞く: 1日の上限なし',
        'AIでの校正: 1日の上限なし',
      ]);
    });

    it('shows only the reason while the AI cannot be used', () => {
      const exhausted = section({ ...hidden, unlimited: false, remainingTokens: 0, daily });
      expect(exhausted.textContent).toContain(AI_EXHAUSTED_MEMBER_MESSAGE);
      expect(lines(exhausted)).toEqual([]);
      TestBed.resetTestingModule();
      const unconfigured = section({ ...hidden, configured: false, daily });
      expect(unconfigured.textContent).toContain('キー設定と保存先');
      expect(unconfigured.querySelector('.own-daily')).toBeNull();
    });
  });

  it('shows an admin the whole workspace, not the own daily uses', () => {
    const { f } = setup({ isAdmin: true });
    expect(f.nativeElement.querySelector('#ai-credits-heading').textContent).toBe('AIクレジット');
    expect(f.nativeElement.querySelector('#ai-usage-heading')).not.toBeNull();
    expect(f.nativeElement.querySelector('.own-daily')).toBeNull();
  });

  it('shows member exhausted copy without edit UI', () => {
    const { f } = setup({
      isAdmin: false,
      getAICredits: vi.fn(() => of(credits({ remainingTokens: 0 }))),
    });
    expect(f.nativeElement.textContent).toContain(AI_EXHAUSTED_MEMBER_MESSAGE);
    expect(f.nativeElement.textContent).not.toContain('上限トークン');
    expect(f.nativeElement.querySelector('.credits-edit')).toBeNull();
  });

  it('treats remainingTokens null as exhausted (fail-closed)', () => {
    const { f } = setup({
      isAdmin: false,
      getAICredits: vi.fn(() =>
        of(credits({ unlimited: false, remainingTokens: null, limitTokens: 1000 })),
      ),
    });
    expect(f.nativeElement.textContent).toContain(AI_EXHAUSTED_MEMBER_MESSAGE);
  });

  it('shows admin exhausted copy with edit UI', () => {
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of(credits({ remainingTokens: 0 }))),
    });
    expect(f.nativeElement.textContent).toContain(AI_CREDITS_EXHAUSTED_ADMIN);
    expect(f.nativeElement.querySelector('.credits-edit')).toBeTruthy();
  });

  it('shows admins what sign-ups and trials used today, with a notice from 80%', () => {
    const quota = (used: number) => ({ limit: 200, used, remaining: Math.max(0, 200 - used) });
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of(credits({ selfSignUpDaily: quota(12) }))),
    });
    const element = (selector: string) => f.nativeElement.querySelector(selector)?.textContent.trim();
    expect(element('.self-signup-daily dt')).toBe(SELF_SIGNUP_DAILY_LABEL);
    expect(element('.self-signup-daily dd')).toBe('12 / 200 件');
    expect(element('.self-signup-notice')).toBeUndefined();
    f.componentInstance.credits.set(credits({ selfSignUpDaily: quota(160) }));
    f.detectChanges();
    expect(element('.self-signup-notice')).toBe(selfSignUpDailyNotice(quota(160)));
    for (const selfSignUpDaily of [null, undefined]) {
      f.componentInstance.credits.set(credits({ selfSignUpDaily }));
      f.detectChanges();
      expect(element('.self-signup-daily')).toBeUndefined();
      expect(element('.self-signup-notice')).toBeUndefined();
    }
  });

  it('reloads usage without refetching credits', () => {
    const { f, getAICredits } = setup();
    const before = getAICredits.mock.calls.length;
    f.componentInstance.reloadUsage();
    expect(getAICredits.mock.calls.length).toBe(before);
  });

  it('restores draft limit when unlimited is turned off', () => {
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of(credits({ limitTokens: 1234, remainingTokens: 1000 }))),
    });
    f.componentInstance.onUnlimitedChange(true);
    expect(f.componentInstance.draftLimit()).toBe('');
    f.componentInstance.onUnlimitedChange(false);
    expect(f.componentInstance.draftLimit()).toBe('1234');
  });

  it('shows unset guidance when key missing and hides exhausted', () => {
    const { f } = setup({
      getAIUsage: vi.fn(() =>
        of({ requestCount: 0, inputTokens: 0, outputTokens: 0, configured: false }),
      ),
      getAICredits: vi.fn(() =>
        of(credits({ configured: false, remainingTokens: 0 })),
      ),
    });
    expect(f.nativeElement.textContent).toContain('キー設定と保存先');
    expect(f.nativeElement.textContent).not.toContain(AI_EXHAUSTED_MEMBER_MESSAGE);
    expect(f.nativeElement.textContent).not.toContain(AI_CREDITS_EXHAUSTED_ADMIN);
  });

  it('keeps usage visible when credits fail', () => {
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => throwError(() => ({ status: 500, error: { message: 'c-fail' } }))),
    });
    expect(f.componentInstance.usage()?.requestCount).toBe(2);
    expect(f.nativeElement.textContent).toContain('c-fail');
  });

  it('keeps credits visible when usage fails', () => {
    const { f } = setup({
      isAdmin: true,
      getAIUsage: vi.fn(() => throwError(() => ({ status: 401, error: { message: '要ログイン' } }))),
      getAICredits: vi.fn(() => of(credits({ remainingTokens: 42 }))),
    });
    expect(f.componentInstance.error()).toBeTruthy();
    expect(f.nativeElement.textContent).toContain('42');
  });

  it('shows error when usage load fails', () => {
    const { f } = setup({
      isAdmin: true,
      getAIUsage: vi.fn(() => throwError(() => ({ status: 401, error: { message: '要ログイン' } }))),
    });
    expect(f.componentInstance.error()).toBeTruthy();
  });

  it('shows edit UI for admin and disables limit when unlimited', () => {
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() =>
        of(credits({ unlimited: true, limitTokens: null, remainingTokens: null })),
      ),
    });
    expect(f.nativeElement.querySelector('.credits-edit')).toBeTruthy();
    const input = f.nativeElement.querySelector('input[aria-label="上限トークン"]') as HTMLInputElement;
    expect(input.hasAttribute('disabled')).toBe(true);
  });

  describe('unlimited checkbox label', () => {
    const unlimitedCheckbox = (f: ReturnType<typeof setup>['f']) =>
      f.nativeElement.querySelector('.unlimited-label input[type="checkbox"]') as HTMLInputElement;

    const setupAdmin = () =>
      setup({
        isAdmin: true,
        getAICredits: vi.fn(() => of(credits({ limitTokens: 1000, remainingTokens: 900 }))),
      });

    it('the unlimited checkbox starts unchecked and has exactly one label with its text', () => {
      const { f } = setupAdmin();
      const checkbox = unlimitedCheckbox(f);
      // The CSS fix is bound to the .unlimited-label class, so the checkbox must be found through it.
      expect(checkbox).toBeTruthy();
      expect(checkbox.checked).toBe(false);
      expect(checkbox.labels?.length).toBe(1);
      expect(checkbox.labels![0].textContent?.trim()).toBe('上限なし');
    });

    it('clicking the text checks the box and sets the unlimited draft', () => {
      const { f } = setupAdmin();
      unlimitedCheckbox(f).labels![0].click();
      f.detectChanges();
      expect(unlimitedCheckbox(f).checked).toBe(true);
      expect(f.componentInstance.draftUnlimited()).toBe(true);
    });

    it('clicking the text again unchecks the box and clears the unlimited draft', () => {
      const { f } = setupAdmin();
      unlimitedCheckbox(f).labels![0].click();
      f.detectChanges();
      unlimitedCheckbox(f).labels![0].click();
      f.detectChanges();
      expect(unlimitedCheckbox(f).checked).toBe(false);
      expect(f.componentInstance.draftUnlimited()).toBe(false);
    });
  });

  it('saves unlimited with limitTokens null', () => {
    const putAICredits = vi.fn(() =>
      of(credits({ unlimited: true, limitTokens: null, remainingTokens: null })),
    );
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of(credits({ limitTokens: 100 }))),
      putAICredits,
    });
    f.componentInstance.onUnlimitedChange(true);
    f.componentInstance.saveCredits();
    expect(putAICredits).toHaveBeenCalledWith({ limitTokens: null });
  });

  it('saves numeric limit and updates credits from PUT response', () => {
    const putRes = credits({ limitTokens: 5000, usedTokens: 100, remainingTokens: 4900 });
    const putAICredits = vi.fn(() => of(putRes));
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of(credits({ limitTokens: 1000, remainingTokens: 900 }))),
      putAICredits,
    });
    f.componentInstance.onUnlimitedChange(false);
    f.componentInstance.onLimitInput('5000');
    f.componentInstance.saveCredits();
    f.detectChanges();
    expect(putAICredits).toHaveBeenCalledWith({ limitTokens: 5000 });
    expect(f.componentInstance.credits()?.limitTokens).toBe(5000);
    expect(f.nativeElement.textContent).toContain('4900');
    expect(f.nativeElement.textContent).toContain('5000');
  });

  it('shows saving label and blocks double submit while PUT is in flight', () => {
    const pending = new Subject<AICredits>();
    const putAICredits = vi.fn(() => pending);
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of(credits({ limitTokens: 1000 }))),
      putAICredits,
    });
    f.componentInstance.onLimitInput('2000');
    f.componentInstance.saveCredits();
    f.detectChanges();
    const btn = f.nativeElement.querySelector('.credits-edit button.primary') as HTMLButtonElement;
    expect(btn.textContent).toContain('保存中…');
    expect(btn.hasAttribute('disabled')).toBe(true);
    f.componentInstance.saveCredits();
    expect(putAICredits).toHaveBeenCalledTimes(1);
    pending.next(credits({ limitTokens: 2000, remainingTokens: 1900 }));
    pending.complete();
    f.detectChanges();
    expect(f.componentInstance.saving()).toBe(false);
  });

  it('ignores stale credits responses after reload', () => {
    const first = new Subject<AICredits>();
    const second = new Subject<AICredits>();
    const getAICredits = vi
      .fn()
      .mockReturnValueOnce(first)
      .mockReturnValueOnce(second);
    const { f } = setup({ getAICredits });
    f.componentInstance.reloadCredits();
    second.next(credits({ remainingTokens: 11 }));
    second.complete();
    f.detectChanges();
    expect(f.componentInstance.credits()?.remainingTokens).toBe(11);
    first.next(credits({ remainingTokens: 99 }));
    first.complete();
    f.detectChanges();
    expect(f.componentInstance.credits()?.remainingTokens).toBe(11);
  });

  it('keeps draft and credits on save failure', () => {
    const putAICredits = vi.fn(() =>
      throwError(() => ({ status: 400, error: { message: 'サーバ拒否' } })),
    );
    const { f } = setup({
      isAdmin: true,
      getAICredits: vi.fn(() => of(credits({ limitTokens: 1000 }))),
      putAICredits,
    });
    f.componentInstance.onLimitInput('2000');
    f.componentInstance.saveCredits();
    f.detectChanges();
    expect(f.componentInstance.draftLimit()).toBe('2000');
    expect(f.componentInstance.credits()?.limitTokens).toBe(1000);
    expect(f.componentInstance.saveError()).toContain('サーバ拒否');
    expect(f.componentInstance.saving()).toBe(false);
  });

  it('rejects empty negative and non-integer without PUT', () => {
    const putAICredits = vi.fn(() => of(credits()));
    const { f } = setup({ isAdmin: true, putAICredits });
    f.componentInstance.onUnlimitedChange(false);

    f.componentInstance.onLimitInput('');
    f.componentInstance.saveCredits();
    expect(f.componentInstance.clientError()).toBe(AI_CREDITS_LIMIT_INVALID);

    f.componentInstance.onLimitInput('-1');
    f.componentInstance.saveCredits();
    expect(f.componentInstance.clientError()).toBe(AI_CREDITS_LIMIT_INVALID);

    f.componentInstance.onLimitInput('1.5');
    f.componentInstance.saveCredits();
    expect(f.componentInstance.clientError()).toBe(AI_CREDITS_LIMIT_INVALID);

    expect(putAICredits).not.toHaveBeenCalled();
  });

  it('hides edit UI for member', () => {
    const { f, putAICredits } = setup({ isAdmin: false });
    expect(f.nativeElement.querySelector('.credits-edit')).toBeNull();
    f.componentInstance.saveCredits();
    expect(putAICredits).not.toHaveBeenCalled();
  });

  it('shows password section for member and submits changePassword', () => {
    const changePassword = vi.fn(() => of({ id: 2, loginName: 'm', displayName: 'M', role: 'member' }));
    const { f } = setup({ isAdmin: false, changePassword });
    expect(f.nativeElement.querySelector('#password-heading')).toBeTruthy();
    const submit = f.nativeElement.querySelector(
      '.password-form button[type="submit"]',
    ) as HTMLButtonElement;
    expect(submit.classList.contains('primary')).toBe(true);
    f.componentInstance.currentPassword.set('old-pass');
    f.componentInstance.newPassword.set('new-pass12');
    f.componentInstance.confirmPassword.set('new-pass12');
    f.componentInstance.submitPasswordChange();
    expect(changePassword).toHaveBeenCalledWith('old-pass', 'new-pass12');
    expect(f.componentInstance.passwordOk()).toContain('パスワードを変更しました');
  });

  it('reloads the API key list after a password change, because the server revokes every key', () => {
    const key = { id: 7, name: 'cli', keyPrefix: 'sbk_abcd1234', createdAt: '2026-01-01T00:00:00Z', lastUsedAt: null };
    const { f, listAPIKeys } = setup({ isAdmin: false });
    listAPIKeys.mockReturnValue(of([key]));
    f.componentInstance.reloadAPIKeys();
    expect(f.componentInstance.apiKeys()).toHaveLength(1);

    listAPIKeys.mockClear();
    listAPIKeys.mockReturnValue(of([]));
    f.componentInstance.currentPassword.set('old-pass');
    f.componentInstance.newPassword.set('new-pass12');
    f.componentInstance.confirmPassword.set('new-pass12');
    f.componentInstance.submitPasswordChange();

    expect(listAPIKeys).toHaveBeenCalledTimes(1);
    expect(f.componentInstance.apiKeys()).toEqual([]);
    expect(f.componentInstance.passwordOk()).toBe(
      'パスワードを変更しました。他の端末のセッションと API キーは無効です。',
    );
  });

  it('clears the one-time API key banner after a password change, because that key is revoked', () => {
    const { f } = setup({ isAdmin: false });
    f.componentInstance.apiKeyName.set('cli');
    f.componentInstance.createAPIKey();
    expect(f.componentInstance.mintedKey()).not.toBeNull();
    f.componentInstance.currentPassword.set('old-pass');
    f.componentInstance.newPassword.set('new-pass12');
    f.componentInstance.confirmPassword.set('new-pass12');
    f.componentInstance.submitPasswordChange();
    expect(f.componentInstance.mintedKey()).toBeNull();
  });

  it('does not reload the API key list when the password change fails', () => {
    const changePassword = vi.fn(() => throwError(() => ({ error: { message: 'NG' } })));
    const { f, listAPIKeys } = setup({ changePassword });
    listAPIKeys.mockClear();
    f.componentInstance.currentPassword.set('wrong');
    f.componentInstance.newPassword.set('new-pass12');
    f.componentInstance.confirmPassword.set('new-pass12');
    f.componentInstance.submitPasswordChange();
    expect(listAPIKeys).not.toHaveBeenCalled();
  });

  it('surfaces changePassword API errors', () => {
    const changePassword = vi.fn(() =>
      throwError(() => ({ error: { message: '現在のパスワードが正しくありません。' } })),
    );
    const { f } = setup({ changePassword });
    f.componentInstance.currentPassword.set('wrong');
    f.componentInstance.newPassword.set('new-pass12');
    f.componentInstance.confirmPassword.set('new-pass12');
    f.componentInstance.submitPasswordChange();
    expect(f.componentInstance.passwordError()).toBe('現在のパスワードが正しくありません。');
  });

  it('submits logoutAll from password section', () => {
    const logoutAll = vi.fn(() => of(undefined));
    const navigateByUrl = vi.fn(() => Promise.resolve(true));
    const { f } = setup({ logoutAll });
    vi.spyOn(f.componentInstance['router'], 'navigateByUrl').mockImplementation(navigateByUrl);
    const btn = f.nativeElement.querySelector('.logout-all-block button') as HTMLButtonElement;
    expect(btn?.textContent?.trim()).toBe('すべての端末からログアウト');
    btn.click();
    expect(logoutAll).toHaveBeenCalled();
    expect(navigateByUrl).toHaveBeenCalledWith('/login');
  });

  describe('logout (this device)', () => {
    const btn = (f: { nativeElement: HTMLElement }, block: string) =>
      f.nativeElement.querySelector(`.${block} button`) as HTMLButtonElement;
    const spyNav = (f: { componentInstance: SettingsPage }) =>
      vi
        .spyOn(f.componentInstance['router'], 'navigateByUrl')
        .mockImplementation(() => Promise.resolve(true));

    it('logs out and navigates to /login', () => {
      const logout = vi.fn(() => of(undefined));
      const { f } = setup({ logout });
      const nav = spyNav(f);
      expect(btn(f, 'logout-block')?.textContent?.trim()).toBe('ログアウト');
      btn(f, 'logout-block').click();
      expect(logout).toHaveBeenCalledTimes(1);
      expect(nav).toHaveBeenCalledWith('/login');
    });

    it('navigates to /login even when logout fails', () => {
      const logout = vi.fn(() => throwError(() => ({ status: 500 })));
      const { f } = setup({ logout });
      const nav = spyNav(f);
      btn(f, 'logout-block').click();
      expect(nav).toHaveBeenCalledWith('/login');
      expect(f.componentInstance.logoutSaving()).toBe(false);
    });

    it('disables and ignores re-entry while pending, then recovers', () => {
      const pending = new Subject<void>();
      const logout = vi.fn(() => pending);
      const { f } = setup({ logout });
      const nav = spyNav(f);
      btn(f, 'logout-block').click();
      f.detectChanges();
      expect(btn(f, 'logout-block').disabled).toBe(true);
      expect(btn(f, 'logout-block').textContent?.trim()).toBe('ログアウト中…');
      f.componentInstance.logout();
      expect(logout).toHaveBeenCalledTimes(1);
      pending.next();
      pending.complete();
      expect(f.componentInstance.logoutSaving()).toBe(false);
      expect(nav).toHaveBeenCalledWith('/login');
    });

    it('completes logout and navigates even if the page is destroyed while pending', () => {
      const pending = new Subject<void>();
      const { f } = setup({ logout: vi.fn(() => pending) });
      const nav = spyNav(f);
      btn(f, 'logout-block').click();
      f.destroy();
      expect(pending.observed).toBe(true);
      pending.next();
      pending.complete();
      expect(nav).toHaveBeenCalledWith('/login');
    });

    it('blocks logoutAll while logout is pending', () => {
      const logoutAll = vi.fn(() => of(undefined));
      const { f } = setup({ logout: vi.fn(() => new Subject<void>()), logoutAll });
      spyNav(f);
      btn(f, 'logout-block').click();
      f.detectChanges();
      expect(btn(f, 'logout-all-block').disabled).toBe(true);
      f.componentInstance.logoutAllDevices();
      expect(logoutAll).not.toHaveBeenCalled();
    });

    it('blocks logout while logoutAll is pending', () => {
      const logout = vi.fn(() => of(undefined));
      const { f } = setup({ logout, logoutAll: vi.fn(() => new Subject<void>()) });
      spyNav(f);
      btn(f, 'logout-all-block').click();
      f.detectChanges();
      expect(btn(f, 'logout-block').disabled).toBe(true);
      f.componentInstance.logout();
      expect(logout).not.toHaveBeenCalled();
    });
  });

  it('shows AI chat reopen radios when AI is unconfigured', () => {
    const { f } = setup({
      getAIUsage: vi.fn(() =>
        of({ requestCount: 0, inputTokens: 0, outputTokens: 0, configured: false }),
      ),
      getAICredits: vi.fn(() => of(credits({ configured: false }))),
    });
    const text = (f.nativeElement.textContent as string).replace(/\s+/g, ' ');
    expect(text).toContain('再表示時の初期画面');
    expect(text).toContain('新しい会話');
    expect(f.nativeElement.querySelector('#ai-chat-reopen-heading')?.textContent).toBe('AI チャット');
  });

  it('checks the new-conversation radio by default', () => {
    const { f } = setup();
    const radios = Array.from(
      f.nativeElement.querySelectorAll('input[name="ai-chat-reopen-mode"]') as NodeListOf<HTMLInputElement>,
    );
    expect(radios.find((r) => r.value === 'new')?.checked).toBe(true);
    expect(radios.find((r) => r.value === 'latest')?.checked).toBe(false);
  });

  it('persists latest reopen mode when the latest radio is selected', () => {
    const { f } = setup();
    const latest = f.nativeElement.querySelector(
      'input[name="ai-chat-reopen-mode"][value="latest"]',
    ) as HTMLInputElement;
    latest.click();
    f.detectChanges();
    expect(localStorage.getItem(AI_CHAT_REOPEN_MODE_KEY)).toBe('latest');
    expect(latest.checked).toBe(true);
    expect(
      (
        f.nativeElement.querySelector(
          'input[name="ai-chat-reopen-mode"][value="new"]',
        ) as HTMLInputElement
      ).checked,
    ).toBe(false);
    expect(f.componentInstance.aiChatReopenMode()).toBe('latest');
  });

  describe('during a trial', () => {
    const open = (confirmed: boolean) => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(confirmed);
      const page = setup({ trialEndsAt: '2026-12-26T05:05:00Z', oauth: { githubLogin: true } });
      vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
      const click = (block: string) =>
        (page.f.nativeElement.querySelector(`.${block} button`) as HTMLButtonElement).click();
      return { ...page, confirm, click };
    };
    afterEach(() => vi.restoreAllMocks());

    it('shows and asks for nothing that a trial cannot use', () => {
      const { f, getAIUsage, getAICredits, listAPIKeys } = open(true);
      const headings = [...f.nativeElement.querySelectorAll('h2')].map((h) => h.textContent);
      expect(headings).toEqual(['ログアウト', 'サイドバー', 'AI チャット']);
      expect(f.nativeElement.querySelector('input[type="password"]')).toBeNull();
      expect(f.nativeElement.querySelector('.page-heading').textContent).toContain('お試しでは');
      for (const request of [getAIUsage, getAICredits, listAPIKeys]) {
        expect(request).not.toHaveBeenCalled();
      }
    });

    it.each(['logout-block', 'logout-all-block'])('asks before %s', (block) => {
      const { confirm, click, logout, logoutAll } = open(false);
      click(block);
      expect(confirm).toHaveBeenCalledWith(expect.stringContaining('この環境には戻れません。'));
      expect(logout).not.toHaveBeenCalled();
      expect(logoutAll).not.toHaveBeenCalled();
      confirm.mockReturnValue(true);
      click(block);
      expect(logout.mock.calls.length + logoutAll.mock.calls.length).toBe(1);
    });
  });

  describe('reopen option labels', () => {
    const radio = (f: ReturnType<typeof setup>['f'], value: string) =>
      f.nativeElement.querySelector(
        `input[name="ai-chat-reopen-mode"][value="${value}"]`,
      ) as HTMLInputElement;

    it('clicking the text moves the selection to that option and back', () => {
      const { f } = setup();
      // Preconditions: the default option, "new", is selected, and each radio has exactly one label.
      expect(radio(f, 'new').checked).toBe(true);
      expect(radio(f, 'latest').checked).toBe(false);
      expect(radio(f, 'new').labels?.length).toBe(1);
      expect(radio(f, 'latest').labels?.length).toBe(1);

      radio(f, 'latest').labels![0].click();
      f.detectChanges();
      expect(radio(f, 'latest').checked).toBe(true);
      expect(radio(f, 'new').checked).toBe(false);

      radio(f, 'new').labels![0].click();
      f.detectChanges();
      expect(radio(f, 'new').checked).toBe(true);
      expect(radio(f, 'latest').checked).toBe(false);
    });

    it('clicking the text persists the chosen option', () => {
      const { f } = setup();
      radio(f, 'latest').labels![0].click();
      f.detectChanges();
      expect(localStorage.getItem(AI_CHAT_REOPEN_MODE_KEY)).toBe('latest');
      radio(f, 'new').labels![0].click();
      f.detectChanges();
      expect(localStorage.getItem(AI_CHAT_REOPEN_MODE_KEY)).toBe('new');
    });

    it('shows the text of each option as its label', () => {
      const { f } = setup();
      const radios = Array.from(
        f.nativeElement.querySelectorAll(
          'input[name="ai-chat-reopen-mode"]',
        ) as NodeListOf<HTMLInputElement>,
      );
      const texts = radios.map((r) =>
        (r.labels?.[0]?.textContent ?? '').replace(/\s+/g, ' ').trim(),
      );
      expect(texts).toEqual(['新しい会話', '前回の続き（いちばん新しい会話）']);
    });
  });
});
