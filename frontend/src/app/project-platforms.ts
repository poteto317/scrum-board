import { Component, DestroyRef, ElementRef, computed, inject, input, output, signal } from '@angular/core';
import { Modal } from './modal';
import { PROJECT_PLATFORMS, Project, ProjectPlatform } from './models';
import { ProjectSession } from './project-session';
import { ignoreRepeatedKey, isRepeatedClick } from './repeated-press';

/** プロジェクトの対象環境を設定するダイアログ（#443） */
@Component({
  selector: 'app-project-platforms',
  imports: [Modal],
  template: `
    <dialog
      appModal
      class="modal-backdrop"
      aria-labelledby="modal-platforms-title"
      aria-describedby="modal-platforms-project"
      (cancel)="$event.preventDefault(); close()"
      (close)="closed.emit()"
    >
      <section class="modal" tabindex="-1">
        <header class="modal-header">
          <h2 id="modal-platforms-title">対象環境</h2>
          <button
            class="icon-button"
            type="button"
            aria-label="閉じる"
            [disabled]="saving()"
            (click)="close()"
            (keydown)="ignoreRepeatedKey($event)"
          >
            ×
          </button>
        </header>
        <p id="modal-platforms-project">{{ project().name }}</p>
        <fieldset [disabled]="saving() || busy()">
          <legend class="sr-only">{{ project().name }} の対象環境</legend>
          @for (name of choices; track name) {
            <label>
              <input
                #box
                type="checkbox"
                [value]="name"
                [checked]="selected().includes(name)"
                (change)="toggle(name, box.checked)"
              />
              {{ name }}
            </label>
          }
        </fieldset>
        @if (session.error()) {
          <p class="form-error" role="alert">{{ session.error() }}</p>
        }
        <div class="form-actions">
          <!-- disabled would drop the focus while saving, so it only refuses to act -->
          <button
            class="primary"
            type="button"
            [attr.aria-disabled]="saving() || busy() ? true : null"
            (click)="save()"
            (keydown)="ignoreRepeatedKey($event)"
          >
            {{ saving() ? '保存中…' : '保存' }}
          </button>
        </div>
      </section>
    </dialog>
  `,
  styles: `
    #modal-platforms-project {
      overflow-wrap: anywhere;
    }
    fieldset {
      display: flex;
      flex-wrap: wrap;
      gap: 4px 14px;
      min-width: 0;
      border: 0;
      margin: 0 0 1rem;
      padding: 0;
    }
    label {
      display: inline-flex;
      align-items: center;
      min-height: 36px;
      margin: 0;
      gap: 6px;
      cursor: pointer;
    }
    input {
      width: 16px;
      height: 16px;
      margin: 0;
      padding: 0;
      accent-color: var(--accent);
    }
    input:focus-visible {
      outline: 2px solid var(--accent);
      outline-offset: 2px;
    }
    button[aria-disabled='true'] {
      cursor: wait;
      opacity: 0.55;
    }
  `,
})
export class ProjectPlatforms {
  protected readonly session = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);
  readonly project = input.required<Project>();
  readonly busy = input.required<boolean>();
  readonly notice = output<string>();
  readonly closed = output<void>();
  protected readonly choices = PROJECT_PLATFORMS;
  protected readonly draft = signal<ProjectPlatform[] | null>(null);
  protected readonly saving = signal(false);
  protected readonly selected = computed(() => this.draft() ?? this.project().platforms ?? []);
  protected readonly ignoreRepeatedKey = ignoreRepeatedKey;

  constructor() {
    // ダブルクリックの 2 回目（開くボタンから落ちるものを含む）は、テンプレートの (click) より先に止める
    const host: HTMLElement = inject(ElementRef).nativeElement;
    const ignore = (event: MouseEvent) => {
      if (!isRepeatedClick(event)) return;
      event.preventDefault();
      event.stopImmediatePropagation();
    };
    host.addEventListener('click', ignore, true);
    this.destroyRef.onDestroy(() => host.removeEventListener('click', ignore, true));
  }

  protected toggle(name: ProjectPlatform, checked: boolean) {
    const current = this.selected();
    this.draft.set(
      this.choices.filter((value) => (value === name ? checked : current.includes(value))),
    );
  }

  protected close() {
    if (this.saving()) return;
    this.session.error.set('');
    this.closed.emit();
  }

  protected save() {
    if (this.saving() || this.busy()) return;
    const draft = this.draft();
    if (!draft || this.isSaved(draft)) {
      this.close();
      return;
    }
    this.notice.emit('');
    this.saving.set(true);
    this.session.setPlatforms(this.project().id, draft).subscribe({
      next: (saved) => {
        if (this.destroyRef.destroyed) return;
        this.notice.emit(`「${saved.name}」の対象環境を保存しました。`);
        this.closed.emit();
      },
      // ProjectSession keeps the message. The selection stays for retry.
      error: () => this.saving.set(false),
    });
  }

  private isSaved(draft: ProjectPlatform[]): boolean {
    const saved = this.project().platforms ?? [];
    return saved.length === draft.length && draft.every((name) => saved.includes(name));
  }
}
