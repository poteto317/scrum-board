import type { HttpClient } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api, type AICredits } from './api';
import { aiApi, type AIChatModel } from './api-ai';
import { AuthSession } from './auth-session';
import { ProjectAiChat } from './project-ai-chat';
import { ProjectAiProviderChoice } from './project-ai-chat-provider-choice';
import { resolveProvider } from './project-ai-chat-provider';
import {
  OPENAI_DESTINATION_NOTICE,
  OPENAI_TODO_DESTINATION_NOTICE,
  chatModelLabel,
} from './project-ai-chat-provider-copy';
import { aiProviderKey, readSavedProvider, saveProvider } from './project-ai-chat-provider-prefs';
import { ProjectSession } from './project-session';

const claude: AIChatModel = { provider: 'claude', model: 'claude-haiku-5-5' };
const openai: AIChatModel = { provider: 'openai', model: 'gpt-6-luna' };
/** ほかのテストと localStorage が重ならない利用者 */
const ME = 39601;
const OTHER = 39602;

afterEach(() => {
  for (const id of [ME, OTHER]) localStorage.removeItem(aiProviderKey(id));
  TestBed.resetTestingModule();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('saved provider', () => {
  it('is kept per user', () => {
    saveProvider(ME, 'openai');
    expect(readSavedProvider(ME)).toBe('openai');
    expect(readSavedProvider(OTHER)).toBeNull();
    saveProvider(null, 'openai');
    expect(readSavedProvider(null)).toBeNull();
  });

  it('ignores unknown values and a storage that cannot be used', () => {
    localStorage.setItem(aiProviderKey(ME), 'gemini');
    expect(readSavedProvider(ME)).toBeNull();
    const broken = () => {
      throw new Error('denied');
    };
    vi.stubGlobal('localStorage', { getItem: broken, setItem: broken });
    expect(readSavedProvider(ME)).toBeNull();
    expect(() => saveProvider(ME, 'openai')).not.toThrow();
    vi.unstubAllGlobals();
  });
});

describe('resolveProvider', () => {
  it.each([
    ['nothing saved: the first one', [claude, openai], null, 'claude', null],
    ['the saved one', [claude, openai], 'openai', 'openai', null],
    ['the saved one is gone', [claude], 'openai', 'claude', 'openai'],
    ['only OpenAI', [openai], null, 'openai', null],
    ['only OpenAI, Claude was saved', [openai], 'claude', 'openai', 'claude'],
    ['no model', [], 'openai', null, null],
    ['an unknown list keeps the saved one', undefined, 'openai', 'openai', null],
    ['an unknown list, nothing saved', undefined, null, 'claude', null],
  ] as const)('%s', (_name, models, saved, provider, unavailable) => {
    expect(resolveProvider(models, saved)).toEqual({ provider, unavailable });
  });
});

it('does not match a saved model across providers and restores it on recovery', () => {
  const sameName = { ...claude, model: openai.model };
  const available = signal([claude, sameName, openai]);
  const choice = new ProjectAiProviderChoice(available);
  choice.load(ME);
  choice.choose(openai);
  available.set([claude, sameName]);
  expect(choice.selected()).toEqual(claude);
  available.set([claude, sameName, openai]);
  expect(choice.selected()).toEqual(openai);
});

it('labels a model', () => {
  expect(chatModelLabel(claude)).toBe('Claude（claude-haiku-5-5）');
  expect(chatModelLabel({ provider: 'openai', model: '' })).toBe('OpenAI');
});

describe('ProjectAiChat: choosing the AI', () => {
  const quota = { limit: 20, used: 1, remaining: 19 };
  const credits = (chatModels?: AIChatModel[], more: Partial<AICredits> = {}): AICredits => ({
    limitTokens: null,
    usedTokens: 0,
    remainingTokens: null,
    unlimited: true,
    approximate: true,
    period: 'cumulative',
    configured: true,
    ...(chatModels ? { chatModels } : {}),
    ...more,
  });
  const reply = { conversation: { id: 5 }, assistant: { id: 2 }, messages: [] };
  let sent: Record<string, unknown>[];
  /** 押さえている応答。空なら、すぐに答える */
  let held: ((res: Response) => void)[] | null;
  const done = () =>
    new Response(`event: done\ndata: ${JSON.stringify(reply)}\n\n`, {
      headers: { 'Content-Type': 'text/event-stream' },
    });

  beforeEach(() => {
    sent = [];
    held = null;
    vi.stubGlobal('fetch', (_url: string, init: RequestInit) => {
      sent.push(JSON.parse(init.body as string));
      if (!held) return Promise.resolve(done());
      return new Promise<Response>((resolve) => held!.push(resolve));
    });
  });

  function setup(getAICredits: () => unknown) {
    const user = signal<{ id: number } | null>({ id: ME });
    const api = {
      ...aiApi(null as unknown as HttpClient),
      listProjectAIConversations: () => of([]),
      getAICredits,
      boardMeta: () => of({ columns: [{ id: 2, name: 'Todo', position: 0 }] }),
      proofreadItem: vi.fn(() => of({ title: '校正後', description: '校正後' })),
      createItem: vi.fn(() => of({ number: 7 })),
    };
    TestBed.configureTestingModule({
      imports: [ProjectAiChat],
      providers: [
        provideRouter([]),
        { provide: Api, useValue: api },
        { provide: AuthSession, useValue: { user, isAdmin: () => false } },
        { provide: ProjectSession, useValue: { activeId: signal(1), recheckIfRefused: vi.fn() } },
      ],
    });
    const f = TestBed.createComponent(ProjectAiChat);
    f.componentRef.setInput('projectId', 1);
    f.detectChanges();
    return { f, user, api };
  }

  type F = ComponentFixture<ProjectAiChat>;
  const select = (f: F) =>
    f.nativeElement.querySelector('select[name="provider"]') as HTMLSelectElement | null;
  const notice = (f: F) => f.nativeElement.querySelector('#ai-chat-provider')?.textContent ?? '';
  const describedBy = (f: F) =>
    f.nativeElement.querySelector('#ai-chat-input')?.getAttribute('aria-describedby');
  const text = (f: F) => f.nativeElement.textContent as string;
  function choose(f: F, provider: string) {
    const el = select(f)!;
    el.value = Array.from(el.options).find((o) => o.value.startsWith(provider + ':'))!.value;
    el.dispatchEvent(new Event('change'));
    f.detectChanges();
  }
  async function settle(f: F) {
    for (let i = 0; i < 3; i++) {
      await new Promise((r) => setTimeout(r));
      f.detectChanges();
    }
  }
  async function send(f: F, message = '質問') {
    f.componentInstance.draft.set(message);
    f.componentInstance.send();
    await settle(f);
  }
  function todoMode(f: F) {
    (f.nativeElement.querySelector('input[name="createTodo"]') as HTMLInputElement).click();
    f.detectChanges();
  }

  it('offers each model independently and remembers the selected pair', async () => {
    const models = [claude, { ...claude, model: 'other' }, openai, { ...openai, model: 'other' }];
    const { f } = setup(() => of(credits(models)));
    expect(select(f)!.options.length).toBe(4);
    for (const [i, entry] of models.entries()) {
      const el = select(f)!;
      el.selectedIndex = i;
      el.dispatchEvent(new Event('change'));
      f.detectChanges();
      await send(f, '質問' + i);
      expect(sent[i]).toMatchObject(entry);
    }
    f.componentInstance.aiChoice.load(ME);
    expect(f.componentInstance.aiChoice.selected()).toEqual(models[3]);
  });

  it('sends the default until another one is chosen, and remembers the choice', async () => {
    const { f } = setup(() => of(credits([claude, openai])));
    expect(Array.from(select(f)!.options).map((o) => o.textContent?.trim())).toEqual([
      'Claude（claude-haiku-5-5）',
      'OpenAI（gpt-6-luna）',
    ]);
    expect(select(f)!.value).toBe('claude:' + claude.model);
    expect(notice(f)).toBe('');
    expect(describedBy(f)).toBeNull();
    await send(f);
    choose(f, 'openai');
    expect(notice(f)).toBe(OPENAI_DESTINATION_NOTICE);
    expect(describedBy(f)).toBe('ai-chat-provider');
    await send(f);
    expect(sent.map((b) => b['provider'])).toEqual(['claude', 'openai']);
    expect(readSavedProvider(ME)).toBe('openai');
  });

  it('shows the remembered choice when the list arrives late', async () => {
    saveProvider(ME, 'openai');
    const late = new Subject<AICredits>();
    const { f } = setup(() => late);
    expect(select(f)).toBeNull();
    late.next(credits([claude, openai], { daily: { resetAt: '', chat: quota, format: quota } }));
    f.detectChanges();
    expect(select(f)!.value).toBe('openai:' + openai.model);
    expect(describedBy(f)).toBe('ai-chat-provider ai-chat-daily');
    await send(f);
    expect(sent[0]['provider']).toBe('openai');
  });

  it('restores the chosen model after a temporary outage without changing saved preferences', () => {
    const second = { ...openai, model: 'second' };
    const list = new Subject<AICredits>();
    const { f } = setup(() => list);
    list.next(credits([claude, openai, second]));
    f.detectChanges();
    const picker = select(f)!;
    picker.selectedIndex = 2;
    picker.dispatchEvent(new Event('change'));
    f.detectChanges();
    expect(f.componentInstance.aiChoice.selected()).toEqual(second);
    f.componentInstance.credits.set(credits([claude]));
    f.detectChanges();
    expect(text(f)).toContain('Claude（claude-haiku-5-5）');
    f.componentInstance.credits.set(credits([claude, openai]));
    f.detectChanges();
    expect(f.componentInstance.aiChoice.selected()).toEqual(openai);
    f.componentInstance.credits.set(credits([claude, openai, second]));
    f.detectChanges();
    expect(select(f)!.selectedIndex).toBe(2);
  });

  it('asks for a new selection when the server no longer offers the model', async () => {
    const { f } = setup(() => of(credits([claude, openai])));
    const message = '選んだモデルは使えません。AIモデルを選び直してください。';
    vi.stubGlobal('fetch', () => Promise.resolve(Response.json({ message }, { status: 400 })));
    await send(f);
    expect(text(f)).toContain(message);
  });

  it('keeps the choice made when the send was pressed', async () => {
    held = [];
    const { f } = setup(() => of(credits([claude, openai])));
    await send(f, '1');
    choose(f, 'openai');
    await send(f, '2');
    choose(f, 'claude');
    await send(f, '3');
    for (let i = 0; i < 3; i++) {
      held[i](done());
      await settle(f);
    }
    expect(sent.map((b) => [b['message'], b['provider'], b['model']])).toEqual([
      ['1', 'claude', claude.model],
      ['2', 'openai', openai.model],
      ['3', 'claude', claude.model],
    ]);
  });

  it('says so when the remembered choice cannot be used, and keeps it', async () => {
    saveProvider(ME, 'openai');
    const { f } = setup(() => of(credits([claude])));
    expect(select(f)).toBeNull();
    expect(notice(f)).toBe('前に選んだ OpenAI は今は使えないため、Claude を使います。');
    await send(f);
    expect(sent[0]['provider']).toBe('claude');
    expect(readSavedProvider(ME)).toBe('openai');
  });

  it('tells where the text goes when OpenAI is the only one', async () => {
    const { f } = setup(() => of(credits([openai])));
    expect(select(f)).toBeNull();
    expect(notice(f)).toBe(OPENAI_DESTINATION_NOTICE);
    await send(f);
    expect(sent[0]['provider']).toBe('openai');
    expect(readSavedProvider(ME)).toBeNull();
  });

  it.each([
    ['openai', OPENAI_DESTINATION_NOTICE],
    ['claude', ''],
    [null, ''],
  ] as const)('sends %s when the list cannot be read', async (saved, shown) => {
    if (saved) saveProvider(ME, saved);
    const { f } = setup(() => throwError(() => new Error('offline')));
    expect(notice(f)).toBe(shown);
    await send(f);
    expect(sent[0]['provider']).toBe(saved ?? 'claude');
  });

  it('keeps the draft when no visible model is available', async () => {
    const { f } = setup(() => of(credits([])));
    await send(f);
    expect(sent).toHaveLength(0);
    expect(f.componentInstance.draft()).toBe('質問');
  });

  it('keeps the exact saved model when the list cannot be read', async () => {
    saveProvider(ME, 'openai', 'second');
    const { f } = setup(() => throwError(() => new Error('offline')));
    await send(f);
    expect(sent[0]).toMatchObject({ provider: 'openai', model: 'second' });
  });

  it.each(['openai', null] as const)(
    'sends no provider to a server that lists none (saved: %s)',
    async (saved) => {
      if (saved) saveProvider(ME, saved);
      const { f } = setup(() => of(credits()));
      expect(notice(f)).toBe('');
      await send(f);
      expect(sent[0]).not.toHaveProperty('provider');
    },
  );

  it('follows the user', async () => {
    saveProvider(ME, 'openai');
    const { f, user } = setup(() => of(credits([claude, openai])));
    expect(select(f)!.value).toBe('openai:' + openai.model);
    user.set({ id: OTHER });
    f.detectChanges();
    expect(select(f)!.value).toBe('claude:' + claude.model);
    expect(notice(f)).toBe('');
    await send(f);
    expect(sent[0]['provider']).toBe('claude');
    user.set({ id: ME });
    f.detectChanges();
    expect(select(f)!.value).toBe('openai:' + openai.model);
  });

  it('names the model list 「AIモデル」', () => {
    const { f } = setup(() => of(credits([claude, openai])));
    const label = select(f)!.closest('label')!;
    expect(label.firstChild!.textContent!.trim()).toBe('AIモデル');
  });

  it('can be changed for a Todo, and says where the draft goes', async () => {
    const { f, api } = setup(() => of(credits([claude, openai])));
    todoMode(f);
    expect(select(f)!.disabled).toBe(false);
    expect(notice(f)).toBe('');
    choose(f, 'openai');
    expect(notice(f)).toBe(OPENAI_TODO_DESTINATION_NOTICE);
    await send(f, '原文');
    expect(api.proofreadItem).toHaveBeenCalledExactlyOnceWith({
      title: '原文',
      description: '原文',
      provider: 'openai',
      model: openai.model,
    });
    expect(api.createItem.mock.calls[0]).toEqual([
      expect.not.objectContaining({ provider: expect.anything() }),
    ]);
  });

  it('cannot be changed while the Todo is being created', () => {
    const { f, api } = setup(() => of(credits([claude, openai])));
    api.proofreadItem.mockReturnValue(new Subject());
    todoMode(f);
    f.componentInstance.draft.set('原文');
    f.componentInstance.send();
    f.detectChanges();
    expect(select(f)!.disabled).toBe(true);
  });

  it('sends no AI with a Todo to a server that lists none', async () => {
    const { f, api } = setup(() => of(credits()));
    todoMode(f);
    await send(f, '原文');
    expect(api.proofreadItem).toHaveBeenCalledExactlyOnceWith({
      title: '原文',
      description: '原文',
    });
  });

  it('asks for no proofreading when no AI is shown', async () => {
    const { f, api } = setup(() => of(credits([], { formatConfigured: true })));
    todoMode(f);
    expect(text(f)).toContain('校正は使えないため、入力したまま作ります。');
    await send(f, '原文');
    expect(api.proofreadItem).not.toHaveBeenCalled();
  });

  it('creates the Todo as written when the server cannot proofread', async () => {
    const daily = { resetAt: '2026-12-25T00:00:00+09:00', chat: quota, format: quota };
    const { f, api } = setup(() => of(credits([openai], { formatConfigured: false, daily })));
    todoMode(f);
    expect(text(f)).toContain('校正は使えないため、入力したまま作ります。');
    expect(text(f)).not.toContain('AIで校正します');
    expect(f.nativeElement.querySelector('#ai-chat-daily')).toBeNull();
    await send(f, '原文');
    expect(api.proofreadItem).not.toHaveBeenCalled();
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith({
      projectId: 1,
      columnId: 2,
      title: '原文',
      description: '原文',
    });
    expect(text(f)).toContain('Todo #7 を作成しました。');
    expect(text(f)).not.toContain('校正ができなかった');
  });

  it.each([true, undefined])('proofreads when formatConfigured is %s', async (formatConfigured) => {
    const { f, api } = setup(() => of(credits([claude], { formatConfigured })));
    todoMode(f);
    expect(text(f)).toContain('AIで校正します');
    await send(f, '原文');
    expect(api.proofreadItem).toHaveBeenCalledTimes(1);
  });
});
