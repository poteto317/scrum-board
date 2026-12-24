import type { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { projectQuery } from './api-query';
import { ConditionalGetResult, getJSONConditional } from './conditional-get';
import { ItemOrderColumn } from './item-order';
import {
  BoardData,
  BoardMeta,
  BoardSettings,
  CardLayout,
  Item,
  Column,
  Project,
  ProjectMember,
  RoadmapEdit,
  RoadmapView,
} from './models';

export type BoardSettingsPatchResponse = {
  settings: BoardSettings;
  items?: Item[];
};

export function boardApi(http: HttpClient) {
  return {
    board(projectId?: number) {
      return http.get<BoardData>('/api/board', projectQuery(projectId));
    },
    boardConditional(
      projectId?: number,
      etag?: string | null,
    ): Observable<ConditionalGetResult<BoardData>> {
      return getJSONConditional<BoardData>(http, '/api/board', { projectId, etag });
    },
    /** Columns and settings only (no items). Use this when a screen does not need the items. */
    boardMeta(projectId?: number) {
      return http.get<BoardMeta>('/api/board/meta', projectQuery(projectId));
    },
    /** boardMeta() with If-None-Match: a 304 is mapped to notModified (backlog polling). */
    boardMetaConditional(
      projectId?: number,
      etag?: string | null,
    ): Observable<ConditionalGetResult<BoardMeta>> {
      return getJSONConditional<BoardMeta>(http, '/api/board/meta', { projectId, etag });
    },
    /**
     * `projectId` is the project on screen. The server only checks it while all projects share these
     * settings. The active project and password age are sent without it.
     */
    patchBoardSettings(
      body: {
        cardLayout?: CardLayout;
        mobileBoardColumnId?: number;
        activeProjectId?: number;
        passwordMaxAgeDays?: number;
      },
      projectId?: number,
    ) {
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
      return http.patch<BoardSettingsPatchResponse>(
        '/api/board/settings',
        payload,
        projectQuery(projectId),
      );
    },
    listProjects() {
      return http.get<{ projects: Project[] }>('/api/projects');
    },
    createProject(name: string) {
      return http.post<Project>('/api/projects', { name });
    },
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
      return http.patch<Project>(`/api/projects/${id}`, body);
    },
    deleteProject(id: number) {
      return http.delete<void>(`/api/projects/${id}`);
    },
    reorderProjects(projectIds: number[]) {
      return http.put<{ projects: Project[] }>('/api/projects/order', { projectIds });
    },
    listProjectMembers(id: number) {
      return http.get<{ members: ProjectMember[] }>(`/api/projects/${id}/members`);
    },
    addProjectMember(id: number, loginName: string) {
      return http.post<ProjectMember>(`/api/projects/${id}/members`, { loginName });
    },
    removeProjectMember(id: number, userId: number) {
      return http.delete<void>(`/api/projects/${id}/members/${userId}`);
    },
    setColumnProjects(id: number, projectIds: number[]) {
      return http.put<Column>(`/api/columns/${id}/projects`, { projectIds });
    },
    createColumn(name: string, projectId?: number) {
      return http.post<Column>('/api/columns', { name }, projectQuery(projectId));
    },
    reorderColumns(columnIds: number[], projectId?: number) {
      return http.put<{ columns: Column[] }>('/api/columns/order', { columnIds, projectId });
    },
    reorderItems(columns: ItemOrderColumn[]) {
      return http.put<{ items: Item[] }>('/api/items/order', { columns });
    },
    backlog(projectId?: number) {
      return http.get<{ items: Item[] }>('/api/backlog', projectQuery(projectId));
    },
    backlogConditional(
      projectId?: number,
      etag?: string | null,
    ): Observable<ConditionalGetResult<{ items: Item[] }>> {
      return getJSONConditional<{ items: Item[] }>(http, '/api/backlog', {
        projectId,
        etag,
      });
    },
    reorderBacklog(itemIds: number[]) {
      // `items` holds only the cards whose position changed (possibly none), not the whole backlog.
      return http.put<{ items: Item[] }>('/api/backlog/order', { itemIds });
    },
  };
}
