import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { CommandTemplate } from './command-template';
import { ItemTemplate } from './item-template';
import { ConditionalGetResult, getJSONConditional } from './conditional-get';
import { ItemOrderColumn } from './item-order';
import { WorkspaceListFiltersInput } from './list-filter';
import { Label, LabelInput, LabelPatch } from './label';
import { WorkspaceHeaderMenu } from './header-menu';
import { UserPublic } from './auth';
import {
  BoardData,
  BoardMeta,
  BoardSettings,
  SecurityAuditEvent,
  CardLayout,
  Item,
  ItemComment,
  ItemInput,
  ItemPatch,
  Column,
  HistoryPage,
  Project,
  RoadmapEdit,
  RoadmapView,
  Sprint,
  SprintPatch,
  SprintSummary,
  SprintWeeklyRule,
  normalizeComment,
} from './models';
import { map, Observable } from 'rxjs';
import {
  buildProjectAIChatPostBody,
  postProjectAIChatStream,
  type ProjectAIChatStreamHandlers,
} from './project-ai-chat-stream';

export type { ConditionalGetResult };

export type { ItemOrderColumn };

export type BoardSettingsPatchResponse = {
  settings: BoardSettings;
  items?: Item[];
};

export type FirebasePublicConfig = {
  apiKey: string;
  authDomain: string;
  projectId: string;
};

export type PublicConfig = {
  publicOrigin: string;
  firebase?: FirebasePublicConfig;
};

export type APIKeyPublic = {
  id: number;
  name: string;
  keyPrefix: string;
  createdAt: string;
  lastUsedAt: string | null;
};

export type APIKeyCreated = APIKeyPublic & {
  apiKey: string;
};

export type TrashItem = {
  id: number;
  number: number;
  title: string;
  projectId: number;
  deletedAt: string;
};

export type ItemAttachment = {
  id: number;
  itemId: number;
  commentId?: number;
  field: string;
  contentType: string;
  byteSize: number;
  originalName: string;
  createdAt: string;
};

export type CoveragePackageKind = 'directory' | 'file' | 'component';

/** One breakdown line of a coverage record. `kind` is always set in responses. */
export type CoveragePackage = {
  name: string;
  percent: number;
  kind: CoveragePackageKind;
};

export type CoverageRecord = {
  id: number;
  projectId: number;
  percent: number;
  branch: string;
  commitSha: string;
  note: string;
  packages: CoveragePackage[];
  /** Breakdown line count. On list responses, packages is empty and this signals presence. */
  packageCount: number;
  createdByUserId: number;
  createdByName: string;
  createdAt: string;
};

export type PerfSample = {
  path: string;
  method?: string;
  medianMs: number;
  p95Ms?: number | null;
  ttfbMs?: number | null;
  bytes?: number | null;
  gzipBytes?: number | null;
};

export type PerfRecord = {
  id: number;
  projectId: number;
  label: string;
  note: string | null;
  source: string | null;
  samples: PerfSample[];
  sampleCount: number;
  medianMsAvg: number;
  createdByUserId: number;
  createdByName: string;
  createdAt: string;
};

export type RecurringRule = {
  id: number;
  projectId: number;
  name: string;
  title: string;
  description: string;
  cron: string;
  timezone: string;
  columnId: number;
  enabled: boolean;
  lastFiredAt: string | null;
  createdAt: string;
  updatedAt: string;
};

export type RecurringRuleInput = {
  name: string;
  title: string;
  description?: string;
  cron: string;
  timezone?: string;
  columnId: number;
  enabled?: boolean;
  /** Must match the active project when set (same contract as item create). */
  projectId?: number;
};

export type RecurringRulePatch = {
  name?: string;
  title?: string;
  description?: string;
  cron?: string;
  timezone?: string;
  columnId?: number;
  enabled?: boolean;
};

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

export type WeeklyReportFields = {
  accomplishments: string;
  nextWeek: string;
  blockers: string;
};

export type WeeklyReport = {
  weekStart: string;
  fields: WeeklyReportFields;
  updatedAt?: string;
};

export type WeeklyReportSuggestion = {
  number: number;
  title: string;
};

export type AIUsage = {
  requestCount: number;
  inputTokens: number;
  outputTokens: number;
  configured: boolean;
};

export type AICredits = {
  limitTokens: number | null;
  usedTokens: number;
  remainingTokens: number | null;
  unlimited: boolean;
  approximate: boolean;
  period: string;
  configured: boolean;
};

@Injectable({ providedIn: 'root' })
export class Api {
  private readonly http = inject(HttpClient);
  publicConfig() {
    return this.http.get<PublicConfig>('/api/public-config');
  }
  me() {
    return this.http.get<UserPublic>('/api/auth/me');
  }
  login(loginName: string, password: string) {
    return this.http.post<UserPublic>('/api/auth/login', { loginName, password });
  }
  firebaseLogin(idToken: string) {
    return this.http.post<UserPublic>('/api/auth/firebase', { idToken });
  }
  listAPIKeys() {
    return this.http.get<APIKeyPublic[]>('/api/users/me/api-keys');
  }
  createAPIKey(name: string) {
    return this.http.post<APIKeyCreated>('/api/users/me/api-keys', { name });
  }
  revokeAPIKey(id: number) {
    return this.http.delete(`/api/users/me/api-keys/${id}`, { responseType: 'text' });
  }
  logout() {
    return this.http.post('/api/auth/logout', {}, { responseType: 'text' });
  }
  logoutAll() {
    return this.http.post('/api/auth/logout-all', {}, { responseType: 'text' });
  }
  changePassword(currentPassword: string, newPassword: string) {
    return this.http.post<UserPublic>('/api/auth/change-password', {
      currentPassword,
      newPassword,
    });
  }
  listUsers() {
    return this.http.get<UserPublic[]>('/api/users');
  }
  createUser(input: {
    loginName: string;
    password: string;
    displayName: string;
    role?: string;
  }) {
    return this.http.post<UserPublic>('/api/users', input);
  }
  patchUser(
    id: number,
    patch: { displayName?: string; role?: string; disabled?: boolean; password?: string },
  ) {
    return this.http.patch<UserPublic>(`/api/users/${id}`, patch);
  }
  board(projectId?: number) {
    const params =
      projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.get<BoardData>('/api/board', params ? { params } : {});
  }
  boardConditional(
    projectId?: number,
    etag?: string | null,
  ): Observable<ConditionalGetResult<BoardData>> {
    return getJSONConditional<BoardData>(this.http, '/api/board', { projectId, etag });
  }
  /** Columns and settings only (no items). Use this when a screen does not need the items. */
  boardMeta() {
    return this.http.get<BoardMeta>('/api/board/meta');
  }
  /** boardMeta() with If-None-Match: a 304 is mapped to notModified (backlog polling). */
  boardMetaConditional(etag?: string | null): Observable<ConditionalGetResult<BoardMeta>> {
    return getJSONConditional<BoardMeta>(this.http, '/api/board/meta', { etag });
  }
  patchBoardSettings(body: {
    cardLayout?: CardLayout;
    mobileBoardColumnId?: number;
    activeProjectId?: number;
    passwordMaxAgeDays?: number;
  }) {
    const payload: {
      cardLayout?: CardLayout;
      mobileBoardColumnId?: number;
      activeProjectId?: number;
      passwordMaxAgeDays?: number;
    } = {};
    if (body.cardLayout !== undefined) payload.cardLayout = body.cardLayout;
    if (body.mobileBoardColumnId !== undefined) {
      payload.mobileBoardColumnId = body.mobileBoardColumnId;
    }
    if (body.activeProjectId !== undefined) payload.activeProjectId = body.activeProjectId;
    if (body.passwordMaxAgeDays !== undefined) {
      payload.passwordMaxAgeDays = body.passwordMaxAgeDays;
    }
    return this.http.patch<BoardSettingsPatchResponse>('/api/board/settings', payload);
  }
  listProjects() {
    return this.http.get<{ projects: Project[] }>('/api/projects');
  }
  createProject(name: string) {
    return this.http.post<Project>('/api/projects', { name });
  }
  patchProject(
    id: number,
    body: {
      name?: string;
      roadmapView?: RoadmapView;
      roadmapEdit?: RoadmapEdit;
      drawMyMapEmbedUrl?: string | null;
      repositoryUrl?: string | null;
    },
  ) {
    return this.http.patch<Project>(`/api/projects/${id}`, body);
  }
  deleteProject(id: number) {
    return this.http.delete<void>(`/api/projects/${id}`);
  }
  reorderProjects(projectIds: number[]) {
    return this.http.put<{ projects: Project[] }>('/api/projects/order', { projectIds });
  }
  itemByNumber(number: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.get<Item>(`/api/items/by-number/${number}`, params ? { params } : {});
  }
  /** itemByNumber with If-None-Match: a 304 is mapped to notModified (detail / solution polling). */
  itemByNumberConditional(
    number: number,
    projectId?: number,
    etag?: string | null,
  ): Observable<ConditionalGetResult<Item>> {
    return getJSONConditional<Item>(this.http, `/api/items/by-number/${number}`, {
      projectId,
      etag,
    });
  }
  history(number: number, before = 0, projectId?: number) {
    const params: Record<string, string> = {};
    if (before) params['before'] = String(before);
    if (projectId && projectId > 0) params['projectId'] = String(projectId);
    return this.http.get<HistoryPage>(`/api/items/by-number/${number}/history`, {
      params: Object.keys(params).length ? params : {},
    });
  }
  listComments(number: number, projectId?: number, before?: number) {
    const params: Record<string, string> = {};
    if (projectId && projectId > 0) params['projectId'] = String(projectId);
    if (before && before > 0) params['before'] = String(before);
    return this.http
      .get<{ comments: ItemComment[]; nextBefore: number }>(
        `/api/items/by-number/${number}/comments`,
        { params },
      )
      .pipe(
        map((res) => ({
          comments: (res.comments ?? []).map((c) => normalizeComment(c)),
          nextBefore: res.nextBefore ?? 0,
        })),
      );
  }
  createComment(
    number: number,
    input: { body: string },
    projectId?: number,
  ) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http
      .post<ItemComment>(`/api/items/by-number/${number}/comments`, input, params ? { params } : {})
      .pipe(map((c) => normalizeComment(c)));
  }
  updateComment(
    number: number,
    id: number,
    patch: { body: string },
    projectId?: number,
  ) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    const body = { body: patch.body };
    return this.http
      .patch<ItemComment>(
        `/api/items/by-number/${number}/comments/${id}`,
        body,
        params ? { params } : {},
      )
      .pipe(map((c) => normalizeComment(c)));
  }
  deleteComment(number: number, id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.delete<void>(
      `/api/items/by-number/${number}/comments/${id}`,
      params ? { params } : {},
    );
  }
  /** 呼び出したユーザー自身の、そのプロジェクトでいちばん新しい会話（メッセージは古い順） */
  getLatestProjectAIChat(projectId: number) {
    return this.http.get<Partial<ProjectAIChatView>>(`/api/projects/${projectId}/ai-chat`).pipe(
      map((res): ProjectAIChatView => {
        const conversation = res.conversation ?? null;
        // 会話の無いメッセージは、どの会話のものとも言えないので出さない
        return { conversation, messages: conversation ? (res.messages ?? []) : [] };
      }),
    );
  }
  /** 呼び出したユーザー自身の、そのプロジェクトの会話（更新の新しい順） */
  listProjectAIConversations(projectId: number) {
    return this.http
      .get<{ conversations?: ProjectAIConversation[] }>(
        `/api/projects/${projectId}/ai-conversations`,
      )
      .pipe(map((res) => res.conversations ?? []));
  }
  getProjectAIConversation(projectId: number, conversationId: number) {
    return this.http.get<ProjectAIConversationView>(
      `/api/projects/${projectId}/ai-conversations/${conversationId}`,
    );
  }
  deleteProjectAIConversation(projectId: number, conversationId: number) {
    return this.http.delete<void>(`/api/projects/${projectId}/ai-conversations/${conversationId}`);
  }
  /** 提案の状態だけを変える（確保・破棄・解放・作成の結果の記録）。409 は本文に現在の提案 */
  updateProjectAIProposal(projectId: number, proposalId: number, body: ProjectAIProposalUpdate) {
    return this.http.patch<ProjectAIProposal>(
      `/api/projects/${projectId}/ai-proposals/${proposalId}`,
      body,
    );
  }
  /**
   * conversation は続ける会話の ID か、新しい会話を作る 'new'。
   * focusItemNumber はアイテム詳細から送るときだけ付ける。
   * replaceFromMessageId は直前 user メッセージの編集再送信時だけ付ける（conversation は ID 必須）。
   * crossProjectSearch は常に boolean で送る（サーバがツール範囲の正とする）。
   */
  postProjectAIChat(
    projectId: number,
    message: string,
    conversation: ConversationRef,
    focusItemNumber?: number,
    replaceFromMessageId?: number,
    crossProjectSearch = false,
    imageIds?: number[],
  ) {
    const body = buildProjectAIChatPostBody(
      message,
      conversation,
      focusItemNumber,
      replaceFromMessageId,
      crossProjectSearch,
      imageIds,
    );
    return this.http.post<ProjectAIChatPostResponse>(`/api/projects/${projectId}/ai-chat`, body);
  }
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
  ) {
    const body = buildProjectAIChatPostBody(
      message,
      conversation,
      focusItemNumber,
      replaceFromMessageId,
      crossProjectSearch,
      imageIds,
    );
    return postProjectAIChatStream(projectId, body, handlers, signal);
  }
  uploadProjectAIChatImage(projectId: number, file: File) {
    const body = new FormData();
    body.append('file', file, file.name);
    return this.http.post<ProjectAIChatImage>(`/api/projects/${projectId}/ai-chat-images`, body);
  }
  getProjectAIChatImageContent(projectId: number, imageId: number) {
    return this.http.get(`/api/projects/${projectId}/ai-chat-images/${imageId}/content`, {
      responseType: 'blob',
      observe: 'response',
    });
  }
  getAIUsage() {
    return this.http.get<AIUsage>('/api/ai/usage');
  }
  getAICredits() {
    return this.http.get<AICredits>('/api/ai/credits');
  }
  putAICredits(body: { limitTokens: number | null }) {
    return this.http.put<AICredits>('/api/ai/credits', body);
  }
  getSecurityAudit(limit = 50) {
    return this.http.get<{ events: SecurityAuditEvent[] }>('/api/security-audit', {
      params: { limit: String(limit) },
    });
  }
  listAttachments(number: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http
      .get<{ attachments: ItemAttachment[] }>(
        `/api/items/by-number/${number}/attachments`,
        params ? { params } : {},
      )
      .pipe(map((res) => res.attachments ?? []));
  }
  attachmentsFromAIChatImages(
    number: number,
    imageIds: number[],
    projectId?: number,
  ) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.post<{ attached: number; failed: number }>(
      `/api/items/by-number/${number}/attachments/from-ai-chat-images`,
      { imageIds },
      params ? { params } : {},
    );
  }
  uploadAttachment(
    number: number,
    file: File,
    field: 'description' | 'solution' | 'comment',
    projectId?: number,
    commentId?: number,
  ) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    const body = new FormData();
    body.append('file', file, file.name);
    body.append('field', field);
    if (commentId != null && commentId > 0) {
      body.append('commentId', String(commentId));
    }
    return this.http.post<ItemAttachment>(
      `/api/items/by-number/${number}/attachments`,
      body,
      params ? { params } : {},
    );
  }
  deleteAttachment(number: number, id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.delete<void>(
      `/api/items/by-number/${number}/attachments/${id}`,
      params ? { params } : {},
    );
  }
  prTitles(urls: string[]) {
    return this.http.post<{ titles: Record<string, string> }>('/api/pr-titles', { urls });
  }
  linkPreviews(urls: string[]) {
    return this.http.post<{
      previews: Record<string, { ok: boolean; title?: string }>;
    }>('/api/link-previews', { urls });
  }
  createColumn(name: string) {
    return this.http.post<Column>('/api/columns', { name });
  }
  reorderColumns(columnIds: number[]) {
    return this.http.put<{ columns: Column[] }>('/api/columns/order', { columnIds });
  }
  reorderItems(columns: ItemOrderColumn[]) {
    return this.http.put<{ items: Item[] }>('/api/items/order', { columns });
  }
  backlog(projectId?: number) {
    const params =
      projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.get<{ items: Item[] }>('/api/backlog', params ? { params } : {});
  }
  backlogConditional(
    projectId?: number,
    etag?: string | null,
  ): Observable<ConditionalGetResult<{ items: Item[] }>> {
    return getJSONConditional<{ items: Item[] }>(this.http, '/api/backlog', {
      projectId,
      etag,
    });
  }
  reorderBacklog(itemIds: number[]) {
    return this.http.put<{ items: Item[] }>('/api/backlog/order', { itemIds });
  }
  createItem(input: ItemInput) {
    return this.http.post<Item>('/api/items', input);
  }
  updateItem(id: number, input: ItemPatch) {
    return this.http.patch<Item>(`/api/items/${id}`, input);
  }
  patchItemAcl(
    id: number,
    body: {
      viewAccess: 'public' | 'open' | 'restricted';
      editAccess: 'open' | 'restricted';
      viewUserIds: number[];
      editUserIds: number[];
    },
  ) {
    return this.http.patch<Item>(`/api/items/${id}/acl`, body);
  }
  updateAssigneeByNumber(number: number, assignee: string, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.patch<Item>(
      `/api/items/by-number/${number}/assignee`,
      { assignee },
      params ? { params } : {},
    );
  }
  deleteItem(id: number) {
    return this.http.delete<void>(`/api/items/${id}`);
  }
  listSprints(projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.get<{ sprints: SprintSummary[] }>('/api/sprints', params ? { params } : {});
  }
  createSprint(input: {
    name: string;
    goal?: string;
    startDate: string;
    endDate?: string | null;
    weekly?: boolean;
    projectId?: number;
  }) {
    type CreateBody = {
      name: string;
      startDate: string;
      goal?: string;
      endDate?: string;
      weekly?: boolean;
      projectId?: number;
    };
    const body: CreateBody = {
      name: input.name,
      startDate: input.startDate,
    };
    if (input.weekly) {
      body.weekly = true;
    } else if (input.endDate !== undefined && input.endDate !== null) {
      body.endDate = input.endDate;
    }
    if (input.goal !== undefined) body.goal = input.goal;
    if (input.projectId !== undefined && input.projectId > 0) body.projectId = input.projectId;
    return this.http.post<Sprint>('/api/sprints', body);
  }
  listSprintWeeklyRules(projectId: number) {
    return this.http.get<{ rules: SprintWeeklyRule[] }>('/api/sprint-weekly-rules', {
      params: { projectId: String(projectId) },
    });
  }
  disableSprintWeeklyRule(ruleId: number, projectId: number) {
    return this.http.patch<SprintWeeklyRule>(`/api/sprint-weekly-rules/${ruleId}`, { enabled: false }, {
      params: { projectId: String(projectId) },
    });
  }
  getSprint(id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.get<Sprint>(`/api/sprints/${id}`, params ? { params } : {});
  }
  patchSprint(id: number, patch: SprintPatch, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    const body: Record<string, unknown> = {};
    if (patch.name !== undefined) body['name'] = patch.name;
    if (patch.goal !== undefined) body['goal'] = patch.goal;
    if (patch.startDate !== undefined) body['startDate'] = patch.startDate;
    if (patch.endDate !== undefined) body['endDate'] = patch.endDate;
    if (patch.velocity !== undefined) body['velocity'] = patch.velocity;
    return this.http.patch<Sprint>(`/api/sprints/${id}`, body, params ? { params } : {});
  }
  deleteSprint(id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.delete<void>(`/api/sprints/${id}`, params ? { params } : {});
  }
  replaceSprintItems(id: number, itemIds: number[], projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.put<Sprint>(
      `/api/sprints/${id}/items`,
      { itemIds },
      params ? { params } : {},
    );
  }
  activateSprint(id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.post<Sprint>(
      `/api/sprints/${id}/activate`,
      {},
      params ? { params } : {},
    );
  }
  completeSprint(id: number, velocity?: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    const body = velocity !== undefined ? { velocity } : {};
    return this.http.post<Sprint>(
      `/api/sprints/${id}/complete`,
      body,
      params ? { params } : {},
    );
  }
  listTrash(projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.get<{ items: TrashItem[] }>('/api/trash', params ? { params } : {});
  }
  getCoverageRecord(id: number, projectId: number) {
    return this.http.get<CoverageRecord>(`/api/coverage-records/${id}`, {
      params: { projectId: String(projectId) },
    });
  }

  listCoverageRecords(projectId: number) {
    return this.http.get<{ items: CoverageRecord[] }>('/api/coverage-records', {
      params: { projectId: String(projectId) },
    });
  }
  deleteCoverageRecord(id: number, projectId: number) {
    return this.http.delete<void>(`/api/coverage-records/${id}`, {
      params: { projectId: String(projectId) },
    });
  }
  listPerfRecords(projectId: number) {
    return this.http.get<{ items: PerfRecord[] }>('/api/perf-records', {
      params: { projectId: String(projectId) },
    });
  }
  getPerfRecord(id: number, projectId: number) {
    return this.http.get<PerfRecord>(`/api/perf-records/${id}`, {
      params: { projectId: String(projectId) },
    });
  }
  deletePerfRecord(id: number, projectId: number) {
    return this.http.delete<void>(`/api/perf-records/${id}`, {
      params: { projectId: String(projectId) },
    });
  }
  listArchivedItems(
    projectId?: number,
    opts?: { limit?: number; before?: number },
  ) {
    const params: Record<string, string> = {};
    if (projectId && projectId > 0) params['projectId'] = String(projectId);
    if (opts?.limit && opts.limit > 0) params['limit'] = String(opts.limit);
    if (opts?.before && opts.before > 0) params['before'] = String(opts.before);
    return this.http.get<{ items: Item[]; nextBefore: number }>('/api/archive', {
      params,
    });
  }
  restoreArchivedItem(id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.post<Item>(
      `/api/items/${id}/unarchive`,
      {},
      params ? { params } : {},
    );
  }
  restoreItem(id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.post<Item>(
      `/api/items/${id}/restore`,
      {},
      params ? { params } : {},
    );
  }
  hardDeleteTrashItem(id: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.delete<void>(`/api/trash/${id}`, params ? { params } : {});
  }
  purgeTrash() {
    return this.http.post<{ purged: number }>('/api/trash/purge', {});
  }
  listRecurringRules() {
    return this.http.get<{ rules: RecurringRule[] }>('/api/recurring-rules');
  }
  createRecurringRule(input: RecurringRuleInput) {
    return this.http.post<RecurringRule>('/api/recurring-rules', input);
  }
  patchRecurringRule(id: number, patch: RecurringRulePatch) {
    return this.http.patch<RecurringRule>(`/api/recurring-rules/${id}`, patch);
  }
  deleteRecurringRule(id: number) {
    return this.http.delete<void>(`/api/recurring-rules/${id}`);
  }
  listCommandTemplates() {
    return this.http.get<{ templates: CommandTemplate[] }>('/api/command-templates');
  }
  createCommandTemplate(input: { name: string; template: string }) {
    return this.http.post<CommandTemplate>('/api/command-templates', input);
  }
  updateCommandTemplate(id: number, input: { name?: string; template?: string }) {
    return this.http.patch<CommandTemplate>(`/api/command-templates/${id}`, input);
  }
  deleteCommandTemplate(id: number) {
    return this.http.delete<void>(`/api/command-templates/${id}`);
  }
  listItemTemplates(projectId: number) {
    return this.http.get<{ templates: ItemTemplate[] }>('/api/item-templates', {
      params: { projectId: String(projectId) },
    });
  }
  createItemTemplate(
    projectId: number,
    input: { name: string; titleTemplate: string; descriptionTemplate: string },
  ) {
    return this.http.post<ItemTemplate>('/api/item-templates', input, {
      params: { projectId: String(projectId) },
    });
  }
  updateItemTemplate(
    projectId: number,
    id: number,
    input: { name?: string; titleTemplate?: string; descriptionTemplate?: string },
  ) {
    return this.http.patch<ItemTemplate>(`/api/item-templates/${id}`, input, {
      params: { projectId: String(projectId) },
    });
  }
  deleteItemTemplate(projectId: number, id: number) {
    return this.http.delete<void>(`/api/item-templates/${id}`, {
      params: { projectId: String(projectId) },
    });
  }
  reorderItemTemplates(projectId: number, templateIds: number[]) {
    return this.http.put<{ templates: ItemTemplate[] }>(
      '/api/item-templates/order',
      { templateIds },
      { params: { projectId: String(projectId) } },
    );
  }
  listItemCommandTemplatesByNumber(number: number, projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.get<{ templates: CommandTemplate[] }>(
      `/api/items/by-number/${number}/command-templates`,
      params ? { params } : {},
    );
  }
  replaceItemCommandTemplatesByNumber(number: number, templateIds: number[], projectId?: number) {
    const params = projectId && projectId > 0 ? { projectId: String(projectId) } : undefined;
    return this.http.put<{ templates: CommandTemplate[] }>(
      `/api/items/by-number/${number}/command-templates`,
      { templateIds },
      params ? { params } : {},
    );
  }
  listCommandTemplateDefaults() {
    return this.http.get<{ templateIds: number[] }>('/api/command-template-defaults');
  }
  replaceCommandTemplateDefaults(templateIds: number[]) {
    return this.http.put<{ templateIds: number[] }>('/api/command-template-defaults', {
      templateIds,
    });
  }
  applyCommandTemplatesToAllItems(templateIds: number[]) {
    return this.http.post<void>('/api/command-templates/apply-to-all-items', { templateIds });
  }
  listFilter() {
    return this.http.get<WorkspaceListFiltersInput>('/api/list-filter');
  }
  putListFilter(filter: WorkspaceListFiltersInput) {
    return this.http.put<WorkspaceListFiltersInput>('/api/list-filter', filter);
  }
  listLabels() {
    return this.http.get<{ labels: Label[] }>('/api/labels');
  }
  createLabel(input: LabelInput) {
    return this.http.post<Label>('/api/labels', input);
  }
  updateLabel(id: number, patch: LabelPatch) {
    return this.http.patch<Label>(`/api/labels/${id}`, patch);
  }
  deleteLabel(id: number) {
    return this.http.delete<void>(`/api/labels/${id}`);
  }
  headerMenu() {
    return this.http.get<WorkspaceHeaderMenu>('/api/header-menu');
  }
  putHeaderMenu(menu: WorkspaceHeaderMenu) {
    return this.http.put<WorkspaceHeaderMenu>('/api/header-menu', menu);
  }
  getWeeklyReport(weekStart: string) {
    return this.http.get<WeeklyReport>('/api/weekly-reports', {
      params: { weekStart },
    });
  }
  putWeeklyReport(weekStart: string, fields: WeeklyReportFields) {
    return this.http.put<WeeklyReport>('/api/weekly-reports', { fields }, { params: { weekStart } });
  }
  listWeeklyReportSuggestions(weekStart: string) {
    return this.http.get<{ suggestions: WeeklyReportSuggestion[] }>('/api/weekly-reports/suggestions', {
      params: { weekStart },
    });
  }
  getRoadmapEmbed(projectId: number) {
    return this.http.get<{ embedUrl: string | null }>('/api/roadmap-embed', {
      params: { projectId: String(projectId) },
    });
  }
  downloadRoadmapExport(projectId: number) {
    return this.http.get('/api/roadmap-export', {
      params: { projectId: String(projectId) },
      responseType: 'blob',
      observe: 'response',
    });
  }
}
