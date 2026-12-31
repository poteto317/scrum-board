import type { HttpClient } from '@angular/common/http';
import { map } from 'rxjs';
import {
  buildProjectAIChatPostBody,
  postProjectAIChatStream,
  type ProjectAIChatStreamHandlers,
} from './project-ai-chat-stream';

export type ProjectAIConversation = {
  id: number;
  projectId: number;
  title: string;
  createdAt: string;
  updatedAt: string;
};

/** チャット user メッセージに付く画像参照（assistant には付かない）。 */
export type ProjectAIChatImageRef = {
  id: number;
  contentType: string;
  contentUrl: string;
};

/** 先アップロードした compose 画像（未紐づけ含む）。 */
export type ProjectAIChatImage = ProjectAIChatImageRef & {
  byteSize: number;
  createdAt: string;
};

export type ProjectAIMessage = {
  id: number;
  projectId: number;
  conversationId: number;
  role: 'user' | 'assistant';
  body: string;
  inputTokens?: number;
  outputTokens?: number;
  createdAt: string;
  /** user メッセージの画像（無ければ省略） */
  images?: ProjectAIChatImageRef[];
  /** 回答の提案（assistant だけ。無ければ省略） */
  proposals?: ProjectAIProposal[];
};

export type ProjectAIProposalKind =
  | 'status_change'
  | 'description_edit'
  | 'item_create'
  | 'column_create'
  | 'recurring_create'
  | 'recurring_set_enabled'
  | 'recurring_delete';

export type ProjectAIProposalState = 'pending' | 'applied' | 'dismissed';

/** AI の提案。適用は、利用者がボタンを押したときに、既存のアイテムの API で行う */
export type ProjectAIProposal = {
  id: number;
  messageId: number;
  kind: ProjectAIProposalKind;
  state: ProjectAIProposalState;
  itemNumber?: number;
  itemTitle?: string;
  columnId?: number;
  columnName?: string;
  title?: string;
  description?: string;
  baseDescription?: string;
  recurringName?: string;
  cron?: string;
  timezone?: string;
  recurringRuleId?: number;
  createdItemNumber?: number;
  createdRecurringRuleId?: number;
  targetEnabled?: boolean;
  baseEnabled?: boolean;
  /** 同一 turn のユーザー発話にリンクしたチャット画像（item_create） */
  sourceImageIds?: number[];
  createdAt: string;
  updatedAt: string;
};

export type ProjectAIProposalUpdate = {
  state: ProjectAIProposalState;
  createdItemNumber?: number;
  createdRecurringRuleId?: number;
};

/** 会話の指定。保存済みは ID、まだ保存されていない新しい会話は 'new' */
export type ConversationRef = number | 'new';

/** いちばん新しい会話とそのやりとり。会話が 1 つも無ければ conversation は null */
export type ProjectAIChatView = {
  conversation: ProjectAIConversation | null;
  messages: ProjectAIMessage[];
};

export type ProjectAIConversationView = {
  conversation: ProjectAIConversation;
  messages: ProjectAIMessage[];
};

export type ProjectAIChatPostResponse = {
  conversation: ProjectAIConversation;
  assistant: ProjectAIMessage;
  messages: ProjectAIMessage[];
};

export type AIUsage = {
  requestCount: number;
  inputTokens: number;
  outputTokens: number;
  configured: boolean;
};

/** 1 日の上限と、今日の件数（呼び出した人の 1 種類分か、会員登録した人とお試しの合計） */
export type AIDailyQuota = { limit: number; used: number; remaining: number };

/** 今日の残り。上限の無い種類は null。resetAt は、使った件数が 0 に戻る時刻 */
export type AIDaily = {
  resetAt: string;
  chat: AIDailyQuota | null;
  format: AIDailyQuota | null;
  /** 会員登録した人とお試しの人の、合計の上限に達したか。前の版のサーバーの応答には無い */
  sharedUsedUp?: boolean;
};

/** どの会社の AI に聞くか */
export type AIProvider = 'claude' | 'openai';

export type AIChatModel = { provider: AIProvider; model: string };

export type AICredits = {
  limitTokens: number | null;
  usedTokens: number;
  remainingTokens: number | null;
  unlimited: boolean;
  approximate: boolean;
  period: string;
  /** どれかの AI に聞けるか */
  configured: boolean;
  /** 「AIに聞く」で選べるもの。先頭が既定。前の版のサーバーの応答には無い */
  chatModels?: AIChatModel[];
  /** 本人の設定用。非表示のモデルも含む。 */
  availableChatModels?: AIChatModel[];
  /** 管理者が共有の OpenAI キーを保存できる場合だけ true */
  canSaveClaudeKey?: boolean;
  canSaveOpenAIKey?: boolean;
  /** 校正が使えるか（AI での起票には Claude の鍵が必要）。前の版のサーバーの応答には無い */
  formatConfigured?: boolean;
  /** 1 日の上限が掛からない人は null。前の版のサーバーの応答には無い */
  daily?: AIDaily | null;
  /** 会員登録した人とお試しの人の、今日の合計。管理者以外は null。前の版のサーバーの応答には無い */
  selfSignUpDaily?: AIDailyQuota | null;
};

export function aiApi(http: HttpClient) {
  return {
    /** 呼び出したユーザー自身の、そのプロジェクトでいちばん新しい会話（メッセージは古い順） */
    getLatestProjectAIChat(projectId: number) {
      return http.get<Partial<ProjectAIChatView>>(`/api/projects/${projectId}/ai-chat`).pipe(
        map((res): ProjectAIChatView => {
          const conversation = res.conversation ?? null;
          // 会話の無いメッセージは、どの会話のものとも言えないので出さない
          return { conversation, messages: conversation ? (res.messages ?? []) : [] };
        }),
      );
    },
    /** 呼び出したユーザー自身の、そのプロジェクトの会話（更新の新しい順） */
    listProjectAIConversations(projectId: number) {
      return http
        .get<{ conversations?: ProjectAIConversation[] }>(
          `/api/projects/${projectId}/ai-conversations`,
        )
        .pipe(map((res) => res.conversations ?? []));
    },
    getProjectAIConversation(projectId: number, conversationId: number) {
      return http.get<ProjectAIConversationView>(
        `/api/projects/${projectId}/ai-conversations/${conversationId}`,
      );
    },
    deleteProjectAIConversation(projectId: number, conversationId: number) {
      return http.delete<void>(`/api/projects/${projectId}/ai-conversations/${conversationId}`);
    },
    /** 提案の状態だけを変える（確保・破棄・解放・作成の結果の記録）。409 は本文に現在の提案 */
    updateProjectAIProposal(projectId: number, proposalId: number, body: ProjectAIProposalUpdate) {
      return http.patch<ProjectAIProposal>(
        `/api/projects/${projectId}/ai-proposals/${proposalId}`,
        body,
      );
    },
    /**
     * conversation は続ける会話の ID か、新しい会話を作る 'new'。
     * focusItemNumber はアイテム詳細から送るときだけ付ける。
     * replaceFromMessageId は直前 user メッセージの編集再送信時だけ付ける（conversation は ID 必須）。
     * crossProjectSearch は常に boolean で送る（サーバがツール範囲の正とする）。
     * provider は聞く AI。付けなければサーバーの既定。
     */
    postProjectAIChat(
      projectId: number,
      message: string,
      conversation: ConversationRef,
      focusItemNumber?: number,
      replaceFromMessageId?: number,
      crossProjectSearch = false,
      imageIds?: number[],
      provider?: AIProvider,
      model?: string,
    ) {
      const body = buildProjectAIChatPostBody(
        message,
        conversation,
        focusItemNumber,
        replaceFromMessageId,
        crossProjectSearch,
        imageIds,
        provider,
        model,
      );
      return http.post<ProjectAIChatPostResponse>(`/api/projects/${projectId}/ai-chat`, body);
    },
    /** SSE streaming POST (see project-ai-chat-stream.ts). */
    postProjectAIChatStream(
      projectId: number,
      message: string,
      conversation: ConversationRef,
      handlers: ProjectAIChatStreamHandlers,
      focusItemNumber?: number,
      replaceFromMessageId?: number,
      crossProjectSearch = false,
      signal?: AbortSignal,
      imageIds?: number[],
      provider?: AIProvider,
      model?: string,
    ) {
      const body = buildProjectAIChatPostBody(
        message,
        conversation,
        focusItemNumber,
        replaceFromMessageId,
        crossProjectSearch,
        imageIds,
        provider,
        model,
      );
      return postProjectAIChatStream(projectId, body, handlers, signal);
    },
    uploadProjectAIChatImage(projectId: number, file: File) {
      const body = new FormData();
      body.append('file', file, file.name);
      return http.post<ProjectAIChatImage>(`/api/projects/${projectId}/ai-chat-images`, body);
    },
    getProjectAIChatImageContent(projectId: number, imageId: number) {
      return http.get(`/api/projects/${projectId}/ai-chat-images/${imageId}/content`, {
        responseType: 'blob',
        observe: 'response',
      });
    },
    getAIUsage() {
      return http.get<AIUsage>('/api/ai/usage');
    },
    saveChatModels(expectedUserId: number, models: (AIChatModel & { visible: boolean })[]) {
      return http.put<void>('/api/ai/chat-models', { expectedUserId, models });
    },
    getAIKeyStatus(provider: 'claude' | 'openai') {
      return http.get<{ status: 'active' | 'invalid' | 'missing' | 'unknown' | 'disabled' }>(`/api/ai/${provider}-key`);
    },
    saveAIKey(provider: 'claude' | 'openai', key: string) {
      return http.put<void>(`/api/ai/${provider}-key`, { key });
    },
    getAICredits() {
      return http.get<AICredits>('/api/ai/credits');
    },
    putAICredits(body: { limitTokens: number | null }) {
      return http.put<AICredits>('/api/ai/credits', body);
    },
  };
}
