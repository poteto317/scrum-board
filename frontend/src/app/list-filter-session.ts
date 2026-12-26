import { DestroyRef, Injectable, inject } from '@angular/core';
import { Api } from './api';
import { withId } from './id-list';
import {
  ListFilter,
  ListFilterView,
  WorkspaceListFilters,
  WorkspaceListFiltersInput,
  cloneListFilter,
  cloneWorkspaceListFilters,
  emptyListFilter,
  emptyWorkspaceListFilters,
  listFiltersEqual,
  withStatusShown,
} from './list-filter';
import { ProjectSession } from './project-session';
import { ProjectSettingSync } from './project-setting-sync';

export const LIST_FILTER_LOAD_FAILURE = 'フィルタ設定を読み込めませんでした。再試行してください。';
export const LIST_FILTER_SAVE_FAILURE = 'フィルタ設定の保存に失敗しました。';
export const LIST_FILTER_QUERY_MAX = 200;

/** The search word, columns and labels the user filters by, for each project. */
@Injectable({ providedIn: 'root' })
export class ListFilterSession {
  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly sync = new ProjectSettingSync<
    ListFilterView,
    ListFilter,
    WorkspaceListFilters,
    WorkspaceListFiltersInput
  >({
    destroyRef: inject(DestroyRef),
    projectId: this.projectSession.shownProjectId,
    subjectCleared$: this.projectSession.subjectCleared$,
    keys: ['board', 'backlog'],
    empty: emptyWorkspaceListFilters,
    clone: cloneWorkspaceListFilters,
    clonePart: cloneListFilter,
    partsEqual: listFiltersEqual,
    fromResponse: (res) => this.stripDeletedLabels(cloneWorkspaceListFilters(res)),
    get: (projectId) => this.api.listFilter(projectId),
    put: (projectId, body) => this.api.putListFilter(projectId, body),
    loadFailure: LIST_FILTER_LOAD_FAILURE,
    saveFailure: LIST_FILTER_SAVE_FAILURE,
  });
  /** Draft used for UI and client-side matching (both views). */
  readonly filters = this.sync.value;
  readonly loadError = this.sync.loadError;
  readonly saveError = this.sync.saveError;

  /** Deleted label ids observed in this session so in-flight GET/PUT never resurrects them. */
  private readonly deletedLabelIds = new Set<number>();

  filter(view: ListFilterView): ListFilter {
    return this.filters()[view];
  }

  load(options?: { force?: boolean }) {
    this.sync.load(options);
  }

  retryLoad() {
    this.load({ force: true });
  }

  setQuery(view: ListFilterView, query: string) {
    const clipped = [...query].slice(0, LIST_FILTER_QUERY_MAX).join('');
    this.editView(view, (f) => ({ ...f, query: clipped }));
  }

  /** Ticks or unticks a column. `knownColumnIds` are the columns of the project on screen. */
  setStatusShown(view: ListFilterView, knownColumnIds: number[], columnId: number, on: boolean) {
    this.editView(view, (f) => ({
      ...f,
      statusIds: withStatusShown(f.statusIds, knownColumnIds, columnId, on),
    }));
  }

  toggleLabel(view: ListFilterView, labelId: number) {
    const on = !this.filter(view).labelIds.includes(labelId);
    this.editView(view, (f) => ({
      ...f,
      labelIds: withId(f.labelIds, labelId, on && !this.deletedLabelIds.has(labelId)),
    }));
  }

  private editView(view: ListFilterView, change: (filter: ListFilter) => ListFilter) {
    this.sync.edit((f) => ({ ...f, [view]: change(f[view]) }));
  }

  /** Remove deleted label from both draft and confirmed filters without marking dirty. */
  pruneDeletedLabel(labelId: number) {
    this.deletedLabelIds.add(labelId);
    const strip = (f: ListFilter): ListFilter => ({
      ...f,
      labelIds: f.labelIds.filter((id) => id !== labelId),
    });
    this.sync.rewrite((cur) => ({
      board: strip(cur.board),
      backlog: strip(cur.backlog),
    }));
  }

  private stripDeletedLabels(wf: WorkspaceListFilters): WorkspaceListFilters {
    if (this.deletedLabelIds.size === 0) return wf;
    const strip = (f: ListFilter): ListFilter => ({
      ...f,
      labelIds: f.labelIds.filter((id) => !this.deletedLabelIds.has(id)),
    });
    return {
      board: strip(wf.board),
      backlog: strip(wf.backlog),
    };
  }

  clear(view: ListFilterView) {
    this.editView(view, emptyListFilter);
  }
}
