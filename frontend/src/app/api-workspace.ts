import type { HttpClient } from '@angular/common/http';
import { projectParams } from './api-query';
import { WorkspaceListFiltersInput } from './list-filter';
import { Label, LabelInput, LabelPatch } from './label';
import { WorkspaceHeaderMenu } from './header-menu';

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
  /** cron に合う週のうち、N 週ごとにだけ起票する（1 = 毎週）。 */
  intervalWeeks: number;
  /** 間隔の起点の週に含まれる日（YYYY-MM-DD）。null は作成日。 */
  intervalStart: string | null;
};

export type RecurringRuleInput = {
  name: string;
  title: string;
  description?: string;
  cron: string;
  timezone?: string;
  columnId: number;
  enabled?: boolean;
  intervalWeeks?: number;
  intervalStart?: string | null;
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
  intervalWeeks?: number;
  intervalStart?: string | null;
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

export function workspaceApi(http: HttpClient) {
  return {
    listRecurringRules() {
      return http.get<{ rules: RecurringRule[] }>('/api/recurring-rules');
    },
    createRecurringRule(input: RecurringRuleInput) {
      return http.post<RecurringRule>('/api/recurring-rules', input);
    },
    patchRecurringRule(id: number, patch: RecurringRulePatch) {
      return http.patch<RecurringRule>(`/api/recurring-rules/${id}`, patch);
    },
    deleteRecurringRule(id: number) {
      return http.delete<void>(`/api/recurring-rules/${id}`);
    },
    listFilter(projectId: number) {
      return http.get<WorkspaceListFiltersInput>('/api/list-filter', {
        params: projectParams(projectId),
      });
    },
    putListFilter(projectId: number, filter: WorkspaceListFiltersInput) {
      return http.put<WorkspaceListFiltersInput>('/api/list-filter', filter, {
        params: projectParams(projectId),
      });
    },
    listLabels(projectId: number) {
      return http.get<{ labels: Label[] }>('/api/labels', { params: projectParams(projectId) });
    },
    createLabel(projectId: number, input: LabelInput) {
      return http.post<Label>('/api/labels', input, { params: projectParams(projectId) });
    },
    updateLabel(id: number, patch: LabelPatch) {
      return http.patch<Label>(`/api/labels/${id}`, patch);
    },
    deleteLabel(id: number) {
      return http.delete<void>(`/api/labels/${id}`);
    },
    headerMenu(projectId: number) {
      return http.get<WorkspaceHeaderMenu>('/api/header-menu', {
        params: projectParams(projectId),
      });
    },
    putHeaderMenu(projectId: number, menu: WorkspaceHeaderMenu) {
      return http.put<WorkspaceHeaderMenu>('/api/header-menu', menu, {
        params: projectParams(projectId),
      });
    },
    getWeeklyReport(weekStart: string) {
      return http.get<WeeklyReport>('/api/weekly-reports', {
        params: { weekStart },
      });
    },
    putWeeklyReport(weekStart: string, fields: WeeklyReportFields) {
      return http.put<WeeklyReport>('/api/weekly-reports', { fields }, { params: { weekStart } });
    },
    listWeeklyReportSuggestions(weekStart: string) {
      return http.get<{ suggestions: WeeklyReportSuggestion[] }>(
        '/api/weekly-reports/suggestions',
        {
          params: { weekStart },
        },
      );
    },
    getRoadmapEmbed(projectId: number) {
      return http.get<{ embedUrl: string | null }>('/api/roadmap-embed', {
        params: projectParams(projectId),
      });
    },
    downloadRoadmapExport(projectId: number) {
      return http.get('/api/roadmap-export', {
        params: projectParams(projectId),
        responseType: 'blob',
        observe: 'response',
      });
    },
  };
}
