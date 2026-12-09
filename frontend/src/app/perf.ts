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
  readonly timeFormat = PERF_TIME_FORMAT;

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
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }
}
