import { columnsForProject } from './column-scope';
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
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Subscription, finalize } from 'rxjs';
import { Api, RecurringRule } from './api';
import { errorMessage } from './api-error';
import { fetchBoardMeta } from './conditional-get';
import { describeCron } from './cron-label';
import { textLimit } from './form-validation';
import { Modal } from './modal';
import { Column } from './models';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';
import { RecurringSession } from './recurring-session';

@Component({
  selector: 'app-recurring',
  imports: [RouterLink, ReactiveFormsModule, Modal, ActiveProjectContext],
  templateUrl: './recurring.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './recurring.css',
})
export class RecurringPage implements OnInit {
  readonly session = inject(RecurringSession);
  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);

  /** テンプレートから `describeCron` を呼ぶための参照（日本語にできなければ null。そのとき一覧は元の式を出す）。 */
  readonly cronLabel = describeCron;
  readonly projectSwitching = computed(() => this.projectSession.switching());
  private readonly allColumns = signal<Column[]>([]);
  readonly columns = computed(() => columnsForProject(this.allColumns(), this.projectSession.activeId()));
  readonly actionError = signal('');
  readonly busy = signal(false);
  readonly editorOpen = signal(false);
  readonly editing = signal<RecurringRule | null>(null);
  readonly confirmDelete = signal<RecurringRule | null>(null);
  readonly pageBusy = computed(
    () => this.busy() || this.projectSwitching() || this.session.loading(),
  );

  /** Sync re-entry lock (L-653); set before signal/UI busy can flush. */
  private actionLocked = false;
  private columnsSub?: Subscription;

  readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [textLimit(80, true)] }),
    title: new FormControl('', { nonNullable: true, validators: [textLimit(200, true)] }),
    description: new FormControl('', { nonNullable: true, validators: [textLimit(10000)] }),
    // Defaults match BE defaultRecurringTZ / create omit behavior.
    cron: new FormControl('0 9 * * 1', {
      nonNullable: true,
      validators: [Validators.required],
    }),
    timezone: new FormControl('Asia/Tokyo', {
      nonNullable: true,
      validators: [Validators.required],
    }),
    columnId: new FormControl<number | null>(null, { validators: [Validators.required] }),
    enabled: new FormControl(true, { nonNullable: true }),
    intervalWeeks: new FormControl(1, {
      nonNullable: true,
      validators: [Validators.required, Validators.min(1), Validators.max(52)],
    }),
    intervalStart: new FormControl('', { nonNullable: true }),
  });

  /** 一覧の間隔表記（毎週なら null）。 */
  intervalLabel(rule: RecurringRule): string | null {
    const n = rule.intervalWeeks ?? 1;
    if (n <= 1) return null;
    const label = n === 2 ? '隔週' : `${n}週ごと`;
    return rule.intervalStart ? `${label}（${rule.intervalStart} の週から）` : label;
  }

  ngOnInit() {
    this.load();
    this.loadColumns();
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadForProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => {
      this.columnsSub?.unsubscribe();
      this.session.clear();
      this.actionLocked = false;
    });
  }

  columnName(columnId: number): string {
    return this.columns().find((c) => c.id === columnId)?.name ?? `列 #${columnId}`;
  }

  load() {
    this.session.load();
  }

  openCreate() {
    if (this.pageBusy() || this.editorOpen() || this.confirmDelete()) return;
    this.editing.set(null);
    this.actionError.set('');
    const firstCol = this.columns()[0]?.id ?? null;
    this.form.reset({
      name: '',
      title: '',
      description: '',
      cron: '0 9 * * 1',
      timezone: 'Asia/Tokyo',
      columnId: firstCol,
      enabled: true,
      intervalWeeks: 1,
      intervalStart: '',
    });
    this.editorOpen.set(true);
  }

  openEdit(rule: RecurringRule) {
    if (this.pageBusy() || this.editorOpen() || this.confirmDelete()) return;
    this.editing.set(rule);
    this.actionError.set('');
    this.form.reset({
      name: rule.name,
      title: rule.title,
      description: rule.description,
      cron: rule.cron,
      timezone: rule.timezone,
      columnId: rule.columnId,
      enabled: rule.enabled,
      intervalWeeks: rule.intervalWeeks ?? 1,
      intervalStart: rule.intervalStart ?? '',
    });
    this.editorOpen.set(true);
  }

  closeEditor() {
    if (this.busy()) return;
    this.editorOpen.set(false);
    this.editing.set(null);
  }

  save() {
    if (this.actionLocked || this.busy() || this.projectSwitching()) return;
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    this.actionLocked = true;
    this.busy.set(true);
    this.actionError.set('');
    const v = this.form.getRawValue();
    const columnId = v.columnId;
    if (columnId == null) {
      this.actionLocked = false;
      this.busy.set(false);
      return;
    }
    const body = {
      name: v.name.trim(),
      title: v.title.trim(),
      description: v.description,
      cron: v.cron.trim(),
      timezone: v.timezone.trim(),
      columnId,
      enabled: v.enabled,
      intervalWeeks: Number(v.intervalWeeks),
      intervalStart: v.intervalStart.trim() || null,
    };
    const editing = this.editing();
    const req = editing ? this.session.patch(editing.id, body) : this.session.create(body);
    req
      .pipe(
        finalize(() => {
          this.actionLocked = false;
          this.busy.set(false);
        }),
      )
      .subscribe({
        next: () => {
          this.editorOpen.set(false);
          this.editing.set(null);
        },
        error: (err) => this.actionError.set(errorMessage(err)),
      });
  }

  toggleEnabled(rule: RecurringRule) {
    if (this.actionLocked || this.busy() || this.projectSwitching()) return;
    if (this.editorOpen() || this.confirmDelete()) return;
    this.actionLocked = true;
    this.busy.set(true);
    this.actionError.set('');
    this.session
      .patch(rule.id, { enabled: !rule.enabled })
      .pipe(
        finalize(() => {
          this.actionLocked = false;
          this.busy.set(false);
        }),
      )
      .subscribe({
        error: (err) => this.actionError.set(errorMessage(err)),
      });
  }

  askDelete(rule: RecurringRule, event?: Event) {
    if (this.ignoreRepeatOrDouble(event)) return;
    if (this.pageBusy() || this.editorOpen() || this.confirmDelete()) return;
    this.confirmDelete.set(rule);
  }

  cancelDelete(event?: Event) {
    if (this.ignoreRepeatOrDouble(event)) return;
    if (this.busy()) return;
    this.confirmDelete.set(null);
  }

  confirmDeleteNow(event?: Event) {
    if (this.ignoreRepeatOrDouble(event)) return;
    const rule = this.confirmDelete();
    if (!rule || this.actionLocked || this.busy() || this.projectSwitching()) return;
    this.actionLocked = true;
    this.busy.set(true);
    this.actionError.set('');
    this.session
      .delete(rule.id)
      .pipe(
        finalize(() => {
          this.actionLocked = false;
          this.busy.set(false);
        }),
      )
      .subscribe({
        next: () => this.confirmDelete.set(null),
        error: (err) => this.actionError.set(errorMessage(err)),
      });
  }

  /** @internal project-switch reload: UI reset only; list fetch lives in RecurringSession. */
  reloadForProjectSwitch() {
    this.columnsSub?.unsubscribe();
    this.actionLocked = false;
    this.busy.set(false);
    this.editorOpen.set(false);
    this.editing.set(null);
    this.confirmDelete.set(null);
    this.actionError.set('');
    this.allColumns.set([]); // they are those of the project before
    this.loadColumns();
    this.session.reloadForProjectSwitch(() => this.projectSession.endSwitch());
  }

  private loadColumns() {
    this.columnsSub?.unsubscribe();
    this.columnsSub = fetchBoardMeta(
      this.api,
      this.projectSession.activeId() ?? undefined,
    ).subscribe({
      next: (meta) => {
        this.allColumns.set(meta.columns ?? []);
        const col = this.form.controls.columnId.value;
        if (!this.columns().some((c) => c.id === col)) {
          this.form.controls.columnId.setValue(this.columns()[0]?.id ?? null);
        }
      },
      error: () => {
        this.allColumns.set([]);
      },
    });
  }

  private ignoreRepeatOrDouble(event?: Event): boolean {
    if (!event) return false;
    if (event instanceof KeyboardEvent && event.repeat) return true;
    if (event instanceof MouseEvent && event.detail > 1) return true;
    return false;
  }
}
