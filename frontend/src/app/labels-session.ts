import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { EMPTY, Observable, Subject, finalize, tap } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import {
  Label,
  LabelCatalogChange,
  LabelInput,
  LabelPatch,
  normalizeLabels,
} from './label';
import { ListFilterSession } from './list-filter-session';
import { Item } from './models';
import { ProjectBoardCache } from './project-board-cache';

export const LABELS_LOAD_FAILURE = 'ラベルを読み込めませんでした。再試行してください。';

@Injectable({ providedIn: 'root' })
export class LabelsSession {
  private readonly api = inject(Api);
  private readonly cache = inject(ProjectBoardCache);
  private readonly listFilter = inject(ListFilterSession);

  /** The project the labels below belong to: undefined while not known yet, null when none is usable. */
  private readonly shown = signal<number | null | undefined>(undefined);
  readonly projectId = this.shown.asReadonly();
  readonly labels = signal<Label[]>([]);
  readonly loaded = signal(false);
  private readonly requesting = signal(false);
  readonly loading = computed(() => this.requesting() || this.projectId() === undefined);
  readonly loadError = signal('');
  /** The screen has just opened and still waits for its first catalog. */
  private readonly opening = signal(true);
  /**
   * The label ids a filter may use. Null while the first catalog of a screen is on its way: the
   * saved ids then apply as they are, so the whole list does not flash. After a switch or a failed
   * load the saved ids may belong to another project and would hide every item, so none applies.
   */
  readonly knownLabelIds = computed<number[] | null>(() => {
    if (this.loaded()) return this.labels().map((l) => l.id);
    return this.opening() ? null : [];
  });

  private readonly changesSubject = new Subject<LabelCatalogChange>();
  readonly changes$ = this.changesSubject.asObservable();

  private loadGeneration = 0;
  private mutationGeneration = 0;

  clear(): void {
    this.mutationGeneration++;
    this.shown.set(undefined);
    this.opening.set(true);
    this.dropCatalog();
  }

  private dropCatalog(): void {
    this.loadGeneration++;
    this.labels.set([]);
    this.loaded.set(false);
    this.requesting.set(false);
    this.loadError.set('');
  }

  /**
   * Shows the labels of projectId, or none for null. Unlike clear(), a rename or a delete that is
   * still on its way keeps updating the items and filters it touches.
   */
  use(projectId: number | null, options?: { opening?: boolean }): void {
    if (projectId !== this.projectId()) {
      this.shown.set(projectId);
      this.dropCatalog();
    }
    if (!this.loaded()) this.opening.set(options?.opening === true);
    this.load();
  }

  load(options?: { force?: boolean }): void {
    const projectId = this.projectId();
    if (projectId == null || (this.requesting() && options?.force !== true)) return;
    const generation = ++this.loadGeneration;
    this.requesting.set(true);
    this.loadError.set('');
    this.api
      .listLabels(projectId)
      .pipe(
        finalize(() => {
          if (generation === this.loadGeneration) {
            this.requesting.set(false);
          }
        }),
      )
      .subscribe({
        next: (res) => {
          if (generation !== this.loadGeneration) return;
          this.labels.set(normalizeLabels(res?.labels));
          this.loaded.set(true);
          this.loadError.set('');
        },
        error: (err: unknown) => {
          if (generation !== this.loadGeneration) return;
          this.opening.set(false);
          // L-002: keep previously loaded labels visible on refresh failure.
          this.loadError.set(errorMessage(err) || LABELS_LOAD_FAILURE);
        },
      });
  }

  /** Refresh catalog in the background when server items show label additions/renames/recolors (L-475). */
  syncWithObservedItems(items: readonly Item[]): void {
    if (!this.loaded() || this.loading()) return;
    const byId = new Map(this.labels().map((l) => [l.id, l]));
    for (const item of items) {
      if (item.projectId !== this.projectId()) continue;
      for (const l of item.labels ?? []) {
        const known = byId.get(l.id);
        if (!known || known.name !== l.name || known.color !== l.color) {
          this.load();
          return;
        }
      }
    }
  }

  create(input: LabelInput): Observable<Label> {
    const mutGen = this.mutationGeneration;
    const projectId = this.projectId();
    if (projectId == null) return EMPTY;
    return this.api.createLabel(projectId, input).pipe(
      tap((created) => {
        if (mutGen !== this.mutationGeneration) return;
        this.patchCatalog(projectId, (cur) => normalizeLabels([...cur, created]));
      }),
    );
  }

  update(id: number, patch: LabelPatch): Observable<Label> {
    const mutGen = this.mutationGeneration;
    const projectId = this.projectId();
    return this.api.updateLabel(id, patch).pipe(
      tap((updated) => {
        if (mutGen !== this.mutationGeneration) return;
        this.patchCatalog(projectId, (cur) =>
          normalizeLabels(cur.map((l) => (l.id === id ? updated : l))),
        );
        this.cache.syncUpdatedLabel(updated);
        this.changesSubject.next({ kind: 'updated', label: updated });
      }),
    );
  }

  remove(id: number): Observable<void> {
    const mutGen = this.mutationGeneration;
    const projectId = this.projectId();
    return this.api.deleteLabel(id).pipe(
      tap(() => {
        if (mutGen !== this.mutationGeneration) return;
        this.patchCatalog(projectId, (cur) => cur.filter((l) => l.id !== id));
        this.cache.pruneDeletedLabel(id);
        this.listFilter.pruneDeletedLabel(id);
        this.changesSubject.next({ kind: 'deleted', id });
      }),
    );
  }

  /**
   * Changes the catalog of projectId and drops a load that started before the change; no-op once
   * another project is shown. A first load that is dropped starts again, or nothing would arrive.
   */
  private patchCatalog(
    projectId: number | null | undefined,
    change: (labels: Label[]) => Label[],
  ): void {
    if (projectId !== this.projectId()) return;
    if (!this.loaded()) {
      this.load({ force: true });
      return;
    }
    this.loadGeneration++;
    this.requesting.set(false);
    this.loadError.set('');
    this.labels.update(change);
  }
}

/**
 * Keeps the label catalog on the project a screen shows. projectId returns undefined while that is
 * not known yet. onSwitch runs when the project changes after the screen opened. Call it in an
 * injection context.
 */
export function followProjectLabels(
  projectId: () => number | null | undefined,
  onSwitch?: () => void,
): void {
  const session = inject(LabelsSession);
  let shown: number | null | undefined;
  effect(() => {
    const next = projectId();
    // The source may change far more often than the id (an item, on every save).
    if (next === undefined || next === shown) return;
    untracked(() => {
      const opening = shown === undefined;
      shown = next;
      session.use(next, { opening });
      if (!opening) onSwitch?.();
    });
  });
}
