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
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Subscription, finalize } from 'rxjs';
import { Api, CoverageRecord } from './api';
import { errorMessage } from './api-error';
import { textLimit } from './form-validation';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';
import { buildCoverageChartModel } from './coverage-chart';

@Component({
  selector: 'app-coverage',
  imports: [RouterLink, ReactiveFormsModule, DatePipe, DecimalPipe, ActiveProjectContext],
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
  readonly saving = signal(false);
  readonly busyId = signal<number | null>(null);
  readonly pageBusy = computed(
    () => this.saving() || this.busyId() !== null || this.projectSwitching(),
  );
  readonly chart = computed(() => {
    if (this.loading() || this.error() || this.projectSession.activeId() == null) return null;
    return buildCoverageChartModel(this.items());
  });

  private loadGeneration = 0;
  private actionGeneration = 0;
  private projectSwitchSub?: Subscription;
  private actionLocked = false;

  readonly form = new FormGroup({
    percent: new FormControl<number | null>(null, {
      validators: [Validators.required, Validators.min(0), Validators.max(100)],
    }),
    branch: new FormControl('', { nonNullable: true, validators: [textLimit(200, true)] }),
    commitSha: new FormControl('', { nonNullable: true, validators: [textLimit(64)] }),
    note: new FormControl('', { nonNullable: true, validators: [textLimit(500)] }),
  });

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
    this.saving.set(false);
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

  add() {
    if (this.actionLocked || this.pageBusy()) return;
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    const projectId = this.projectSession.activeId();
    if (projectId == null) return;
    const generation = ++this.actionGeneration;
    this.actionLocked = true;
    this.saving.set(true);
    this.actionError.set('');
    const v = this.form.getRawValue();
    const percent = v.percent;
    if (percent == null) {
      this.actionLocked = false;
      this.saving.set(false);
      return;
    }
    this.api
      .createCoverageRecord(projectId, {
        percent,
        branch: v.branch.trim(),
        commitSha: v.commitSha.trim(),
        note: v.note,
      })
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) {
            this.actionLocked = false;
            this.saving.set(false);
          }
        }),
      )
      .subscribe({
        next: (created) => {
          if (generation !== this.actionGeneration) return;
          this.items.update((rows) => [created, ...rows].slice(0, 200));
          this.form.reset({ percent: null, branch: '', commitSha: '', note: '' });
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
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
