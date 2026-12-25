import { ActiveProjectContext } from './active-project-context';
import { DatePipe } from '@angular/common';
import {
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { Subscription, finalize } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { formatItemNumber } from './item-number';
import { normalizeItem } from './board-data';
import { applyLabelCatalogChangeToItems } from './label';
import { LabelBadges } from './label-badges';
import { LabelsSession } from './labels-session';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

@Component({
  selector: 'app-archive',
  imports: [RouterLink, DatePipe, ActiveProjectContext, LabelBadges],
  templateUrl: './archive.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './archive.css',
})
export class Archive implements OnInit {
  readonly formatItemNumber = formatItemNumber;

  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly labelsSession = inject(LabelsSession);
  private readonly destroyRef = inject(DestroyRef);

  readonly projectSwitching = computed(() => this.projectSession.switching());
  readonly items = signal<ReturnType<typeof normalizeItem>[]>([]);
  readonly nextBefore = signal(0);
  readonly loading = signal(true);
  readonly loadingMore = signal(false);
  readonly error = signal('');
  readonly busyId = signal<number | null>(null);
  readonly actionError = signal('');

  private loadGeneration = 0;
  private actionGeneration = 0;
  private projectSwitchSub?: Subscription;

  ngOnInit() {
    this.load();
    this.labelsSession.changes$.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((change) => {
      this.items.update((rows) => {
        const res = applyLabelCatalogChangeToItems(rows, change);
        return res.changed ? res.items : rows;
      });
    });
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadForProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => {
      this.projectSwitchSub?.unsubscribe();
      this.loadGeneration++;
      this.actionGeneration++;
    });
  }

  load() {
    const generation = ++this.loadGeneration;
    this.loading.set(true);
    this.error.set('');
    this.actionError.set('');
    this.nextBefore.set(0);
    this.api
      .listArchivedItems(this.projectSession.activeId() ?? undefined)
      .pipe(
        finalize(() => {
          if (generation === this.loadGeneration) this.loading.set(false);
        }),
      )
      .subscribe({
        next: (res) => {
          if (generation !== this.loadGeneration) return;
          this.items.set((res.items ?? []).map((item) => normalizeItem(item)));
          this.nextBefore.set(res.nextBefore ?? 0);
          this.projectSession.endSwitch();
        },
        error: (err) => {
          if (generation !== this.loadGeneration) return;
          this.items.set([]);
          this.nextBefore.set(0);
          this.error.set(errorMessage(err));
          this.projectSession.endSwitch();
        },
      });
  }

  loadMore() {
    const before = this.nextBefore();
    if (!before || this.loading() || this.loadingMore() || this.projectSwitching()) return;
    const generation = this.loadGeneration;
    this.loadingMore.set(true);
    this.api
      .listArchivedItems(this.projectSession.activeId() ?? undefined, { before })
      .pipe(finalize(() => this.loadingMore.set(false)))
      .subscribe({
        next: (res) => {
          if (generation !== this.loadGeneration) return;
          const more = (res.items ?? []).map((item) => normalizeItem(item));
          this.items.update((rows) => {
            const shown = new Set(rows.map((row) => row.id));
            return rows.concat(more.filter((row) => !shown.has(row.id)));
          });
          this.nextBefore.set(res.nextBefore ?? 0);
        },
        error: (err) => {
          if (generation !== this.loadGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }

  /** @internal project-switch reload with stale-response protection. */
  reloadForProjectSwitch() {
    this.projectSwitchSub?.unsubscribe();
    const generation = ++this.loadGeneration;
    ++this.actionGeneration;
    this.busyId.set(null);
    this.loading.set(true);
    this.loadingMore.set(false);
    this.error.set('');
    this.actionError.set('');
    this.nextBefore.set(0);
    this.projectSwitchSub = this.api
      .listArchivedItems(this.projectSession.activeId() ?? undefined)
      .subscribe({
        next: (res) => {
          if (generation !== this.loadGeneration) return;
          this.items.set((res.items ?? []).map((item) => normalizeItem(item)));
          this.nextBefore.set(res.nextBefore ?? 0);
          this.loading.set(false);
          this.projectSession.endSwitch();
        },
        error: (err) => {
          if (generation !== this.loadGeneration) return;
          this.items.set([]);
          this.nextBefore.set(0);
          this.error.set(errorMessage(err));
          this.loading.set(false);
          this.projectSession.endSwitch();
        },
      });
  }

  restore(item: ReturnType<typeof normalizeItem>) {
    if (this.busyId() !== null || this.projectSwitching()) return;
    const generation = ++this.actionGeneration;
    this.busyId.set(item.id);
    this.actionError.set('');
    this.api
      .restoreArchivedItem(item.id, this.projectSession.activeId() ?? undefined)
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.busyId.set(null);
        }),
      )
      .subscribe({
        next: () => {
          if (generation !== this.actionGeneration) return;
          this.items.update((rows) => {
            const next = rows.filter((row) => row.id !== item.id);
            // カーソル行を解除したら、残りの末尾 id を before にして続きを読めるようにする
            if (this.nextBefore() === item.id) {
              this.nextBefore.set(next.length ? next[next.length - 1].id : 0);
            }
            return next;
          });
          this.refreshFirstPage(generation);
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }

  /**
   * Done が30件のときに解除すると、代わりに最も古いアイテムがアーカイブへ移る。それを一覧の先頭に出す。
   * 読み込み済みの続きは、先頭のページとつながるときだけ残す。失敗しても解除は済んでいるので、エラーは出さない。
   */
  private refreshFirstPage(generation: number) {
    this.api.listArchivedItems(this.projectSession.activeId() ?? undefined).subscribe({
      next: (res) => {
        if (generation !== this.actionGeneration) return;
        const first = (res.items ?? []).map((item) => normalizeItem(item));
        const firstIds = new Set(first.map((row) => row.id));
        const rows = this.items();
        const rest = rows.filter((row) => !firstIds.has(row.id));
        const next = res.nextBefore ?? 0;
        if (next && rest.length === rows.length) {
          // 重なりが無いと、間に未取得のアイテムがありうる。先頭から読み直し、応答待ちの続きは捨てる
          this.loadGeneration++;
          this.items.set(first);
          this.nextBefore.set(next);
          return;
        }
        this.items.set(first.concat(rest));
        // 続きが残っていれば、カーソルは続きの末尾のまま
        if (!rest.length) this.nextBefore.set(next);
      },
      error: () => undefined,
    });
  }
}
