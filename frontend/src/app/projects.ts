import {
  CdkDrag,
  CdkDragDrop,
  CdkDragHandle,
  CdkDropList,
  moveItemInArray,
} from '@angular/cdk/drag-drop';
import {
  afterNextRender,
  Component,
  computed,
  effect,
  inject,
  Injector,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { errorMessage } from './api-error';
import { CopyFeedbackBanner } from './copy-feedback-banner';
import { textLimit } from './form-validation';
import { COPY_FEEDBACK_CLEAR_MS } from './latest-copy-feedback';
import { Modal } from './modal';
import { Project } from './models';
import { ProjectPlatforms } from './project-platforms';
import { normalizeRepositoryUrlInput } from './project-repository-url';
import { ProjectMembers } from './project-members';
import { ProjectSession } from './project-session';
import { ReceivedInvitations } from './received-invitations';
import { ignoreRepeatedKey } from './repeated-press';
import { isSendKey } from './send-key';
import { Trial } from './trial';

@Component({
  selector: 'app-projects',
  imports: [
    RouterLink,
    ReactiveFormsModule,
    Modal,
    CopyFeedbackBanner,
    ProjectMembers,
    ProjectPlatforms,
    ReceivedInvitations,
    CdkDropList,
    CdkDrag,
    CdkDragHandle,
  ],
  templateUrl: './projects.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './projects.css',
})
export class ProjectsPage {
  readonly projectSession = inject(ProjectSession);
  protected readonly trial = inject(Trial);

  readonly modalOpen = signal(false);
  readonly formError = signal('');
  readonly saving = signal(false);
  /** Local order for optimistic DnD; null means use session.projects(). */
  readonly draftOrder = signal<Project[] | null>(null);

  readonly projectForm = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [textLimit(80, true)] }),
  });

  /** The project whose members are shown. One at a time keeps the list readable. */
  readonly membersOf = signal<number | null>(null);

  /** The project whose platform dialog is open. */
  readonly platformsOf = signal<number | null>(null);
  readonly platformsProject = computed(
    () => this.list().find((p) => p.id === this.platformsOf() && p.canManage) ?? null,
  );

  /** The result of an action that no other part of the page shows. */
  readonly notice = signal('');

  constructor() {
    // The dialog is gone with its project. Forget it, so that it does not reopen by itself.
    effect(() => {
      if (this.platformsOf() !== null && !this.platformsProject()) this.platformsOf.set(null);
    });
    effect((onCleanup) => {
      if (!this.notice()) return;
      const timer = setTimeout(() => this.notice.set(''), COPY_FEEDBACK_CLEAR_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }

  onLeft(project: Project) {
    this.notice.set(`「${project.name}」から抜けました。`);
  }

  toggleMembers(project: Project) {
    this.notice.set('');
    this.membersOf.update((id) => (id === project.id ? null : project.id));
  }

  readonly list = computed(() => this.draftOrder() ?? this.projectSession.projects());
  readonly pageBusy = computed(
    () => this.projectSession.switching() || this.projectSession.mutating() || this.saving(),
  );

  private platformsOpener: HTMLElement | null = null;
  private readonly injector = inject(Injector);

  openPlatforms(project: Project, event: Event) {
    if (this.pageBusy()) return;
    this.platformsOpener = event.currentTarget as HTMLElement;
    this.notice.set('');
    this.projectSession.error.set('');
    this.platformsOf.set(project.id);
  }

  /** The dialog is removed from the page before it closes, so the browser cannot restore focus. */
  closePlatforms() {
    this.platformsOf.set(null);
    afterNextRender(() => this.platformsOpener?.focus(), { injector: this.injector });
  }

  openAdd() {
    if (this.modalOpen() || this.pageBusy()) {
      return;
    }
    this.notice.set('');
    this.projectForm.reset({ name: '' });
    this.formError.set('');
    this.projectSession.error.set('');
    this.modalOpen.set(true);
  }

  closeModal() {
    if (this.saving()) return;
    this.modalOpen.set(false);
    this.projectForm.reset({ name: '' });
    this.formError.set('');
  }

  submitAdd() {
    if (this.pageBusy()) {
      return;
    }
    if (this.projectForm.invalid) {
      this.projectForm.markAllAsTouched();
      return;
    }
    const name = this.projectForm.controls.name.value.trim();
    this.saving.set(true);
    this.formError.set('');
    let gotNext = false;
    this.projectSession.create(name).subscribe({
      next: (project) => {
        gotNext = true;
        this.modalOpen.set(false);
        this.projectForm.reset({ name: '' });
        this.draftOrder.set(null);
        this.switchToCreatedProject(project.id);
      },
      error: (e) => {
        this.formError.set(e instanceof Error && e.message ? e.message : errorMessage(e));
        this.saving.set(false);
      },
      complete: () => {
        if (!gotNext) {
          this.formError.set('作成できませんでした');
          this.saving.set(false);
        }
      },
    });
  }

  private switchToCreatedProject(projectId: number) {
    let gotSwitched = false;
    this.projectSession.switchTo(projectId).subscribe({
      next: () => {
        gotSwitched = true;
        this.saving.set(false);
      },
      error: () => this.saving.set(false),
      complete: () => {
        if (!gotSwitched) {
          this.projectSession.error.set('切替できませんでした');
          this.saving.set(false);
        }
      },
    });
    this.projectSession.endMutating();
  }

  rename(project: Project) {
    if (this.pageBusy()) return;
    const name = window.prompt('新しいプロジェクト名', project.name);
    if (name == null) return;
    this.notice.set('');
    this.projectSession.rename(project.id, name);
  }

  readonly repoDrafts = signal<Record<number, string>>({});
  /** Wrong URLs. Each rejected save has a new id: the page then shows a new alert, which is read again. */
  readonly repoErrors = signal<Record<number, { id: number; message: string }>>({});
  private lastRepoErrorId = 0;

  repoDraft(project: Project): string {
    const drafts = this.repoDrafts();
    if (Object.prototype.hasOwnProperty.call(drafts, project.id)) {
      return drafts[project.id]!;
    }
    return project.repositoryUrl ?? '';
  }

  onRepoDraft(projectId: number, value: string) {
    this.notice.set('');
    this.repoDrafts.update((m) => ({ ...m, [projectId]: value }));
    this.repoErrors.update((m) => {
      const next = { ...m };
      delete next[projectId];
      return next;
    });
  }

  onRepoEnter(event: KeyboardEvent, project: Project) {
    if (!isSendKey(event)) return;
    event.preventDefault();
    if (!event.repeat) this.saveRepositoryUrl(project);
  }

  /** A held key would press the next button: a save that keeps the focus, or one in a new dialog. */
  protected readonly ignoreRepeatedKey = ignoreRepeatedKey;

  saveRepositoryUrl(project: Project) {
    if (this.pageBusy()) return;
    this.notice.set('');
    const raw = this.repoDraft(project);
    const normalized = normalizeRepositoryUrlInput(raw);
    if (normalized === null) {
      this.repoErrors.update((m) => ({
        ...m,
        [project.id]: {
          id: ++this.lastRepoErrorId,
          message:
            'https で始まる URL（ホスト必須・ユーザー情報なし・最大 2048 文字）を入力してください。',
        },
      }));
      return;
    }
    this.projectSession.setRepositoryUrl(project.id, normalized).subscribe({
      next: () => {
        const result = normalized
          ? 'を保存しました'
          : project.repositoryUrl
            ? 'を消しました'
            : 'は空のままです';
        this.notice.set(`「${project.name}」のリポジトリ URL ${result}。`);
        this.repoDrafts.update((m) => {
          const next = { ...m };
          delete next[project.id];
          return next;
        });
        this.repoErrors.update((m) => {
          const next = { ...m };
          delete next[project.id];
          return next;
        });
      },
      error: () => {
        // session.error already set; keep draft for retry
      },
    });
  }

  canDelete(): boolean {
    return this.projectSession.canDelete();
  }

  onDestructiveKeydown(event: KeyboardEvent) {
    if ((event.key === 'Enter' || event.key === ' ') && event.repeat) {
      event.preventDefault();
    }
  }

  delete(project: Project) {
    if (!this.canDelete()) return;
    const ok = window.confirm(
      `「${project.name}」を削除しますか？アイテムが無いプロジェクトだけ削除できます。このプロジェクトのラベルとステータスも消えます。`,
    );
    if (!ok) return;
    this.notice.set('');
    this.draftOrder.set(null);
    this.projectSession.delete(project.id);
  }

  onDrop(event: CdkDragDrop<Project[]>) {
    if (event.previousIndex === event.currentIndex) return;
    if (this.pageBusy()) return;
    const before = this.list().slice();
    const next = before.slice();
    moveItemInArray(next, event.previousIndex, event.currentIndex);
    this.applyReorder(next);
  }

  move(index: number, delta: -1 | 1) {
    if (this.pageBusy()) return;
    const before = this.list().slice();
    const j = index + delta;
    if (j < 0 || j >= before.length) return;
    const next = before.slice();
    moveItemInArray(next, index, j);
    this.applyReorder(next);
  }

  onMoveKeydown(event: KeyboardEvent) {
    if ((event.key === 'Enter' || event.key === ' ') && event.repeat) {
      event.preventDefault();
    }
  }

  private applyReorder(next: Project[]) {
    this.notice.set('');
    // Failures surface via ProjectSession.error; drop draft so list() reads session again.
    this.draftOrder.set(next);
    const ids = next.map((p) => p.id);
    let gotNext = false;
    this.projectSession.reorder(ids).subscribe({
      next: () => {
        gotNext = true;
        this.draftOrder.set(null);
      },
      error: () => {
        this.draftOrder.set(null);
      },
      complete: () => {
        if (!gotNext) {
          this.draftOrder.set(null);
        }
      },
    });
  }
}
