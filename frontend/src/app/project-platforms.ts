import { Component, computed, DestroyRef, inject, input, output, signal } from '@angular/core';
import { PROJECT_PLATFORMS, Project, ProjectPlatform } from './models';
import { ProjectSession } from './project-session';

@Component({
  selector: 'app-project-platforms',
  template: `
    <fieldset [disabled]="busy()">
      <legend>
        <span class="sr-only">{{ project().name }} の</span>対象環境
      </legend>
      <div class="choices">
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
        <button
          type="button"
          class="secondary"
          [attr.aria-label]="project().name + ' の対象環境を保存'"
          [disabled]="!draft()"
          (click)="save()"
        >
          保存
        </button>
      </div>
    </fieldset>
  `,
  styles: `
    :host {
      flex-basis: 100%;
      min-width: 0;
      padding-inline-start: min(2.25rem, 8%);
    }
    fieldset {
      min-width: 0;
      border: 0;
      margin: 0;
      padding: 0;
    }
    legend {
      padding: 0;
      font-size: 0.85rem;
      color: var(--accent);
    }
    .choices {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 4px 14px;
    }
    label {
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
  `,
})
export class ProjectPlatforms {
  private readonly session = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);
  readonly project = input.required<Project>();
  readonly busy = input.required<boolean>();
  readonly notice = output<string>();
  protected readonly choices = PROJECT_PLATFORMS;
  protected readonly draft = signal<ProjectPlatform[] | null>(null);
  protected readonly selected = computed(() => this.draft() ?? this.project().platforms ?? []);

  protected toggle(name: ProjectPlatform, checked: boolean) {
    const current = this.selected();
    this.draft.set(
      this.choices.filter((value) => (value === name ? checked : current.includes(value))),
    );
  }

  protected save() {
    const draft = this.draft();
    if (this.busy() || !draft) return;
    this.notice.emit('');
    this.session.setPlatforms(this.project().id, draft).subscribe({
      next: (saved) => {
        if (this.destroyRef.destroyed) return;
        this.draft.set(null);
        this.notice.emit(`「${saved.name}」の対象環境を保存しました。`);
      },
      error: () => {
        // ProjectSession displays the error. Keep this row's draft for retry.
      },
    });
  }
}
