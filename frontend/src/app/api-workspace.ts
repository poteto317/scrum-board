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
    listFilter() {
      return http.get<WorkspaceListFiltersInput>('/api/list-filter');
    },
    putListFilter(filter: WorkspaceListFiltersInput) {
      return http.put<WorkspaceListFiltersInput>('/api/list-filter', filter);
    },
    listLabels() {
      return http.get<{ labels: Label[] }>('/api/labels');
    },
    createLabel(input: LabelInput) {
      return http.post<Label>('/api/labels', input);
    },
    updateLabel(id: number, patch: LabelPatch) {
      return http.patch<Label>(`/api/labels/${id}`, patch);
    },
    deleteLabel(id: number) {
      return http.delete<void>(`/api/labels/${id}`);
    },
    headerMenu() {
      return http.get<WorkspaceHeaderMenu>('/api/header-menu');
    },
    putHeaderMenu(menu: WorkspaceHeaderMenu) {
      return http.put<WorkspaceHeaderMenu>('/api/header-menu', menu);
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
