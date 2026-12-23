import { computed, DestroyRef, signal } from '@angular/core';
import { finalize, Observable, Subscription } from 'rxjs';
import { errorMessage } from './api-error';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

export type ProjectRecordListDeps<T extends { id: number }> = {
  projectSession: ProjectSession;
  destroyRef: DestroyRef;
  list: (projectId: number) => Observable<{ items: T[] }>;
  remove: (id: number, projectId: number) => Observable<unknown>;
  /** Runs first in `load`. */
  onLoadStart?: () => void;
  /** Runs first in the project-switch reload. */
  onSwitchReloadStart?: () => void;
  /** Runs when a list arrives, after `endSwitch()`. */
  onLoaded?: () => void;
  /** Runs after a deleted row has left the list, while it is still busy. */
  onRemoved?: (record: T) => void;
};

/**
 * What the coverage and perf screens share: the active project's records, loading them again on a
 * project switch, and deleting one.
 */
export class ProjectRecordList<T extends { id: number }> {
  readonly projectSwitching = computed(() => this.deps.projectSession.switching());
  readonly items = signal<T[]>([]);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
  readonly busyId = signal<number | null>(null);
  readonly pageBusy = computed(() => this.busyId() !== null || this.projectSwitching());

  private loadGeneration = 0;
  private actionGeneration = 0;
  private projectSwitchSub?: Subscription;
  private actionLocked = false;

  constructor(private readonly deps: ProjectRecordListDeps<T>) {}

  /** Loads the list and follows project switches until the screen is destroyed. */
  start() {
    const { projectSession, destroyRef } = this.deps;
    this.load();
    bindProjectSwitchReload(projectSession, destroyRef, () => this.reloadForProjectSwitch());
    destroyRef.onDestroy(() => {
      this.projectSwitchSub?.unsubscribe();
      this.loadGeneration++;
      this.actionGeneration++;
      this.actionLocked = false;
    });
  }

  load() {
    const { projectSession, list, onLoadStart, onLoaded } = this.deps;
    onLoadStart?.();
    const generation = ++this.loadGeneration;
    this.loading.set(true);
    this.error.set('');
    this.actionError.set('');
    const projectId = projectSession.activeId();
    if (projectId == null) {
      this.items.set([]);
      this.loading.set(false);
      return;
    }
    list(projectId)
      .pipe(
        finalize(() => {
          if (generation === this.loadGeneration) this.loading.set(false);
        }),
      )
      .subscribe({
        next: (res) => {
          if (generation !== this.loadGeneration) return;
          this.items.set(res.items ?? []);
          projectSession.endSwitch();
          onLoaded?.();
        },
        error: (err) => {
          if (generation !== this.loadGeneration) return;
          this.items.set([]);
          this.error.set(errorMessage(err));
          projectSession.endSwitch();
        },
      });
  }

  /** Project-switch reload with stale-response protection. */
  reloadForProjectSwitch() {
    const { projectSession, list, onSwitchReloadStart, onLoaded } = this.deps;
    this.projectSwitchSub?.unsubscribe();
    onSwitchReloadStart?.();
    const generation = ++this.loadGeneration;
    ++this.actionGeneration;
    this.busyId.set(null);
    this.actionLocked = false;
    this.loading.set(true);
    this.error.set('');
    this.actionError.set('');
    const projectId = projectSession.activeId();
    if (projectId == null) {
      this.items.set([]);
      this.loading.set(false);
      projectSession.endSwitch();
      return;
    }
    this.projectSwitchSub = list(projectId).subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        this.items.set(res.items ?? []);
        this.loading.set(false);
        projectSession.endSwitch();
        onLoaded?.();
      },
      error: (err) => {
        if (generation !== this.loadGeneration) return;
        this.items.set([]);
        this.error.set(errorMessage(err));
        this.loading.set(false);
        projectSession.endSwitch();
      },
    });
  }

  remove(record: T) {
    if (this.actionLocked || this.pageBusy()) return;
    const { projectSession, remove, onRemoved } = this.deps;
    const projectId = projectSession.activeId();
    if (projectId == null) return;
    const generation = ++this.actionGeneration;
    this.actionLocked = true;
    this.busyId.set(record.id);
    this.actionError.set('');
    remove(record.id, projectId)
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) {
            this.actionLocked = false;
            this.busyId.set(null);
          }
        }),
      )
      .subscribe({
        next: () => {
          if (generation !== this.actionGeneration) return;
          this.items.update((rows) => rows.filter((row) => row.id !== record.id));
          onRemoved?.(record);
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }
}
