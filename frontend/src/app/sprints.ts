import { ActiveProjectContext } from './active-project-context';
import {
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Subscription, finalize, forkJoin, map } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { textLimit } from './form-validation';
import { Modal } from './modal';
import { SPRINT_NAME_MAX, SprintSummary, SprintWeeklyRule, sprintStatusLabel } from './models';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';
import { validateSprintMetaForSave } from './sprint-meta';
import { SprintCreateDuration, sprintPresetEndDate } from './sprint-duration';

@Component({
  selector: 'app-sprints',
  imports: [RouterLink, ReactiveFormsModule, Modal, ActiveProjectContext],
  templateUrl: './sprints.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './sprints.css',
})
export class Sprints implements OnInit {
  readonly statusLabel = sprintStatusLabel;

  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);

  readonly projectSwitching = computed(() => this.projectSession.switching());
  private loadGeneration = 0;
  private createGeneration = 0;
  private disableRuleGeneration = 0;
  private projectSwitchSub?: Subscription;

  readonly sprints = signal<SprintSummary[]>([]);
  readonly weeklyRules = signal<SprintWeeklyRule[]>([]);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly createOpen = signal(false);
  readonly creating = signal(false);
  readonly formError = signal('');
  readonly disableRuleError = signal('');
  readonly disablingRuleId = signal<number | null>(null);

  readonly createForm = new FormGroup({
    name: new FormControl('', {
      nonNullable: true,
      validators: [textLimit(SPRINT_NAME_MAX, true)],
    }),
    startDate: new FormControl('', { nonNullable: true }),
    endDate: new FormControl('', { nonNullable: true }),
    duration: new FormControl<SprintCreateDuration>('2', { nonNullable: true }),
  });

  ngOnInit() {
    this.load();
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadForProjectSwitch(),
    );
    this.createForm.controls.startDate.valueChanges.subscribe(() => this.syncPresetEndDate());
    this.createForm.controls.duration.valueChanges.subscribe(() => this.syncPresetEndDate());
    this.destroyRef.onDestroy(() => {
      this.projectSwitchSub?.unsubscribe();
      this.loadGeneration++;
      this.createGeneration++;
      this.disableRuleGeneration++;
    });
  }

  load() {
    this.fetchSprintList(false);
  }

  /** @internal project-switch reload (generation-guarded). */
  reloadForProjectSwitch() {
    this.fetchSprintList(true);
  }

  private fetchSprintList(projectSwitch: boolean) {
    if (projectSwitch) {
      this.projectSwitchSub?.unsubscribe();
    }
    const generation = ++this.loadGeneration;
    if (projectSwitch) {
      ++this.createGeneration;
      this.createOpen.set(false);
      this.creating.set(false);
      this.formError.set('');
    }
    this.loading.set(true);
    this.error.set('');
    this.disableRuleError.set('');
    const projectId = this.projectSession.activeId() ?? undefined;
    const req = (projectId && projectId > 0
      ? forkJoin({
          sprints: this.api.listSprints(projectId),
          rules: this.api.listSprintWeeklyRules(projectId),
        })
      : this.api
          .listSprints(projectId)
          .pipe(map((sprints) => ({ sprints, rules: { rules: [] as SprintWeeklyRule[] } })))
    ).pipe(
      finalize(() => {
        if (generation === this.loadGeneration) this.loading.set(false);
      }),
    );
    const sub = req.subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        if ('sprints' in res && 'rules' in res) {
          this.sprints.set(sortSprintSummaries(res.sprints.sprints ?? []));
          this.weeklyRules.set(res.rules.rules ?? []);
        } else {
          const list = res as { sprints: SprintSummary[] };
          this.sprints.set(sortSprintSummaries(list.sprints ?? []));
          this.weeklyRules.set([]);
        }
        this.error.set('');
        this.projectSession.endSwitch();
      },
      error: (err) => {
        if (generation !== this.loadGeneration) return;
        this.sprints.set([]);
        this.weeklyRules.set([]);
        this.error.set(errorMessage(err));
        this.projectSession.endSwitch();
      },
    });
    if (projectSwitch) {
      this.projectSwitchSub = sub;
    }
  }

  durationMode(): SprintCreateDuration {
    return this.createForm.controls.duration.value;
  }

  endDateReadonly(): boolean {
    const mode = this.durationMode();
    return mode === '1' || mode === '2' || mode === '3' || mode === '4';
  }

  showEndDateField(): boolean {
    return this.durationMode() !== 'weekly';
  }

  openCreate() {
    if (this.loading() || this.creating() || this.projectSwitching()) return;
    this.createForm.reset({
      name: '',
      startDate: '',
      endDate: '',
      duration: '2',
    });
    this.formError.set('');
    this.createOpen.set(true);
  }

  closeCreate() {
    if (this.creating()) return;
    this.createOpen.set(false);
    this.formError.set('');
  }

  syncPresetEndDate() {
    if (!this.endDateReadonly()) return;
    const start = this.createForm.controls.startDate.value;
    const weeks = Number(this.durationMode());
    if (!start || !Number.isFinite(weeks)) return;
    const end = sprintPresetEndDate(start, weeks);
    if (end) {
      this.createForm.controls.endDate.setValue(end, { emitEvent: false });
    }
  }

  submitCreate() {
    if (this.creating() || this.projectSwitching()) return;
    if (this.createForm.invalid) {
      this.createForm.markAllAsTouched();
      return;
    }
    const { name, startDate, endDate, duration } = this.createForm.getRawValue();
    const trimmed = name.trim();
    const weekly = duration === 'weekly';
    if (!trimmed || !startDate) {
      this.createForm.markAllAsTouched();
      return;
    }
    if (!weekly) {
      if (!endDate) {
        this.createForm.markAllAsTouched();
        return;
      }
      const metaError = validateSprintMetaForSave(trimmed, '', startDate, endDate);
      if (metaError) {
        this.formError.set(metaError);
        return;
      }
    }
    const generation = ++this.createGeneration;
    this.creating.set(true);
    this.formError.set('');
    const projectId = this.projectSession.activeId() ?? undefined;
    this.api
      .createSprint(
        weekly
          ? { name: trimmed, startDate, weekly: true, projectId }
          : { name: trimmed, startDate, endDate, projectId },
      )
      .pipe(
        finalize(() => {
          if (generation === this.createGeneration) this.creating.set(false);
        }),
      )
      .subscribe({
        next: (created) => {
          if (generation !== this.createGeneration) return;
          this.createOpen.set(false);
          this.sprints.update((rows) => {
            const next = [
              {
                id: created.id,
                projectId: created.projectId,
                name: created.name,
                goal: created.goal,
                startDate: created.startDate,
                endDate: created.endDate,
                status: created.status,
                velocity: created.velocity,
                itemCount: created.itemCount ?? created.items?.length ?? 0,
                createdAt: created.createdAt,
                updatedAt: created.updatedAt,
              },
              ...rows.filter((r) => r.id !== created.id),
            ];
            return sortSprintSummaries(next);
          });
          if (weekly && projectId) {
            this.api.listSprintWeeklyRules(projectId).subscribe({
              next: (res) => this.weeklyRules.set(res.rules ?? []),
            });
          }
        },
        error: (err) => {
          if (generation !== this.createGeneration) return;
          this.formError.set(errorMessage(err));
        },
      });
  }

  disableWeeklyRule(rule: SprintWeeklyRule) {
    const projectId = this.projectSession.activeId();
    if (this.disablingRuleId() !== null || !projectId || projectId <= 0) return;
    const generation = ++this.disableRuleGeneration;
    this.disablingRuleId.set(rule.id);
    this.disableRuleError.set('');
    this.api
      .disableSprintWeeklyRule(rule.id, projectId)
      .pipe(
        finalize(() => {
          if (generation === this.disableRuleGeneration) this.disablingRuleId.set(null);
        }),
      )
      .subscribe({
        next: (updated) => {
          if (generation !== this.disableRuleGeneration) return;
          this.weeklyRules.update((rows) =>
            rows.map((r) => (r.id === updated.id ? updated : r)),
          );
        },
        error: (err) => {
          if (generation !== this.disableRuleGeneration) return;
          this.disableRuleError.set(errorMessage(err));
        },
      });
  }

  formatEndDate(endDate: string | null): string {
    return endDate ?? '期限なし';
  }
}

/** Match API list order: startDate desc, then id desc. */
export function sortSprintSummaries(rows: SprintSummary[]): SprintSummary[] {
  return [...rows].sort((a, b) => {
    if (a.startDate !== b.startDate) return a.startDate < b.startDate ? 1 : -1;
    return b.id - a.id;
  });
}