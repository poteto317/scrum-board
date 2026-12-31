import type { HttpClient } from '@angular/common/http';
import { map, Observable } from 'rxjs';
import type { AIProvider } from './api-ai';
import { projectQuery } from './api-query';
import { ConditionalGetResult, getJSONConditional } from './conditional-get';
import { Item, ItemComment, ItemInput, ItemPatch, HistoryPage, normalizeComment } from './models';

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

export function itemApi(http: HttpClient) {
  return {
    item(id: number) {
      return http.get<Item>(`/api/items/${id}`);
    },
    itemByNumber(number: number, projectId?: number) {
      return http.get<Item>(`/api/items/by-number/${number}`, projectQuery(projectId));
    },
    /** itemByNumber with If-None-Match: a 304 is mapped to notModified (detail / solution polling). */
    itemByNumberConditional(
      number: number,
      projectId?: number,
      etag?: string | null,
    ): Observable<ConditionalGetResult<Item>> {
      return getJSONConditional<Item>(http, `/api/items/by-number/${number}`, {
        projectId,
        etag,
      });
    },
    history(number: number, before = 0, projectId?: number) {
      const params: Record<string, string> = {};
      if (before) params['before'] = String(before);
      Object.assign(params, projectQuery(projectId).params);
      return http.get<HistoryPage>(`/api/items/by-number/${number}/history`, {
        params: Object.keys(params).length ? params : {},
      });
    },
    listComments(number: number, projectId?: number, before?: number) {
      const params: Record<string, string> = {};
      Object.assign(params, projectQuery(projectId).params);
      if (before && before > 0) params['before'] = String(before);
      return http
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
    },
    createComment(number: number, input: { body: string }, projectId?: number) {
      return http
        .post<ItemComment>(
          `/api/items/by-number/${number}/comments`,
          input,
          projectQuery(projectId),
        )
        .pipe(map((c) => normalizeComment(c)));
    },
    updateComment(number: number, id: number, patch: { body: string }, projectId?: number) {
      const body = { body: patch.body };
      return http
        .patch<ItemComment>(
          `/api/items/by-number/${number}/comments/${id}`,
          body,
          projectQuery(projectId),
        )
        .pipe(map((c) => normalizeComment(c)));
    },
    deleteComment(number: number, id: number, projectId?: number) {
      return http.delete<void>(
        `/api/items/by-number/${number}/comments/${id}`,
        projectQuery(projectId),
      );
    },
    listAttachments(number: number, projectId?: number) {
      return http
        .get<{ attachments: ItemAttachment[] }>(
          `/api/items/by-number/${number}/attachments`,
          projectQuery(projectId),
        )
        .pipe(map((res) => res.attachments ?? []));
    },
    attachmentsFromAIChatImages(number: number, imageIds: number[], projectId?: number) {
      return http.post<{ attached: number; failed: number; message?: string }>(
        `/api/items/by-number/${number}/attachments/from-ai-chat-images`,
        { imageIds },
        projectQuery(projectId),
      );
    },
    uploadAttachment(
      number: number,
      file: File,
      field: 'description' | 'solution' | 'comment',
      projectId?: number,
      commentId?: number,
    ) {
      const body = new FormData();
      body.append('file', file, file.name);
      body.append('field', field);
      if (commentId != null && commentId > 0) {
        body.append('commentId', String(commentId));
      }
      return http.post<ItemAttachment>(
        `/api/items/by-number/${number}/attachments`,
        body,
        projectQuery(projectId),
      );
    },
    deleteAttachment(number: number, id: number, projectId?: number) {
      return http.delete<void>(
        `/api/items/by-number/${number}/attachments/${id}`,
        projectQuery(projectId),
      );
    },
    itemTitles(projectId: number, numbers: number[]) {
      return http.get<{ items: { number: number; title: string }[] }>(
        `/api/item-titles?projectId=${projectId}&numbers=${numbers.join(',')}`,
      );
    },
    prTitles(urls: string[]) {
      return http.post<{ titles: Record<string, string> }>('/api/pr-titles', { urls });
    },
    linkPreviews(urls: string[]) {
      return http.post<{
        previews: Record<string, { ok: boolean; title?: string }>;
      }>('/api/link-previews', { urls });
    },
    proofreadItem(
      draft: { title: string; description: string; provider?: AIProvider; model?: string },
    ) {
      return http.post<{ title: string; description: string }>('/api/items/proofread', draft);
    },
    createItem(input: ItemInput) {
      return http.post<Item>('/api/items', input);
    },
    updateItem(id: number, input: ItemPatch) {
      return http.patch<Item>(`/api/items/${id}`, input);
    },
    patchItemAcl(
      id: number,
      body: {
        viewAccess: 'public' | 'open' | 'restricted';
        editAccess: 'open' | 'restricted';
        viewUserIds: number[];
        editUserIds: number[];
      },
    ) {
      return http.patch<Item>(`/api/items/${id}/acl`, body);
    },
    updateAssigneeByNumber(number: number, assignee: string, projectId?: number) {
      return http.patch<Item>(
        `/api/items/by-number/${number}/assignee`,
        { assignee },
        projectQuery(projectId),
      );
    },
    deleteItem(id: number) {
      return http.delete<void>(`/api/items/${id}`);
    },
    listArchivedItems(projectId?: number, opts?: { limit?: number; before?: number }) {
      const params: Record<string, string> = {};
      Object.assign(params, projectQuery(projectId).params);
      if (opts?.limit && opts.limit > 0) params['limit'] = String(opts.limit);
      if (opts?.before && opts.before > 0) params['before'] = String(opts.before);
      return http.get<{ items: Item[]; nextBefore: number }>('/api/archive', {
        params,
      });
    },
    restoreArchivedItem(id: number, projectId?: number) {
      return http.post<Item>(`/api/items/${id}/unarchive`, {}, projectQuery(projectId));
    },
    listTrash(projectId?: number) {
      return http.get<{ items: TrashItem[] }>('/api/trash', projectQuery(projectId));
    },
    restoreItem(id: number, projectId?: number) {
      return http.post<Item>(`/api/items/${id}/restore`, {}, projectQuery(projectId));
    },
    hardDeleteTrashItem(id: number, projectId?: number) {
      return http.delete<void>(`/api/trash/${id}`, projectQuery(projectId));
    },
    purgeTrash() {
      return http.post<{ purged: number }>('/api/trash/purge', {});
    },
  };
}
