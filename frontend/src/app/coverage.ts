import { ActiveProjectContext } from './active-project-context';
import { DatePipe, DecimalPipe } from '@angular/common';
import {
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';
import { Api, CoverageRecord } from './api';
import { errorMessage } from './api-error';
import { ProjectRecordList } from './project-record-list';
import { ProjectSession } from './project-session';
import { buildCoverageChartModel } from './coverage-chart';
import {
  hasBreakdown,
  needsBreakdownFetch,
  packagesLoaded,
  pickBreakdownRecord,
} from './coverage-breakdown';
import { CoverageBreakdownPanel } from './coverage-breakdown-panel';
import { COVERAGE_TIME_FORMAT } from './coverage-time';

@Component({
  selector: 'app-coverage',
  imports: [RouterLink, DatePipe, DecimalPipe, ActiveProjectContext, CoverageBreakdownPanel],
  templateUrl: './coverage.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './coverage.css',
})
export class CoveragePage implements OnInit {
  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);

  private readonly list = new ProjectRecordList<CoverageRecord>({
    projectSession: this.projectSession,
    destroyRef: this.destroyRef,
    list: (projectId) => this.api.listCoverageRecords(projectId),
    remove: (id, projectId) => this.api.deleteCoverageRecord(id, projectId),
    onLoadStart: () => this.cancelBreakdownFetch(),
    onSwitchReloadStart: () => this.cancelBreakdownFetch(),
    onLoaded: () => this.ensureBreakdownForCurrent(),
    onRemoved: () => this.ensureBreakdownForCurrent(),
  });

  readonly projectSwitching = this.list.projectSwitching;
  readonly items = this.list.items;
  readonly loading = this.list.loading;
  readonly error = this.list.error;
  readonly actionError = this.list.actionError;
  readonly busyId = this.list.busyId;
  readonly breakdownLoading = signal(false);
  readonly pageBusy = this.list.pageBusy;
  readonly chart = computed(() => {
    if (this.loading() || this.error() || this.projectSession.activeId() == null) return null;
    return buildCoverageChartModel(this.items());
  });

  readonly timeFormat = COVERAGE_TIME_FORMAT;
  readonly hasBreakdown = hasBreakdown;
  /** Requested selection only; the shown record is derived so every items() change re-picks it. */
  private readonly selectedRecordId = signal<number | null>(null);
  /** Candidate row for selection UI (aria-pressed); may still be loading packages. */
  readonly breakdownCandidate = computed(() =>
    pickBreakdownRecord(this.items(), this.selectedRecordId()),
  );
  /** Loaded payload for the panel only. */
  readonly breakdownRecord = computed(() => {
    const picked = this.breakdownCandidate();
    if (!picked || !packagesLoaded(picked)) return null;
    return picked;
  });

  private breakdownGeneration = 0;
  private breakdownSub?: Subscription;

  ngOnInit() {
    this.list.start();
    this.destroyRef.onDestroy(() => {
      this.breakdownSub?.unsubscribe();
      this.breakdownGeneration++;
    });
  }

  private cancelBreakdownFetch() {
    this.breakdownSub?.unsubscribe();
    this.breakdownGeneration++;
    this.breakdownLoading.set(false);
  }

  load() {
    this.list.load();
  }

  /** @internal project-switch reload with stale-response protection. */
  reloadForProjectSwitch() {
    this.list.reloadForProjectSwitch();
  }

  selectRecord(id: number) {
    this.selectedRecordId.set(id);
    this.ensureBreakdown(id);
  }

  private ensureBreakdownForCurrent() {
    const picked = pickBreakdownRecord(this.items(), this.selectedRecordId());
    if (!picked) {
      this.cancelBreakdownFetch();
      return;
    }
    this.ensureBreakdown(picked.id);
  }

  private ensureBreakdown(id: number) {
    const projectId = this.projectSession.activeId();
    if (projectId == null) {
      this.cancelBreakdownFetch();
      return;
    }
    const row = this.items().find((r) => r.id === id);
    if (!row || !needsBreakdownFetch(row)) {
      this.cancelBreakdownFetch();
      this.actionError.set('');
      return;
    }

    this.breakdownSub?.unsubscribe();
    const generation = ++this.breakdownGeneration;
    const requestedId = id;
    this.breakdownLoading.set(true);
    this.actionError.set('');
    this.breakdownSub = this.api.getCoverageRecord(id, projectId).subscribe({
      next: (detail) => {
        if (generation !== this.breakdownGeneration) return;
        if (detail.id !== requestedId) {
          this.breakdownLoading.set(false);
          return;
        }
        const wanted = pickBreakdownRecord(this.items(), this.selectedRecordId());
        if (!wanted || wanted.id !== requestedId) {
          this.breakdownLoading.set(false);
          return;
        }
        this.items.update((rows) =>
          rows.map((r) =>
            r.id === requestedId
              ? {
                  ...r,
                  packages: detail.packages ?? [],
                  packageCount: detail.packageCount ?? detail.packages?.length ?? 0,
                }
              : r,
          ),
        );
        this.breakdownLoading.set(false);
      },
      error: (err) => {
        if (generation !== this.breakdownGeneration) return;
        this.breakdownLoading.set(false);
        this.actionError.set(errorMessage(err));
      },
    });
  }

  remove(record: CoverageRecord) {
    this.list.remove(record);
  }
}
