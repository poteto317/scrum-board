import { DestroyRef, Injectable, inject } from '@angular/core';
import { Api } from './api';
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
} from './list-filter';
import { WorkspaceSettingSync } from './workspace-setting-sync';

export const LIST_FILTER_LOAD_FAILURE = 'フィルタ設定を読み込めませんでした。再試行してください。';
export const LIST_FILTER_SAVE_FAILURE = 'フィルタ設定の保存に失敗しました。';
export const LIST_FILTER_QUERY_MAX = 200;

@Injectable({ providedIn: 'root' })
export class ListFilterSession {
  private readonly api = inject(Api);
  private readonly destroyRef = inject(DestroyRef);
  private readonly sync = new WorkspaceSettingSync<
    ListFilterView,
    ListFilter,
    WorkspaceListFilters,
    WorkspaceListFiltersInput
  >({
    destroyRef: this.destroyRef,
    keys: ['board', 'backlog'],
    empty: emptyWorkspaceListFilters,
    clone: cloneWorkspaceListFilters,
    clonePart: cloneListFilter,
    partsEqual: listFiltersEqual,
    fromResponse: (res) => this.stripDeletedLabels(cloneWorkspaceListFilters(res)),
    get: () => this.api.listFilter(),
    put: (body) => this.api.putListFilter(body),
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
    this.filters.update((f) => ({
      ...f,
      [view]: { ...f[view], query: clipped },
    }));
    this.sync.edited();
  }

  toggleStatus(view: ListFilterView, columnId: number) {
    this.filters.update((f) => {
      const cur = f[view];
      const has = cur.statusIds.includes(columnId);
      return {
        ...f,
        [view]: {
          ...cur,
          statusIds: has ? cur.statusIds.filter((id) => id !== columnId) : [...cur.statusIds, columnId],
        },
      };
    });
    this.sync.edited();
  }

  toggleLabel(view: ListFilterView, labelId: number) {
    this.filters.update((f) => {
      const cur = f[view];
      const has = cur.labelIds.includes(labelId);
      return {
        ...f,
        [view]: {
          ...cur,
          labelIds: has ? cur.labelIds.filter((id) => id !== labelId) : [...cur.labelIds, labelId],
        },
      };
    });
    this.sync.edited();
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
    this.filters.update((f) => ({
      ...f,
      [view]: emptyListFilter(),
    }));
    this.sync.edited();
  }
}
