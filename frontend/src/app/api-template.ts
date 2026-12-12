import { projectParams, projectQuery } from './api-query';
import type { HttpClient } from '@angular/common/http';
import { CommandTemplate } from './command-template';
import { ItemTemplate } from './item-template';

export function templateApi(http: HttpClient) {
  return {
    listCommandTemplates() {
      return http.get<{ templates: CommandTemplate[] }>('/api/command-templates');
    },
    createCommandTemplate(input: { name: string; template: string }) {
      return http.post<CommandTemplate>('/api/command-templates', input);
    },
    updateCommandTemplate(id: number, input: { name?: string; template?: string }) {
      return http.patch<CommandTemplate>(`/api/command-templates/${id}`, input);
    },
    deleteCommandTemplate(id: number) {
      return http.delete<void>(`/api/command-templates/${id}`);
    },
    listItemTemplates(projectId: number) {
      return http.get<{ templates: ItemTemplate[] }>('/api/item-templates', {
        params: projectParams(projectId),
      });
    },
    createItemTemplate(
      projectId: number,
      input: { name: string; titleTemplate: string; descriptionTemplate: string },
    ) {
      return http.post<ItemTemplate>('/api/item-templates', input, {
        params: projectParams(projectId),
      });
    },
    updateItemTemplate(
      projectId: number,
      id: number,
      input: { name?: string; titleTemplate?: string; descriptionTemplate?: string },
    ) {
      return http.patch<ItemTemplate>(`/api/item-templates/${id}`, input, {
        params: projectParams(projectId),
      });
    },
    deleteItemTemplate(projectId: number, id: number) {
      return http.delete<void>(`/api/item-templates/${id}`, {
        params: projectParams(projectId),
      });
    },
    reorderItemTemplates(projectId: number, templateIds: number[]) {
      return http.put<{ templates: ItemTemplate[] }>(
        '/api/item-templates/order',
        { templateIds },
        { params: projectParams(projectId) },
      );
    },
    listItemCommandTemplatesByNumber(number: number, projectId?: number) {
      return http.get<{ templates: CommandTemplate[] }>(
        `/api/items/by-number/${number}/command-templates`,
        projectQuery(projectId),
      );
    },
    replaceItemCommandTemplatesByNumber(number: number, templateIds: number[], projectId?: number) {
      return http.put<{ templates: CommandTemplate[] }>(
        `/api/items/by-number/${number}/command-templates`,
        { templateIds },
        projectQuery(projectId),
      );
    },
    listCommandTemplateDefaults() {
      return http.get<{ templateIds: number[] }>('/api/command-template-defaults');
    },
    replaceCommandTemplateDefaults(templateIds: number[]) {
      return http.put<{ templateIds: number[] }>('/api/command-template-defaults', {
        templateIds,
      });
    },
    applyCommandTemplatesToAllItems(templateIds: number[]) {
      return http.post<void>('/api/command-templates/apply-to-all-items', { templateIds });
    },
  };
}
