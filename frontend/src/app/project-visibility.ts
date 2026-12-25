import { Injectable, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { EMPTY, Observable, Subject, catchError, concatMap, defer, takeUntil, tap } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { Project } from './models';

type Change = { project: Pick<Project, 'id' | 'name'>; hidden: boolean };

function apply(ids: ReadonlySet<number>, { project, hidden }: Change): ReadonlySet<number> {
  const next = new Set(ids);
  if (hidden) next.add(project.id);
  else next.delete(project.id);
  return next;
}

/**
 * Which projects the user took out of the project menu. A change shows at once and is saved in the
 * background, one after the other, so that the last choice for a project is the one that stays.
 */
@Injectable({ providedIn: 'root' })
export class ProjectVisibility {
  private readonly api = inject(Api);
  /** What the server said last. */
  private readonly confirmed = signal<ReadonlySet<number>>(new Set());
  /** The changes the server has not answered yet, oldest first. */
  private readonly changes = signal<readonly Change[]>([]);
  private readonly queue = new Subject<Change>();
  private readonly cleared = new Subject<void>();
  private readonly saveFailedSubject = new Subject<void>();
  /** A save failed: the user may have been removed from the project. */
  readonly saveFailed$ = this.saveFailedSubject.asObservable();

  /** A new set after every change, save and load. */
  readonly hiddenIds = computed(() => this.changes().reduce(apply, this.confirmed()));
  private readonly failureState = signal<{ name: string; message: string } | null>(null);
  /**
   * The last change that could not be saved, until the next one. It has the name because the project
   * may be gone from the list by the time the message is read.
   */
  readonly failure = this.failureState.asReadonly();

  constructor() {
    this.queue
      .pipe(
        concatMap((change) => this.save(change)),
        takeUntilDestroyed(),
      )
      .subscribe();
  }

  /** Take over what a load of the project list brought. */
  adopt(ids: readonly number[]): void {
    this.confirmed.set(new Set(ids));
  }

  setHidden(project: Change['project'], hidden: boolean): void {
    const change = { project, hidden };
    this.failureState.set(null);
    this.changes.update((list) => [...list, change]);
    this.queue.next(change);
  }

  /** The user has seen the message. */
  dismissFailure(): void {
    this.failureState.set(null);
  }

  /** Forget the user: nothing that waits is sent, and no answer on its way counts. */
  clear(): void {
    this.changes.set([]);
    this.confirmed.set(new Set());
    this.failureState.set(null);
    this.cleared.next();
  }

  private save(change: Change): Observable<unknown> {
    return defer(() => {
      if (!this.changes().includes(change)) return EMPTY;
      return this.api.setProjectHidden(change.project.id, change.hidden).pipe(
        tap(() => {
          this.confirmed.update((ids) => apply(ids, change));
          this.settle(change);
        }),
        catchError((e) => {
          this.settle(change);
          this.failureState.set({ name: change.project.name, message: errorMessage(e) });
          this.saveFailedSubject.next();
          return EMPTY;
        }),
        takeUntil(this.cleared),
      );
    });
  }

  private settle(change: Change): void {
    this.changes.update((list) => list.filter((c) => c !== change));
  }
}
