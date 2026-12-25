import { ApplicationRef, signal } from '@angular/core';
import { DeferBlockBehavior, DeferBlockState, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { isObservable, of, Subject } from 'rxjs';
import type { ConversationRef, ProjectAIChatPostResponse } from './api';
import type { ProjectAIChatStreamHandlers } from './project-ai-chat-stream';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { AiChatContext } from './ai-chat-context';
import { AiChatFab } from './ai-chat-fab';
import type { AiChatFocusItem } from './ai-chat-target';
import { Api, AICredits } from './api';
import { AuthSession } from './auth-session';
import { ProjectAiChat } from './project-ai-chat';
import {
  AI_CHAT_DOCK_WIDTH_CSS_VAR,
  AI_CHAT_DOCK_WIDTH_PX_KEY,
  clearAiChatDockWidthPx,
} from './ai-chat-dock-width-prefs';
import {
  AI_CHAT_REOPEN_MODE_KEY,
  setAiChatReopenModeReadOverrideForTests,
} from './project-ai-chat-reopen-prefs';
import { ProjectSession } from './project-session';

const okCredits: AICredits = {
  limitTokens: null,
  usedTokens: 0,
  remainingTokens: null,
  unlimited: true,
  approximate: true,
  period: 'cumulative',
  configured: true,
};

const exhaustedCredits: AICredits = {
  limitTokens: 100,
  usedTokens: 100,
  remainingTokens: 0,
  unlimited: false,
  approximate: true,
  period: 'cumulative',
  configured: true,
};

function authStub(opts: { status?: string; user?: { id: number; loginName: string; displayName: string; role: string; disabled: boolean } | null } = {}) {
  const user =
    opts.user === null
      ? null
      : (opts.user ?? {
          id: 1,
          loginName: 'u',
          displayName: 'U',
          role: 'member',
          disabled: false,
        });
  return {
    status: signal(opts.status ?? 'authenticated'),
    user: signal(user),
    isAdmin: () => user?.role === 'admin',
  };
}

const handlers = { onDescriptionApplied: () => {}, onCommentApplied: () => {} };
const detailTarget = (
  partial: Partial<AiChatFocusItem> & { projectId?: number } = {},
): { projectId: number; item: AiChatFocusItem } => {
  const { projectId = 1, ...item } = partial;
  return {
    projectId,
    item: { number: 3, itemId: 30, title: 'ログインの修正', canEdit: true, ...item },
  };
};
const conversation = {
  id: 5,
  projectId: 1,
  title: '質問',
  createdAt: '2026-11-26T00:00:00Z',
  updatedAt: '2026-11-26T00:00:00Z',
};
const answer = {
  id: 2,
  projectId: 1,
  conversationId: 5,
  role: 'assistant',
  body: '回答',
  createdAt: '2026-11-26T00:00:00Z',
};

function setup(opts: {
  auth?: ReturnType<typeof authStub>;
  url?: string;
  activeId?: number | null;
  getAICredits?: ReturnType<typeof vi.fn>;
  getLatestProjectAIChat?: ReturnType<typeof vi.fn>;
  /** Hold the chat's @defer block until the test renders a state by hand. */
  deferManual?: boolean;
} = {}) {
  const auth = opts.auth ?? authStub();
  const activeId = signal<number | null>(opts.activeId === undefined ? 1 : opts.activeId);
  const api = {
    getLatestProjectAIChat: opts.getLatestProjectAIChat ?? vi.fn(() => of({ conversation, messages: [answer] })),
    listProjectAIConversations: vi.fn(() => of([conversation])),
    getProjectAIConversation: vi.fn(() => of({ conversation, messages: [answer] })),
    deleteProjectAIConversation: vi.fn(() => of(undefined)),
    postProjectAIChat: vi.fn(() => of({ conversation, assistant: answer, messages: [answer] })),
    postProjectAIChatStream: vi.fn(),
    updateItem: vi.fn(() => of({ id: 10 })),
    createComment: vi.fn(() => of({ id: 1 })),
    getAICredits: opts.getAICredits ?? vi.fn(() => of(okCredits)),
  };
  (api.postProjectAIChatStream as ReturnType<typeof vi.fn>).mockImplementation(
    async (
      projectId: number,
      message: string,
      conversation: ConversationRef,
      handlers: ProjectAIChatStreamHandlers,
      focusItemNumber?: number,
      replaceFromMessageId?: number,
      crossProjectSearch?: boolean,
      signal?: AbortSignal,
    ) => {
      const post = api.postProjectAIChat as (
        projectId: number,
        message: string,
        conversation: ConversationRef,
        focusItemNumber?: number,
        replaceFromMessageId?: number,
        crossProjectSearch?: boolean,
      ) => unknown;
      const result = post(
        projectId,
        message,
        conversation,
        focusItemNumber,
        replaceFromMessageId,
        crossProjectSearch,
      );
      if (isObservable(result)) {
        const sub = (result as import('rxjs').Observable<ProjectAIChatPostResponse>).subscribe({
          next: (res) => handlers.onDone(res),
          error: (err) => handlers.onError(err),
        });
        signal?.addEventListener('abort', () => sub.unsubscribe(), { once: true });
        return;
      }
      handlers.onDone(result as ProjectAIChatPostResponse);
    });
  TestBed.configureTestingModule({
    deferBlockBehavior: opts.deferManual ? DeferBlockBehavior.Manual : DeferBlockBehavior.Playthrough,
    imports: [AiChatFab],
    providers: [
      provideRouter([{ path: '**', children: [] }]),
      AiChatContext,
      { provide: AuthSession, useValue: auth },
      {
        provide: ProjectSession,
        useValue: { activeId },
      },
      { provide: Api, useValue: api },
    ],
  });
  const router = TestBed.inject(Router);
  vi.spyOn(router, 'url', 'get').mockReturnValue(opts.url ?? '/');
  const ctx = TestBed.inject(AiChatContext);
  const f = TestBed.createComponent(AiChatFab);
  f.detectChanges();
  return { f, ctx, auth, activeId, router, api };
}

function flushRender() {
  TestBed.inject(ApplicationRef).tick();
}

function cssText(): string {
  return Array.from(document.styleSheets)
    .map((sheet) => {
      try {
        return Array.from(sheet.cssRules)
          .map((rule) => rule.cssText)
          .join('\n');
      } catch {
        return '';
      }
    })
    .join('\n');
}

type Fab = ReturnType<typeof setup>['f'];
const entry = (f: Fab) => f.nativeElement.querySelector('.ai-chat-fab-entry') as HTMLButtonElement | null;
const chat = (f: Fab) => f.nativeElement.querySelector('app-project-ai-chat') as HTMLElement | null;
const applyButtonEls = (f: Fab) =>
  Array.from(
    (f.nativeElement as HTMLElement).querySelectorAll<HTMLButtonElement>('.ai-chat-actions button'),
  );
const applyButtons = (f: Fab) => applyButtonEls(f).map((b) => b.textContent?.trim());
/** Opens the panel and waits for the lazy chat chunk (a @defer block) to render. */
async function openPanel(f: Fab) {
  entry(f)!.click();
  f.detectChanges();
  // The fake timers also hold back the deferred block's load: let the pending ones run first.
  await vi.advanceTimersByTimeAsync(0);
  await f.whenStable();
  f.detectChanges();
}
const chatPanel = (f: Fab) =>
  f.debugElement.query(By.directive(ProjectAiChat)).componentInstance as ProjectAiChat;
const expandButton = (f: Fab) =>
  f.nativeElement.querySelector('.ai-chat-fab-expand') as HTMLButtonElement;
function ask(f: Fab, message: string) {
  const panel = chatPanel(f);
  panel.draft.set(message);
  panel.send();
  f.detectChanges();
}
function spyWindowOpen(result: Window | null = { opener: window } as Window) {
  return vi.spyOn(window, 'open').mockReturnValue(result);
}
function expectOpenedAiChat(
  open: ReturnType<typeof spyWindowOpen>,
  query: Record<string, string | number>,
) {
  expect(open).toHaveBeenCalledTimes(1);
  const [url, target, features] = open.mock.calls[0]!;
  expect(target).toBe('_blank');
  // noopener を features に付けると成功時も null になるため第3引数は使わない
  expect(features).toBeUndefined();
  const returned = open.mock.results[0]?.value as { opener: unknown } | null | undefined;
  if (returned) {
    expect(returned.opener).toBeNull();
  }
  const href = String(url);
  expect(href).toContain('/ai-chat');
  for (const [key, value] of Object.entries(query)) {
    expect(href).toContain(`${key}=${value}`);
  }
  return href;
}

describe('AiChatFab', () => {
  // The chat is a @defer block, i.e. a dynamic import. Load the module once before the fake timers
  // start: a module fetch that waits on a faked timer never resolves. Even though the module is
  // imported statically above, dropping this makes the first panel open time out.
  beforeAll(async () => {
    await import('./project-ai-chat');
  });

  function useLatestReopen() {
    setAiChatReopenModeReadOverrideForTests('latest');
  }

  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    setAiChatReopenModeReadOverrideForTests(null);
    localStorage.removeItem(AI_CHAT_REOPEN_MODE_KEY);
    clearAiChatDockWidthPx();
    document.documentElement.style.removeProperty(AI_CHAT_DOCK_WIDTH_CSS_VAR);
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
    vi.unstubAllGlobals(); // undo matchMedia stubs; workers are shared between spec files
    vi.useRealTimers();
    document.querySelectorAll('dialog[open]').forEach((d) => d.removeAttribute('open'));
  });

  describe('entry', () => {
    it('hides entry when not logged in', () => {
      const { f, ctx } = setup({ auth: authStub({ status: 'anonymous', user: null }) });
      ctx.setBoard();
      f.detectChanges();
      expect(entry(f)).toBeNull();
    });

    it('hides entry for a disabled user', () => {
      const { f, ctx } = setup({
        auth: authStub({
          user: { id: 1, loginName: 'u', displayName: 'U', role: 'member', disabled: true },
        }),
      });
      ctx.setBoard();
      f.detectChanges();
      expect(entry(f)).toBeNull();
    });

    it('hides entry on excluded routes', () => {
      const { f, ctx } = setup({ url: '/ai-chat' });
      ctx.setBoard();
      f.detectChanges();
      expect(entry(f)).toBeNull();
    });

    it('shows entry on settings with the active project', () => {
      const { f, ctx } = setup({ url: '/settings' });
      ctx.clear();
      f.detectChanges();
      expect(entry(f)).toBeTruthy();
    });

    it('hides entry on settings while no project is active', () => {
      const { f, ctx } = setup({ url: '/settings', activeId: null });
      ctx.clear();
      f.detectChanges();
      expect(entry(f)).toBeNull();
    });

    it('shows entry with default other when a project is active', () => {
      const { f } = setup();
      expect(entry(f)).toBeTruthy();
    });

    it('hides entry on board and backlog while no project is active', () => {
      const { f, ctx, activeId } = setup({ activeId: null });
      ctx.setBoard();
      f.detectChanges();
      expect(entry(f)).toBeNull();
      ctx.setBacklog();
      f.detectChanges();
      expect(entry(f)).toBeNull();
      activeId.set(1);
      f.detectChanges();
      expect(entry(f)).toBeTruthy();
    });

    it('shows entry on item URL with pageKind other when active project is set', () => {
      const { f, ctx } = setup({ url: '/items/3' });
      ctx.clear();
      f.detectChanges();
      expect(entry(f)).toBeTruthy();
    });

    it('hides entry on detail when the item has no project', () => {
      const { f, ctx } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget({ projectId: 0 }), handlers);
      f.detectChanges();
      expect(entry(f)).toBeNull();
    });

    it('keeps entry on a read-only detail', () => {
      const { f, ctx } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget({ canEdit: false }), handlers);
      f.detectChanges();
      expect(entry(f)).toBeTruthy();
    });

    it('does not load anything until the panel is opened', () => {
      const { f, ctx, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      expect(chat(f)).toBeNull();
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(api.getAICredits).not.toHaveBeenCalled();
    });

    it('keeps entry openable when credits are exhausted', async () => {
      const { f, ctx } = setup({ getAICredits: vi.fn(() => of(exhaustedCredits)) });
      ctx.setBoard();
      f.detectChanges();
      expect(entry(f)!.disabled).toBe(false);
      await openPanel(f);
      expect(chat(f)).toBeTruthy();
    });
  });

  describe('board and backlog', () => {
    it('asks about the active project without picking an item on board', async () => {
      const { f, ctx, api } = setup({ activeId: 4 });
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      expect(f.nativeElement.querySelector('select')).toBeNull();
      expect(chat(f)).toBeTruthy();
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      ask(f, '期限が近いものは');
      expect(api.postProjectAIChat).toHaveBeenCalledWith(4, '期限が近いものは', 'new', undefined, undefined, false);
    });

    it('asks about the active project without picking an item on backlog', async () => {
      const { f, ctx, api } = setup({ url: '/backlog', activeId: 4 });
      ctx.setBacklog();
      f.detectChanges();
      await openPanel(f);
      expect(f.nativeElement.querySelector('select')).toBeNull();
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      ask(f, 'Doing は');
      expect(api.postProjectAIChat).toHaveBeenCalledWith(4, 'Doing は', 'new', undefined, undefined, false);
    });

    it('shows no apply buttons on board', async () => {
      useLatestReopen();
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      expect(f.nativeElement.querySelector('.ai-chat-msg[data-role="assistant"]')).toBeTruthy();
      expect(applyButtons(f)).toEqual([]);
    });
  });

  describe('item detail', () => {
    it('uses the item project (not the active one) and sends the open item number', async () => {
      const { f, ctx, api } = setup({ url: '/items/3', activeId: 1 });
      ctx.setDetail(detailTarget({ projectId: 7 }), handlers);
      f.detectChanges();
      await openPanel(f);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      ask(f, '要約して');
      expect(api.postProjectAIChat).toHaveBeenCalledWith(7, '要約して', 'new', 3, undefined, false);
    });

    it('shows apply buttons only when the open item is editable', async () => {
      useLatestReopen();
      const { f, ctx } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      await openPanel(f);
      expect(applyButtons(f)).toEqual(['説明に反映', 'コメント追加']);
      ctx.setDetail(detailTarget({ canEdit: false }), handlers);
      f.detectChanges();
      expect(applyButtons(f)).toEqual([]);
      expect(chat(f)).toBeTruthy();
    });

    it('confirms apply with the number and title of the open item', async () => {
      useLatestReopen();
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
      const { f, ctx } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      await openPanel(f);
      const [toDescription, toComment] = applyButtonEls(f);
      toDescription.click();
      toComment.click();
      expect(confirm.mock.calls[0][0]).toContain('#3 ログインの修正 の説明を');
      expect(confirm.mock.calls[1][0]).toContain('#3 ログインの修正 に');
    });

    it('keeps the same chat (no reload) when moving to another item of the same project', async () => {
      useLatestReopen();
      const { f, ctx, api } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      await openPanel(f);
      const first = chat(f);
      ctx.setDetail(detailTarget({ number: 4, itemId: 40, title: '別' }), handlers);
      f.detectChanges();
      expect(chat(f)).toBe(first);
      expect(api.getLatestProjectAIChat).toHaveBeenCalledTimes(1);
      ask(f, 'これは');
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, 'これは', 5, 4, undefined, false);
    });

    it('keeps the chat and shows the in-flight answer when moving from one item detail to another', async () => {
      useLatestReopen();
      const { f, ctx, api } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      await openPanel(f);
      const firstEl = chat(f);
      const firstInstance = f.debugElement.query(By.directive(ProjectAiChat)).componentInstance;
      const pending = new Subject<{
        conversation: typeof conversation;
        assistant: typeof answer;
        messages: (typeof answer)[];
      }>();
      api.postProjectAIChat.mockReturnValue(pending);
      ask(f, '長い質問');
      // 実物の遷移順: 次のアイテムを読み込む間は開いているアイテムだけ外れ、読み込めたら setDetail
      ctx.releaseDetailItem();
      f.detectChanges();
      // 入口は open 中は非表示だが、ドックと送信中のチャットは残る
      expect(f.componentInstance.open()).toBe(true);
      expect(entry(f)).toBeNull();
      expect(chat(f)).toBe(firstEl);
      expect(applyButtons(f)).toEqual([]);
      ctx.setDetail(detailTarget({ number: 4, itemId: 40, title: '別' }), handlers);
      f.detectChanges();
      expect(chat(f)).toBe(firstEl);
      expect(f.debugElement.query(By.directive(ProjectAiChat)).componentInstance).toBe(firstInstance);
      const late = { ...answer, id: 9, body: '移動の後に届いた回答' };
      pending.next({ conversation, assistant: late, messages: [answer, late] });
      pending.complete();
      f.detectChanges();
      expect(chat(f)!.textContent).toContain('移動の後に届いた回答');
      expect(api.getLatestProjectAIChat).toHaveBeenCalledTimes(1);
    });

    it('starts empty when the next item detail belongs to another project', async () => {
      const { f, ctx, api } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      await openPanel(f);
      ctx.releaseDetailItem();
      f.detectChanges();
      ctx.setDetail(detailTarget({ number: 4, itemId: 40, projectId: 7 }), handlers);
      f.detectChanges();
      expect(chat(f)).toBeTruthy();
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
    });

    it('reloads the history when the next item detail belongs to another project (latest reopen)', async () => {
      useLatestReopen();
      const { f, ctx, api } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      await openPanel(f);
      ctx.releaseDetailItem();
      f.detectChanges();
      ctx.setDetail(detailTarget({ number: 4, itemId: 40, projectId: 7 }), handlers);
      f.detectChanges();
      expect(chat(f)).toBeTruthy();
      expect(api.getLatestProjectAIChat).toHaveBeenLastCalledWith(7);
    });

    it('forwards descriptionApplied and commentApplied to context handlers', () => {
      const onDescriptionApplied = vi.fn();
      const onCommentApplied = vi.fn();
      const { f, ctx } = setup();
      ctx.setDetail(detailTarget(), { onDescriptionApplied, onCommentApplied });
      f.detectChanges();
      f.componentInstance.onDescriptionApplied({ id: 30 } as never);
      f.componentInstance.onCommentApplied();
      expect(onDescriptionApplied).toHaveBeenCalledWith({ id: 30 });
      expect(onCommentApplied).toHaveBeenCalled();
    });
  });

  describe('project switch', () => {
    it('closes the panel, then shows the history of the new project when reopened', async () => {
      useLatestReopen();
      const other = { ...answer, id: 9, projectId: 2, body: '別のプロジェクトの回答' };
      const getLatestProjectAIChat = vi.fn((projectId: number) =>
        of({ conversation, messages: projectId === 2 ? [other] : [answer] }),
      );
      const { f, ctx, activeId } = setup({ getLatestProjectAIChat });
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      expect(f.nativeElement.textContent).toContain('回答');
      activeId.set(2);
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(false);
      expect(chat(f)).toBeNull();
      await openPanel(f);
      expect(getLatestProjectAIChat).toHaveBeenLastCalledWith(2);
      expect(f.nativeElement.textContent).toContain('別のプロジェクトの回答');
      expect(f.nativeElement.querySelectorAll('.ai-chat-msg')).toHaveLength(1);
    });

    it('reopens an empty new conversation after project switch when prefs are new', async () => {
      const { f, ctx, activeId, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      activeId.set(2);
      f.detectChanges();
      await openPanel(f);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(chatPanel(f).conversationId()).toBeNull();
      expect(f.nativeElement.textContent).toContain('このプロジェクトについて質問できます。');
    });
  });

  describe('user switch', () => {
    it('shows the history of the new user, not the previous one', async () => {
      useLatestReopen();
      const mine = { ...answer, id: 9, body: '次のユーザーの回答' };
      const getLatestProjectAIChat = vi
        .fn()
        .mockReturnValueOnce(of({ conversation, messages: [answer] }))
        .mockReturnValueOnce(of({ conversation, messages: [mine] }));
      const { f, ctx, auth } = setup({ getLatestProjectAIChat });
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      auth.user.set({ id: 2, loginName: 'v', displayName: 'V', role: 'member', disabled: false });
      f.detectChanges();
      f.detectChanges();
      expect(getLatestProjectAIChat).toHaveBeenCalledTimes(2);
      const bodies = Array.from(f.nativeElement.querySelectorAll('.ai-chat-body')).map(
        (el) => (el as HTMLElement).textContent,
      );
      expect(bodies).toEqual(['次のユーザーの回答']);
    });

    it('does not load latest after user switch when prefs are new', async () => {
      const { f, ctx, auth, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      auth.user.set({ id: 2, loginName: 'v', displayName: 'V', role: 'member', disabled: false });
      f.detectChanges();
      f.detectChanges();
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(chatPanel(f).conversationId()).toBeNull();
    });
  });

  describe('lazy chat chunk', () => {
    const statusText = (f: Fab) =>
      f.nativeElement.querySelector('.ai-chat-fab-body .ai-chat-fab-status')?.textContent?.trim() ?? null;

    it('keeps the chat out of the panel until its chunk has loaded, then shows it', async () => {
      const { f, ctx } = setup({ deferManual: true });
      ctx.setBoard();
      f.detectChanges();
      entry(f)!.click();
      f.detectChanges();
      // The panel itself (header, close button) is there; the chat is not.
      expect(f.nativeElement.querySelector('.ai-chat-fab-panel')).toBeTruthy();
      expect(chat(f)).toBeNull();
      const [block] = await f.getDeferBlocks();
      await block.render(DeferBlockState.Loading);
      expect(statusText(f)).toBe('読み込み中…');
      expect(chat(f)).toBeNull();
      await block.render(DeferBlockState.Complete);
      expect(chat(f)).toBeTruthy();
      expect(statusText(f)).toBeNull();
    });

    it('closes while the chunk is loading and shows one chat after reopening', async () => {
      const { f, ctx } = setup({ deferManual: true });
      ctx.setBoard();
      f.detectChanges();
      entry(f)!.click();
      f.detectChanges();
      // Close while the chat is not there yet.
      f.nativeElement.querySelector('.ai-chat-fab-close').click();
      f.detectChanges();
      expect(f.nativeElement.querySelector('.ai-chat-fab-panel')).toBeNull();
      expect(entry(f)).toBeTruthy();
      entry(f)!.click();
      f.detectChanges();
      const blocks = await f.getDeferBlocks();
      expect(blocks.length).toBe(1);
      await blocks[0].render(DeferBlockState.Complete);
      expect(f.nativeElement.querySelectorAll('app-project-ai-chat').length).toBe(1);
    });

    it('opens the full page without a conversation while the chunk is still loading', async () => {
      const { f, ctx } = setup({ deferManual: true });
      ctx.setBoard();
      f.detectChanges();
      entry(f)!.click();
      f.detectChanges();
      const [block] = await f.getDeferBlocks();
      await block.render(DeferBlockState.Loading);
      const open = spyWindowOpen();
      f.nativeElement.querySelector('.ai-chat-fab-expand').click();
      f.detectChanges();
      expect(open).toHaveBeenCalledTimes(1);
      const href = String(open.mock.calls[0]![0]);
      expect(href).toContain('/ai-chat');
      expect(href).toContain('project=1');
      expect(href).not.toContain('conversation=8');
    });

    it('tells the user to reload when the chunk cannot be loaded', async () => {
      const { f, ctx } = setup({ deferManual: true });
      ctx.setBoard();
      f.detectChanges();
      entry(f)!.click();
      f.detectChanges();
      const [block] = await f.getDeferBlocks();
      await block.render(DeferBlockState.Error);
      expect(statusText(f)).toContain('再読み込み');
      expect(chat(f)).toBeNull();
    });

    it('can still close the panel after the load failed', async () => {
      const { f, ctx } = setup({ deferManual: true });
      ctx.setBoard();
      f.detectChanges();
      entry(f)!.click();
      f.detectChanges();
      const [block] = await f.getDeferBlocks();
      await block.render(DeferBlockState.Error);
      f.nativeElement.querySelector('.ai-chat-fab-close').click();
      f.detectChanges();
      expect(f.nativeElement.querySelector('.ai-chat-fab-panel')).toBeNull();
      expect(entry(f)).toBeTruthy();
    });
  });

  describe('open and close', () => {
    it('reopens an empty new conversation after close when prefs are new', async () => {
      const { f, ctx, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      f.componentInstance.closePanel({ restoreFocus: false });
      f.detectChanges();
      await openPanel(f);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(chatPanel(f).conversationId()).toBeNull();
    });

    it('closes panel when navigating off ai-chat routes', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      expect(f.componentInstance.open()).toBe(true);
      // simulate routeUrl update that onNavigation reads
      (f.componentInstance as unknown as { routeUrl: { set: (u: string) => void } }).routeUrl.set(
        '/ai-chat',
      );
      f.componentInstance.onNavigation();
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(false);
    });

    it('keeps panel open when navigating to another chrome route', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      (f.componentInstance as unknown as { routeUrl: { set: (u: string) => void } }).routeUrl.set(
        '/settings',
      );
      f.componentInstance.onNavigation();
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
    });

    it('does not close on Esc while a dialog is open', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      vi.advanceTimersByTime(300);
      const dialog = document.createElement('dialog');
      dialog.setAttribute('open', '');
      document.body.appendChild(dialog);
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
      dialog.remove();
    });

    it('hides the entry button while the panel is open and shows it again after close', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      expect(entry(f)).toBeTruthy();
      await openPanel(f);
      expect(f.componentInstance.open()).toBe(true);
      expect(entry(f)).toBeNull();
      f.componentInstance.closePanel({ restoreFocus: false });
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(false);
      expect(entry(f)).toBeTruthy();
    });

    it('closes on Esc after open guard and restores focus to entry', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      flushRender();
      expect(f.componentInstance.open()).toBe(true);
      expect(entry(f)).toBeNull();
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
      vi.advanceTimersByTime(300);
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      f.detectChanges();
      flushRender();
      expect(f.componentInstance.open()).toBe(false);
      const btn = entry(f)!;
      expect(document.activeElement).toBe(btn);
    });

    it('ignores Esc while composing or keyCode 229', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      vi.advanceTimersByTime(300);
      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, isComposing: true }),
      );
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
      const ime = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true });
      Object.defineProperty(ime, 'keyCode', { get: () => 229 });
      document.dispatchEvent(ime);
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
    });

    it('ignores Esc repeat', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      vi.advanceTimersByTime(300);
      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, repeat: true }),
      );
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
    });

    it('skips focus restore when a dialog is open', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      flushRender();
      vi.advanceTimersByTime(300);
      const dialog = document.createElement('dialog');
      dialog.setAttribute('open', '');
      document.body.appendChild(dialog);
      f.componentInstance.closePanel({ restoreFocus: true });
      f.detectChanges();
      flushRender();
      const btn = entry(f)!;
      expect(document.activeElement).not.toBe(btn);
      dialog.remove();
    });

    it('renders a full-height dock panel with expand control', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const panel = f.nativeElement.querySelector('#ai-chat-fab-panel') as HTMLElement;
      expect(panel).toBeTruthy();
      expect(panel.querySelector('.ai-chat-fab-expand')).toBeTruthy();
      expect(panel.querySelector('.ai-chat--dock')).toBeTruthy();
    });

    it('does not close on Esc while a textarea is focused (L-522)', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      vi.advanceTimersByTime(300);
      const ta = f.nativeElement.querySelector('textarea') as HTMLTextAreaElement;
      expect(ta).toBeTruthy();
      ta.focus();
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
    });

    it('labels the expand control as opening in a new tab', async () => {
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const btn = expandButton(f);
      expect(btn.textContent?.trim()).toBe('新しいタブ');
      expect(btn.getAttribute('aria-label')).toBe('AIチャットを新しいタブで開く');
    });

    it('closes the dock only after a successful window.open to /ai-chat', async () => {
      const { f, ctx, router } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const nav = vi.spyOn(router, 'navigate');
      const prepare = vi.spyOn(
        (f.componentInstance as unknown as { location: { prepareExternalUrl: (u: string) => string } })
          .location,
        'prepareExternalUrl',
      );
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      f.detectChanges();
      expect(prepare).toHaveBeenCalled();
      expectOpenedAiChat(open, { project: 1, conversation: 'new' });
      expect(nav).not.toHaveBeenCalled();
      expect(f.componentInstance.open()).toBe(false);
      expect(f.componentInstance.expanding()).toBe(false);
    });

    it('hands the conversation picked in the dock over to the page', async () => {
      const { f, ctx, router, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const picked = { ...conversation, id: 8 };
      api.getProjectAIConversation.mockReturnValue(of({ conversation: picked, messages: [] }));
      chatPanel(f).selectConversation(8);
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      expectOpenedAiChat(open, { project: 1, conversation: 8 });
      expect(nav).not.toHaveBeenCalled();
    });

    it('hands an unsaved new conversation over as conversation=new', async () => {
      const { f, ctx, router } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      chatPanel(f).startNew();
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      expectOpenedAiChat(open, { project: 1, conversation: 'new' });
      expect(nav).not.toHaveBeenCalled();
    });

    it('opens the page without a conversation while the dock has not settled one yet', async () => {
      useLatestReopen();
      const { f, ctx, router } = setup({ getLatestProjectAIChat: vi.fn(() => new Subject()) });
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      const href = expectOpenedAiChat(open, { project: 1 });
      expect(href).not.toContain('conversation=');
      expect(nav).not.toHaveBeenCalled();
    });

    it('does not carry the conversation of a closed dock over to the next one', async () => {
      useLatestReopen();
      const { f, ctx, router, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      f.componentInstance.closePanel({ restoreFocus: false });
      f.detectChanges();
      api.getLatestProjectAIChat.mockReturnValue(new Subject());
      await openPanel(f);
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      const href = expectOpenedAiChat(open, { project: 1 });
      expect(href).not.toContain('conversation=');
      expect(nav).not.toHaveBeenCalled();
    });

    it('cannot expand while the dock is sending, and can again after the answer', async () => {
      useLatestReopen();
      const { f, ctx, router, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const pending = new Subject<unknown>();
      api.postProjectAIChat.mockReturnValue(pending as never);
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      ask(f, '長い質問');
      expect(expandButton(f).disabled).toBe(true);
      f.componentInstance.expandToPage();
      expect(open).not.toHaveBeenCalled();
      expect(nav).not.toHaveBeenCalled();
      expect(f.componentInstance.open()).toBe(true);
      pending.next({ conversation, assistant: answer, messages: [answer] });
      f.detectChanges();
      expect(expandButton(f).disabled).toBe(false);
      f.componentInstance.expandToPage();
      expect(open).toHaveBeenCalledTimes(1);
    });

    it('can expand after a dock that was closed while sending is opened again', async () => {
      const { f, ctx, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      api.postProjectAIChat.mockReturnValue(new Subject() as never);
      ask(f, '長い質問');
      expect(expandButton(f).disabled).toBe(true);
      f.componentInstance.closePanel({ restoreFocus: false });
      f.detectChanges();
      await openPanel(f);
      expect(expandButton(f).disabled).toBe(false);
    });

    it('keeps sending (expand disabled) after moving from the board to an item detail while sending', async () => {
      useLatestReopen();
      const { f, ctx, router, api } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      api.postProjectAIChat.mockReturnValue(new Subject() as never);
      ask(f, '長い質問');
      expect(expandButton(f).disabled).toBe(true);
      // ボードが破棄され、詳細が自分を伝える。パネルは開いたまま、チャットは作り直される
      ctx.clear();
      f.detectChanges();
      api.getLatestProjectAIChat.mockReturnValue(new Subject());
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      expect(f.componentInstance.open()).toBe(true);
      expect(chat(f)).toBeTruthy();
      // 同じ projectId のままなので送信中は続く（clear で入口が消えない）
      expect(expandButton(f).disabled).toBe(true);
    });

    it('does not hand the conversation of the previous project over while the next one is loading', async () => {
      useLatestReopen();
      const { f, ctx, router, api } = setup({ url: '/items/3' });
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      await openPanel(f);
      ctx.releaseDetailItem();
      f.detectChanges();
      api.getLatestProjectAIChat.mockReturnValue(new Subject());
      ctx.setDetail(detailTarget({ number: 4, itemId: 40, projectId: 7 }), handlers);
      f.detectChanges();
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      expectOpenedAiChat(open, { project: 7 });
      expect(nav).not.toHaveBeenCalled();
    });

    it('keeps the conversation the new chat reports right after it is made again', async () => {
      const { f, ctx, router } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      ctx.clear();
      f.detectChanges();
      ctx.setDetail(detailTarget(), handlers);
      f.detectChanges();
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      expectOpenedAiChat(open, { project: 1, conversation: 'new' });
      expect(nav).not.toHaveBeenCalled();
    });

    it('passes the detail project id when it differs from activeId', async () => {
      const { f, ctx, router, activeId } = setup({ activeId: 1 });
      activeId.set(1);
      ctx.setDetail(detailTarget({ projectId: 7 }), handlers);
      f.detectChanges();
      await openPanel(f);
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      f.componentInstance.expandToPage();
      expectOpenedAiChat(open, { project: 7, conversation: 'new' });
      expect(nav).not.toHaveBeenCalled();
    });

    it('keeps the dock open when window.open is blocked', async () => {
      const { f, ctx, router } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const nav = vi.spyOn(router, 'navigate');
      spyWindowOpen(null);
      f.componentInstance.expandToPage();
      f.detectChanges();
      expect(nav).not.toHaveBeenCalled();
      expect(f.componentInstance.open()).toBe(true);
      expect(f.componentInstance.expanding()).toBe(false);
    });

    it('keeps the dock open when createUrlTree throws', async () => {
      const { f, ctx, router } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const nav = vi.spyOn(router, 'navigate');
      const open = spyWindowOpen();
      vi.spyOn(router, 'createUrlTree').mockImplementation(() => {
        throw new Error('url tree failed');
      });
      f.componentInstance.expandToPage();
      f.detectChanges();
      expect(open).not.toHaveBeenCalled();
      expect(nav).not.toHaveBeenCalled();
      expect(f.componentInstance.open()).toBe(true);
      expect(f.componentInstance.expanding()).toBe(false);
    });
  });

  describe('dock width resize', () => {
    function stubDesktopMatchMedia() {
      vi.stubGlobal(
        'matchMedia',
        vi.fn(() => ({
          matches: false,
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
        })),
      );
    }

    it('shows a left-edge resize handle when the panel is open', async () => {
      stubDesktopMatchMedia();
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const handle = f.nativeElement.querySelector('.ai-chat-fab-resize-handle') as HTMLElement;
      expect(handle).toBeTruthy();
      expect(handle.getAttribute('aria-hidden')).toBe('true');
    });

    it('updates the dock CSS variable while dragging and persists on pointer up', async () => {
      stubDesktopMatchMedia();
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const panel = f.nativeElement.querySelector('#ai-chat-fab-panel') as HTMLElement;
      const handle = f.nativeElement.querySelector('.ai-chat-fab-resize-handle') as HTMLElement;
      vi.spyOn(panel, 'getBoundingClientRect').mockReturnValue({
        width: 400,
        height: 600,
        top: 0,
        left: 0,
        right: 400,
        bottom: 600,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });
      handle.setPointerCapture = vi.fn();
      handle.releasePointerCapture = vi.fn();
      handle.hasPointerCapture = vi.fn(() => true);
      handle.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, clientX: 500, pointerId: 1 }),
      );
      handle.dispatchEvent(
        new PointerEvent('pointermove', { bubbles: true, clientX: 420, pointerId: 1 }),
      );
      expect(document.documentElement.style.getPropertyValue(AI_CHAT_DOCK_WIDTH_CSS_VAR).trim()).toBe(
        '480px',
      );
      handle.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, pointerId: 1 }));
      expect(localStorage.getItem(AI_CHAT_DOCK_WIDTH_PX_KEY)).toBe('480');
    });

    it('does not persist width when pointer up without a drag', async () => {
      stubDesktopMatchMedia();
      localStorage.removeItem(AI_CHAT_DOCK_WIDTH_PX_KEY);
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const panel = f.nativeElement.querySelector('#ai-chat-fab-panel') as HTMLElement;
      const handle = f.nativeElement.querySelector('.ai-chat-fab-resize-handle') as HTMLElement;
      vi.spyOn(panel, 'getBoundingClientRect').mockReturnValue({
        width: 400,
        height: 600,
        top: 0,
        left: 0,
        right: 400,
        bottom: 600,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });
      handle.setPointerCapture = vi.fn();
      handle.releasePointerCapture = vi.fn();
      handle.hasPointerCapture = vi.fn(() => true);
      handle.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, clientX: 500, pointerId: 3 }),
      );
      handle.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, pointerId: 3 }));
      expect(localStorage.getItem(AI_CHAT_DOCK_WIDTH_PX_KEY)).toBeNull();
    });

    it('does not start resize on mobile viewport', async () => {
      vi.stubGlobal(
        'matchMedia',
        vi.fn((q: string) => ({
          matches: q.includes('639'),
          addEventListener: vi.fn(),
          removeEventListener: vi.fn(),
        })),
      );
      const { f, ctx } = setup();
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      const handle = f.nativeElement.querySelector('.ai-chat-fab-resize-handle') as HTMLElement;
      handle.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, clientX: 500, pointerId: 2 }),
      );
      expect(f.componentInstance['dockResizePointerId']).toBeNull();
    });
  });

  describe('dock layout', () => {
    it('contracts fab-body > app-project-ai-chat height chain for long dock history', async () => {
      useLatestReopen();
      const longMessages = Array.from({ length: 40 }, (_, i) => ({
        id: i + 1,
        projectId: 1,
        conversationId: 5,
        role: (i % 2 === 0 ? 'user' : 'assistant') as 'user' | 'assistant',
        body: `m${i + 1}`,
        createdAt: '2026-12-01T00:00:00Z',
      }));
      const { f, ctx } = setup({
        getLatestProjectAIChat: vi.fn(() => of({ conversation, messages: longMessages })),
      });
      ctx.setBoard();
      f.detectChanges();
      await openPanel(f);
      flushRender();

      const panel = f.nativeElement.querySelector('#ai-chat-fab-panel') as HTMLElement;
      expect(chat(f)).toBeTruthy();
      expect(panel.querySelectorAll('.ai-chat-msg').length).toBe(40);
      expect(panel.querySelector('.ai-chat-compose')).toBeTruthy();

      // jsdom では layout 寸法が信頼できないため、#227 のホスト高さチェーンは CSSOM 契約で固定する
      const fabCss = cssText()
        .split('\n')
        .filter((line) => line.includes('ai-chat-fab-body'))
        .join('\n');
      const hostRule = fabCss.match(
        /\.ai-chat-fab-body(?:\[[^\]]+\])?\s*>\s*app-project-ai-chat(?:\[[^\]]+\])?[^{]*\{[^}]+\}/,
      )?.[0];
      expect(hostRule).toBeTruthy();
      expect(hostRule).toMatch(/display:\s*flex/);
      expect(hostRule).toMatch(/flex-direction:\s*column/);
      expect(hostRule).toMatch(/flex:\s*1(?:\s+1\s+0%)?/);
      expect(hostRule).toMatch(/min-height:\s*0(?:px)?/);
      expect(hostRule).toMatch(/height:\s*100%/);
      expect(hostRule).toMatch(/overflow:\s*hidden/);
    });
  });
});
