import { DatePipe, DecimalPipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  OnInit,
  computed,
  effect,
  inject,
  signal,
  untracked,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';
import { ActiveProjectContext } from './active-project-context';
import { Api, CodeLineRecord } from './api';
import { errorMessage } from './api-error';
import { buildCodeLineRows, formatDiff } from './code-lines-diff';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

/** Shared so the visible time and the delete button's aria-label stay identical. */
const TIME_FORMAT = 'yyyy/MM/dd HH:mm';

@Component({
  selector: 'app-code-lines',
  imports: [RouterLink, DatePipe, DecimalPipe, ActiveProjectContext],
  templateUrl: './code-lines.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './code-lines.css',
})
export class CodeLinesPage implements OnInit {
  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);

  readonly projectSwitching = computed(() => this.projectSession.switching());
  readonly items = signal<CodeLineRecord[]>([]);
  readonly rows = computed(() => buildCodeLineRows(this.items()));
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
  readonly busyId = signal<number | null>(null);
  readonly pageBusy = computed(() => this.busyId() !== null || this.projectSwitching());
  readonly formatDiff = formatDiff;
  readonly timeFormat = TIME_FORMAT;
  /** Opening the page directly can run before the session knows the active project. */
  private readonly waitingForProject = signal(false);
  readonly projectLoadError = computed(() =>
    this.waitingForProject() ? this.projectSession.error() : '',
  );

  private listSub?: Subscription;
  /** A delete that answers after a reload or leaving the page must not touch the new list. */
  private actionGeneration = 0;

  constructor() {
    effect(() => {
      if (this.waitingForProject() && this.projectSession.bootstrapped()) {
        untracked(() => this.load());
      }
    });
  }

  ngOnInit() {
    this.load();
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () => this.load());
    this.destroyRef.onDestroy(() => {
      this.listSub?.unsubscribe();
      this.actionGeneration++;
    });
  }

  load() {
    // Unsubscribing drops the answer of an earlier load, including another project's.
    this.listSub?.unsubscribe();
    this.actionGeneration++;
    this.busyId.set(null);
    this.loading.set(true);
    this.error.set('');
    this.actionError.set('');
    const projectId = this.projectSession.activeId();
    const waiting = projectId == null && !this.projectSession.bootstrapped();
    this.waitingForProject.set(waiting);
    if (waiting) return;
    if (projectId == null) {
      this.items.set([]);
      this.loading.set(false);
      this.projectSession.endSwitch();
      return;
    }
    this.listSub = this.api.listCodeLineRecords(projectId).subscribe({
      next: (res) => {
        this.items.set(res.items ?? []);
        this.loading.set(false);
        this.projectSession.endSwitch();
      },
      error: (err) => {
        this.items.set([]);
        this.error.set(errorMessage(err));
        this.loading.set(false);
        this.projectSession.endSwitch();
      },
    });
  }

  reloadProjects() {
    this.projectSession.load();
  }

  remove(record: CodeLineRecord) {
    if (this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null) return;
    const generation = ++this.actionGeneration;
    this.busyId.set(record.id);
    this.actionError.set('');
    this.api.deleteCodeLineRecord(record.id, projectId).subscribe({
      next: () => {
        if (generation !== this.actionGeneration) return;
        this.busyId.set(null);
        this.items.update((rows) => rows.filter((row) => row.id !== record.id));
      },
      error: (err) => {
        if (generation !== this.actionGeneration) return;
        this.busyId.set(null);
        this.actionError.set(errorMessage(err));
      },
    });
  }
}
