import { signal, WritableSignal } from '@angular/core';
import { FormControl, FormGroup } from '@angular/forms';
import { finalize } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import {
  CreateItemPendingAttachments,
  resolveCreateAttachProjectId,
  uploadCreateItemPendingAttachments,
} from './create-item-pending-attachments';
import { textLimit } from './form-validation';
import { ItemTemplatesCreateSession } from './item-templates-create-session';
import { Column, Item } from './models';
import { clipboardFilesToAttach } from './paste-content';
import { ProjectSession } from './project-session';
import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';
import { TRIAL_NO_FILES, Trial } from './trial';

export type AddItemDraftDeps = {
  api: Api;
  projectSession: ProjectSession;
  itemTemplates: ItemTemplatesCreateSession;
  saving: WritableSignal<boolean>;
  formError: WritableSignal<string>;
  trial: Trial;
};

export type AddItemSubmit = {
  /** The screen's own guard, asked after the form and `saving`. */
  blocked: () => boolean;
  columns: () => Column[];
  /** Puts the new item into the screen's list and cache; returns the item the attachments go to. */
  created: (card: Item) => Item;
  closeDialog: () => void;
  afterClose?: () => void;
};

/**
 * What the board's and the backlog's add-item dialogs share: the form, the labels picked, the
 * attachments waiting to be uploaded, and creating the item.
 */
export class AddItemDraft {
  readonly form = new FormGroup({
    title: new FormControl('', { nonNullable: true, validators: [textLimit(200, true)] }),
    description: new FormControl('', { nonNullable: true, validators: [textLimit(10000)] }),
  });
  /** The title error is armed only when the add button was pressed with an invalid title, never by blur (#255). */
  readonly titleErrorArmed = signal(false);
  readonly labelIds = signal<number[]>([]);
  readonly labelNotice = signal('');
  readonly pending = new CreateItemPendingAttachments();
  /** A failed upload after the item was created; it outlives the dialog. */
  readonly attachError = signal('');

  constructor(private readonly deps: AddItemDraftDeps) {}

  /** Empties what the last dialog left; the screen opens the dialog after this. */
  reset() {
    this.form.reset({ title: '', description: '' });
    this.titleErrorArmed.set(false);
    this.deps.formError.set('');
    this.labelIds.set([]);
    this.labelNotice.set('');
    this.pending.clear();
    this.deps.itemTemplates.resetSelection();
    this.deps.itemTemplates.load(this.deps.projectSession.activeId());
  }

  chooseLabels(ids: number[]) {
    this.labelIds.set(ids);
    this.labelNotice.set('');
  }

  /** The chosen labels belong to the project that was shown before. */
  dropLabels() {
    if (this.labelIds().length === 0) return;
    this.labelIds.set([]);
    this.labelNotice.set('プロジェクトを切り替えたため、ラベルの選択を外しました。');
  }

  paste(event: ClipboardEvent) {
    const files = clipboardFilesToAttach(event.clipboardData);
    if (!files.length) return;
    event.preventDefault();
    if (this.deps.trial.active()) {
      this.pending.setHint(TRIAL_NO_FILES);
      return;
    }
    void this.pending.queue(files, this.deps.saving());
  }

  selectFiles(event: Event) {
    const input = event.target as HTMLInputElement | null;
    const list = input?.files;
    if (!list?.length) return;
    const files = Array.from(list);
    if (input) input.value = '';
    void this.pending.queue(files, this.deps.saving());
  }

  removeFile(index: number) {
    this.pending.removeAt(index, this.deps.saving());
  }

  /** No unsubscribe on destroy: an item created after the screen is left still gets its attachments. */
  submit(options: AddItemSubmit) {
    const { api, projectSession, saving, formError } = this.deps;
    if (this.form.controls.title.invalid) this.titleErrorArmed.set(true);
    if (this.form.invalid || saving() || options.blocked()) return;
    if (this.pending.blockSubmitIfBusy()) return;
    const todoId = todoColumnId(options.columns());
    if (todoId == null) {
      formError.set(TODO_COLUMN_MISSING);
      return;
    }
    saving.set(true);
    formError.set('');
    const value = this.form.getRawValue();
    const labelIds = this.labelIds();
    const shownProjectId = projectSession.shownProjectId();
    this.form.disable({ emitEvent: false });
    api
      .createItem({
        ...value,
        title: value.title.trim(),
        columnId: todoId,
        // The project on screen may differ from the one the server has as the active one.
        ...(shownProjectId ? { projectId: shownProjectId } : {}),
        ...(labelIds.length > 0 ? { labelIds } : {}),
      })
      .pipe(
        finalize(() => {
          saving.set(false);
          this.form.enable({ emitEvent: false });
        }),
      )
      .subscribe({
        next: (card) => {
          const item = options.created(card);
          this.labelIds.set([]);
          const files = this.pending.takeSnapshotAndClear();
          const itemNumber = item.number;
          const projectId = resolveCreateAttachProjectId(item.projectId, projectSession.activeId());
          options.closeDialog();
          options.afterClose?.();
          uploadCreateItemPendingAttachments({
            files,
            upload: (file) => api.uploadAttachment(itemNumber, file, 'description', projectId),
            onFailure: (message) => this.attachError.set(message),
          });
        },
        error: (e) => {
          formError.set(errorMessage(e));
          // The project goes in the body, where the interceptor does not look for it.
          projectSession.recheckIfRefused(shownProjectId ?? null, e?.status);
        },
      });
  }
}
