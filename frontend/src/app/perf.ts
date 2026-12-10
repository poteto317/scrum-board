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
import { RouterLink } from '@angular/router';
import { Subscription, finalize } from 'rxjs';
import { Api, PerfRecord } from './api';
import { errorMessage } from './api-error';
import { buildPerfChartModel } from './perf-chart';
import { buildPerfCompare, orderPerfComparePair } from './perf-compare';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

const PERF_TIME_FORMAT = 'yyyy/MM/dd HH:mm';

@Component({
  selector: 'app-perf',
  imports: [RouterLink, DatePipe, ActiveProjectContext],
  templateUrl: './perf.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './perf.css',
})
export class PerfPage implements OnInit {
  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);

  readonly projectSwitching = computed(() => this.projectSession.switching());
  readonly items = signal<PerfRecord[]>([]);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
  readonly busyId = signal<number | null>(null);
  readonly pageBusy = computed(() => this.busyId() !== null || this.projectSwitching());
  readonly expandedId = signal<number | null>(null);
  readonly selectedIds = signal<number[]>([]);
  readonly samplesLoadingIds = signal<number[]>([]);
  readonly timeFormat = PERF_TIME_FORMAT;
  readonly chart = computed(() => {
    if (this.loading() || this.error() || this.projectSession.activeId() == null) return null;
    return buildPerfChartModel(this.items());
  });
  readonly compare = computed(() => {
    const ids = this.selectedIds();
    if (
      ids.length !== 2 ||
      this.loading() ||
      this.error() ||
      this.projectSession.activeId() == null
    ) {
      return null;
    }
    const rows = this.items();
    const a = rows.find((r) => r.id === ids[0]);
    const b = rows.find((r) => r.id === ids[1]);
    if (!a || !b) return null;
    if (!hasSamplesLoaded(a) || !hasSamplesLoaded(b)) return null;
    const [older, newer] = orderPerfComparePair(a, b);
    return buildPerfCompare(older, newer);
  });
  readonly expandedRecord = computed(() => {
    const id = this.expandedId();
    if (id == null) return null;
    const row = this.items().find((r) => r.id === id);
    if (!row || !hasSamplesLoaded(row)) return null;
    return row;
  });

  private loadGeneration = 0;
  private actionGeneration = 0;
  private samplesGenById = new Map<number, number>();
  private samplesSubs = new Map<number, Subscription>();
  private projectSwitchSub?: Subscription;
  private actionLocked = false;

  ngOnInit() {
    this.load();
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadForProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => {
      this.projectSwitchSub?.unsubscribe();
      this.cancelAllSamplesFetches();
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
      .listPerfRecords(projectId)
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

  reloadForProjectSwitch() {
    this.projectSwitchSub?.unsubscribe();
    const generation = ++this.loadGeneration;
    ++this.actionGeneration;
    this.busyId.set(null);
    this.actionLocked = false;
    this.expandedId.set(null);
    this.selectedIds.set([]);
    this.cancelAllSamplesFetches();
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
    this.projectSwitchSub = this.api.listPerfRecords(projectId).subscribe({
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

  toggleExpand(id: number) {
    this.expandedId.update((cur) => (cur === id ? null : id));
    if (this.expandedId() === id) this.ensureSamples(id);
  }

  isSelected(id: number) {
    return this.selectedIds().includes(id);
  }

  toggleSelect(id: number) {
    this.selectedIds.update((cur) => {
      if (cur.includes(id)) return cur.filter((x) => x !== id);
      if (cur.length >= 2) return cur;
      return [...cur, id];
    });
    if (this.selectedIds().includes(id)) this.ensureSamples(id);
  }

  isSamplesLoading(id: number) {
    return this.samplesLoadingIds().includes(id);
  }

  private cancelAllSamplesFetches() {
    for (const sub of this.samplesSubs.values()) sub.unsubscribe();
    this.samplesSubs.clear();
    this.samplesGenById.clear();
    this.samplesLoadingIds.set([]);
  }

  private ensureSamples(id: number) {
    const projectId = this.projectSession.activeId();
    if (projectId == null) return;
    const row = this.items().find((r) => r.id === id);
    if (!row || !needsSamplesFetch(row)) return;
    this.samplesSubs.get(id)?.unsubscribe();
    const generation = (this.samplesGenById.get(id) ?? 0) + 1;
    this.samplesGenById.set(id, generation);
    const requestedId = id;
    this.samplesLoadingIds.update((ids) => (ids.includes(id) ? ids : [...ids, id]));
    this.actionError.set('');
    const sub = this.api.getPerfRecord(id, projectId).subscribe({
      next: (detail) => {
        if (this.samplesGenById.get(requestedId) !== generation || detail.id !== requestedId) {
          this.samplesLoadingIds.update((ids) => ids.filter((x) => x !== requestedId));
          return;
        }
        this.items.update((rows) =>
          rows.map((r) =>
            r.id === requestedId
              ? {
                  ...r,
                  samples: detail.samples ?? [],
                  sampleCount: detail.sampleCount ?? detail.samples?.length ?? 0,
                  medianMsAvg: detail.medianMsAvg ?? r.medianMsAvg,
                }
              : r,
          ),
        );
        this.samplesLoadingIds.update((ids) => ids.filter((x) => x !== requestedId));
        this.samplesSubs.delete(requestedId);
      },
      error: (err) => {
        if (this.samplesGenById.get(requestedId) !== generation) return;
        this.samplesLoadingIds.update((ids) => ids.filter((x) => x !== requestedId));
        this.samplesSubs.delete(requestedId);
        this.actionError.set(errorMessage(err));
      },
    });
    this.samplesSubs.set(id, sub);
  }

  selectDisabled(id: number) {
    return this.selectedIds().length >= 2 && !this.isSelected(id);
  }

  formatCompareCell(value: number | null) {
    return value == null ? '—' : String(value);
  }

  remove(record: PerfRecord) {
    if (this.actionLocked || this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null) return;
    const generation = ++this.actionGeneration;
    this.actionLocked = true;
    this.busyId.set(record.id);
    this.actionError.set('');
    this.api
      .deletePerfRecord(record.id, projectId)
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
          if (this.expandedId() === record.id) this.expandedId.set(null);
          this.selectedIds.update((ids) => ids.filter((x) => x !== record.id));
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }
}

export function needsSamplesFetch(record: PerfRecord): boolean {
  const count = record.sampleCount ?? 0;
  const loaded = record.samples?.length ?? 0;
  return count > 0 && loaded === 0;
}

export function hasSamplesLoaded(record: PerfRecord): boolean {
  const count = record.sampleCount ?? 0;
  if (count <= 0) return true;
  return (record.samples?.length ?? 0) > 0;
}
