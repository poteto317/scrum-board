import { Component, DestroyRef, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { finalize, forkJoin } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import type { Column, Project } from './models';
import { ProjectBoardCache } from './project-board-cache';

@Component({
  selector: 'app-column-scope-settings',
  templateUrl: './column-scope-settings.html',
  styleUrl: './column-scope-settings.css',
})
export class ColumnScopeSettings {
  private readonly api = inject(Api);
  private readonly cache = inject(ProjectBoardCache);
  private readonly fetcher = inject(BoardConditionalFetcher);
  private readonly destroyRef = inject(DestroyRef);

  readonly columns = signal<Column[] | null>(null);
  readonly projects = signal<Project[]>([]);
  readonly selected = signal<Column | null>(null);
  readonly shared = signal(true);
  readonly ids = signal<number[]>([]);
  readonly busy = signal(false);
  readonly error = signal('');
  readonly saved = signal(false);

  load() {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    forkJoin({ meta: this.api.boardMeta(), list: this.api.listProjects() })
      .pipe(
        takeUntilDestroyed(this.destroyRef),
        finalize(() => this.busy.set(false)),
      )
      .subscribe({
        next: ({ meta, list }) => {
          const columns = meta.columns.filter((c) => c.name !== 'Todo');
          this.projects.set(list.projects);
          this.columns.set(columns);
          if (columns.length) this.select(columns[0].id);
        },
        error: (e) => this.error.set(errorMessage(e)),
      });
  }

  select(id: number) {
    const column = this.columns()?.find((c) => c.id === id);
    if (!column) return;
    this.selected.set(column);
    this.shared.set(!column.projectIds?.length);
    this.ids.set(column.projectIds ?? []);
    this.edited();
  }

  toggle(id: number) {
    this.ids.update((ids) => (ids.includes(id) ? ids.filter((v) => v !== id) : [...ids, id]));
    this.edited();
  }

  edited() {
    this.error.set('');
    this.saved.set(false);
  }

  save() {
    const column = this.selected();
    if (!column || this.busy() || (!this.shared() && !this.ids().length)) return;
    this.busy.set(true);
    this.edited();
    // Let the write finish even if the user leaves settings so old snapshots are invalidated.
    this.api
      .setColumnProjects(column.id, this.shared() ? [] : this.ids())
      .pipe(finalize(() => this.busy.set(false)))
      .subscribe({
        next: (updated) => {
          this.cache.clear();
          this.fetcher.clear();
          this.columns.update(
            (cols) => cols?.map((c) => (c.id === updated.id ? updated : c)) ?? null,
          );
          this.select(updated.id);
          this.saved.set(true);
        },
        error: (e) => this.error.set(errorMessage(e)),
      });
  }
}
