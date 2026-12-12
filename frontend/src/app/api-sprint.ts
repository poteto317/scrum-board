import { projectParams, projectQuery } from './api-query';
import type { HttpClient } from '@angular/common/http';
import { Sprint, SprintPatch, SprintSummary, SprintWeeklyRule } from './models';

export function sprintApi(http: HttpClient) {
  return {
    listSprints(projectId?: number) {
      return http.get<{ sprints: SprintSummary[] }>('/api/sprints', projectQuery(projectId));
    },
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
      return http.post<Sprint>('/api/sprints', body);
    },
    listSprintWeeklyRules(projectId: number) {
      return http.get<{ rules: SprintWeeklyRule[] }>('/api/sprint-weekly-rules', {
        params: projectParams(projectId),
      });
    },
    disableSprintWeeklyRule(ruleId: number, projectId: number) {
      return http.patch<SprintWeeklyRule>(
        `/api/sprint-weekly-rules/${ruleId}`,
        { enabled: false },
        {
          params: projectParams(projectId),
        },
      );
    },
    getSprint(id: number, projectId?: number) {
      return http.get<Sprint>(`/api/sprints/${id}`, projectQuery(projectId));
    },
    patchSprint(id: number, patch: SprintPatch, projectId?: number) {
      const body: Record<string, unknown> = {};
      if (patch.name !== undefined) body['name'] = patch.name;
      if (patch.goal !== undefined) body['goal'] = patch.goal;
      if (patch.startDate !== undefined) body['startDate'] = patch.startDate;
      if (patch.endDate !== undefined) body['endDate'] = patch.endDate;
      if (patch.velocity !== undefined) body['velocity'] = patch.velocity;
      return http.patch<Sprint>(`/api/sprints/${id}`, body, projectQuery(projectId));
    },
    deleteSprint(id: number, projectId?: number) {
      return http.delete<void>(`/api/sprints/${id}`, projectQuery(projectId));
    },
    replaceSprintItems(id: number, itemIds: number[], projectId?: number) {
      return http.put<Sprint>(`/api/sprints/${id}/items`, { itemIds }, projectQuery(projectId));
    },
    activateSprint(id: number, projectId?: number) {
      return http.post<Sprint>(`/api/sprints/${id}/activate`, {}, projectQuery(projectId));
    },
    completeSprint(id: number, velocity?: number, projectId?: number) {
      const body = velocity !== undefined ? { velocity } : {};
      return http.post<Sprint>(`/api/sprints/${id}/complete`, body, projectQuery(projectId));
    },
  };
}
