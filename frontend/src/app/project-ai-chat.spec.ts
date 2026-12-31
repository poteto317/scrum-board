import { ApplicationRef, signal } from '@angular/core';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { isObservable, of, Subject, throwError } from 'rxjs';
import type { ProjectAIChatStreamHandlers } from './project-ai-chat-stream';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AiChatFocusItem } from './ai-chat-target';
import { componentCss } from './test/component-css';
import { ProjectAiProposalCard } from './project-ai-proposal-card';
import {
  Api,
  AICredits,
  ProjectAIChatPostResponse,
  ProjectAIChatView,
  ProjectAIConversation,
  ProjectAIConversationView,
  ProjectAIMessage,
  ProjectAIProposal,
} from './api';
import {
  AI_EXHAUSTED_MEMBER_MESSAGE,
  AI_EXHAUSTED_MESSAGE,
  AI_LOW_REMAINING_MESSAGE,
  AI_UNCONFIGURED_MESSAGE,
} from './ai-unavailable-copy';
import { AuthSession } from './auth-session';
import { ProjectSession } from './project-session';
import { ProjectAiChat } from './project-ai-chat';
import {
  AI_CHAT_IMAGE_BATCH_HINT,
  AI_CHAT_IMAGE_BUSY_HINT,
  AI_CHAT_IMAGE_HINT,
} from './prepare-ai-chat-image-uploads';
import { CROSS_PROJECT_SEARCH_KEY } from './project-ai-chat-cross-project-prefs';
import {
  AI_CHAT_REOPEN_MODE_KEY,
  setAiChatReopenModeReadOverrideForTests,
} from './project-ai-chat-reopen-prefs';
import type { ConversationRef } from './api';

const c5: ProjectAIConversation = {
  id: 5,
  projectId: 1,
  title: '要約して',
  createdAt: '2026-11-21T00:00:00Z',
  updatedAt: '2026-11-21T00:00:01Z',
};
const c4: ProjectAIConversation = { ...c5, id: 4, title: '期限が近いものは' };
const c9: ProjectAIConversation = { ...c5, id: 9, title: '新しい話題' };
const m1: ProjectAIMessage = {
  id: 1,
  projectId: 1,
  conversationId: 5,
  role: 'user',
  body: '要約して',
  createdAt: '2026-11-21T00:00:00Z',
};
const m2: ProjectAIMessage = {
  id: 2,
  projectId: 1,
  conversationId: 5,
  role: 'assistant',
  body: '要約です',
  createdAt: '2026-11-21T00:00:01Z',
};
const m3: ProjectAIMessage = { ...m2, id: 3, conversationId: 4, body: '別の履歴' };
const m9: ProjectAIMessage = { ...m2, id: 9, conversationId: 9, body: '新しい回答' };
/** いちばん新しい会話（c5）とそのやりとり */
const latest: ProjectAIChatView = { conversation: c5, messages: [m1, m2] };
const noChat: ProjectAIChatView = { conversation: null, messages: [] };
const otherChat: ProjectAIChatView = { conversation: c4, messages: [m3] };
const older: ProjectAIConversationView = { conversation: c4, messages: [m3] };
const posted: ProjectAIChatPostResponse = { conversation: c5, assistant: m2, messages: [m1, m2] };
const postedNew: ProjectAIChatPostResponse = { conversation: c9, assistant: m9, messages: [m9] };

const httpError = (status: number, message?: string) =>
  throwError(() => ({ status, error: message ? { message } : {} }));

const okCredits: AICredits = {
  limitTokens: null,
  usedTokens: 0,
  remainingTokens: null,
  unlimited: true,
  approximate: true,
  period: 'cumulative',
  configured: true,
};

const focus: AiChatFocusItem = { number: 3, itemId: 10, title: 'ログインの修正', canEdit: true };

type User = { id: number; loginName: string; displayName: string; role: string; disabled: boolean };
const userOf = (id: number): User => ({
  id,
  loginName: `u${id}`,
  displayName: `U${id}`,
  role: 'member',
  disabled: false,
});

type Stub = ReturnType<typeof vi.fn>;

function wireProjectAiChatStreamStub(stubs: {
  postProjectAIChat: Stub;
  postProjectAIChatStream: Stub;
}) {
  stubs.postProjectAIChatStream.mockImplementation(async (
    projectId: number,
    message: string,
    conversation: ConversationRef,
    handlers: ProjectAIChatStreamHandlers,
    focusItemNumber?: number,
    replaceFromMessageId?: number,
    crossProjectSearch?: boolean,
    signal?: AbortSignal,
    imageIds?: number[],
  ) => {
      const post = stubs.postProjectAIChat as (
        projectId: number,
        message: string,
        conversation: ConversationRef,
        focusItemNumber?: number,
        replaceFromMessageId?: number,
        crossProjectSearch?: boolean,
        imageIds?: number[],
      ) => unknown;
      const result =
        imageIds != null && imageIds.length > 0
          ? post(
              projectId,
              message,
              conversation,
              focusItemNumber,
              replaceFromMessageId,
              crossProjectSearch,
              imageIds,
            )
          : post(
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
}

function setup(
  api: {
    boardMeta?: Stub;
    proofreadItem?: Stub;
    createItem?: Stub;
    attachmentsFromAIChatImages?: Stub;
    getLatestProjectAIChat?: Stub;
    listProjectAIConversations?: Stub;
    getProjectAIConversation?: Stub;
    deleteProjectAIConversation?: Stub;
    postProjectAIChat?: Stub;
    postProjectAIChatStream?: Stub;
    updateItem?: Stub;
    createComment?: Stub;
    getAICredits?: Stub;
    uploadProjectAIChatImage?: Stub;
  } = {},
  opts: {
    focusItem?: AiChatFocusItem | null;
    user?: User | null;
    layout?: 'fab' | 'dock' | 'page';
    initialConversationId?: unknown;
  } = {},
) {
  const user = signal<User | null>(opts.user === undefined ? userOf(1) : opts.user);
  const activeId = signal<number | null>(1);
  const recheckIfRefused = vi.fn();
  const stubs = {
    boardMeta: vi.fn(() => of(todoMeta)),
    proofreadItem: vi.fn(() => of({ title: '校正後', description: '整えた説明' })),
    createItem: vi.fn(() => of({ number: 348 })),
    getLatestProjectAIChat: vi.fn(() => of(latest)),
    listProjectAIConversations: vi.fn(() => of([c5, c4])),
    getProjectAIConversation: vi.fn(() => of(older)),
    deleteProjectAIConversation: vi.fn(() => of(undefined)),
    postProjectAIChat: vi.fn(() => of(posted)),
    postProjectAIChatStream: vi.fn(),
    updateItem: vi.fn(() => of({ id: 10 })),
    createComment: vi.fn(() => of({ id: 1 })),
    getAICredits: vi.fn(() => of(okCredits)),
    uploadProjectAIChatImage: vi.fn((_projectId: number, file: File) =>
      of({ id: 101, contentType: file.type, contentUrl: '/api/x/101' }),
    ),
    listItemTemplates: vi.fn(() => of({ templates: [] })),
    ...api,
  };
  wireProjectAiChatStreamStub(stubs);
  TestBed.configureTestingModule({
    imports: [ProjectAiChat],
    providers: [
      provideRouter([]),
      { provide: Api, useValue: stubs },
      { provide: AuthSession, useValue: { user, isAdmin: () => user()?.role === 'admin' } },
      { provide: ProjectSession, useValue: { activeId, recheckIfRefused } },
    ],
  });
  const f = TestBed.createComponent(ProjectAiChat);
  const c = f.componentInstance;
  const shown: ConversationRef[] = [];
  const sendingEvents: boolean[] = [];
  c.conversationChange.subscribe((ref) => shown.push(ref));
  c.sendingChange.subscribe((sending) => sendingEvents.push(sending));
  f.componentRef.setInput('projectId', 1);
  f.componentRef.setInput('focusItem', opts.focusItem === undefined ? focus : opts.focusItem);
  if (opts.layout) f.componentRef.setInput('layout', opts.layout);
  if ('initialConversationId' in opts) {
    f.componentRef.setInput('initialConversationId', opts.initialConversationId);
  }
  f.detectChanges();
  return { f, c, user, activeId, recheckIfRefused, api: stubs, shown, sendingEvents };
}

type Fixture = { nativeElement: HTMLElement };
const text = (f: Fixture) => f.nativeElement.textContent ?? '';
const button = (f: Fixture, selector: string) =>
  f.nativeElement.querySelector<HTMLButtonElement>(selector)!;
const input = (f: Fixture) =>
  f.nativeElement.querySelector<HTMLTextAreaElement>('#ai-chat-input');
const rows = (f: Fixture) =>
  Array.from(f.nativeElement.querySelectorAll<HTMLButtonElement>('.ai-chat-conversation-open'));
const rowDeletes = (f: Fixture) =>
  Array.from(f.nativeElement.querySelectorAll<HTMLButtonElement>('.ai-chat-conversation-delete'));
const rowTitles = (f: Fixture) =>
  Array.from(f.nativeElement.querySelectorAll('.ai-chat-conversation-title')).map(
    (el) => el.textContent,
  );
const rowTimes = (f: Fixture) =>
  Array.from(f.nativeElement.querySelectorAll('.ai-chat-conversation-time')).map(
    (el) => el.textContent,
  );
const list = (f: Fixture) => f.nativeElement.querySelector<HTMLElement>('.ai-chat-conversations');
const openHistory = (f: { nativeElement: HTMLElement; detectChanges: () => void }) => {
  button(f, '.ai-chat-history-toggle').click();
  f.detectChanges();
};
const bodies = (f: Fixture) =>
  Array.from(f.nativeElement.querySelectorAll('.ai-chat-body')).map((el) => el.textContent);
const applyButtons = (f: Fixture) =>
  Array.from(
    f.nativeElement.querySelectorAll<HTMLButtonElement>(
      '.ai-chat-msg[data-role="assistant"] .ai-chat-actions button',
    ),
  ).map((b) => b.textContent?.trim());
/** 切り替え・新しい会話・履歴行の削除が、どれも押せないか */
function actionsDisabled(f: Fixture) {
  const actions = [button(f, '.ai-chat-new'), ...rows(f), ...rowDeletes(f)];
  return actions.every((b) => b.disabled);
}


async function flushSend(f: ComponentFixture<ProjectAiChat>): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  f.detectChanges();
  await new Promise((r) => setTimeout(r, 0));
  f.detectChanges();
}

/** Invoke card.applyFromAuto for kinds that do not onDone-auto-apply (#291: item_create does). */
async function applyVisibleProposals(f: ComponentFixture<ProjectAiChat>): Promise<void> {
  f.detectChanges();
  const host = f.componentInstance;
  for (const de of f.debugElement.queryAll(By.directive(ProjectAiProposalCard))) {
    await de.componentInstance.applyFromAuto();
    host.undoAvailable.set(host.proposalUndo.peek() != null);
  }
  f.detectChanges();
}

describe('ProjectAiChat', () => {
  function useLatestReopen() {
    setAiChatReopenModeReadOverrideForTests('latest');
  }

  afterEach(() => {
    setAiChatReopenModeReadOverrideForTests(null);
    localStorage.removeItem(CROSS_PROJECT_SEARCH_KEY);
    localStorage.removeItem(AI_CHAT_REOPEN_MODE_KEY);
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  describe('layout', () => {
    it('does not add dock or page modifiers for the default fab layout', () => {
      const { f } = setup({}, { focusItem: null });
      const section = f.nativeElement.querySelector('.ai-chat') as HTMLElement;
      expect(section.classList.contains('ai-chat--dock')).toBe(false);
      expect(section.classList.contains('ai-chat--page')).toBe(false);
    });

    it('marks dock layout', () => {
      const { f } = setup({}, { focusItem: null, layout: 'dock' });
      expect(f.nativeElement.querySelector('.ai-chat')?.classList.contains('ai-chat--dock')).toBe(
        true,
      );
    });

    it('marks page layout without focus apply buttons', () => {
      const { f } = setup({}, { focusItem: null, layout: 'page' });
      expect(f.nativeElement.querySelector('.ai-chat')?.classList.contains('ai-chat--page')).toBe(
        true,
      );
      expect(applyButtons(f)).toEqual([]);
    });

    it('hides apply buttons on page layout even when focusItem is editable', () => {
      const { f } = setup({}, { focusItem: focus, layout: 'page' });
      expect(applyButtons(f)).toEqual([]);
    });
  });

  describe('first load', () => {
    it('opens a new conversation and loads the list and credits without getLatest on init', () => {
      const { c, api } = setup();
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
      expect(api.listProjectAIConversations).toHaveBeenCalledWith(1);
      expect(api.getProjectAIConversation).not.toHaveBeenCalled();
      expect(api.getAICredits).toHaveBeenCalledTimes(1);
      expect(c.conversationId()).toBeNull();
      expect(c.messages()).toEqual([]);
      expect(c.conversations()).toEqual([c5, c4]);
    });

    it('loads the latest conversation, the conversation list and credits when reopen prefs are latest', () => {
      useLatestReopen();
      const { c, api } = setup();
      expect(api.getLatestProjectAIChat).toHaveBeenCalledTimes(1);
      expect(api.getLatestProjectAIChat).toHaveBeenCalledWith(1);
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
      expect(api.listProjectAIConversations).toHaveBeenCalledWith(1);
      expect(api.getProjectAIConversation).not.toHaveBeenCalled();
      expect(api.getAICredits).toHaveBeenCalledTimes(1);
      expect(c.conversationId()).toBe(5);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.conversations()).toEqual([c5, c4]);
    });

    it('opens an empty new conversation when there is no conversation yet', () => {
      useLatestReopen();
      const { f, c } = setup({ getLatestProjectAIChat: vi.fn(() => of(noChat)) });
      expect(c.conversationId()).toBeNull();
      expect(f.nativeElement.querySelector('.ai-chat-empty')?.textContent).toBe(
        'このプロジェクトについて質問できます。',
      );
    });

    it('shows the load error and reloads on retry (L-001)', () => {
      useLatestReopen();
      const getLatestProjectAIChat = vi
        .fn()
        .mockReturnValueOnce(httpError(500, '失敗'))
        .mockReturnValueOnce(of(latest));
      const { f, c } = setup({ getLatestProjectAIChat });
      expect(c.loadError()).toBe('失敗');
      expect(input(f)).toBeNull();
      button(f, '.ai-chat-thread .ai-chat-error button').click();
      f.detectChanges();
      expect(c.loadError()).toBe('');
      expect(c.messages()).toEqual([m1, m2]);
      expect(input(f)!.disabled).toBe(false);
    });

    it('applies credits and the list that return after the conversation, and enables the input (L-571)', () => {
      useLatestReopen();
      const credits = new Subject<AICredits>();
      const conversations = new Subject<ProjectAIConversation[]>();
      const { f, c } = setup({
        getAICredits: vi.fn(() => credits),
        listProjectAIConversations: vi.fn(() => conversations),
      });
      expect(c.conversationId()).toBe(5);
      expect(input(f)!.disabled).toBe(true);
      credits.next({ ...okCredits, unlimited: false, limitTokens: 1000, remainingTokens: 50 });
      conversations.next([c5, c4]);
      f.detectChanges();
      expect(c.lowRemaining()).toBe(true);
      expect(c.conversations()).toEqual([c5, c4]);
      expect(c.listState()).toBe('ready');
      expect(input(f)!.disabled).toBe(false);
    });

    it('cannot send until the first load settles which conversation is shown (L-669)', () => {
      useLatestReopen();
      const pending = new Subject<ProjectAIChatView>();
      const { f, c, api } = setup({ getLatestProjectAIChat: vi.fn(() => pending) });
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
      expect(input(f)).toBeNull();
      pending.next(latest);
      f.detectChanges();
      expect(input(f)!.disabled).toBe(false);
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, 'hi', 5, 3, undefined, false);
    });

    it('cannot send after the first load failed', () => {
      useLatestReopen();
      const { c, api } = setup({ getLatestProjectAIChat: vi.fn(() => httpError(500, '失敗')) });
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
    });
  });

  describe('initialConversationId', () => {
    it('opens the given conversation instead of the latest one', () => {
      const { c, api } = setup({}, { initialConversationId: 4 });
      expect(api.getProjectAIConversation).toHaveBeenCalledWith(1, 4);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
      expect(c.conversationId()).toBe(4);
      expect(c.messages()).toEqual([m3]);
    });

    it('opens an empty new conversation for new, reading only the list', () => {
      const { f, c, api, shown } = setup({}, { initialConversationId: 'new' });
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(api.getProjectAIConversation).not.toHaveBeenCalled();
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
      expect(c.conversationId()).toBeNull();
      expect(c.messages()).toEqual([]);
      expect(shown).toEqual(['new']);
      expect(input(f)!.disabled).toBe(false);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, 'hi', 'new', 3, undefined, false);
    });

    it('opens a new conversation when the given one is gone (404) and reopen prefs are new', () => {
      const getProjectAIConversation = vi.fn(() => httpError(404, '会話が見つかりません。'));
      const { c, api, shown } = setup({ getProjectAIConversation }, { initialConversationId: 99 });
      expect(getProjectAIConversation).toHaveBeenCalledWith(1, 99);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(c.conversationId()).toBeNull();
      expect(c.loadError()).toBe('');
      expect(shown).toEqual(['new']);
    });

    it('falls back to the latest conversation when the given one is gone (404) and prefs are latest', () => {
      useLatestReopen();
      const getProjectAIConversation = vi.fn(() => httpError(404, '会話が見つかりません。'));
      const { c, api, shown } = setup({ getProjectAIConversation }, { initialConversationId: 99 });
      expect(getProjectAIConversation).toHaveBeenCalledWith(1, 99);
      expect(api.getLatestProjectAIChat).toHaveBeenCalledWith(1);
      expect(c.conversationId()).toBe(5);
      expect(c.loadError()).toBe('');
      expect(shown).toEqual([5]);
    });

    it('treats other failures as a load error and retries the same conversation', () => {
      const getProjectAIConversation = vi
        .fn()
        .mockReturnValueOnce(httpError(500, '失敗'))
        .mockReturnValueOnce(of(older));
      const { f, c, api, shown } = setup({ getProjectAIConversation }, { initialConversationId: 4 });
      expect(c.loadError()).toBe('失敗');
      expect(shown).toEqual([]);
      button(f, '.ai-chat-thread .ai-chat-error button').click();
      expect(getProjectAIConversation).toHaveBeenLastCalledWith(1, 4);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(c.conversationId()).toBe(4);
    });

    it('treats invalid values as not given', () => {
      for (const value of [0, -1, 1.5, 'abc']) {
        const { c, api } = setup({}, { initialConversationId: value });
        expect(api.getProjectAIConversation).not.toHaveBeenCalled();
        expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
        expect(c.conversationId()).toBeNull();
        TestBed.resetTestingModule();
      }
    });

    it('is used only for the first load, not after projectId changes', () => {
      const { f, c, api } = setup({}, { initialConversationId: 4 });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(api.getProjectAIConversation).toHaveBeenCalledTimes(1);
      expect(api.getLatestProjectAIChat).not.toHaveBeenCalled();
      expect(c.conversationId()).toBeNull();
    });

    it('reloads latest on projectId change when reopen prefs are latest', () => {
      useLatestReopen();
      const { f, c, api } = setup({}, { initialConversationId: 4 });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(api.getProjectAIConversation).toHaveBeenCalledTimes(1);
      expect(api.getLatestProjectAIChat).toHaveBeenCalledWith(2);
      expect(c.conversationId()).toBe(5);
    });

    it('is dropped when projectId changes before the first load finishes', () => {
      useLatestReopen();
      const pending = new Subject<ProjectAIConversationView>();
      const getProjectAIConversation = vi.fn(() => pending);
      const { f, c, api } = setup({ getProjectAIConversation }, { initialConversationId: 4 });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(getProjectAIConversation).toHaveBeenCalledTimes(1);
      expect(api.getLatestProjectAIChat).toHaveBeenCalledWith(2);
      pending.next(older);
      expect(c.conversationId()).toBe(5);
    });

    it('is dropped when the user changes before the first load finishes', () => {
      useLatestReopen();
      const getProjectAIConversation = vi.fn(() => new Subject<ProjectAIConversationView>());
      const { f, c, api, user } = setup({ getProjectAIConversation }, { initialConversationId: 4 });
      user.set(userOf(2));
      f.detectChanges();
      expect(getProjectAIConversation).toHaveBeenCalledTimes(1);
      expect(api.getLatestProjectAIChat).toHaveBeenCalledTimes(1);
      expect(c.conversationId()).toBe(5);
    });

    it('ignores later changes of the input', () => {
      const { f, c, api } = setup({}, { initialConversationId: 4 });
      f.componentRef.setInput('initialConversationId', 5);
      f.detectChanges();
      expect(api.getProjectAIConversation).toHaveBeenCalledTimes(1);
      expect(c.conversationId()).toBe(4);
    });
  });

  describe('conversationChange', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('does not emit until the first load finishes', () => {
      const pending = new Subject<ProjectAIChatView>();
      const { shown } = setup({ getLatestProjectAIChat: vi.fn(() => pending) });
      expect(shown).toEqual([]);
      pending.next(latest);
      expect(shown).toEqual([5]);
    });

    it('emits new when there is no conversation yet', () => {
      const { shown } = setup({ getLatestProjectAIChat: vi.fn(() => of(noChat)) });
      expect(shown).toEqual(['new']);
    });

    it('emits each time the shown conversation changes', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { c, shown } = setup({ postProjectAIChat: vi.fn(() => of(postedNew)) });
      c.selectConversation(4);
      c.startNew();
      c.draft.set('hi');
      c.send();
      c.deleteConversation(9);
      expect(shown).toEqual([5, 4, 'new', 9, 'new']);
    });

    it('does not emit again when sending keeps the same conversation', () => {
      const { c, shown } = setup();
      c.draft.set('hi');
      c.send();
      expect(shown).toEqual([5]);
    });

    it('emits the conversation of the new project after projectId changes', () => {
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(of(latest)).mockReturnValueOnce(of(latest));
      const { f, shown } = setup({ getLatestProjectAIChat });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(shown).toEqual([5, 5]);
    });
  });

  describe('conversation list', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('lists titles and update times, newest first, as buttons', () => {
      const { f } = setup({}, { layout: 'page' });
      openHistory(f);
      expect(rowTitles(f)).toEqual(['要約して', '期限が近いものは']);
      expect(rowTimes(f)).toEqual(
        [c5, c4].map((conv) => {
          const at = new Date(conv.updatedAt);
          const two = (n: number) => String(n).padStart(2, '0');
          return `${at.getFullYear()}/${two(at.getMonth() + 1)}/${two(at.getDate())} ${two(at.getHours())}:${two(at.getMinutes())}`;
        }),
      );
      expect(rows(f).every((row) => row.tagName === 'BUTTON')).toBe(true);
    });

    it('marks only the shown conversation with aria-current', () => {
      const { f, c } = setup({}, { layout: 'page' });
      openHistory(f);
      expect(rows(f).map((row) => row.getAttribute('aria-current'))).toEqual(['true', null]);
      c.startNew();
      f.detectChanges();
      openHistory(f);
      expect(rows(f).map((row) => row.getAttribute('aria-current'))).toEqual([null, null]);
    });

    it('labels each delete button with the conversation it deletes', () => {
      const { f } = setup({}, { layout: 'page' });
      openHistory(f);
      expect(rowDeletes(f).map((b) => b.getAttribute('aria-label'))).toEqual([
        '会話「要約して」を削除',
        '会話「期限が近いものは」を削除',
      ]);
    });

    it('shows loading, not the empty message, while the list is loading (L-002)', () => {
      const pending = new Subject<ProjectAIConversation[]>();
      const { f, c } = setup(
        { listProjectAIConversations: vi.fn(() => pending) },
        { layout: 'page' },
      );
      openHistory(f);
      expect(c.listState()).toBe('loading');
      expect(list(f)!.textContent).toContain('読み込み中…');
      expect(list(f)!.textContent).not.toContain('会話はまだありません。');
      pending.next([]);
      f.detectChanges();
      expect(list(f)!.textContent).toContain('会話はまだありません。');
      expect(list(f)!.textContent).not.toContain('読み込み中…');
    });

    it('shows the list error with a retry, not the empty message', () => {
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(httpError(500, '一覧を読めません'))
        .mockReturnValueOnce(of([c5]));
      const { f, c } = setup({ listProjectAIConversations }, { layout: 'page' });
      openHistory(f);
      expect(c.listState()).toBe('error');
      expect(list(f)!.querySelector('[role="alert"]')?.textContent).toContain('一覧を読めません');
      expect(list(f)!.textContent).not.toContain('会話はまだありません。');
      // 一覧が読めなくても、表示中の会話には続けられる
      expect(input(f)!.disabled).toBe(false);
      list(f)!.querySelector<HTMLButtonElement>('button')!.click();
      f.detectChanges();
      expect(c.listState()).toBe('ready');
      expect(rowTitles(f)).toEqual(['要約して']);
    });

    it('shows the empty message only when the list was read and has no conversation', () => {
      const { f } = setup(
        { getLatestProjectAIChat: vi.fn(() => of(noChat)), listProjectAIConversations: vi.fn(() => of([])) },
        { layout: 'page' },
      );
      openHistory(f);
      expect(list(f)!.textContent).toContain('会話はまだありません。');
    });
  });

  describe('history toggle', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('swaps the messages for the list in the dock, and back', () => {
      const { f } = setup({}, { layout: 'dock' });
      const toggle = button(f, '.ai-chat-history-toggle');
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      expect(toggle.getAttribute('aria-controls')).toBe('ai-chat-conversations');
      expect(list(f)).toBeNull();
      expect(f.nativeElement.querySelector('.ai-chat-list')).not.toBeNull();
      toggle.click();
      f.detectChanges();
      expect(toggle.getAttribute('aria-expanded')).toBe('true');
      expect(list(f)!.id).toBe('ai-chat-conversations');
      expect(f.nativeElement.querySelector('.ai-chat-list')).toBeNull();
      expect(input(f)).not.toBeNull();
      toggle.click();
      f.detectChanges();
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      expect(list(f)).toBeNull();
      expect(f.nativeElement.querySelector('.ai-chat-list')).not.toBeNull();
    });

    it('returns to the messages after a conversation is picked', () => {
      const { f, c } = setup({}, { layout: 'dock' });
      button(f, '.ai-chat-history-toggle').click();
      f.detectChanges();
      rows(f)[1].click();
      f.detectChanges();
      expect(c.historyOpen()).toBe(false);
      expect(list(f)).toBeNull();
      expect(bodies(f)).toEqual(['別の履歴']);
    });

    it('returns to the messages when the shown conversation is picked again, without reloading', () => {
      const { f, c, api } = setup({}, { layout: 'dock' });
      button(f, '.ai-chat-history-toggle').click();
      f.detectChanges();
      rows(f)[0].click();
      expect(api.getProjectAIConversation).not.toHaveBeenCalled();
      expect(c.historyOpen()).toBe(false);
    });

    it('hides the list on a page until history is opened, with the toggle visible', () => {
      const { f } = setup({}, { layout: 'page' });
      expect(f.nativeElement.querySelector('.ai-chat-history-toggle')).not.toBeNull();
      expect(list(f)).toBeNull();
      expect(f.nativeElement.querySelector('.ai-chat-list')).not.toBeNull();
      openHistory(f);
      expect(list(f)).not.toBeNull();
      expect(f.nativeElement.querySelector('.ai-chat-list')).toBeNull();
      button(f, '.ai-chat-history-toggle').click();
      f.detectChanges();
      expect(list(f)).toBeNull();
      expect(f.nativeElement.querySelector('.ai-chat-list')).not.toBeNull();
    });

    it('returns to the thread after a conversation is picked on a page', () => {
      const { f, c } = setup({}, { layout: 'page' });
      openHistory(f);
      rows(f)[1].click();
      f.detectChanges();
      expect(c.historyOpen()).toBe(false);
      expect(list(f)).toBeNull();
      expect(bodies(f)).toEqual(['別の履歴']);
    });

    it('closes the history list after starting a new conversation on a page', () => {
      const { f, c } = setup({}, { layout: 'page' });
      openHistory(f);
      expect(list(f)).not.toBeNull();
      button(f, '.ai-chat-new').click();
      f.detectChanges();
      expect(c.historyOpen()).toBe(false);
      expect(list(f)).toBeNull();
    });

  });

  describe('new conversation', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('empties the view without calling the server and moves focus to the input', () => {
      const { f, c, api } = setup();
      const calls = () =>
        Object.values(api).reduce((sum, stub) => sum + stub.mock.calls.length, 0);
      const before = calls();
      button(f, '.ai-chat-new').click();
      f.detectChanges();
      expect(calls()).toBe(before);
      expect(c.conversationId()).toBeNull();
      expect(c.messages()).toEqual([]);
      expect(document.activeElement).toBe(input(f));
    });

    it('closes the history list in the dock', () => {
      const { c } = setup({}, { layout: 'dock' });
      c.toggleHistory();
      c.startNew();
      expect(c.historyOpen()).toBe(false);
    });

    it('sends as a new conversation and reads the list again, with the new one at the top', () => {
      const postProjectAIChat = vi.fn(() => of(postedNew));
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValue(of([c9, c5, c4]));
      const { f, c } = setup(
        { postProjectAIChat, listProjectAIConversations },
        { layout: 'page' },
      );
      c.startNew();
      c.draft.set('新しい話題');
      c.send();
      f.detectChanges();
      expect(postProjectAIChat).toHaveBeenCalledWith(1, '新しい話題', 'new', 3, undefined, false);
      expect(c.conversationId()).toBe(9);
      expect(c.messages()).toEqual([m9]);
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
      expect(c.conversations()).toEqual([c9, c5, c4]);
      openHistory(f);
      expect(rows(f).map((row) => row.getAttribute('aria-current'))).toEqual(['true', null, null]);
      // 続きは、できた会話に送る。同じ会話なので、一覧は読み直さない
      c.draft.set('続き');
      c.send();
      expect(postProjectAIChat).toHaveBeenLastCalledWith(1, '続き', 9, 3, undefined, false);
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
    });

    it('drops a conversation the server trimmed when the new one was stored', () => {
      // 上限まであるときに新しい会話を作ると、サーバーはいちばん古い会話（c4）を消す
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValue(of([c9, c5]));
      const { c } = setup({ postProjectAIChat: vi.fn(() => of(postedNew)), listProjectAIConversations });
      c.startNew();
      c.draft.set('新しい話題');
      c.send();
      expect(c.conversations()).toEqual([c9, c5]);
    });
  });

  describe('pick a conversation', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('shows its messages and continues it', () => {
      const { f, c, api } = setup({}, { layout: 'page' });
      openHistory(f);
      rows(f)[1].click();
      f.detectChanges();
      expect(api.getProjectAIConversation).toHaveBeenCalledWith(1, 4);
      expect(c.conversationId()).toBe(4);
      expect(bodies(f)).toEqual(['別の履歴']);
      openHistory(f);
      expect(rows(f).map((row) => row.getAttribute('aria-current'))).toEqual([null, 'true']);
      c.draft.set('続き');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, '続き', 4, 3, undefined, false);
    });

    it('moves focus to the input when the picked row disappears with the list (dock)', async () => {
      const { f, c } = setup({}, { layout: 'dock' });
      c.toggleHistory();
      f.detectChanges();
      rows(f)[1].focus();
      rows(f)[1].click();
      f.detectChanges();
      await f.whenStable();
      // 一覧ごと消えるので、フォーカスを body に落とさない
      expect(c.historyOpen()).toBe(false);
      expect(document.activeElement).toBe(input(f));
    });

    it('moves focus to the input when a deleted row disappears', async () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { f, c } = setup({}, { layout: 'page' });
      openHistory(f);
      const del = f.nativeElement.querySelectorAll('.ai-chat-conversation-delete')[1] as HTMLButtonElement;
      del.focus();
      del.click();
      f.detectChanges();
      await f.whenStable();
      expect(c.conversations().length).toBe(1);
      expect(document.activeElement).toBe(input(f));
    });

    it('cannot send while the conversation is being switched', () => {
      const pending = new Subject<ProjectAIConversationView>();
      const { f, c, api } = setup({ getProjectAIConversation: vi.fn(() => pending) });
      c.selectConversation(4);
      f.detectChanges();
      expect(c.switching()).toBe(true);
      expect(input(f)!.disabled).toBe(true);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
      pending.next(older);
      f.detectChanges();
      expect(input(f)!.disabled).toBe(false);
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, 'hi', 4, 3, undefined, false);
    });

    it('keeps the previous conversation and shows the error when switching fails (not 404)', () => {
      const getProjectAIConversation = vi.fn(() => httpError(500, '読めません'));
      const { f, c, api, shown } = setup({ getProjectAIConversation });
      c.selectConversation(4);
      f.detectChanges();
      expect(c.conversationId()).toBe(5);
      expect(bodies(f)).toEqual(['要約して', '要約です']);
      expect(c.error()).toBe('読めません');
      expect(c.loadError()).toBe('');
      expect(c.switching()).toBe(false);
      expect(input(f)!.disabled).toBe(false);
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
      expect(shown).toEqual([5]);
    });

    it('reloads the list and says the conversation is missing on 404', () => {
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValueOnce(of([c5]));
      const getProjectAIConversation = vi.fn(() => httpError(404, 'サーバーの文言'));
      const { f, c } = setup(
        { listProjectAIConversations, getProjectAIConversation },
        { layout: 'dock' },
      );
      c.toggleHistory();
      c.selectConversation(4);
      f.detectChanges();
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
      expect(c.conversations()).toEqual([c5]);
      expect(c.conversationId()).toBe(5);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.error()).toBe('会話が見つかりません。');
      // 一覧を開いたままでも、文言は見える
      expect(f.nativeElement.querySelector('p.ai-chat-error')?.textContent).toBe(
        '会話が見つかりません。',
      );
    });
  });

  describe('delete a conversation', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('hides the header delete on the default ask-AI layout (AC2)', () => {
      const { f } = setup();
      expect(f.nativeElement.textContent).not.toContain('この会話を削除');
    });

    it('hides the header delete on the page layout (AC2)', () => {
      const { f } = setup({}, { layout: 'page' });
      expect(f.nativeElement.textContent).not.toContain('この会話を削除');
    });

    it('deletes the shown conversation from the history row and becomes a new conversation', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { f, c, api } = setup({}, { layout: 'page' });
      openHistory(f);
      rowDeletes(f)[0].click();
      f.detectChanges();
      expect(confirm).toHaveBeenCalledWith('この会話を削除しますか？');
      expect(api.deleteProjectAIConversation).toHaveBeenCalledWith(1, 5);
      expect(c.conversationId()).toBeNull();
      expect(c.messages()).toEqual([]);
      expect(c.conversations()).toEqual([c4]);
      expect(c.deleting()).toBe(false);
    });

    it('deletes another conversation from the list and keeps the shown one', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { f, c, api } = setup({}, { layout: 'page' });
      openHistory(f);
      rowDeletes(f)[1].click();
      f.detectChanges();
      expect(confirm).toHaveBeenCalledWith('この会話を削除しますか？');
      expect(api.deleteProjectAIConversation).toHaveBeenCalledWith(1, 4);
      expect(c.conversationId()).toBe(5);
      expect(c.messages()).toEqual([m1, m2]);
      expect(rowTitles(f)).toEqual(['要約して']);
    });

    it('keeps the conversation when the confirm is cancelled', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(false);
      const { f, c, api } = setup({}, { layout: 'page' });
      openHistory(f);
      rowDeletes(f)[0].click();
      expect(api.deleteProjectAIConversation).not.toHaveBeenCalled();
      expect(c.messages()).toEqual([m1, m2]);
    });

    it('keeps the conversation and shows the error when delete fails (L-001)', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const deleteProjectAIConversation = vi.fn(() => httpError(500, '消せません'));
      const { f, c } = setup({ deleteProjectAIConversation }, { layout: 'page' });
      openHistory(f);
      rowDeletes(f)[0].click();
      expect(c.conversationId()).toBe(5);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.conversations()).toEqual([c5, c4]);
      expect(c.error()).toBe('消せません');
      expect(c.deleting()).toBe(false);
    });

    it('treats 404 as deleted: it was already gone elsewhere', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const deleteProjectAIConversation = vi.fn(() => httpError(404, '会話が見つかりません。'));
      const { f, c } = setup({ deleteProjectAIConversation }, { layout: 'page' });
      openHistory(f);
      rowDeletes(f)[0].click();
      expect(c.conversationId()).toBeNull();
      expect(c.messages()).toEqual([]);
      expect(c.conversations()).toEqual([c4]);
      expect(c.error()).toBe('');
      expect(c.deleting()).toBe(false);
    });

    it('ignores a second click of a double-click on the row button (L-408)', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { f, api } = setup({}, { layout: 'page' });
      openHistory(f);
      rowDeletes(f)[0].dispatchEvent(
        new MouseEvent('click', { bubbles: true, cancelable: true, detail: 2 }),
      );
      expect(confirm).not.toHaveBeenCalled();
      expect(api.deleteProjectAIConversation).not.toHaveBeenCalled();
    });

    it('deletes from the history list in the dock after opening history (AC1)', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { f, c, api } = setup({}, { layout: 'dock' });
      c.toggleHistory();
      f.detectChanges();
      rowDeletes(f)[0].click();
      f.detectChanges();
      expect(confirm).toHaveBeenCalled();
      expect(api.deleteProjectAIConversation).toHaveBeenCalledWith(1, 5);
      expect(c.conversations()).toEqual([c4]);
      expect(c.conversationId()).toBeNull();
    });

    it('discards images attached before checking Todo when the shown conversation is deleted (#373)', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { f, c } = setup({}, { layout: 'page' });
      c.pendingImages.set([
        { id: 42, contentType: 'image/png', contentUrl: '/42', previewUrl: '/42' },
      ]);
      f.detectChanges();
      todoToggle(f).click();
      f.detectChanges();
      expect(c.todoMode()).toBe(true);
      openHistory(f);
      rowDeletes(f)[0].click();
      f.detectChanges();
      expect(c.conversationId()).toBeNull();
      expect(c.todoMode()).toBe(false);
      expect(c.pendingImages()).toEqual([]);
    });

    it('reloads the list instead of patching it when the list was not read yet', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const first = new Subject<ProjectAIConversation[]>();
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(first)
        .mockReturnValueOnce(of([c4]));
      const { c } = setup({ listProjectAIConversations }, { layout: 'page' });
      c.deleteConversation(5);
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
      first.next([c5, c4]);
      expect(c.conversations()).toEqual([c4]);
      expect(c.listState()).toBe('ready');
    });
  });

  describe('locked while busy', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('disables switch, new and delete while sending, and enables them after', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c, api } = setup(
        { postProjectAIChat: vi.fn(() => pending) },
        { layout: 'page' },
      );
      openHistory(f);
      expect(actionsDisabled(f)).toBe(false);
      c.draft.set('hi');
      c.send();
      f.detectChanges();
      expect(rows(f)).toHaveLength(2);
      expect(actionsDisabled(f)).toBe(true);
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      c.selectConversation(4);
      c.startNew();
      c.deleteConversation(4);
      expect(api.getProjectAIConversation).not.toHaveBeenCalled();
      expect(api.deleteProjectAIConversation).not.toHaveBeenCalled();
      expect(c.conversationId()).toBe(5);
      pending.next(posted);
      f.detectChanges();
      expect(button(f, '.ai-chat-new').disabled).toBe(false);
      expect(rowDeletes(f).every((b) => !b.disabled)).toBe(true);
      expect(rows(f).every((row) => !row.disabled)).toBe(true);
    });

    it('disables them while the first load is in flight', () => {
      const pending = new Subject<ProjectAIChatView>();
      const { f, c, api } = setup(
        { getLatestProjectAIChat: vi.fn(() => pending) },
        { layout: 'page' },
      );
      openHistory(f);
      expect(rows(f)).toHaveLength(2);
      expect(actionsDisabled(f)).toBe(true);
      c.selectConversation(4);
      c.startNew();
      expect(api.getProjectAIConversation).not.toHaveBeenCalled();
      expect(c.loading()).toBe(true);
      pending.next(latest);
      f.detectChanges();
      expect(actionsDisabled(f)).toBe(false);
    });

    it('disables them after the first load failed, until the retry settles the conversation', () => {
      const getLatestProjectAIChat = vi
        .fn()
        .mockReturnValueOnce(httpError(500, '失敗'))
        .mockReturnValueOnce(of(latest));
      const { f, c } = setup({ getLatestProjectAIChat }, { layout: 'page' });
      openHistory(f);
      expect(actionsDisabled(f)).toBe(true);
      c.reload();
      f.detectChanges();
      expect(actionsDisabled(f)).toBe(false);
    });

    it('disables them while a conversation is being switched', () => {
      const pending = new Subject<ProjectAIConversationView>();
      const { f, c, api } = setup(
        { getProjectAIConversation: vi.fn(() => pending) },
        { layout: 'page' },
      );
      openHistory(f);
      rows(f)[1].click();
      f.detectChanges();
      expect(actionsDisabled(f)).toBe(true);
      c.selectConversation(5);
      c.startNew();
      expect(api.getProjectAIConversation).toHaveBeenCalledTimes(1);
      pending.next(older);
      f.detectChanges();
      expect(c.conversationId()).toBe(4);
      expect(actionsDisabled(f)).toBe(false);
    });

    it('disables them, and the input, while a conversation is being deleted', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const pending = new Subject<void>();
      const { f, c, api } = setup(
        { deleteProjectAIConversation: vi.fn(() => pending) },
        { layout: 'page' },
      );
      openHistory(f);
      rowDeletes(f)[1].click();
      f.detectChanges();
      expect(c.deleting()).toBe(true);
      expect(actionsDisabled(f)).toBe(true);
      expect(input(f)!.disabled).toBe(true);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
      pending.next();
      f.detectChanges();
      expect(actionsDisabled(f)).toBe(false);
      expect(input(f)!.disabled).toBe(false);
    });

    it('keeps the history toggle usable while sending', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => pending) }, { layout: 'dock' });
      c.draft.set('hi');
      c.send();
      f.detectChanges();
      expect(button(f, '.ai-chat-history-toggle').disabled).toBe(false);
    });
  });

  describe('cross-project search', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('defaults off when localStorage throws (L-056)', () => {
      vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
        throw new Error('quota');
      });
      const { c, f } = setup();
      expect(c.crossProjectSearch()).toBe(false);
      expect(f.nativeElement.querySelector('.ai-chat-cross-project')).toBeTruthy();
    });

    it('stacks the cross-project checkbox above the todo checkbox (#371)', () => {
      const { f } = setup();
      const boxes = f.nativeElement.querySelectorAll('.ai-chat-options input[type="checkbox"]');
      expect([...boxes].map((box) => (box as HTMLInputElement).name)).toEqual([
        'crossProjectSearch',
        'createTodo',
      ]);
    });

    it('unticks the cross-project box when the todo box is ticked (#442)', async () => {
      localStorage.setItem(CROSS_PROJECT_SEARCH_KEY, '1');
      const { f, c, api } = setup();
      const cross = f.nativeElement.querySelector(
        'input[name="crossProjectSearch"]',
      ) as HTMLInputElement;
      const settle = async () => {
        f.detectChanges();
        await f.whenStable();
      };
      await settle();
      expect(cross.checked).toBe(true);

      todoToggle(f).click();
      await settle();
      expect([cross.checked, cross.disabled]).toEqual([false, true]);
      expect(c.crossProjectSearch()).toBe(false);
      expect(localStorage.getItem(CROSS_PROJECT_SEARCH_KEY)).toBe('0');

      todoToggle(f).click();
      await settle();
      expect([cross.checked, cross.disabled]).toEqual([false, false]);
      c.draft.set('戻して送る');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, '戻して送る', 5, 3, undefined, false);
    });

    it('restores the checkbox from localStorage and posts the flag', () => {
      localStorage.setItem(CROSS_PROJECT_SEARCH_KEY, '1');
      const { f, c, api } = setup();
      expect(c.crossProjectSearch()).toBe(true);
      const box = f.nativeElement.querySelector(
        '.ai-chat-cross-project input[type="checkbox"]',
      ) as HTMLInputElement;
      expect(box).toBeTruthy();
      expect(box.disabled).toBe(false);
      c.draft.set('横断して');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(
        1,
        '横断して',
        5,
        3,
        undefined,
        true,
      );
      c.setCrossProjectSearch(false);
      expect(localStorage.getItem(CROSS_PROJECT_SEARCH_KEY)).toBe('0');
      expect(box.disabled).toBe(false);
    });

    it('stays enabled while sending', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => pending) });
      c.draft.set('hi');
      c.send();
      f.detectChanges();
      const box = f.nativeElement.querySelector(
        '.ai-chat-cross-project input[type="checkbox"]',
      ) as HTMLInputElement;
      expect(box.disabled).toBe(false);
      pending.next(posted);
    });
  });

  describe('send', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('clears draft before the response arrives (#245)', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => pending) });
      c.draft.set('hi');
      c.send();
      expect(c.draft()).toBe('');
      expect(c.sending()).toBe(true);
      expect(input(f)!.disabled).toBe(false);
      pending.next(posted);
      f.detectChanges();
      expect(c.sending()).toBe(false);
    });

    it('queues a second send until the first stream finishes (#245)', () => {
      const first = new Subject<ProjectAIChatPostResponse>();
      const second = new Subject<ProjectAIChatPostResponse>();
      const postProjectAIChat = vi
        .fn()
        .mockReturnValueOnce(first)
        .mockReturnValueOnce(second);
      const { f, c } = setup({ postProjectAIChat });
      c.draft.set('one');
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledTimes(1);
      c.draft.set('two');
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledTimes(1);
      expect(c.draft()).toBe('');
      expect(c.queuedCount()).toBe(1);
      f.detectChanges();
      expect(f.nativeElement.querySelector('.ai-chat-queued')?.textContent?.trim()).toBe(
        '待機中 1 件',
      );
      first.next(posted);
      expect(postProjectAIChat).toHaveBeenCalledTimes(2);
      expect(postProjectAIChat).toHaveBeenLastCalledWith(1, 'two', 5, 3, undefined, false);
      second.next(posted);
      expect(c.sending()).toBe(false);
      expect(c.queuedCount()).toBe(0);
      f.detectChanges();
      expect(f.nativeElement.querySelector('.ai-chat-queued')).toBeNull();
    });

    it('drops queued sends when the project scope resets (#245)', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const postProjectAIChat = vi.fn(() => pending);
      const { f, c } = setup({ postProjectAIChat });
      c.draft.set('one');
      c.send();
      c.draft.set('two');
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledTimes(1);
      expect(c.queuedCount()).toBe(1);
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(c.queuedCount()).toBe(0);
      expect(f.nativeElement.querySelector('.ai-chat-queued')).toBeNull();
      pending.next(posted);
      expect(postProjectAIChat).toHaveBeenCalledTimes(1);
      expect(c.sending()).toBe(false);
    });

    it('binds a queued follow-up to the conversation created by the first send (#245)', () => {
      const first = new Subject<ProjectAIChatPostResponse>();
      const second = new Subject<ProjectAIChatPostResponse>();
      const postProjectAIChat = vi
        .fn()
        .mockReturnValueOnce(first)
        .mockReturnValueOnce(second);
      const { c } = setup(
        { getLatestProjectAIChat: vi.fn(() => of(noChat)), postProjectAIChat },
      );
      expect(c.conversationId()).toBeNull();
      c.draft.set('one');
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledWith(1, 'one', 'new', 3, undefined, false);
      c.draft.set('two');
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledTimes(1);
      first.next(postedNew);
      expect(postProjectAIChat).toHaveBeenCalledTimes(2);
      expect(postProjectAIChat).toHaveBeenLastCalledWith(1, 'two', 9, 3, undefined, false);
      second.next(postedNew);
      expect(c.sending()).toBe(false);
    });

    it('does not send while imageBusy (#245)', () => {
      const { c, api } = setup();
      c.imageBusy.set(true);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
      expect(c.draft()).toBe('hi');
    });

    it('continues the shown conversation without focusItemNumber when no item is open', () => {
      const { c, api } = setup({}, { focusItem: null });
      c.draft.set('期限が近いものは');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, '期限が近いものは', 5, undefined, undefined, false);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.draft()).toBe('');
      expect(c.sending()).toBe(false);
      expect(c.error()).toBe('');
    });

    it('sends the open item number from item detail', () => {
      const { c, api } = setup();
      c.draft.set('要約して');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, '要約して', 5, 3, undefined, false);
    });

    it('sends the open item number even when the item is read-only', () => {
      const { c, api } = setup({}, { focusItem: { ...focus, canEdit: false } });
      c.draft.set('要約して');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, '要約して', 5, 3, undefined, false);
    });

    it('moves the conversation it sent to to the top of the list', () => {
      const updated = { ...c4, updatedAt: '2026-11-26T00:00:00Z' };
      const postProjectAIChat = vi.fn(() =>
        of({ conversation: updated, assistant: m3, messages: [m3] }),
      );
      const { c, api } = setup({ postProjectAIChat });
      c.selectConversation(4);
      c.draft.set('続き');
      c.send();
      expect(c.conversations()).toEqual([updated, c5]);
      // 送った会話に保存されたので、手元で先頭に置く（一覧は読み直さない）
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
    });

    it('reads the list again when the answer was stored in another conversation than the one sent to', () => {
      // モデルを待つ間に、送った先の会話（c5）が消された。回答は新しい会話（c9）に保存される
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValue(of([c9, c4]));
      const postProjectAIChat = vi.fn(() => of(postedNew));
      const { c, shown } = setup({ listProjectAIConversations, postProjectAIChat });
      c.draft.set('続き');
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledWith(1, '続き', 5, 3, undefined, false);
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
      expect(c.conversations()).toEqual([c9, c4]);
      expect(c.conversationId()).toBe(9);
      expect(c.messages()).toEqual([m9]);
      expect(shown).toEqual([5, 9]);
    });

    it('shows the searching status while waiting for the answer', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => pending) });
      c.draft.set('hi');
      c.send();
      f.detectChanges();
      expect(f.nativeElement.querySelector('.ai-chat-sending')?.textContent).toBe('調べています…');
      pending.next(posted);
      f.detectChanges();
      expect(f.nativeElement.querySelector('.ai-chat-sending')).toBeNull();
    });

    it('reports sending through sendingChange', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { c, sendingEvents } = setup({ postProjectAIChat: vi.fn(() => pending) });
      expect(sendingEvents).toEqual([]);
      c.draft.set('hi');
      c.send();
      expect(sendingEvents).toEqual([true]);
      pending.next(posted);
      expect(sendingEvents).toEqual([true, false]);
    });

    it('reports the end of sending when the send fails', () => {
      const { c, sendingEvents } = setup({ postProjectAIChat: vi.fn(() => httpError(500, '失敗')) });
      c.draft.set('hi');
      c.send();
      expect(sendingEvents).toEqual([true, false]);
    });

    it('does not send twice while waiting', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const postProjectAIChat = vi.fn(() => pending);
      const { c } = setup({ postProjectAIChat });
      c.draft.set('hi');
      c.send();
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledTimes(1);
    });

    it('rejects empty and overlong messages before POST', () => {
      const { c, api } = setup();
      c.draft.set('   ');
      c.send();
      expect(c.error()).toBe('メッセージを入力してください。');
      c.draft.set('あ'.repeat(4001));
      c.send();
      expect(c.error()).toContain('4000');
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
    });

    it('sends imageIds and allows empty body with pending images', () => {
      const { f, c, api } = setup();
      c.pendingImages.set([
        {
          id: 42,
          contentType: 'image/png',
          contentUrl: '/api/projects/1/ai-chat-images/42/content',
          previewUrl: 'blob:pending',
        },
      ]);
      c.draft.set('');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, '', 5, 3, undefined, false, [42]);
      expect(c.pendingImages()).toEqual([]);
      expect(f.nativeElement.querySelectorAll('.ai-chat-msg-thumb').length).toBeGreaterThanOrEqual(0);
    });

    it('shows history thumbs from message.images', () => {
      const withImg: ProjectAIMessage = {
        ...m1,
        images: [
          {
            id: 7,
            contentType: 'image/png',
            contentUrl: '/api/projects/1/ai-chat-images/7/content',
          },
        ],
      };
      const { f } = setup({
        getLatestProjectAIChat: vi.fn(() => of({ conversation: c5, messages: [withImg, m2] })),
      });
      const thumbs = Array.from(
        f.nativeElement.querySelectorAll('.ai-chat-msg-thumb'),
      ) as HTMLImageElement[];
      expect(thumbs).toHaveLength(1);
      expect(thumbs[0].src).toContain('/api/projects/1/ai-chat-images/7/content');
      // A long history must not fetch every image at once, nor decode them on the main thread.
      expect(thumbs[0].getAttribute('loading')).toBe('lazy');
      expect(thumbs[0].getAttribute('decoding')).toBe('async');
    });

    it('clears draft on accept and shows server message on 503 (L-001)', () => {
      const postProjectAIChat = vi.fn(() => httpError(503, 'AIが設定されていません。'));
      const { c } = setup({ postProjectAIChat });
      c.draft.set('hi');
      c.send();
      expect(c.draft()).toBe('');
      expect(c.sending()).toBe(false);
      expect(c.error()).toBe('AIが設定されていません。');
      expect(c.conversationId()).toBe(5);
    });

    it('clears draft on accept and shows server message on 429', () => {
      const postProjectAIChat = vi.fn(() =>
        throwError(() => ({
          status: 429,
          error: { message: 'AI利用上限に達しています。', code: 'ai_credit_limit' },
        })),
      );
      const { c } = setup({ postProjectAIChat });
      c.draft.set('hi');
      c.send();
      expect(c.draft()).toBe('');
      expect(c.error()).toBe('AI利用上限に達しています。');
    });

    it('switches to a new conversation and clears the draft when the shown conversation is gone (404)', () => {
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValueOnce(of([c4]))
        .mockReturnValueOnce(of([c9, c4]));
      const postProjectAIChat = vi
        .fn()
        .mockReturnValueOnce(httpError(404, '会話が見つかりません。'))
        .mockReturnValueOnce(of(postedNew));
      const { c, shown } = setup({ listProjectAIConversations, postProjectAIChat });
      c.draft.set('続き');
      c.send();
      expect(postProjectAIChat).toHaveBeenCalledWith(1, '続き', 5, 3, undefined, false);
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
      expect(c.conversations()).toEqual([c4]);
      expect(c.conversationId()).toBeNull();
      expect(c.messages()).toEqual([]);
      expect(c.draft()).toBe('');
      expect(c.sending()).toBe(false);
      expect(c.error()).toBe('この会話は見つかりませんでした。新しい会話として送り直せます。');
      expect(shown).toEqual([5, 'new']);
      // 新しい下書きで送り直すと、新しい会話になる
      c.draft.set('続き');
      c.send();
      expect(postProjectAIChat).toHaveBeenLastCalledWith(1, '続き', 'new', 3, undefined, false);
      expect(c.conversationId()).toBe(9);
      expect(c.draft()).toBe('');
      expect(c.conversations()).toEqual([c9, c4]);
    });

    it('shows the server message when a new conversation gets 404 (the project is gone)', () => {
      const postProjectAIChat = vi.fn(() => httpError(404, 'プロジェクトが見つかりません。'));
      const { c, api } = setup({ getLatestProjectAIChat: vi.fn(() => of(noChat)), postProjectAIChat });
      c.draft.set('hi');
      c.send();
      expect(c.error()).toBe('プロジェクトが見つかりません。');
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
    });

    it('drops the answer, but ends sending, when another conversation is shown by then', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { c } = setup({ postProjectAIChat: vi.fn(() => pending) });
      c.draft.set('hi');
      c.send();
      expect(c.draft()).toBe('');
      // 押せなくしてあるので画面からは起きない。応答を反映する条件そのものを確かめる
      c.conversationId.set(4);
      c.messages.set([m3]);
      pending.next(posted);
      expect(c.messages()).toEqual([m3]);
      expect(c.conversationId()).toBe(4);
      expect(c.draft()).toBe('');
      expect(c.sending()).toBe(false);
    });

    it('tells the session when the project refuses the message', () => {
      const refused = { status: 404, error: { message: '見つかりません。' } };
      const { c, recheckIfRefused } = setup({
        postProjectAIChat: vi.fn(() => throwError(() => refused)),
      });
      c.draft.set('hi');
      c.send();
      expect(recheckIfRefused.mock.calls).toEqual([[1, 404]]);
    });

    it('drops the error, but ends sending, when another conversation is shown by then', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { c } = setup({ postProjectAIChat: vi.fn(() => pending) });
      c.draft.set('hi');
      c.send();
      c.conversationId.set(4);
      pending.error({ status: 404, error: { message: '会話が見つかりません。' } });
      expect(c.conversationId()).toBe(4);
      expect(c.error()).toBe('');
      expect(c.sending()).toBe(false);
    });

    it('does not let a list response started before the send overwrite the list', () => {
      const first = new Subject<ProjectAIConversation[]>();
      const second = new Subject<ProjectAIConversation[]>();
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(first)
        .mockReturnValueOnce(second);
      const { c } = setup({
        getLatestProjectAIChat: vi.fn(() => of(noChat)),
        listProjectAIConversations,
        postProjectAIChat: vi.fn(() => of(postedNew)),
      });
      c.draft.set('新しい話題');
      c.send();
      // 一覧をまだ読めていないので、送信の後の一覧を読み直す
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
      first.next([c5, c4]);
      expect(c.conversations()).toEqual([]);
      expect(c.listState()).toBe('loading');
      second.next([c9, c5, c4]);
      expect(c.conversations()).toEqual([c9, c5, c4]);
      expect(c.listState()).toBe('ready');
    });

    it('ignores Enter while IME is composing', () => {
      const { c, api } = setup();
      c.draft.set('途中');
      c.onComposeKeydown({
        key: 'Enter',
        shiftKey: false,
        isComposing: true,
        keyCode: 229,
        preventDefault: () => undefined,
      } as KeyboardEvent);
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
    });

    it('styles the send button as primary with ai-chat-send', () => {
      const { f } = setup();
      f.detectChanges();
      const send = f.nativeElement.querySelector(
        'form.ai-chat-compose button[type="submit"]',
      ) as HTMLButtonElement | null;
      expect(send).toBeTruthy();
      expect(send!.classList.contains('primary')).toBe(true);
      expect(send!.classList.contains('ai-chat-send')).toBe(true);
      expect(send!.textContent).toContain('送信');
      expect(send!.querySelector('.ai-chat-send-icon')?.getAttribute('aria-hidden')).toBe(
        'true',
      );
    });
  });

  describe('edit last user message', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('shows edit only on the last user message when compose is active', () => {
      const { f } = setup();
      f.detectChanges();
      const edits = f.nativeElement.querySelectorAll(
        '.ai-chat-msg[data-role="user"] button',
      ) as NodeListOf<HTMLButtonElement>;
      expect([...edits].some((b) => b.textContent?.includes('編集'))).toBe(true);
      expect(
        [...edits].filter((b) => b.textContent?.includes('編集')).length,
      ).toBe(1);
    });

    it('loads the message into draft and can cancel', () => {
      const { f, c } = setup();
      f.detectChanges();
      c.startEdit(m1);
      expect(c.draft()).toBe(m1.body);
      expect(c.editingFromMessageId()).toBe(m1.id);
      c.cancelEdit();
      expect(c.draft()).toBe('');
      expect(c.editingFromMessageId()).toBeNull();
    });

    it('resends with replaceFromMessageId and conversation id', () => {
      const { c, api } = setup();
      c.startEdit(m1);
      c.draft.set('直した');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalledWith(1, '直した', 5, 3, m1.id, false);
    });

    it('replaces messages and clears editing when resend succeeds', () => {
      const replaced: ProjectAIChatPostResponse = {
        conversation: c5,
        assistant: { ...m2, id: 20, body: '新しい答え' },
        messages: [
          { ...m1, id: 19, body: '直した' },
          { ...m2, id: 20, body: '新しい答え' },
        ],
      };
      const { c } = setup({ postProjectAIChat: vi.fn(() => of(replaced)) });
      c.startEdit(m1);
      c.draft.set('直した');
      c.send();
      expect(c.editingFromMessageId()).toBeNull();
      expect(c.draft()).toBe('');
      expect(c.messages()).toEqual(replaced.messages);
    });

    it('clears editing and draft on accept when resend fails', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { c } = setup({ postProjectAIChat: vi.fn(() => pending) });
      c.startEdit(m1);
      c.draft.set('直した');
      c.send();
      expect(c.editingFromMessageId()).toBeNull();
      expect(c.draft()).toBe('');
      pending.error({ status: 500, error: { message: '失敗' } });
      expect(c.editingFromMessageId()).toBeNull();
      expect(c.draft()).toBe('');
      expect(c.messages()).toEqual(latest.messages);
    });

    it('clears editing when the shown conversation is deleted', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { c } = setup({}, { layout: 'page' });
      c.startEdit(m1);
      c.deleteConversation(5);
      expect(c.editingFromMessageId()).toBeNull();
      expect(c.conversationId()).toBeNull();
    });

    it('clears editing when projectId changes', () => {
      const { f, c } = setup();
      c.startEdit(m1);
      expect(c.editingFromMessageId()).toBe(m1.id);
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(c.editingFromMessageId()).toBeNull();
    });

    it('clears editing and draft when the shown conversation is gone on send (404)', () => {
      const postProjectAIChat = vi.fn(() => httpError(404, '会話が見つかりません。'));
      const { c } = setup({ postProjectAIChat });
      c.startEdit(m1);
      c.draft.set('直した');
      c.send();
      expect(c.editingFromMessageId()).toBeNull();
      expect(c.draft()).toBe('');
      expect(c.conversationId()).toBeNull();
    });

    it('does not force-scroll when starting edit', () => {
      const { f, c } = setup();
      f.detectChanges();
      TestBed.inject(ApplicationRef).tick();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      let scrollTop = 0;
      Object.defineProperty(list, 'scrollHeight', { configurable: true, get: () => 400 });
      Object.defineProperty(list, 'clientHeight', { configurable: true, get: () => 100 });
      Object.defineProperty(list, 'scrollTop', {
        configurable: true,
        get: () => scrollTop,
        set: (v: number) => {
          scrollTop = v;
        },
      });
      list.dispatchEvent(new Event('scroll'));
      c.startEdit(m1);
      f.detectChanges();
      TestBed.inject(ApplicationRef).tick();
      expect(scrollTop).toBe(0);
    });
  });

  describe('chat images (#258)', () => {
    const origUrl = { create: URL.createObjectURL, revoke: URL.revokeObjectURL };
    const png = () => new File(['x'], 'a.png', { type: 'image/png' });
    const thumbs = (f: Fixture) => f.nativeElement.querySelectorAll('.ai-chat-pending-thumb');
    /** 本物の DataTransfer のうち、コンポーネントが読む部分だけの偽物（`dropEffect` は代入を受ける）。 */
    type FakeTransfer = { types: string[]; files: unknown[]; items: unknown[]; dropEffect?: string };
    const fileDrag = (files: File[]): FakeTransfer => ({ types: ['Files'], files, items: [] });
    const textDrag = (): FakeTransfer => ({ types: ['text/plain'], files: [], items: [] });
    /** jsdom に DragEvent は無いので、dataTransfer を付けた素の Event を使う。 */
    function drag(
      type: 'dragover' | 'drop',
      target: Element,
      dataTransfer: FakeTransfer,
    ) {
      const ev = new Event(type, { bubbles: true, cancelable: true });
      Object.defineProperty(ev, 'dataTransfer', { value: dataTransfer });
      target.dispatchEvent(ev);
      return ev;
    }
    const root = (f: Fixture) => f.nativeElement.querySelector('section.ai-chat')!;
    const attachSpy = (c: ProjectAiChat) =>
      vi
        .spyOn(c as unknown as { attachImages: (files: File[]) => Promise<void> }, 'attachImages')
        .mockResolvedValue(undefined);
    const errorText = (f: Fixture) =>
      f.nativeElement.querySelector('.ai-chat-error')?.textContent?.trim() ?? '';

    beforeEach(() => {
      useLatestReopen();
      URL.createObjectURL = vi.fn(() => 'blob:test');
      URL.revokeObjectURL = vi.fn();
    });

    afterEach(() => {
      // 破棄時の clearPendingImages が revokeObjectURL を呼ぶので、先に破棄してから元へ戻す。
      TestBed.resetTestingModule();
      if (origUrl.create) URL.createObjectURL = origUrl.create;
      else delete (URL as { createObjectURL?: unknown }).createObjectURL;
      if (origUrl.revoke) URL.revokeObjectURL = origUrl.revoke;
      else delete (URL as { revokeObjectURL?: unknown }).revokeObjectURL;
    });

    it('adds a dropped image as a pending preview and prevents the default', async () => {
      const { f, api } = setup();
      f.detectChanges();
      const ev = drag('drop', root(f), fileDrag([png()]));
      expect(ev.defaultPrevented).toBe(true);
      await vi.waitFor(() => {
        f.detectChanges();
        expect(thumbs(f)).toHaveLength(1);
      });
      expect(api.uploadProjectAIChatImage).toHaveBeenCalledTimes(1);
    });

    it('adds a dropped video (empty type, .mp4) as a muted video preview and uploads it with the MIME', async () => {
      const { f, api } = setup();
      f.detectChanges();
      const mp4 = new File(['x'], 'clip.mp4', { type: '' });
      drag('drop', root(f), fileDrag([mp4]));
      await vi.waitFor(() => {
        f.detectChanges();
        expect(f.nativeElement.querySelectorAll('video.ai-chat-pending-thumb')).toHaveLength(1);
      });
      const sent = api.uploadProjectAIChatImage.mock.calls[0][1] as File;
      expect(sent.type).toBe('video/mp4');
      const video = f.nativeElement.querySelector('video.ai-chat-pending-thumb') as HTMLVideoElement;
      expect(video.muted).toBe(true);
      expect(video.getAttribute('preload')).toBe('metadata');
      expect(f.nativeElement.querySelector('img.ai-chat-pending-thumb')).toBeNull();
    });

    it('offers videos in the file picker accept and keeps PDF out', () => {
      const { f } = setup();
      f.detectChanges();
      const input = f.nativeElement.querySelector('label.ai-chat-attach input[type="file"]') as HTMLInputElement;
      const accept = input.getAttribute('accept') ?? '';
      expect(accept).toContain('video/mp4');
      expect(accept).toContain('video/webm');
      expect(accept).toContain('video/quicktime');
      expect(accept).not.toContain('pdf');
    });

    it('shows a video thumbnail in a sent message history and counts it toward the 4-per-turn slots', () => {
      const { f, c } = setup();
      f.detectChanges();
      c.messages.set([
        {
          ...m1,
          images: [
            { id: 5, contentType: 'video/mp4', contentUrl: '/api/x/5' },
            { id: 6, contentType: 'image/png', contentUrl: '/api/x/6' },
          ],
        },
      ]);
      f.detectChanges();
      const li = f.nativeElement.querySelector('.ai-chat-msg-images') as HTMLElement;
      expect(li.querySelectorAll('video.ai-chat-msg-thumb')).toHaveLength(1);
      expect(li.querySelectorAll('img.ai-chat-msg-thumb')).toHaveLength(1);
    });

    it('wraps a video thumbnail in a labelled button that toggles playback on click', () => {
      const { f, c } = setup();
      f.detectChanges();
      c.messages.set([
        { ...m1, images: [{ id: 5, contentType: 'video/mp4', contentUrl: '/api/x/5' }] },
      ]);
      f.detectChanges();
      const btn = f.nativeElement.querySelector(
        '.ai-chat-msg-images button.ai-chat-thumb-button',
      ) as HTMLButtonElement;
      expect(btn).not.toBeNull();
      expect(btn.type).toBe('button');
      expect(btn.getAttribute('aria-label')).toContain('動画を再生: ');
      expect(btn.getAttribute('aria-label')).toContain('添付動画');
      const video = btn.querySelector('video') as HTMLVideoElement;
      const play = vi.spyOn(video, 'play').mockResolvedValue(undefined);
      const spy = vi.spyOn(c, 'toggleThumbVideo');
      btn.click();
      expect(spy).toHaveBeenCalledTimes(1);
      expect(play).toHaveBeenCalledTimes(1);
    });

    it('accepts a file dragover by preventing the default', () => {
      const { f } = setup();
      f.detectChanges();
      expect(drag('dragover', root(f), fileDrag([png()])).defaultPrevented).toBe(true);
    });

    it('shows a no-drop cursor on dragover only while adding is locked', () => {
      const { f, c } = setup();
      f.detectChanges();
      const open = fileDrag([png()]);
      drag('dragover', root(f), open);
      expect(open.dropEffect).toBeUndefined();
      for (const enter of [
        () => c.sending.set(true),
        () => {
          c.sending.set(false);
          c.startEdit(m1);
        },
        () => {
          c.cancelEdit();
          c.creditsLoading.set(true);
        },
      ]) {
        enter();
        f.detectChanges();
        expect(c.imageAttachLocked()).toBe(true);
        const locked = fileDrag([png()]);
        expect(drag('dragover', root(f), locked).defaultPrevented).toBe(true);
        expect(locked.dropEffect).toBe('none');
      }
    });

    it('reads dropped files from items when files is empty', async () => {
      const { f, api } = setup();
      f.detectChanges();
      const item = { kind: 'file', getAsFile: () => png() };
      drag('drop', root(f), { types: ['Files'], files: [], items: [item] });
      await vi.waitFor(() => {
        f.detectChanges();
        expect(thumbs(f)).toHaveLength(1);
      });
      expect(api.uploadProjectAIChatImage).toHaveBeenCalledTimes(1);
    });

    it('rejects a dropped non-image with the type hint and does not upload', async () => {
      const { f, api } = setup();
      f.detectChanges();
      drag('drop', root(f), fileDrag([new File(['x'], 'a.pdf', { type: 'application/pdf' })]));
      await vi.waitFor(() => {
        f.detectChanges();
        expect(errorText(f)).toBe(AI_CHAT_IMAGE_HINT);
      });
      expect(api.uploadProjectAIChatImage).not.toHaveBeenCalled();
      expect(URL.createObjectURL).not.toHaveBeenCalled();
    });

    it('releases the sent image preview when the reply fails', async () => {
      const reply = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => reply) });
      f.detectChanges();
      c.pendingImages.set([
        { id: 7, contentType: 'image/png', contentUrl: '/api/x/7', previewUrl: 'blob:p7' },
      ]);
      c.draft.set('見て');
      c.send();
      f.detectChanges();
      expect(URL.revokeObjectURL).not.toHaveBeenCalledWith('blob:p7');
      reply.error({ status: 500 });
      await vi.waitFor(() => expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:p7'));
    });

    it('releases pending previews that are not sent with the message (edit resend)', () => {
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => new Subject<ProjectAIChatPostResponse>()) });
      f.detectChanges();
      c.startEdit(m1);
      expect(c.editing()).toBe(true);
      // 編集を開いたあとにアップロードが終わった画像（編集再送では送られない）
      c.pendingImages.set([
        { id: 8, contentType: 'image/png', contentUrl: '/api/x/8', previewUrl: 'blob:p8' },
      ]);
      c.draft.set('直して');
      c.send();
      expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:p8');
    });

    it('releases the preview of a queued send that is dropped when the chat is destroyed', () => {
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => new Subject<ProjectAIChatPostResponse>()) });
      f.detectChanges();
      c.draft.set('一つ目');
      c.send();
      c.pendingImages.set([
        { id: 9, contentType: 'image/png', contentUrl: '/api/x/9', previewUrl: 'blob:p9' },
      ]);
      c.draft.set('二つ目');
      c.send();
      expect(c.queuedCount()).toBe(1);
      expect(URL.revokeObjectURL).not.toHaveBeenCalledWith('blob:p9');
      f.destroy();
      expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:p9');
    });

    it('does not revoke anything when a message is sent without images', () => {
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => new Subject<ProjectAIChatPostResponse>()) });
      f.detectChanges();
      c.draft.set('画像なし');
      c.send();
      expect(URL.revokeObjectURL).not.toHaveBeenCalled();
    });

    it('releases the sent image preview when the chat is destroyed mid-stream', () => {
      const reply = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => reply) });
      f.detectChanges();
      c.pendingImages.set([
        { id: 7, contentType: 'image/png', contentUrl: '/api/x/7', previewUrl: 'blob:p7' },
      ]);
      c.draft.set('見て');
      c.send();
      f.detectChanges();
      expect(URL.revokeObjectURL).not.toHaveBeenCalledWith('blob:p7');
      f.destroy();
      expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:p7');
    });

    it('keeps the sent image thumbnail alive until the reply is saved, then releases it', async () => {
      const reply = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => reply) });
      f.detectChanges();
      c.pendingImages.set([
        { id: 7, contentType: 'image/png', contentUrl: '/api/x/7', previewUrl: 'blob:p7' },
      ]);
      c.draft.set('見て');
      c.send();
      f.detectChanges();
      const sentThumb = () =>
        Array.from(
          (f.nativeElement as HTMLElement).querySelectorAll<HTMLImageElement>('.ai-chat-msg[data-role="user"] .ai-chat-msg-thumb'),
        ).filter((img) => img.getAttribute('src') === 'blob:p7');
      expect(sentThumb()).toHaveLength(1);
      expect(URL.revokeObjectURL).not.toHaveBeenCalledWith('blob:p7');
      reply.next(posted);
      reply.complete();
      await vi.waitFor(() => {
        f.detectChanges();
        expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:p7');
      });
      expect(sentThumb()).toHaveLength(0);
    });

    it('leaves text drags alone', () => {
      const { f, c, api } = setup();
      f.detectChanges();
      const spy = attachSpy(c);
      expect(drag('dragover', root(f), textDrag()).defaultPrevented).toBe(false);
      expect(drag('drop', root(f), textDrag()).defaultPrevented).toBe(false);
      expect(spy).not.toHaveBeenCalled();
      expect(api.uploadProjectAIChatImage).not.toHaveBeenCalled();
    });

    it.each([
      ['editing', (c: ProjectAiChat) => c.startEdit(m1), (c: ProjectAiChat) => c.editing()],
      ['sending', (c: ProjectAiChat) => c.sending.set(true), (c: ProjectAiChat) => c.sending()],
      ['compose inactive', (c: ProjectAiChat) => c.creditsLoading.set(true), (c: ProjectAiChat) => c.composeInactive()],
    ])('ignores a dropped image silently while %s, but still prevents the default', (_n, enter, isOn) => {
      const { f, c, api } = setup();
      f.detectChanges();
      enter(c);
      f.detectChanges();
      expect(isOn(c)).toBe(true);
      const spy = attachSpy(c);
      const ev = drag('drop', root(f), fileDrag([png()]));
      expect(ev.defaultPrevented).toBe(true);
      expect(spy).not.toHaveBeenCalled();
      expect(api.uploadProjectAIChatImage).not.toHaveBeenCalled();
      expect(errorText(f)).toBe('');
    });

    const fourImages = () =>
      [1, 2, 3, 4].map((id) => ({
        id,
        contentType: 'image/png',
        contentUrl: `/api/x/${id}`,
        previewUrl: `blob:p${id}`,
      }));

    it.each([
      ['the root', false, (f: Fixture) => root(f)],
      ['the remove button', false, (f: Fixture) => f.nativeElement.querySelector('.ai-chat-pending-remove')!],
      ['the message list', false, (f: Fixture) => f.nativeElement.querySelector('.ai-chat-list')!],
      ['the history list', true, (f: Fixture) => f.nativeElement.querySelector('.ai-chat-conversation-list')!],
    ])('accepts a drop on %s (the whole chat is the drop target)', async (_n, withHistory, pick) => {
      const { f, c, api } = setup();
      f.detectChanges();
      c.pendingImages.set(fourImages().slice(0, 1));
      f.detectChanges();
      if (withHistory) openHistory(f);
      drag('drop', pick(f), fileDrag([png()]));
      await vi.waitFor(() => {
        f.detectChanges();
        expect(thumbs(f)).toHaveLength(2);
      });
      expect(api.uploadProjectAIChatImage).toHaveBeenCalledTimes(1);
    });

    it('shows the existing hint when the turn already has 4 images', async () => {
      const { f, c, api } = setup();
      f.detectChanges();
      c.pendingImages.set(fourImages());
      f.detectChanges();
      drag('drop', root(f), fileDrag([png()]));
      await vi.waitFor(() => {
        f.detectChanges();
        expect(errorText(f)).toBe(AI_CHAT_IMAGE_BATCH_HINT);
      });
      expect(api.uploadProjectAIChatImage).not.toHaveBeenCalled();
    });

    it('shows the busy hint first when an upload is in progress (even with 4 images)', () => {
      const { f, c, api } = setup();
      f.detectChanges();
      c.pendingImages.set(fourImages());
      c.imageBusy.set(true);
      f.detectChanges();
      drag('drop', root(f), fileDrag([png()]));
      f.detectChanges();
      expect(errorText(f)).toBe(AI_CHAT_IMAGE_BUSY_HINT);
      expect(api.uploadProjectAIChatImage).not.toHaveBeenCalled();
    });
  });

  describe('message list autoscroll', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    const flushRender = () => {
      TestBed.inject(ApplicationRef).tick();
    };

    const mockListMetrics = (list: HTMLElement, scrollTop: number) => {
      Object.defineProperty(list, 'scrollHeight', { configurable: true, get: () => 400 });
      Object.defineProperty(list, 'clientHeight', { configurable: true, get: () => 100 });
      Object.defineProperty(list, 'scrollTop', {
        configurable: true,
        get: () => scrollTop,
        set: (v: number) => {
          scrollTop = v;
        },
      });
      return () => scrollTop;
    };

    it('scrolls to bottom when messages grow while stuck', () => {
      const { f, c } = setup();
      f.detectChanges();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      const readTop = mockListMetrics(list, 0);
      c.messages.set([...latest.messages, { ...m2, id: 99, body: '追記' }]);
      f.detectChanges();
      flushRender();
      expect(readTop()).toBe(400);
    });

    it('does not scroll after the user leaves the bottom', () => {
      const { f, c } = setup();
      f.detectChanges();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      const readTop = mockListMetrics(list, 0);
      list.dispatchEvent(new Event('scroll'));
      c.messages.set([...latest.messages, { ...m2, id: 100, body: '上にいる間の返答' }]);
      f.detectChanges();
      flushRender();
      expect(readTop()).toBe(0);
    });

    it('scrolls to bottom again when send re-sticks after scrolling up', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c, api } = setup({ postProjectAIChat: vi.fn(() => pending) });
      f.detectChanges();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      const readTop = mockListMetrics(list, 0);
      list.dispatchEvent(new Event('scroll'));
      expect(readTop()).toBe(0);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalled();
      flushRender();
      expect(readTop()).toBe(400);
      pending.next(posted);
      pending.complete();
    });

    it('re-sticks on send then stays unstuck if user scrolls up before the reply', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c, api } = setup({ postProjectAIChat: vi.fn(() => pending) });
      f.detectChanges();
      flushRender();
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalled();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      const readTop = mockListMetrics(list, 0);
      list.dispatchEvent(new Event('scroll'));
      pending.next(posted);
      pending.complete();
      f.detectChanges();
      flushRender();
      expect(readTop()).toBe(0);
    });

    it('scrolls to bottom when starting a new conversation', () => {
      const { f, c } = setup();
      f.detectChanges();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      const readTop = mockListMetrics(list, 0);
      list.dispatchEvent(new Event('scroll'));
      c.startNew();
      f.detectChanges();
      flushRender();
      expect(readTop()).toBe(400);
    });

    it('scrolls to bottom when selecting another conversation', () => {
      const { f, c } = setup();
      f.detectChanges();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      const readTop = mockListMetrics(list, 0);
      list.dispatchEvent(new Event('scroll'));
      c.selectConversation(4);
      f.detectChanges();
      flushRender();
      expect(readTop()).toBe(400);
    });

    it('does not scroll while loadError is shown', () => {
      const { f, c } = setup({
        getLatestProjectAIChat: vi.fn(() => throwError(() => ({ status: 500, error: { message: 'boom' } }))),
      });
      f.detectChanges();
      flushRender();
      expect(c.loadError()).toBeTruthy();
      expect(f.nativeElement.querySelector('.ai-chat-list')).toBeNull();
    });

    it('keeps scroll position when a new conversation id is assigned after send', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({
        getLatestProjectAIChat: vi.fn(() => of(noChat)),
        postProjectAIChat: vi.fn(() => pending),
      });
      f.detectChanges();
      flushRender();
      c.draft.set('first');
      c.send();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      const readTop = mockListMetrics(list, 0);
      list.dispatchEvent(new Event('scroll'));
      pending.next(postedNew);
      pending.complete();
      f.detectChanges();
      flushRender();
      expect(readTop()).toBe(0);
    });

    it('does not scroll the list while loading has no list', () => {
      const pending = new Subject<ProjectAIChatView>();
      const { f, c } = setup({ getLatestProjectAIChat: vi.fn(() => pending) });
      f.detectChanges();
      flushRender();
      expect(f.nativeElement.querySelector('.ai-chat-list')).toBeNull();
      expect(c.loading()).toBe(true);
      pending.next(latest);
      pending.complete();
      f.detectChanges();
      flushRender();
      const list = f.nativeElement.querySelector('.ai-chat-list') as HTMLElement;
      expect(list).toBeTruthy();
      const readTop = mockListMetrics(list, 0);
      c.messages.set([...latest.messages, { ...m2, id: 101, body: 'load後' }]);
      f.detectChanges();
      flushRender();
      expect(readTop()).toBe(400);
    });
  });

  describe('credits', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    const admin: User = { ...userOf(1), role: 'admin' };

    it('blocks compose when unconfigured and does not POST', () => {
      const getAICredits = vi.fn(() =>
        of({ ...okCredits, configured: false, remainingTokens: 0, limitTokens: 100, unlimited: false }),
      );
      const { f, c, api } = setup({ getAICredits }, { user: admin });
      expect(c.blockReason()).toBe('unconfigured');
      expect(f.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
        AI_UNCONFIGURED_MESSAGE,
      );
      expect(text(f)).not.toContain(AI_LOW_REMAINING_MESSAGE);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
      f.detectChanges();
      expect((f.nativeElement.querySelector('#ai-chat-input') as HTMLTextAreaElement).disabled).toBe(
        true,
      );
      expect(
        (f.nativeElement.querySelector('.ai-chat-compose button[type="submit"]') as HTMLButtonElement)
          .disabled,
      ).toBe(true);
      expect(f.nativeElement.querySelector('a')?.getAttribute('href')).toBe('/settings');
    });

    it('blocks compose when exhausted without low-remaining status', () => {
      const getAICredits = vi.fn(() =>
        of({ ...okCredits, unlimited: false, limitTokens: 1000, usedTokens: 1000, remainingTokens: 0 }),
      );
      const { f, c, api } = setup({ getAICredits }, { user: admin });
      expect(c.blockReason()).toBe('exhausted');
      expect(f.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
        AI_EXHAUSTED_MESSAGE,
      );
      expect(text(f)).not.toContain(AI_LOW_REMAINING_MESSAGE);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
    });

    it('does not send a member to the settings, where only admins can change the limit', () => {
      const exhausted = { ...okCredits, unlimited: false, limitTokens: null, remainingTokens: 0 };
      const getAICredits = vi.fn(() => of<AICredits>(exhausted));
      const { f, c } = setup({ getAICredits });
      const alert = () => f.nativeElement.querySelector('.ai-chat-error') as HTMLElement;
      expect(alert().textContent!.trim()).toBe(AI_EXHAUSTED_MEMBER_MESSAGE);
      c.credits.set({ ...okCredits, configured: false });
      f.detectChanges();
      expect(alert().textContent!.trim()).toBe(AI_UNCONFIGURED_MESSAGE);
      expect(alert().querySelector('a')).toBeNull();
    });

    it('shows low remaining status and still sends', () => {
      const getAICredits = vi.fn(() =>
        of({ ...okCredits, unlimited: false, limitTokens: 1000, usedTokens: 950, remainingTokens: 50 }),
      );
      const { f, c, api } = setup({ getAICredits });
      expect(c.lowRemaining()).toBe(true);
      expect(f.nativeElement.querySelector('[role="status"]')?.textContent).toContain(
        AI_LOW_REMAINING_MESSAGE,
      );
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalled();
    });

    it('does not POST while credits are loading, then allows send', () => {
      const pending = new Subject<AICredits>();
      const { c, api } = setup({ getAICredits: vi.fn(() => pending) });
      expect(c.creditsLoading()).toBe(true);
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).not.toHaveBeenCalled();
      pending.next(okCredits);
      pending.complete();
      expect(c.creditsLoading()).toBe(false);
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalled();
    });

    it('clears blocked state when credits request fails after success', () => {
      const getAICredits = vi
        .fn()
        .mockReturnValueOnce(of({ ...okCredits, configured: false }))
        .mockReturnValueOnce(throwError(() => ({ status: 500 })))
        .mockReturnValue(of(okCredits));
      const { c, api } = setup({ getAICredits });
      expect(c.composeBlocked()).toBe(true);
      c.reload();
      expect(c.composeBlocked()).toBe(false);
      expect(c.credits()).toBeNull();
      c.draft.set('hi');
      c.send();
      expect(api.postProjectAIChat).toHaveBeenCalled();
    });
  });

  describe('apply to the open item', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('shows apply buttons only when the open item is editable', () => {
      const { f } = setup();
      expect(applyButtons(f)).toEqual(['説明に反映', 'コメント追加']);
      f.componentRef.setInput('focusItem', { ...focus, canEdit: false });
      f.detectChanges();
      expect(applyButtons(f)).toEqual([]);
    });

    it('shows no apply buttons without an open item (board / backlog)', () => {
      const { f } = setup({}, { focusItem: null });
      expect(f.nativeElement.querySelector('.ai-chat-msg[data-role="assistant"]')).toBeTruthy();
      expect(applyButtons(f)).toEqual([]);
    });

    it('does not apply when the open item is not editable even if called', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { c, api } = setup({}, { focusItem: { ...focus, canEdit: false } });
      c.applyToDescription('x');
      c.applyAsComment('x');
      expect(confirm).not.toHaveBeenCalled();
      expect(api.updateItem).not.toHaveBeenCalled();
      expect(api.createComment).not.toHaveBeenCalled();
    });

    it('confirms the description apply with the item number, title and notice', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const updated = { id: 10, description: '新説明', updatedAt: 't2' };
      const { c, api } = setup({ updateItem: vi.fn(() => of(updated)) });
      const applied: unknown[] = [];
      c.descriptionApplied.subscribe((item) => applied.push(item));
      c.applyToDescription('新説明');
      expect(confirm).toHaveBeenCalledWith(
        '#3 ログインの修正 の説明をこの内容で置き換えますか？ 回答には、ほかのアイテムの内容が含まれていることがあります。',
      );
      expect(api.updateItem).toHaveBeenCalledWith(10, { description: '新説明' });
      expect(applied).toEqual([updated]);
      expect(c.applying()).toBe(false);
    });

    it('confirms the comment apply with the item number, title and notice', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { c, api } = setup();
      const applied: unknown[] = [];
      c.commentApplied.subscribe(() => applied.push(true));
      c.applyAsComment('要約です');
      expect(confirm).toHaveBeenCalledWith(
        '#3 ログインの修正 にこの内容をコメントとして追加しますか？ 回答には、ほかのアイテムの内容が含まれていることがあります。',
      );
      expect(api.createComment).toHaveBeenCalledWith(3, { body: '要約です' }, 1);
      expect(applied).toEqual([true]);
      expect(c.applying()).toBe(false);
      expect(c.error()).toBe('');
    });

    it('skips apply when confirm is cancelled (L-408)', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(false);
      const { c, api } = setup();
      c.applyToDescription('x');
      c.applyAsComment('x');
      expect(api.updateItem).not.toHaveBeenCalled();
      expect(api.createComment).not.toHaveBeenCalled();
    });

    it('does not report success when description apply fails (L-001)', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const updateItem = vi.fn(() => throwError(() => ({ status: 500, error: { message: '失敗' } })));
      const { c } = setup({ updateItem });
      const applied: unknown[] = [];
      c.descriptionApplied.subscribe((item) => applied.push(item));
      c.applyToDescription('新説明');
      expect(c.applying()).toBe(false);
      expect(c.error()).toBe('失敗');
      expect(applied).toEqual([]);
    });

    it('blocks overlong comment apply before confirm', () => {
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      const { c, api } = setup();
      c.applyAsComment('あ'.repeat(4001));
      expect(confirm).not.toHaveBeenCalled();
      expect(api.createComment).not.toHaveBeenCalled();
      expect(c.error()).toContain('4000');
    });
  });

  describe('stale responses: projectId', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('reloads the conversation, the list and credits when projectId changes', () => {
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(of(latest)).mockReturnValueOnce(of(otherChat));
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValueOnce(of([c4]));
      const { f, c, api } = setup({ getLatestProjectAIChat, listProjectAIConversations });
      c.draft.set('書きかけ');
      c.toggleHistory();
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(getLatestProjectAIChat).toHaveBeenLastCalledWith(2);
      expect(listProjectAIConversations).toHaveBeenLastCalledWith(2);
      expect(api.getAICredits).toHaveBeenCalledTimes(2);
      expect(c.conversationId()).toBe(4);
      expect(c.messages()).toEqual([m3]);
      expect(c.conversations()).toEqual([c4]);
      expect(c.draft()).toBe('');
      expect(c.historyOpen()).toBe(false);
    });

    it('does not show the previous project conversation or list while the new one loads', () => {
      const pending = new Subject<ProjectAIChatView>();
      const pendingList = new Subject<ProjectAIConversation[]>();
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(of(latest)).mockReturnValueOnce(pending);
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValueOnce(pendingList);
      const { f, c } = setup({ getLatestProjectAIChat, listProjectAIConversations });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(c.messages()).toEqual([]);
      expect(c.conversationId()).toBeNull();
      expect(c.conversations()).toEqual([]);
      expect(c.listState()).toBe('loading');
      expect(c.loading()).toBe(true);
    });

    it('drops a stale conversation response after projectId change', () => {
      const pending = new Subject<ProjectAIChatView>();
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(pending).mockReturnValueOnce(of(otherChat));
      const { f, c } = setup({ getLatestProjectAIChat });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      pending.next(latest);
      pending.complete();
      expect(c.messages()).toEqual([m3]);
      expect(c.conversationId()).toBe(4);
    });

    it('drops a stale list response after projectId change', () => {
      const pending = new Subject<ProjectAIConversation[]>();
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(pending)
        .mockReturnValueOnce(of([c4]));
      const { f, c } = setup({ listProjectAIConversations });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(pending.observed).toBe(false);
      pending.next([c5, c4]);
      expect(c.conversations()).toEqual([c4]);
    });

    it('drops a stale switch response after projectId change', () => {
      const pending = new Subject<ProjectAIConversationView>();
      const { f, c } = setup({ getProjectAIConversation: vi.fn(() => pending) });
      c.selectConversation(4);
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(pending.observed).toBe(false);
      pending.next(older);
      expect(c.conversationId()).toBe(5);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.switching()).toBe(false);
    });

    it('drops a stale credits response after projectId change (L-037)', () => {
      const pending = new Subject<AICredits>();
      const getAICredits = vi
        .fn()
        .mockReturnValueOnce(pending)
        .mockReturnValueOnce(of({ ...okCredits, configured: false }));
      const { f, c } = setup({ getAICredits });
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      pending.next(okCredits);
      pending.complete();
      expect(c.blockReason()).toBe('unconfigured');
    });

    it('drops a stale answer after projectId change and lets the user send again', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(of(noChat)).mockReturnValueOnce(of(otherChat));
      const postProjectAIChat = vi.fn().mockReturnValueOnce(pending).mockReturnValueOnce(of(posted));
      const { f, c, sendingEvents } = setup({ getLatestProjectAIChat, postProjectAIChat });
      c.draft.set('hi');
      c.send();
      expect(c.sending()).toBe(true);
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      expect(pending.observed).toBe(false);
      pending.next(posted);
      expect(c.messages()).toEqual([m3]);
      expect(c.sending()).toBe(false);
      expect(sendingEvents).toEqual([true, false]);
      c.draft.set('again');
      c.send();
      expect(postProjectAIChat).toHaveBeenLastCalledWith(2, 'again', 4, 3, undefined, false);
    });

    it('drops a stale delete response after projectId change', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const pending = new Subject<void>();
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(of(latest)).mockReturnValueOnce(of(latest));
      const { f, c } = setup({
        getLatestProjectAIChat,
        deleteProjectAIConversation: vi.fn(() => pending),
      });
      c.deleteConversation(5);
      expect(c.deleting()).toBe(true);
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      pending.next();
      expect(c.conversationId()).toBe(5);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.conversations()).toEqual([c5, c4]);
      expect(c.deleting()).toBe(false);
    });
  });

  describe('stale responses: focusItem only', () => {
    const other: AiChatFocusItem = { number: 4, itemId: 20, title: '別のアイテム', canEdit: true };

    beforeEach(() => {
      useLatestReopen();
    });

    it('does not reload history or credits when only focusItem changes', () => {
      const { f, c, api } = setup();
      c.draft.set('書きかけ');
      f.componentRef.setInput('focusItem', other);
      f.detectChanges();
      f.componentRef.setInput('focusItem', null);
      f.detectChanges();
      expect(api.getLatestProjectAIChat).toHaveBeenCalledTimes(1);
      expect(api.getAICredits).toHaveBeenCalledTimes(1);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.draft()).toBe('書きかけ');
    });

    it('shows the answer when the user moved to another item in the same project', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({
        getLatestProjectAIChat: vi.fn(() => of(noChat)),
        postProjectAIChat: vi.fn(() => pending),
      });
      c.draft.set('要約して');
      c.send();
      f.componentRef.setInput('focusItem', other);
      f.detectChanges();
      expect(c.sending()).toBe(true);
      pending.next(posted);
      expect(c.messages()).toEqual([m1, m2]);
      expect(c.sending()).toBe(false);
    });

    it('drops the description apply response when the open item changed', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const pending = new Subject<{ id: number }>();
      const { f, c } = setup({ updateItem: vi.fn(() => pending) });
      const applied: unknown[] = [];
      c.descriptionApplied.subscribe((item) => applied.push(item));
      c.applyToDescription('新説明');
      expect(c.applying()).toBe(true);
      f.componentRef.setInput('focusItem', other);
      f.detectChanges();
      expect(c.applying()).toBe(false);
      pending.next({ id: 10 });
      expect(applied).toEqual([]);
      expect(c.applying()).toBe(false);
    });

    it('drops the comment apply response and error when the open item changed', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const pending = new Subject<{ id: number }>();
      const { f, c } = setup({ createComment: vi.fn(() => pending) });
      const applied: unknown[] = [];
      c.commentApplied.subscribe(() => applied.push(true));
      c.applyAsComment('要約です');
      f.componentRef.setInput('focusItem', other);
      f.detectChanges();
      pending.error({ status: 500, error: { message: '失敗' } });
      expect(applied).toEqual([]);
      expect(c.error()).toBe('');
    });

    it('keeps the apply response when only title or canEdit of the same item changed', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const pending = new Subject<{ id: number }>();
      const { f, c } = setup({ updateItem: vi.fn(() => pending) });
      const applied: unknown[] = [];
      c.descriptionApplied.subscribe((item) => applied.push(item));
      c.applyToDescription('新説明');
      f.componentRef.setInput('focusItem', { ...focus, title: '改名' });
      f.detectChanges();
      expect(c.applying()).toBe(true);
      pending.next({ id: 10 });
      expect(applied).toEqual([{ id: 10 }]);
      expect(c.applying()).toBe(false);
    });
  });

  describe('stale responses: signed-in user', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('empties the previous user conversation and list, and reloads when the user changes', () => {
      const pending = new Subject<ProjectAIChatView>();
      const pendingList = new Subject<ProjectAIConversation[]>();
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(of(latest)).mockReturnValueOnce(pending);
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValueOnce(pendingList);
      const { f, c, user, api } = setup(
        { getLatestProjectAIChat, listProjectAIConversations },
        { layout: 'page' },
      );
      c.draft.set('前のユーザーの下書き');
      user.set(userOf(2));
      f.detectChanges();
      expect(c.messages()).toEqual([]);
      expect(c.conversationId()).toBeNull();
      expect(c.draft()).toBe('');
      expect(f.nativeElement.querySelector('.ai-chat-msg')).toBeNull();
      expect(c.conversations()).toEqual([]);
      openHistory(f);
      expect(rows(f)).toEqual([]);
      expect(getLatestProjectAIChat).toHaveBeenCalledTimes(2);
      expect(listProjectAIConversations).toHaveBeenCalledTimes(2);
      expect(api.getAICredits).toHaveBeenCalledTimes(2);
      pending.next(otherChat);
      pendingList.next([c4]);
      expect(c.messages()).toEqual([m3]);
      expect(c.conversations()).toEqual([c4]);
    });

    it('drops the in-flight answer of the previous user', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(of(noChat)).mockReturnValueOnce(of(otherChat));
      const { f, c, user } = setup({ getLatestProjectAIChat, postProjectAIChat: vi.fn(() => pending) });
      c.draft.set('hi');
      c.send();
      user.set(userOf(2));
      f.detectChanges();
      expect(pending.observed).toBe(false);
      pending.next(posted);
      expect(c.messages()).toEqual([m3]);
      expect(c.sending()).toBe(false);
    });

    it('drops the previous user answer even before the view notices the change (L-571)', () => {
      const pending = new Subject<ProjectAIChatPostResponse>();
      const { c, user } = setup({
        getLatestProjectAIChat: vi.fn(() => of(noChat)),
        listProjectAIConversations: vi.fn(() => of([])),
        postProjectAIChat: vi.fn(() => pending),
      });
      c.draft.set('hi');
      c.send();
      user.set(userOf(2));
      pending.next(posted);
      expect(c.messages()).toEqual([]);
      expect(c.conversations()).toEqual([]);
    });

    it('drops a stale conversation response of the previous user', () => {
      const pending = new Subject<ProjectAIChatView>();
      const getLatestProjectAIChat = vi.fn().mockReturnValueOnce(pending).mockReturnValueOnce(of(otherChat));
      const { f, c, user } = setup({ getLatestProjectAIChat });
      user.set(userOf(2));
      f.detectChanges();
      pending.next(latest);
      expect(c.messages()).toEqual([m3]);
    });

    it('drops stale list and switch responses of the previous user before the view notices (L-571)', () => {
      const pendingList = new Subject<ProjectAIConversation[]>();
      const pendingSwitch = new Subject<ProjectAIConversationView>();
      const listProjectAIConversations = vi
        .fn()
        .mockReturnValueOnce(of([c5, c4]))
        .mockReturnValueOnce(pendingList);
      const { c, user } = setup({
        listProjectAIConversations,
        getProjectAIConversation: vi.fn(() => pendingSwitch),
      });
      c.selectConversation(4);
      c.loadConversations();
      user.set(userOf(2));
      pendingSwitch.next(older);
      pendingList.next([c4]);
      expect(c.conversationId()).toBe(5);
      expect(c.conversations()).toEqual([c5, c4]);
    });

    it('empties the conversation without reloading when the user signs out', () => {
      const { f, c, user, api } = setup();
      user.set(null);
      f.detectChanges();
      expect(c.messages()).toEqual([]);
      expect(c.conversations()).toEqual([]);
      expect(c.loading()).toBe(false);
      expect(api.getLatestProjectAIChat).toHaveBeenCalledTimes(1);
      expect(api.listProjectAIConversations).toHaveBeenCalledTimes(1);
    });

    it('does not reload when the same user object is replaced', () => {
      const { f, user, api } = setup();
      user.set({ ...userOf(1), displayName: '改名' });
      f.detectChanges();
      expect(api.getLatestProjectAIChat).toHaveBeenCalledTimes(1);
    });
  });

  describe('destroy', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('unsubscribes in-flight loads when destroyed', () => {
      const chat = new Subject<ProjectAIChatView>();
      const conversations = new Subject<ProjectAIConversation[]>();
      const credits = new Subject<AICredits>();
      const { f } = setup({
        getLatestProjectAIChat: vi.fn(() => chat),
        listProjectAIConversations: vi.fn(() => conversations),
        getAICredits: vi.fn(() => credits),
      });
      expect(chat.observed).toBe(true);
      expect(conversations.observed).toBe(true);
      expect(credits.observed).toBe(true);
      f.destroy();
      expect(chat.observed).toBe(false);
      expect(conversations.observed).toBe(false);
      expect(credits.observed).toBe(false);
    });

    it('unsubscribes an in-flight load of the given conversation when destroyed', () => {
      const given = new Subject<ProjectAIConversationView>();
      const { f } = setup(
        { getProjectAIConversation: vi.fn(() => given) },
        { initialConversationId: 4 },
      );
      expect(given.observed).toBe(true);
      f.destroy();
      expect(given.observed).toBe(false);
    });

    it('unsubscribes an in-flight send when destroyed', () => {
      const send = new Subject<ProjectAIChatPostResponse>();
      const { f, c } = setup({ postProjectAIChat: vi.fn(() => send) });
      c.draft.set('hi');
      c.send();
      expect(send.observed).toBe(true);
      f.destroy();
      expect(send.observed).toBe(false);
    });

    it('unsubscribes an in-flight switch when destroyed', () => {
      const pending = new Subject<ProjectAIConversationView>();
      const { f, c } = setup({ getProjectAIConversation: vi.fn(() => pending) });
      c.selectConversation(4);
      expect(pending.observed).toBe(true);
      f.destroy();
      expect(pending.observed).toBe(false);
    });

    it('unsubscribes an in-flight delete and apply when destroyed', () => {
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      const remove = new Subject<void>();
      const apply = new Subject<{ id: number }>();
      const { f, c } = setup({
        deleteProjectAIConversation: vi.fn(() => remove),
        updateItem: vi.fn(() => apply),
      });
      c.applyToDescription('x');
      c.deleteConversation(5);
      expect(remove.observed).toBe(true);
      expect(apply.observed).toBe(true);
      f.destroy();
      expect(remove.observed).toBe(false);
      expect(apply.observed).toBe(false);
    });
  });

  describe('proposals', () => {
    beforeEach(() => {
      useLatestReopen();
    });

    it('shows the proposals under the answer and keeps their new state', async () => {
      const proposal: ProjectAIProposal = {
        id: 31, messageId: 2, kind: 'item_create', state: 'pending', title: '作る', columnId: 1, columnName: 'Todo',
        description: '', createdAt: '', updatedAt: '',
      };
      const withProposal: ProjectAIChatView = { conversation: c5, messages: [m1, { ...m2, proposals: [proposal] }] };
      const { f, c } = setup({ getLatestProjectAIChat: vi.fn(() => of(withProposal)) });
      f.detectChanges();
      const card = f.nativeElement.querySelector('app-project-ai-proposal-card');
      expect(card?.textContent).toContain('アイテム作成: 作る');
      let changedItems = 0;
      c.itemsChanged.subscribe(() => changedItems++);
      c.onProposalChanged({ ...proposal, state: 'dismissed' });
      f.detectChanges();
      expect(c.messages()[1].proposals![0].state).toBe('dismissed');
      expect(text(f)).toContain('破棄しました。');
      expect(changedItems).toBe(0);
    });

    it('auto-applies item_create after send and exposes undo (#291)', async () => {
      const proposal: ProjectAIProposal = {
        id: 41,
        messageId: 2,
        kind: 'item_create',
        state: 'pending',
        title: '即時',
        columnId: 1,
        columnName: 'Todo',
        description: 'd',
        createdAt: '',
        updatedAt: '',
      };
      const assistantWithProposal = { ...m2, proposals: [proposal] };
      const createItem = vi.fn(() => of({ id: 90, number: 12, columnId: 1, title: '即時' }));
      const updateProjectAIProposal = vi.fn((_p: number, _id: number, body: { state: string; createdItemNumber?: number }) =>
        of({ ...proposal, state: body.state, createdItemNumber: body.createdItemNumber }),
      );
      const deleteItem = vi.fn(() => of(undefined));
      const confirm = vi.spyOn(window, 'confirm');
      const { f, c, api } = setup({
        postProjectAIChat: vi.fn(() =>
          of({ conversation: c5, assistant: assistantWithProposal, messages: [m1, assistantWithProposal] }),
        ),
        createItem: createItem as never,
        updateProjectAIProposal: updateProjectAIProposal as never,
        deleteItem: deleteItem as never,
      } as never);
      c.draft.set('作って');
      c.send();
      await flushSend(f);
      expect(confirm).not.toHaveBeenCalled();
      expect(createItem).toHaveBeenCalledWith({
        title: '即時',
        description: 'd',
        columnId: 1,
        projectId: 1,
      });
      expect(c.undoAvailable()).toBe(true);
      await c.undoLastProposalApply();
      expect(deleteItem).toHaveBeenCalledWith(90);
      expect(c.undoAvailable()).toBe(false);
      expect(api.postProjectAIChat).toHaveBeenCalled();
    });

    it('auto-applies multiple item_create pendings in order and undoes all of them in reverse order', async () => {
      const p1: ProjectAIProposal = {
        id: 61,
        messageId: 2,
        kind: 'item_create',
        state: 'pending',
        title: '一件目',
        columnId: 1,
        columnName: 'Todo',
        description: 'a',
        createdAt: '',
        updatedAt: '',
      };
      const p2: ProjectAIProposal = {
        id: 62,
        messageId: 2,
        kind: 'item_create',
        state: 'pending',
        title: '二件目',
        columnId: 1,
        columnName: 'Todo',
        description: 'b',
        createdAt: '',
        updatedAt: '',
      };
      const assistantWithTwo = { ...m2, proposals: [p1, p2] };
      const createOrder: string[] = [];
      const createItem = vi.fn((body: { title: string }) => {
        createOrder.push(body.title);
        return of({
          id: body.title === '一件目' ? 101 : 102,
          number: body.title === '一件目' ? 21 : 22,
          columnId: 1,
          title: body.title,
        });
      });
      const updateProjectAIProposal = vi.fn((_p: number, id: number, body: { state: string; createdItemNumber?: number }) => {
        const src = id === 61 ? p1 : p2;
        return of({ ...src, state: body.state, createdItemNumber: body.createdItemNumber });
      });
      const deleteItem = vi.fn(() => of(undefined));
      const { f, c } = setup({
        postProjectAIChat: vi.fn(() =>
          of({ conversation: c5, assistant: assistantWithTwo, messages: [m1, assistantWithTwo] }),
        ),
        createItem: createItem as never,
        updateProjectAIProposal: updateProjectAIProposal as never,
        deleteItem: deleteItem as never,
      } as never);
      c.draft.set('二つ作って');
      c.send();
      await flushSend(f);
      expect(createOrder).toEqual(['一件目', '二件目']);
      expect(c.undoAvailable()).toBe(true);
      await c.undoLastProposalApply();
      expect(deleteItem.mock.calls).toEqual([[102], [101]]);
      expect(c.undoAvailable()).toBe(false);
    });

    describe('status_change の自動適用（#376）', () => {
      const change = (id: number, itemNumber: number): ProjectAIProposal => ({
        id,
        messageId: 2,
        kind: 'status_change',
        state: 'pending',
        itemNumber,
        itemTitle: `t${itemNumber}`,
        columnId: 2,
        columnName: 'Doing',
        createdAt: '',
        updatedAt: '',
      });

      function start(proposals: ProjectAIProposal[], over: Record<string, unknown> = {}, older: ProjectAIProposal[] = []) {
        const assistant = { ...m2, proposals };
        const messages = older.length ? [{ ...m2, id: 90, proposals: older }, m1, assistant] : [m1, assistant];
        const columns = new Map<number, number>();
        const stubs = {
          postProjectAIChat: vi.fn(() => of({ conversation: c5, assistant, messages })),
          itemByNumber: vi.fn((n: number) => of({ id: n * 10, number: n, columnId: 1, canEdit: true, description: '' })),
          item: vi.fn((id: number) => of({ id, columnId: columns.get(id) ?? 1, canEdit: true })),
          updateItem: vi.fn((id: number, patch: { columnId: number }) => {
            columns.set(id, patch.columnId);
            return of({ id });
          }),
          updateProjectAIProposal: vi.fn((_p: number, id: number, body: { state: string }) =>
            of({ ...[...older, ...proposals].find((p) => p.id === id)!, state: body.state }),
          ),
          ...over,
        };
        const r = setup(stubs as never);
        return { ...r, stubs, columns };
      }

      async function sendOne(f: ComponentFixture<ProjectAiChat>, c: ProjectAiChat) {
        c.draft.set('Doing にして');
        c.send();
        await flushSend(f);
        await flushSend(f);
      }

      it('回答の直後に変え、まとめて逆の順に戻す', async () => {
        const { f, c, stubs } = start([change(1, 7), change(2, 8)]);
        await sendOne(f, c);
        expect(stubs.updateItem.mock.calls).toEqual([[70, { columnId: 2 }], [80, { columnId: 2 }]]);
        stubs.updateItem.mockClear();
        await c.undoLastProposalApply();
        expect(stubs.updateItem.mock.calls).toEqual([[80, { columnId: 1 }], [70, { columnId: 1 }]]);
        expect(c.undoAvailable()).toBe(false);
      });

      it('以前の回答に残っている提案は適用しない', async () => {
        const { f, c, stubs } = start([change(2, 8)], {}, [change(1, 7)]);
        await sendOne(f, c);
        expect(stubs.updateItem.mock.calls).toEqual([[80, { columnId: 2 }]]);
      });

      it('横断検索をオンにして送った回答は、自動で変えない', async () => {
        const { f, c, stubs } = start([change(1, 7)]);
        c.crossProjectSearch.set(true);
        await sendOne(f, c);
        expect(stubs.updateItem).not.toHaveBeenCalled();
      });

      it('後から別の列へ移されたアイテムは飛ばして理由を出し、ほかは戻す', async () => {
        const { f, c, stubs, columns } = start([change(1, 7), change(2, 8)]);
        await sendOne(f, c);
        columns.set(80, 3);
        stubs.updateItem.mockClear();
        await c.undoLastProposalApply();
        expect(stubs.updateItem.mock.calls).toEqual([[70, { columnId: 1 }]]);
        expect(c.error()).toContain('#8 は後から別の列へ移されたため戻しませんでした。');
        expect(c.undoAvailable()).toBe(false);
      });

      it('一時的な失敗では残りを残し、もう一度押せる', async () => {
        const { f, c, stubs } = start([change(1, 7), change(2, 8)]);
        await sendOne(f, c);
        stubs.updateItem.mockClear();
        stubs.updateItem.mockImplementationOnce(() => throwError(() => ({ status: 500, error: { message: '戻し失敗' } })) as never);
        await c.undoLastProposalApply();
        expect(c.error()).toBe('戻し失敗');
        expect(c.undoAvailable()).toBe(true);
        await c.undoLastProposalApply();
        expect(stubs.updateItem.mock.calls.map(([id]) => id)).toEqual([80, 80, 70]);
        expect(c.undoAvailable()).toBe(false);
      });

      it('新しい会話の最初の回答でも適用する', async () => {
        const { f, c, stubs } = start([change(1, 7)]);
        button(f, '.ai-chat-new').click();
        f.detectChanges();
        expect(c.conversationId()).toBeNull();
        await sendOne(f, c);
        expect(stubs.updateItem.mock.calls).toEqual([[70, { columnId: 2 }]]);
      });

      it('適用の途中で会話を切り替えても、ボードに変更を知らせる', async () => {
        const pending = new Subject<{ id: number }>();
        const { f, c, stubs } = start([change(1, 7)]);
        stubs.updateItem.mockImplementationOnce(() => pending as never);
        let changed = 0;
        c.itemsChanged.subscribe(() => changed++);
        await sendOne(f, c);
        button(f, '.ai-chat-new').click();
        f.detectChanges();
        pending.next({ id: 70 });
        pending.complete();
        await flushSend(f);
        expect(changed).toBe(1);
        expect(c.undoAvailable()).toBe(true);
      });

      it('切り替えてすぐ戻っても、ボードに変更を知らせる', async () => {
        const pending = new Subject<{ id: number }>();
        const { f, c, stubs } = start([change(1, 7)], {
          getProjectAIConversation: vi.fn(() => of({ conversation: c5, messages: [] })),
        });
        stubs.updateItem.mockImplementationOnce(() => pending as never);
        let changed = 0;
        c.itemsChanged.subscribe(() => changed++);
        await sendOne(f, c);
        button(f, '.ai-chat-new').click();
        f.detectChanges();
        c.selectConversation(5);
        f.detectChanges();
        expect(c.conversationId()).toBe(5);
        pending.next({ id: 70 });
        pending.complete();
        await flushSend(f);
        expect(changed).toBe(1);
      });

      it('次の回答の適用は、前の適用や取り消しが終わってから始め、取り消し対象を混ぜない', async () => {
        const held = new Subject<{ id: number }>();
        const { f, c, stubs, columns } = start([change(1, 7)]);
        const second = { ...m2, id: 4, proposals: [{ ...change(2, 8), messageId: 4 }] };
        stubs.updateProjectAIProposal.mockImplementation((_p: number, id: number, body: { state: string }) =>
          of({ ...change(id, id === 1 ? 7 : 8), messageId: id === 1 ? 2 : 4, state: body.state as never }),
        );
        await sendOne(f, c);
        stubs.updateItem.mockClear();
        stubs.updateItem.mockImplementationOnce(() => held as never);
        const undoing = c.undoLastProposalApply();
        await flushSend(f);
        stubs.postProjectAIChat.mockReturnValueOnce(of({ conversation: c5, assistant: second, messages: [m1, second] }));
        await sendOne(f, c);
        expect(stubs.updateItem.mock.calls.map(([id]) => id)).toEqual([70]);
        expect(c.undoAvailable()).toBe(false);
        columns.set(70, 1);
        held.next({ id: 70 });
        held.complete();
        await undoing;
        await flushSend(f);
        await flushSend(f);
        expect(stubs.updateItem.mock.calls.map(([id]) => id)).toEqual([70, 80]);
        stubs.updateItem.mockClear();
        await c.undoLastProposalApply();
        expect(stubs.updateItem.mock.calls).toEqual([[80, { columnId: 1 }]]);
      });

      it('適用が終わるまで「元に戻す」を出さない', async () => {
        const second = new Subject<{ id: number }>();
        const { f, c, stubs } = start([change(1, 7), change(2, 8)]);
        stubs.updateItem.mockImplementationOnce(() => of({ id: 70 })).mockImplementationOnce(() => second as never);
        await sendOne(f, c);
        expect(c.undoAvailable()).toBe(false);
        second.next({ id: 80 });
        second.complete();
        await flushSend(f);
        expect(c.undoAvailable()).toBe(true);
      });
    });

    it('skips auto-apply when the proposal is stale', async () => {
      const proposal: ProjectAIProposal = {
        id: 71,
        messageId: 2,
        kind: 'description_edit',
        state: 'pending',
        itemNumber: 7,
        itemTitle: 'ログイン',
        description: '新しい',
        baseDescription: '古い基準',
        createdAt: '',
        updatedAt: '',
      };
      const assistantWithProposal = { ...m2, proposals: [proposal] };
      const updateItem = vi.fn(() => of({ id: 70, number: 7 }));
      const updateProjectAIProposal = vi.fn((_p: number, _id: number, body: { state: string }) =>
        of({ ...proposal, state: body.state }),
      );
      const { f, c } = setup({
        postProjectAIChat: vi.fn(() =>
          of({ conversation: c5, assistant: assistantWithProposal, messages: [m1, assistantWithProposal] }),
        ),
        itemByNumber: vi.fn(() => of({ id: 70, number: 7, description: 'いまの本文', canEdit: true })),
        updateItem: updateItem as never,
        updateProjectAIProposal: updateProjectAIProposal as never,
      } as never);
      c.draft.set('直して');
      c.send();
      await Promise.resolve();
      await Promise.resolve();
      f.detectChanges();
      await new Promise((r) => setTimeout(r, 0));
      f.detectChanges();
      expect(updateItem).not.toHaveBeenCalled();
      expect(updateProjectAIProposal).not.toHaveBeenCalled();
      expect(c.undoAvailable()).toBe(false);
    });

    it('restores the undo slot when undo API fails', async () => {
      const proposal: ProjectAIProposal = {
        id: 42,
        messageId: 2,
        kind: 'item_create',
        state: 'pending',
        title: '失敗Undo',
        columnId: 1,
        columnName: 'Todo',
        description: 'd',
        createdAt: '',
        updatedAt: '',
      };
      const assistantWithProposal = { ...m2, proposals: [proposal] };
      const { f, c } = setup({
        postProjectAIChat: vi.fn(() =>
          of({ conversation: c5, assistant: assistantWithProposal, messages: [m1, assistantWithProposal] }),
        ),
        createItem: vi.fn(() => of({ id: 92, number: 14, columnId: 1, title: '失敗Undo' })) as never,
        updateProjectAIProposal: vi.fn((_p: number, _id: number, body: { state: string; createdItemNumber?: number }) =>
          of({ ...proposal, state: body.state, createdItemNumber: body.createdItemNumber }),
        ) as never,
        deleteItem: vi.fn(() => throwError(() => ({ status: 500, error: { message: '削除失敗' } }))) as never,
      } as never);
      c.draft.set('作って');
      c.send();
      await flushSend(f);
      expect(c.undoAvailable()).toBe(true);
      await c.undoLastProposalApply();
      expect(c.undoAvailable()).toBe(true);
      expect(c.error()).toMatch(/削除失敗|Undo/);
    });

    it('auto-applies item_create but not recurring_delete after send (#291)', async () => {
      const itemProposal: ProjectAIProposal = {
        id: 81,
        messageId: 2,
        kind: 'item_create',
        state: 'pending',
        title: '即時',
        columnId: 1,
        columnName: 'Todo',
        description: '',
        createdAt: '',
        updatedAt: '',
      };
      const deleteProposal: ProjectAIProposal = {
        id: 82,
        messageId: 2,
        kind: 'recurring_delete',
        state: 'pending',
        recurringRuleId: 7,
        recurringName: '週次',
        title: '点検',
        createdAt: '',
        updatedAt: '',
      };
      const assistantWithTwo = { ...m2, proposals: [deleteProposal, itemProposal] };
      const createItem = vi.fn(() => of({ id: 90, number: 12, columnId: 1, title: '即時' }));
      const deleteRecurringRule = vi.fn(() => of(undefined));
      const { f, c } = setup({
        postProjectAIChat: vi.fn(() =>
          of({ conversation: c5, assistant: assistantWithTwo, messages: [m1, assistantWithTwo] }),
        ),
        createItem: createItem as never,
        deleteRecurringRule: deleteRecurringRule as never,
        updateProjectAIProposal: vi.fn((_p: number, id: number, body: { state: string; createdItemNumber?: number }) =>
          of({
            ...(id === 81 ? itemProposal : deleteProposal),
            state: body.state,
            createdItemNumber: body.createdItemNumber,
          }),
        ) as never,
      } as never);
      c.draft.set('混在');
      c.send();
      await flushSend(f);
      expect(createItem).toHaveBeenCalledWith({
        title: '即時',
        description: '',
        columnId: 1,
        projectId: 1,
      });
      expect(deleteRecurringRule).not.toHaveBeenCalled();
    });

    it('applyFromAuto recurring_create and undo deletes the rule', async () => {
      const proposal: ProjectAIProposal = {
        id: 91,
        messageId: 2,
        kind: 'recurring_create',
        state: 'pending',
        recurringName: '週次',
        title: '点検',
        cron: '0 9 * * 6',
        timezone: 'Asia/Tokyo',
        columnId: 1,
        columnName: 'Todo',
        createdAt: '',
        updatedAt: '',
      };
      const assistantWithProposal = { ...m2, proposals: [proposal] };
      const createRecurringRule = vi.fn(() =>
        of({
          id: 15,
          projectId: 1,
          name: '週次',
          title: '点検',
          description: '',
          cron: '0 9 * * 6',
          timezone: 'Asia/Tokyo',
          columnId: 1,
          enabled: true,
          lastFiredAt: null,
          createdAt: '',
          updatedAt: '',
        }),
      );
      const deleteRecurringRule = vi.fn(() => of(undefined));
      const { f, c } = setup({
        postProjectAIChat: vi.fn(() =>
          of({ conversation: c5, assistant: assistantWithProposal, messages: [m1, assistantWithProposal] }),
        ),
        createRecurringRule: createRecurringRule as never,
        deleteRecurringRule: deleteRecurringRule as never,
        updateProjectAIProposal: vi.fn((_p: number, _id: number, body: { state: string; createdRecurringRuleId?: number }) =>
          of({ ...proposal, state: body.state, createdRecurringRuleId: body.createdRecurringRuleId }),
        ) as never,
      } as never);
      c.draft.set('毎週');
      c.send();
      await flushSend(f);
      expect(createRecurringRule).not.toHaveBeenCalled();
      await applyVisibleProposals(f);
      expect(createRecurringRule).toHaveBeenCalled();
      expect(c.undoAvailable()).toBe(true);
      await c.undoLastProposalApply();
      expect(deleteRecurringRule).toHaveBeenCalledWith(15);
    });

    it('does not auto-apply recurring when active project mismatches chat project', async () => {
      const proposal: ProjectAIProposal = {
        id: 92,
        messageId: 2,
        kind: 'recurring_create',
        state: 'pending',
        recurringName: '週次',
        title: '点検',
        cron: '0 9 * * 6',
        columnId: 1,
        columnName: 'Todo',
        createdAt: '',
        updatedAt: '',
      };
      const assistantWithProposal = { ...m2, proposals: [proposal] };
      const createRecurringRule = vi.fn(() => of({ id: 15 }));
      const { f, c, activeId } = setup({
        postProjectAIChat: vi.fn(() =>
          of({ conversation: c5, assistant: assistantWithProposal, messages: [m1, assistantWithProposal] }),
        ),
        createRecurringRule: createRecurringRule as never,
      } as never);
      activeId.set(2);
      c.draft.set('毎週');
      c.send();
      await Promise.resolve();
      await Promise.resolve();
      f.detectChanges();
      await new Promise((r) => setTimeout(r, 0));
      f.detectChanges();
      expect(createRecurringRule).not.toHaveBeenCalled();
      expect(c.undoAvailable()).toBe(false);
    });

    it('does not auto-apply pending proposals that were only loaded from history', async () => {
      const proposal: ProjectAIProposal = {
        id: 51,
        messageId: 2,
        kind: 'item_create',
        state: 'pending',
        title: '履歴',
        columnId: 1,
        columnName: 'Todo',
        description: '',
        createdAt: '',
        updatedAt: '',
      };
      const createItem = vi.fn(() => of({ id: 91, number: 13 }));
      const { f } = setup({
        getLatestProjectAIChat: vi.fn(() =>
          of({ conversation: c5, messages: [m1, { ...m2, proposals: [proposal] }] }),
        ),
        createItem: createItem as never,
      } as never);
      f.detectChanges();
      await new Promise((r) => setTimeout(r, 0));
      expect(createItem).not.toHaveBeenCalled();
      expect(f.nativeElement.querySelector('app-project-ai-proposal-card')).toBeTruthy();
    });
  });
});

const todoMeta = { columns: [{ id: 2, name: 'Todo', position: 0 }] };
const todoToggle = (f: Fixture) =>
  f.nativeElement.querySelector<HTMLInputElement>('input[name="createTodo"]')!;

describe('チャットからTodoを作成', () => {
  afterEach(() => TestBed.resetTestingModule());

  it.each(['dock', 'page'] as const)('%s で送信とTodo作成を同じ幅で表示する', (layout) => {
    const { f } = setup({}, { layout });
    const send = button(f, '.ai-chat-send');
    const css = componentCss(send);
    expect(css('.ai-chat-send', 'width')).toBe('10em');
    expect(css('.ai-chat-compose', 'grid-template-columns')).toBe('minmax(0px, 1fr)');
    expect(css('.ai-chat-options', 'min-width')).toBe('0px');
    expect(send.textContent?.trim()).toBe('送信');
    todoToggle(f).click();
    f.detectChanges();
    expect(button(f, '.ai-chat-send')).toBe(send);
    expect(send.textContent?.trim()).toBe('Todoを作成');
  });

  it('校正を案内し、校正後のタイトルと説明で一度だけ作成する', () => {
    const { f, c, api } = setup();
    todoToggle(f).click();
    c.draft.set('下書き');
    f.detectChanges();
    expect(text(f)).toContain('AIで校正');
    button(f, '.ai-chat-send').click();
    expect(api.proofreadItem).toHaveBeenCalledExactlyOnceWith({ title: '下書き', description: '下書き' });
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith({
      projectId: 1, columnId: 2, title: '校正後', description: '整えた説明',
    });
    f.detectChanges();
    expect(text(f)).not.toContain('原文でTodo');
  });

  it.each(['dock', 'page'] as const)('%s でAI枠切れでも作成し、会話を変えない', (layout) => {
    const { f, c, api } = setup({
      proofreadItem: vi.fn(() => throwError(() => ({ status: 429 }))),
    }, { layout });
    c.credits.set({ ...okCredits, unlimited: false, remainingTokens: 0, limitTokens: 100 });
    f.detectChanges();
    expect(input(f)?.disabled).toBe(true);
    expect(todoToggle(f).checked).toBe(false);
    todoToggle(f).click();
    c.draft.set('整理');
    f.detectChanges();
    const messages = c.messages();
    expect(button(f, '.ai-chat-send').textContent).toContain('Todoを作成');
    expect(c.imageAttachLocked()).toBe(false);
    if (layout === 'dock') button(f, '.ai-chat-send').click();
    else input(f)!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    f.detectChanges();
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ title: '整理', description: '整理' }),
    );
    expect(text(f)).toContain('原文でTodo #348');
    expect(api.postProjectAIChatStream).not.toHaveBeenCalled();
    expect(c.messages()).toBe(messages);
    expect(c.draft()).toBe('');
    expect(todoToggle(f).checked).toBe(true);
    expect(text(f)).toContain('#348');
  });

  it('前プロジェクトの画像処理完了で新しいTodoの画像待ちを解除しない', async () => {
    const old = new Subject<unknown>();
    const current = new Subject<unknown>();
    const upload = vi.fn().mockReturnValueOnce(old).mockReturnValueOnce(current);
    const { f, c, api } = setup({ uploadProjectAIChatImage: upload });
    const png = new File(['png'], 'image.png', { type: 'image/png' });
    const attach = () => c['attachImages']([png]);
    todoToggle(f).click();
    const first = attach();
    await vi.waitFor(() => expect(upload).toHaveBeenCalledOnce());
    f.componentRef.setInput('projectId', 2);
    f.detectChanges();
    todoToggle(f).click();
    c.draft.set('新しいTodo');
    const second = attach();
    await vi.waitFor(() => expect(upload).toHaveBeenCalledTimes(2));
    old.error(new Error('old'));
    await first;
    expect(c.imageBusy()).toBe(true);
    c.send();
    expect(api.createItem).not.toHaveBeenCalled();
    current.error(new Error('current'));
    await second;
    expect(c.imageBusy()).toBe(false);
  });

  it('Todo画像の処理中は会話を変えず、破棄後にプレビューを作らない', async () => {
    const upload = new Subject<unknown>();
    const { f, c, api } = setup({ uploadProjectAIChatImage: vi.fn(() => upload) });
    const create = vi.fn(() => 'blob:late');
    vi.stubGlobal('URL', class extends URL { static override createObjectURL = create; });
    try {
      todoToggle(f).click();
      const paste = new Event('paste', { bubbles: true, cancelable: true });
      const png = new File(['png'], 'image.png', { type: 'image/png' });
      Object.defineProperty(paste, 'clipboardData', {
        value: { files: [png], types: ['Files'], getData: () => '' },
      });
      input(f)!.dispatchEvent(paste);
      await vi.waitFor(() => expect(api.uploadProjectAIChatImage).toHaveBeenCalledOnce());
      c.startNew();
      expect(c.todoMode()).toBe(true);
      f.destroy();
      upload.next({ id: 42, contentType: 'image/png', contentUrl: '/42' });
      upload.complete();
      expect(create).not.toHaveBeenCalled();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('画像のみでもTodoを作成し、コピー中の連打を防ぎ部分失敗を通知する', () => {
    const result = new Subject<{ attached: number; failed: number; message?: string }>();
    const copy = vi.fn(() => result);
    const { f, c, api } = setup({ attachmentsFromAIChatImages: copy });
    const revoke = vi.fn();
    vi.stubGlobal('URL', class extends URL { static override revokeObjectURL = revoke; });
    try {
      todoToggle(f).click();
      c.pendingImages.set([42, 43].map(id => ({
        id, contentType: 'image/png', contentUrl: '/' + id, previewUrl: 'blob:' + id,
      })));
      f.detectChanges();
      expect(todoToggle(f).disabled).toBe(false);
      input(f)!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
      c.send();
      expect(api.createItem).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({
        title: '画像付きTodo', description: '',
      }));
      expect(copy).toHaveBeenCalledExactlyOnceWith(348, [42, 43], 1);
      expect(c.composeInactive()).toBe(true);
      expect(revoke).not.toHaveBeenCalled();
      result.next({ attached: 1, failed: 1, message: '上限です。' });
      f.detectChanges();
      expect(text(f)).toContain('#348');
      expect(text(f)).toContain('上限です。 チャット画像の添付に 1 件失敗しました。');
      expect(c.pendingImages()).toEqual([]);
      expect(revoke).toHaveBeenCalledTimes(2);
      expect(todoToggle(f).checked).toBe(true);
      expect(api.postProjectAIChatStream).not.toHaveBeenCalled();
    } finally {
      f.destroy();
      vi.unstubAllGlobals();
    }
  });

  it('チェックを入れ直さずに続けて作成できる (#454)', () => {
    const { f, c, api } = setup();
    todoToggle(f).click();
    for (const title of ['1件目', '2件目']) {
      c.draft.set(title);
      c.send();
      f.detectChanges();
      expect(c.draft()).toBe('');
      expect(todoToggle(f).checked).toBe(true);
    }
    expect(api.createItem).toHaveBeenCalledTimes(2);
    expect(api.postProjectAIChatStream).not.toHaveBeenCalled();
  });

  it('空白・連打・会話変更を防ぎ、失敗後も入力を残す', () => {
    const result = new Subject<unknown>();
    const { f, c, api } = setup({ createItem: vi.fn(() => result) });
    todoToggle(f).click();
    c.draft.set(' ');
    c.send();
    expect(api.boardMeta).not.toHaveBeenCalled();
    c.draft.set('整理');
    c.pendingImages.set([
      { id: 42, contentType: 'image/png', contentUrl: '/42', previewUrl: '/42' },
    ]);
    c.send();
    c.send();
    f.detectChanges();
    expect(input(f)?.disabled).toBe(true);
    expect(c.actionsLocked()).toBe(true);
    expect(api.createItem).toHaveBeenCalledOnce();
    result.error(new Error('作成失敗'));
    f.detectChanges();
    expect(c.error()).toContain('作成失敗');
    expect(c.pendingImages()).toHaveLength(1);
    expect(c.draft()).toBe('整理');
    expect(todoToggle(f).checked).toBe(true);
    expect(input(f)?.disabled).toBe(false);
    c.startNew();
    f.detectChanges();
    expect(todoToggle(f).checked).toBe(false);
  });

  it('画像を添付した後でもTodoを選べて、作成で添付にコピーする (#373)', () => {
    const copy = vi.fn(() => of({ attached: 1, failed: 0 }));
    const { f, c } = setup({ attachmentsFromAIChatImages: copy });
    c.pendingImages.set([
      { id: 42, contentType: 'image/png', contentUrl: '/42', previewUrl: '/42' },
    ]);
    f.detectChanges();
    todoToggle(f).click();
    f.detectChanges();
    expect(c.todoMode()).toBe(true);
    c.send();
    expect(copy).toHaveBeenCalledExactlyOnceWith(348, [42], 1);
  });

  it('Todoの選択を外しても画像は残り、AIへの送信に載る (#373)', () => {
    const { f, c, api } = setup();
    c.pendingImages.set([
      { id: 42, contentType: 'image/png', contentUrl: '/42', previewUrl: '/42' },
    ]);
    f.detectChanges();
    todoToggle(f).click();
    todoToggle(f).click();
    f.detectChanges();
    expect(c.pendingImages()).toHaveLength(1);
    c.draft.set('この画像を見て');
    c.send();
    expect(api.createItem).not.toHaveBeenCalled();
    expect(api.postProjectAIChatStream).toHaveBeenCalledOnce();
    expect(api.postProjectAIChatStream.mock.calls[0][8]).toEqual([42]);
  });

  it('AIが使えない状態でチェックを外しても残った画像を削除できる (#373)', () => {
    const { f, c } = setup({
      getAICredits: vi.fn(() => of({ ...okCredits, unlimited: false, remainingTokens: 0 })),
    });
    todoToggle(f).click();
    c.pendingImages.set([
      { id: 42, contentType: 'image/png', contentUrl: '/42', previewUrl: '/42' },
    ]);
    f.detectChanges();
    todoToggle(f).click();
    f.detectChanges();
    expect(c.composeInactive()).toBe(true);
    const remove = f.nativeElement.querySelector('.ai-chat-pending-remove') as HTMLButtonElement;
    expect(remove.disabled).toBe(false);
    remove.click();
    expect(c.pendingImages()).toEqual([]);
  });

  it('処理中は画像を削除できない (#373)', () => {
    const { f, c } = setup();
    c.pendingImages.set([
      { id: 42, contentType: 'image/png', contentUrl: '/42', previewUrl: '/42' },
    ]);
    for (const busy of [c.creatingTodo, c.imageBusy, c.deleting, c.applying, c.switching]) {
      busy.set(true);
      f.detectChanges();
      const remove = f.nativeElement.querySelector('.ai-chat-pending-remove') as HTMLButtonElement;
      expect(remove.disabled).toBe(true);
      busy.set(false);
    }
  });

  it('処理中・編集再送・AI送信中は切替不可', () => {
    const { f, c } = setup();
    c.imageBusy.set(true);
    f.detectChanges();
    expect(todoToggle(f).disabled).toBe(true);
    c.imageBusy.set(false);
    c.editingFromMessageId.set(m1.id);
    f.detectChanges();
    expect(todoToggle(f).disabled).toBe(true);
    c.cancelEdit();
    c.sending.set(true);
    f.detectChanges();
    expect(todoToggle(f).disabled).toBe(true);
  });

  it('作成リクエスト後の切替で古い通知と下書き消去を防ぐ', () => {
    const result = new Subject<unknown>();
    const { f, c } = setup({ createItem: vi.fn(() => result) });
    todoToggle(f).click();
    c.draft.set('整理');
    c.send();
    expect(result.observed).toBe(true);
    f.componentRef.setInput('projectId', 2);
    f.detectChanges();
    expect(result.observed).toBe(false);
    c.draft.set('次の入力');
    result.next({ number: 348 });
    f.detectChanges();
    expect(text(f)).not.toContain('#348');
    expect(c.draft()).toBe('次の入力');
  });

  it.each(['別の会話の選択', '利用者の切り替え'])('作成後も、%s ではチェックを外す (#454)', (change) => {
    const { f, c, user } = setup();
    todoToggle(f).click();
    c.draft.set('整理');
    c.send();
    f.detectChanges();
    expect(c.todoMode()).toBe(true);
    if (change === '別の会話の選択') c.selectConversation(4);
    else user.set(null);
    f.detectChanges();
    expect(c.todoMode()).toBe(false);
  });

  it.each(['project', 'user', 'destroy'])('%s 変更後の列情報で起票しない', (change) => {
    const meta = new Subject<unknown>();
    const { f, c, user, api } = setup({ boardMeta: vi.fn(() => meta) });
    todoToggle(f).click();
    c.draft.set('整理');
    c.send();
    expect(meta.observed).toBe(true);
    if (change === 'project') f.componentRef.setInput('projectId', 2);
    if (change === 'user') user.set(userOf(2));
    if (change === 'destroy') f.destroy();
    meta.next(todoMeta);
    expect(api.createItem).not.toHaveBeenCalled();
    if (change !== 'destroy') f.detectChanges();
    expect(meta.observed).toBe(false);
  });
});

describe('今日の残り件数', () => {
  const quota = (remaining: number) => ({ limit: 20, used: 20 - remaining, remaining });
  const withDaily = (chat: number, format = 20): AICredits => ({
    ...okCredits,
    daily: { resetAt: '2026-12-25T00:00:00+09:00', chat: quota(chat), format: quota(format) },
  });
  const refusedMessage =
    'AIに聞くのは1日20件までです。12月25日0時（日本時間）から、また使えます。';
  const refused = { status: 429, error: { code: 'ai_daily_limit', message: refusedMessage } };
  const daily = (f: Fixture) => f.nativeElement.querySelector('#ai-chat-daily');
  const errorOf = (f: Fixture) =>
    f.nativeElement.querySelector('p.ai-chat-error')?.textContent?.trim();
  const picture = (id: number) => ({
    id,
    contentType: 'image/png',
    contentUrl: `/api/x/${id}`,
    previewUrl: `blob:p${id}`,
  });
  const paste = (c: ProjectAiChat, count: number) => {
    const files = Array.from(
      { length: count },
      (_, i) => new File(['x'], `${i}.png`, { type: 'image/png' }),
    );
    c.onComposePaste({
      defaultPrevented: false,
      preventDefault: () => undefined,
      clipboardData: { getData: () => '', items: [], files },
    } as unknown as ClipboardEvent);
  };

  beforeEach(() => {
    setAiChatReopenModeReadOverrideForTests('latest');
    URL.createObjectURL = vi.fn(() => 'blob:new');
    URL.revokeObjectURL = vi.fn();
  });
  afterEach(() => {
    setAiChatReopenModeReadOverrideForTests(null);
    TestBed.resetTestingModule();
  });

  it('入力欄と結び、件数が変わっても読み上げない', () => {
    const { f } = setup({ getAICredits: vi.fn(() => of(withDaily(17))) });
    expect(daily(f)?.textContent).toBe('AIに聞く: 今日はあと17件');
    expect(input(f)?.getAttribute('aria-describedby')).toBe('ai-chat-daily');
    expect(daily(f)?.hasAttribute('role')).toBe(false);
    expect(daily(f)?.hasAttribute('aria-live')).toBe(false);
  });

  it('Todo の作成では校正の残りを出し、使い切ったら校正の案内と替える', () => {
    const { f, c } = setup({ getAICredits: vi.fn(() => of(withDaily(17, 5))) });
    todoToggle(f).click();
    f.detectChanges();
    expect(daily(f)?.textContent).toBe('AIでの校正: 今日はあと5件');
    expect(text(f)).toContain('タイトルと説明をAIで校正します');
    c.credits.set(withDaily(17, 0));
    f.detectChanges();
    expect(daily(f)?.textContent).toBe(
      'AIでの校正: 今日の20件は使い切りました。原文のまま作成します。',
    );
    expect(text(f)).not.toContain('タイトルと説明をAIで校正します');
  });

  it('会員登録した人とお試しの合計の上限に達したら、残りの代わりに伝え、校正の案内を出さない', () => {
    const base = withDaily(17, 5).daily!;
    const shared = (daily: Partial<AICredits['daily']>): AICredits => ({
      ...okCredits,
      daily: { ...base, sharedUsedUp: true, ...daily },
    });
    const { f, c } = setup({ getAICredits: vi.fn(() => of(shared({}))) });
    const reached = '今日は、会員登録した人とお試しの合計の上限に達しました。';
    expect(daily(f)?.textContent).toBe(
      `AIに聞く: ${reached}12月25日0時（日本時間）から、また使えます。`,
    );
    todoToggle(f).click();
    for (const credits of [shared({}), shared({ chat: null, format: null })]) {
      c.credits.set(credits);
      f.detectChanges();
      expect(daily(f)?.textContent).toBe(`AIでの校正: ${reached}原文のまま作成します。`);
      expect(text(f)).not.toContain('タイトルと説明をAIで校正します');
    }
  });

  it.each([
    ['上限の無い人', () => of({ ...okCredits, daily: null })],
    ['前の版の応答', () => of(okCredits)],
    ['読み込みの失敗', () => httpError(500)],
  ])('%s では出さず、送れる', (_name, getAICredits) => {
    const { f, c, api } = setup({ getAICredits: vi.fn(getAICredits) });
    expect(daily(f)).toBeNull();
    expect(input(f)?.hasAttribute('aria-describedby')).toBe(false);
    c.draft.set('質問');
    c.send();
    expect(api.postProjectAIChat).toHaveBeenCalledOnce();
  });

  it('AI が使えない案内が出ているときは出さない', () => {
    const { f } = setup({
      getAICredits: vi.fn(() => of({ ...withDaily(17), configured: false })),
    });
    expect(daily(f)).toBeNull();
  });

  it('0 件の表示でも送信は止めない（断るのはサーバー）', () => {
    const { f, c, api } = setup({ getAICredits: vi.fn(() => of(withDaily(0))) });
    expect(daily(f)?.textContent).toContain('12月25日0時（日本時間）から、また使えます。');
    c.draft.set('質問');
    c.send();
    expect(api.postProjectAIChat).toHaveBeenCalledOnce();
  });

  it.each(['成功', '失敗'])('送信の%sの後に読み直し、その間も表示・入力・待機中の送信を止めない', (end) => {
    const reload = new Subject<AICredits>();
    const getAICredits = vi.fn().mockReturnValueOnce(of(withDaily(17))).mockReturnValue(reload);
    const first = new Subject<ProjectAIChatPostResponse>();
    const second = new Subject<ProjectAIChatPostResponse>();
    const postProjectAIChat = vi.fn().mockReturnValueOnce(first).mockReturnValueOnce(second);
    const { f, c } = setup({ getAICredits, postProjectAIChat });
    for (const message of ['一', '二']) {
      c.draft.set(message);
      c.send();
    }
    if (end === '成功') first.next(posted);
    else first.error({ status: 502 });
    f.detectChanges();
    expect(getAICredits).toHaveBeenCalledTimes(2);
    expect(postProjectAIChat).toHaveBeenCalledTimes(2);
    expect(daily(f)?.textContent).toBe('AIに聞く: 今日はあと17件');
    expect(input(f)?.disabled).toBe(false);
    reload.next(withDaily(16));
    f.detectChanges();
    expect(daily(f)?.textContent).toBe('AIに聞く: 今日はあと16件');
  });

  it('読み直しに失敗したら、前の値を残す', () => {
    const getAICredits = vi
      .fn()
      .mockReturnValueOnce(of(withDaily(17)))
      .mockReturnValue(throwError(() => ({ status: 500 })));
    const { f, c } = setup({ getAICredits });
    c.draft.set('質問');
    c.send();
    f.detectChanges();
    expect(getAICredits).toHaveBeenCalledTimes(2);
    expect(daily(f)?.textContent).toBe('AIに聞く: 今日はあと17件');
  });

  it('最初の読み込みを Todo の後の読み直しが追い越しても、入力できるようになる', () => {
    const getAICredits = vi
      .fn()
      .mockReturnValueOnce(new Subject<AICredits>())
      .mockReturnValue(of(withDaily(17)));
    const { c } = setup({ getAICredits });
    expect(c.creditsLoading()).toBe(true);
    c.todoMode.set(true);
    c.draft.set('下書き');
    c.send();
    expect(c.creditsLoading()).toBe(false);
    expect(c.composeInactive()).toBe(false);
  });

  it.each(['成功', '失敗'])('Todo の作成の%sの後も読み直す', (end) => {
    const getAICredits = vi.fn(() => of(withDaily(0, 0)));
    const { f, c, api } = setup({
      getAICredits,
      proofreadItem: vi.fn(() => throwError(() => refused)),
      createItem: vi.fn(() => (end === '成功' ? of({ number: 5 }) : httpError(500))),
    });
    todoToggle(f).click();
    c.draft.set('下書き');
    c.send();
    f.detectChanges();
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ title: '下書き', description: '下書き' }),
    );
    expect(getAICredits).toHaveBeenCalledTimes(2);
    expect(c.credits()).not.toBeNull();
    if (end === '成功') {
      expect(c.todoNotice()).toBe(
        '今日のAIでの校正の上限に達したため、原文でTodo #5 を作成しました。',
      );
    }
  });

  it('断られた文、待機中の文、画像を戻し、待機中の送信は行わない', () => {
    const reply = new Subject<ProjectAIChatPostResponse>();
    const postProjectAIChat = vi.fn(() => reply);
    const { f, c } = setup({ postProjectAIChat });
    c.pendingImages.set([picture(1)]);
    c.draft.set('一');
    c.send();
    c.pendingImages.set([picture(2), picture(3), picture(4), picture(5)]);
    c.draft.set('二');
    c.send();
    c.draft.set('打ちかけ');
    reply.error(refused);
    f.detectChanges();
    expect(c.draft()).toBe('一\n二\n打ちかけ');
    expect(c.pendingImages().map((i) => i.id)).toEqual([1, 2, 3, 4]);
    expect(c.queuedCount()).toBe(0);
    expect(c.sending()).toBe(false);
    expect(postProjectAIChat).toHaveBeenCalledOnce();
    expect(errorOf(f)).toBe(`${refusedMessage}添付は4件までのため、1件を外しました。`);
    expect(vi.mocked(URL.revokeObjectURL).mock.calls).toEqual([['blob:p5']]);
    expect(bodies(f)).toEqual(['要約して', '要約です']);
  });

  it('戻した画像を、もう一度送れる', () => {
    const reply = new Subject<ProjectAIChatPostResponse>();
    const postProjectAIChat = vi.fn().mockReturnValueOnce(reply).mockReturnValue(of(posted));
    const { c } = setup({ postProjectAIChat });
    c.pendingImages.set([picture(1)]);
    c.draft.set('見て');
    c.send();
    reply.error(refused);
    c.send();
    expect(postProjectAIChat).toHaveBeenCalledTimes(2);
    expect(postProjectAIChat.mock.calls[1]).toEqual(postProjectAIChat.mock.calls[0]);
  });

  it('会員登録した人とお試しの合計の上限で断られた文も戻す', () => {
    const error = { code: 'ai_shared_daily_limit', message: '合計の上限です。' };
    const { f, c } = setup({ postProjectAIChat: vi.fn(() => throwError(() => ({ status: 429, error }))) });
    c.draft.set('質問');
    c.send();
    f.detectChanges();
    expect(c.draft()).toBe('質問');
    expect(errorOf(f)).toBe('合計の上限です。');
  });

  it('編集の再送信が断られたら、編集中に戻る', () => {
    const reply = new Subject<ProjectAIChatPostResponse>();
    const { c } = setup({ postProjectAIChat: vi.fn(() => reply) });
    c.startEdit(m1);
    c.draft.set('直した');
    c.send();
    expect(c.editing()).toBe(false);
    reply.error(refused);
    expect(c.draft()).toBe('直した');
    expect(c.editingFromMessageId()).toBe(m1.id);
  });

  it.each(['ai_busy', 'ai_rate_limit', 'ai_credit_limit'])('%s では戻さず、待機中の送信を続ける', (code) => {
    const reply = new Subject<ProjectAIChatPostResponse>();
    const postProjectAIChat = vi.fn().mockReturnValueOnce(reply).mockReturnValue(of(posted));
    const { c } = setup({ postProjectAIChat });
    for (const message of ['一', '二']) {
      c.draft.set(message);
      c.send();
    }
    reply.error({ status: 429, error: { code, message: 'x' } });
    expect(c.draft()).toBe('');
    expect(postProjectAIChat).toHaveBeenCalledTimes(2);
  });

  it('アップロードの途中で画像が戻っても、添付は 4 件を超えない', async () => {
    const reply = new Subject<ProjectAIChatPostResponse>();
    const upload = new Subject<{ id: number; contentType: string; contentUrl: string }>();
    const uploadProjectAIChatImage = vi.fn(() => upload);
    const { f, c } = setup({ postProjectAIChat: vi.fn(() => reply), uploadProjectAIChatImage });
    c.pendingImages.set([1, 2, 3, 4].map(picture));
    c.draft.set('一');
    c.send();
    paste(c, 1);
    await vi.waitFor(() => expect(uploadProjectAIChatImage).toHaveBeenCalledOnce());
    reply.error(refused);
    upload.next({ id: 9, contentType: 'image/png', contentUrl: '/api/x/9' });
    upload.complete();
    await vi.waitFor(() => expect(c.imageBusy()).toBe(false));
    f.detectChanges();
    expect(c.pendingImages().map((i) => i.id)).toEqual([1, 2, 3, 4]);
    expect(URL.createObjectURL).not.toHaveBeenCalled();
    expect(errorOf(f)).toBe(`${refusedMessage}添付は4件までのため、1件を外しました。`);
  });

  it('アップロードの案内が後から出ても、断られた理由を消さない', async () => {
    const reply = new Subject<ProjectAIChatPostResponse>();
    const upload = new Subject<{ id: number; contentType: string; contentUrl: string }>();
    const uploadProjectAIChatImage = vi.fn(() => upload);
    const { f, c } = setup({ postProjectAIChat: vi.fn(() => reply), uploadProjectAIChatImage });
    c.draft.set('一');
    c.send();
    paste(c, 1);
    await vi.waitFor(() => expect(uploadProjectAIChatImage).toHaveBeenCalledOnce());
    reply.error(refused);
    upload.error({ status: 500, error: { error: 'アップロードの失敗' } });
    await vi.waitFor(() => expect(c.imageBusy()).toBe(false));
    f.detectChanges();
    expect(errorOf(f)?.startsWith(refusedMessage)).toBe(true);
    expect(errorOf(f)?.length).toBeGreaterThan(refusedMessage.length);
  });

  it('アップロードが失敗したら、処理中の案内は失敗の文に替わる', async () => {
    const upload = new Subject<{ id: number; contentType: string; contentUrl: string }>();
    const uploadProjectAIChatImage = vi.fn(() => upload);
    const { c } = setup({ uploadProjectAIChatImage });
    paste(c, 1);
    await vi.waitFor(() => expect(uploadProjectAIChatImage).toHaveBeenCalledOnce());
    c.draft.set('一');
    c.send();
    expect(c.error()).toBe(AI_CHAT_IMAGE_BUSY_HINT);
    upload.error({ status: 500 });
    await vi.waitFor(() => expect(c.imageBusy()).toBe(false));
    expect(c.error()).not.toBe('');
    expect(c.error()).not.toContain(AI_CHAT_IMAGE_BUSY_HINT);
  });

  it('画像のアップロード中に編集の再送信が断られたら、画像を送れる新しいメッセージとして戻す', async () => {
    const reply = new Subject<ProjectAIChatPostResponse>();
    const upload = new Subject<{ id: number; contentType: string; contentUrl: string }>();
    const uploadProjectAIChatImage = vi.fn(() => upload);
    const postProjectAIChat = vi.fn(() => reply);
    const { c } = setup({ postProjectAIChat, uploadProjectAIChatImage });
    c.startEdit(m1);
    c.draft.set('直した');
    c.send();
    paste(c, 1);
    await vi.waitFor(() => expect(uploadProjectAIChatImage).toHaveBeenCalledOnce());
    reply.error(refused);
    upload.next({ id: 9, contentType: 'image/png', contentUrl: '/api/x/9' });
    upload.complete();
    await vi.waitFor(() => expect(c.imageBusy()).toBe(false));
    expect(c.draft()).toBe('直した');
    expect(c.editing()).toBe(false);
    c.send();
    expect(postProjectAIChat).toHaveBeenLastCalledWith(1, '直した', 5, 3, undefined, false, [9]);
  });
});
