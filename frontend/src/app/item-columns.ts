import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { Subscription } from 'rxjs';
import { Api } from './api';
import { scopedProjectId } from './api-query';
import { columnsForProject } from './column-scope';
import { resolveBoardMetaConditional } from './conditional-get';
import { ItemAutosave } from './item-autosave';
import { Column } from './models';

/** The status choices of the item shown. Columns belong to a project, so they follow the item's. */
@Injectable()
export class ItemColumns {
  private readonly api = inject(Api);
  private readonly item = inject(ItemAutosave).item;
  private readonly loaded = signal<{
    projectId?: number;
    columns: Column[];
    etag: string;
  } | null>(null);
  private request?: Subscription;
  private readonly projectId = computed(() => scopedProjectId(this.item()?.projectId));
  /** False from a move until the columns of the new project arrive: the status cannot be changed. */
  readonly ready = computed(() => {
    const loaded = this.loaded();
    return !!loaded && loaded.projectId === this.projectId();
  });
  readonly columns = computed(() =>
    this.ready() ? columnsForProject(this.loaded()!.columns, this.projectId()) : [],
  );

  constructor() {
    effect(() => {
      const projectId = this.projectId();
      const ready = this.ready();
      untracked(() => {
        this.request?.unsubscribe(); // it was for the project before
        if (projectId !== undefined && !ready) this.load(projectId);
      });
    });
    inject(DestroyRef).onDestroy(() => this.request?.unsubscribe());
  }

  set(projectId: number | undefined, columns: Column[], etag = '') {
    this.request?.unsubscribe();
    this.loaded.set({ projectId: scopedProjectId(projectId), columns, etag });
  }

  reset() {
    this.request?.unsubscribe();
    this.loaded.set(null);
  }

  /** The ETag is kept by set(), with its project: an answer that is dropped is asked for again. */
  poll(projectId: number | undefined) {
    const loaded = this.loaded();
    const etag = loaded?.projectId === projectId ? loaded?.etag : '';
    return resolveBoardMetaConditional(this.api, projectId, etag || null);
  }

  private load(projectId: number) {
    // A failure is left to the next poll.
    this.request = this.poll(projectId).subscribe({
      next: (r) => {
        if (r.status === 'ok') this.set(projectId, r.body.columns, r.etag);
      },
      error: () => undefined,
    });
  }
}
