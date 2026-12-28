import { Component, computed, DestroyRef, inject, input, output, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Api } from './api';
import type { AICredits, AIChatModel } from './api-ai';
import { AuthSession } from './auth-session';

const key = (m: AIChatModel) => m.provider + ':' + m.model;

@Component({
  selector: 'app-chat-model-settings',
  templateUrl: './chat-model-settings.html',
  styleUrl: './chat-model-settings.css',
})
export class ChatModelSettings {
  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  private readonly destroyRef = inject(DestroyRef);
  private readonly owner = this.auth.user()?.id;
  readonly credits = input.required<AICredits>();
  readonly saved = output<AIChatModel[]>();
  readonly saving = signal(false);
  readonly error = signal('');
  readonly success = signal(false);
  // Keep only explicit edits so key and limit updates can replace the catalog.
  private readonly edits = signal(new Map<string, boolean>());
  readonly models = computed(() => {
    const visible = new Set(this.credits().chatModels?.map(key));
    return (this.credits().availableChatModels ?? []).map((m) => ({
      ...m, visible: this.edits().get(key(m)) ?? visible.has(key(m)),
    }));
  });
  readonly groups = computed(() => [
    { name: 'Claude', items: this.models().filter((m) => m.provider === 'claude') },
    { name: 'OpenAI', items: this.models().filter((m) => m.provider === 'openai') },
  ].filter((group) => group.items.length));
  readonly count = computed(() => this.models().filter((m) => m.visible).length);
  readonly changed = computed(() => {
    const visible = new Set(this.credits().chatModels?.map(key));
    return this.models().some((m) => m.visible !== visible.has(key(m)));
  });

  setVisible(items: AIChatModel[], visible: boolean) {
    if (this.saving()) return;
    const edits = new Map(this.edits());
    for (const m of items) edits.set(key(m), visible);
    this.edits.set(edits);
    this.error.set('');
    this.success.set(false);
  }

  save() {
    if (!this.owner || this.owner !== this.auth.user()?.id || this.saving() || !this.count() || !this.changed()) return;
    this.saving.set(true);
    this.error.set('');
    const submitted = this.models();
    this.api.saveChatModels(this.owner, submitted).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.saving.set(false);
        this.success.set(true);
        this.edits.set(new Map());
        this.saved.emit(submitted.filter((m) => m.visible).map(({ provider, model }) => ({ provider, model })));
      },
      error: (err) => {
        this.saving.set(false);
        this.error.set(err.status === 409
          ? 'ログイン中の利用者または候補が変わりました。画面を再読み込みしてください。'
          : '保存できませんでした。もう一度お試しください。');
      },
    });
  }
}
