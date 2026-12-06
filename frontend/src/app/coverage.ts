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
import { Subscription, finalize } from 'rxjs';
import { Api, CoverageRecord } from './api';
import { errorMessage } from './api-error';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';
import { buildCoverageChartModel } from './coverage-chart';
import { hasBreakdown, pickBreakdownRecord } from './coverage-breakdown';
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

  readonly projectSwitching = computed(() => this.projectSession.switching());
  readonly items = signal<CoverageRecord[]>([]);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
  readonly busyId = signal<number | null>(null);
  readonly pageBusy = computed(() => this.busyId() !== null || this.projectSwitching());
  readonly chart = computed(() => {
    if (this.loading() || this.error() || this.projectSession.activeId() == null) return null;
    return buildCoverageChartModel(this.items());
  });

  readonly timeFormat = COVERAGE_TIME_FORMAT;
  readonly hasBreakdown = hasBreakdown;
  /** Requested selection only; the shown record is derived so every items() change re-picks it. */
  private readonly selectedRecordId = signal<number | null>(null);
  readonly breakdownRecord = computed(() =>
    pickBreakdownRecord(this.items(), this.selectedRecordId()),
  );

  private loadGeneration = 0;
  private actionGeneration = 0;
  private projectSwitchSub?: Subscription;
  private actionLocked = false;

  ngOnInit() {
    this.load();
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadForProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => {
      this.projectSwitchSub?.unsubscribe();
      this.loadGeneration++;
      this.actionGeneration++;
      this.actionLocked = false;
    });
  }

  load() {
    const generation = ++this.loadGeneration;
    this.loading.set(true);
    this.error.set('');
    this.actionError.set('');
    const projectId = this.projectSession.activeId();
    if (projectId == null) {
      this.items.set([]);
      this.loading.set(false);
      return;
    }
    this.api
      .listCoverageRecords(projectId)
      .pipe(
        finalize(() => {
          if (generation === this.loadGeneration) this.loading.set(false);
        }),
      )
      .subscribe({
        next: (res) => {
          if (generation !== this.loadGeneration) return;
          this.items.set(res.items ?? []);
          this.projectSession.endSwitch();
        },
        error: (err) => {
          if (generation !== this.loadGeneration) return;
          this.items.set([]);
          this.error.set(errorMessage(err));
          this.projectSession.endSwitch();
        },
      });
  }

  /** @internal project-switch reload with stale-response protection. */
  reloadForProjectSwitch() {
    this.projectSwitchSub?.unsubscribe();
    const generation = ++this.loadGeneration;
    ++this.actionGeneration;
    this.busyId.set(null);
    this.actionLocked = false;
    this.loading.set(true);
    this.error.set('');
    this.actionError.set('');
    const projectId = this.projectSession.activeId();
    if (projectId == null) {
      this.items.set([]);
      this.loading.set(false);
      this.projectSession.endSwitch();
      return;
    }
    this.projectSwitchSub = this.api.listCoverageRecords(projectId).subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        this.items.set(res.items ?? []);
        this.loading.set(false);
        this.projectSession.endSwitch();
      },
      error: (err) => {
        if (generation !== this.loadGeneration) return;
        this.items.set([]);
        this.error.set(errorMessage(err));
        this.loading.set(false);
        this.projectSession.endSwitch();
      },
    });
  }

  selectRecord(id: number) {
    this.selectedRecordId.set(id);
  }

  remove(record: CoverageRecord) {
    if (this.actionLocked || this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null) return;
    const generation = ++this.actionGeneration;
    this.actionLocked = true;
    this.busyId.set(record.id);
    this.actionError.set('');
    this.api
      .deleteCoverageRecord(record.id, projectId)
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
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }
}
