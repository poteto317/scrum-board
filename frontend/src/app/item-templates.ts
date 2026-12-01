import { CdkDragDrop, DragDropModule, moveItemInArray } from '@angular/cdk/drag-drop';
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
import { ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { AuthSession } from './auth-session';
import { ITEM_TEMPLATE_MANAGE_LABEL, ItemTemplate } from './item-template';
import { ItemTemplatesCreateSession } from './item-templates-create-session';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

@Component({
  selector: 'app-item-templates',
  imports: [RouterLink, ReactiveFormsModule, DragDropModule, ActiveProjectContext],
  providers: [ItemTemplatesCreateSession],
  templateUrl: './item-templates.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './item-templates.css',
})
export class ItemTemplatesPage implements OnInit {
  readonly session = inject(ItemTemplatesCreateSession);
  private readonly auth = inject(AuthSession);
  private readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);

  readonly title = ITEM_TEMPLATE_MANAGE_LABEL;
  readonly saving = signal(false);
  readonly projectSwitching = computed(() => this.projectSession.switching());
  readonly isAdmin = computed(() => this.auth.isAdmin());
  readonly pageBusy = computed(
    () => this.saving() || this.projectSwitching() || this.session.listLoading(),
  );

  ngOnInit() {
    this.load();
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadForProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => this.session.resetSelection());
  }

  load() {
    this.session.load(this.projectSession.activeId());
  }

  /** @internal project-switch reload: keep switching until list settles. */
  reloadForProjectSwitch() {
    this.session.resetSelection();
    this.saving.set(false);
    this.session.load(this.projectSession.activeId(), () => this.projectSession.endSwitch());
  }

  create() {
    if (!this.isAdmin() || this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null || projectId <= 0) return;
    this.session.create(projectId, this.saving);
  }

  update(id: number) {
    if (!this.isAdmin() || this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null || projectId <= 0) return;
    this.session.update(projectId, id, this.saving);
  }

  remove(id: number) {
    if (!this.isAdmin() || this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null || projectId <= 0) return;
    this.session.remove(projectId, id, this.saving, (m) => confirm(m));
  }

  onDrop(event: CdkDragDrop<ItemTemplate[]>) {
    if (!this.isAdmin() || event.previousIndex === event.currentIndex || this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null || projectId <= 0) return;
    const next = this.session.list().slice();
    moveItemInArray(next, event.previousIndex, event.currentIndex);
    this.session.reorder(projectId, next, this.saving);
  }

  move(index: number, delta: -1 | 1) {
    if (!this.isAdmin() || this.pageBusy()) return;
    const projectId = this.projectSession.activeId();
    if (projectId == null || projectId <= 0) return;
    const before = this.session.list().slice();
    const j = index + delta;
    if (j < 0 || j >= before.length) return;
    const next = before.slice();
    moveItemInArray(next, index, j);
    this.session.reorder(projectId, next, this.saving);
  }

  onMoveKeydown(event: KeyboardEvent) {
    if ((event.key === 'Enter' || event.key === ' ') && event.repeat) {
      event.preventDefault();
    }
  }
}
