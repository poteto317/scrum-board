import { Component, DestroyRef, inject, input, output, signal } from '@angular/core';
import { Modal } from './modal';
import { Project } from './models';
import { normalizeRepositoryUrlInput } from './project-repository-url';
import { ProjectSession } from './project-session';
import { ignoreRepeatedKey, isRepeatedClick } from './repeated-press';
import { isSendKey } from './send-key';

@Component({
  selector: 'app-project-repository-dialog',
  imports: [Modal],
  template: `
    <dialog appModal class="modal-backdrop" aria-labelledby="repo-title" aria-describedby="repo-project"
      (cancel)="$event.preventDefault(); close()" (close)="closed.emit()">
      <section class="modal" tabindex="-1">
        <header class="modal-header">
          <h2 id="repo-title">リポジトリ URL の変更</h2>
          <button type="button" class="icon-button" aria-label="閉じる" [disabled]="saving()"
            (click)="close($event)" (keydown)="ignoreRepeatedKey($event)">×</button>
        </header>
        <p id="repo-project">{{ project().name }}</p>
        <label for="repo-url">リポジトリ URL</label>
        <input #field id="repo-url" type="url" autofocus autocomplete="off" spellcheck="false"
          placeholder="https://github.com/org/repo"
          [value]="draft() ?? project().repositoryUrl ?? ''" [readOnly]="saving() || busy()"
          [attr.aria-invalid]="error()?.invalid ? true : null"
          [attr.aria-describedby]="error() ? 'repo-hint repo-error' : 'repo-hint'"
          (input)="edit(field.value)" (keydown.enter)="onEnter($any($event))" />
        <p id="repo-hint">空欄で保存すると、登録した URL を削除します。</p>
        @for (issue of error() ? [error()!] : []; track issue) {
          <p class="form-error" id="repo-error" role="alert">{{ issue.message }}</p>
        }
        <div class="form-actions">
          <button type="button" class="secondary" [disabled]="saving()"
            (click)="close($event)" (keydown)="ignoreRepeatedKey($event)">キャンセル</button>
          <button type="button" class="primary" [attr.aria-disabled]="saving() || busy() ? true : null"
            (click)="save($event)" (keydown)="ignoreRepeatedKey($event)">
            {{ saving() ? '保存中…' : '保存' }}
          </button>
        </div>
      </section>
    </dialog>
  `,
  styles: `
    #repo-project, .form-error { overflow-wrap: anywhere; }
    #repo-hint { font-size: .875rem; margin-top: .5rem; }
    button[aria-disabled='true'] { cursor: wait; opacity: .55; }
  `,
})
export class ProjectRepositoryDialog {
  private readonly session = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);
  readonly project = input.required<Project>();
  readonly busy = input.required<boolean>();
  readonly closed = output<void>();
  readonly notice = output<string>();
  protected readonly ignoreRepeatedKey = ignoreRepeatedKey;
  protected readonly draft = signal<string | null>(null);
  protected readonly saving = signal(false);
  // A new alert element announces even a repeated error on the next save.
  protected readonly error = signal<{ message: string; invalid: boolean } | null>(null);

  protected edit(value: string) {
    this.draft.set(value);
    this.error.set(null);
  }

  protected close(event?: MouseEvent) {
    if (this.saving() || (event && isRepeatedClick(event))) return;
    this.session.error.set('');
    this.closed.emit();
  }

  protected onEnter(event: KeyboardEvent) {
    if (!isSendKey(event)) return;
    event.preventDefault();
    if (!event.repeat) this.save();
  }

  protected save(event?: MouseEvent) {
    if (this.saving() || this.busy() || (event && isRepeatedClick(event))) return;
    const project = this.project();
    const url = normalizeRepositoryUrlInput(this.draft() ?? project.repositoryUrl ?? '');
    if (url === null) {
      this.error.set({
        invalid: true,
        message: 'https で始まる URL（ホスト必須・ユーザー情報なし・最大 2048 文字）を入力してください。',
      });
      return;
    }
    this.error.set(null);
    this.saving.set(true);
    this.session.setRepositoryUrl(project.id, url).subscribe({
      next: () => {
        if (this.destroyRef.destroyed) return;
        const result = url ? 'を保存しました' : project.repositoryUrl ? 'を消しました' : 'は空のままです';
        this.notice.emit(`「${project.name}」のリポジトリ URL ${result}。`);
        this.closed.emit();
      },
      // ProjectSession completes without a value when another update wins the race.
      complete: () => this.saving.set(false),
      error: () => {
        this.saving.set(false);
        this.error.set({ message: this.session.error(), invalid: false });
      },
    });
  }
}
