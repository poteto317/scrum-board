import { Component, DestroyRef, inject, output, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Api } from './api';
import { AuthSession } from './auth-session';

@Component({
  selector: 'app-openai-key-settings',
  template: `
    <p>「AIに聞く」で全員が使う共通のキーです。OpenAI の利用料はこのキーの契約先に請求されます。</p>
    <label for="openai-key">新しい OpenAI API キー</label>
    <input #field id="openai-key" type="password" autocomplete="new-password"
      maxlength="1024" spellcheck="false" [disabled]="saving()" (input)="message.set('')" />
    <button class="primary" id="save-openai-key" type="button" [disabled]="saving()" (click)="save(field)">
      {{ saving() ? '保存中…' : 'キーを保存' }}
    </button>
    <p role="status">{{ message() }}</p>
  `,
  styles: [':host { display: block; } input { width: min(100%, 24rem); margin: .5rem 0; display: block; }'],
})
export class OpenAIKeySettings {
  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  private readonly destroyRef = inject(DestroyRef);
  private readonly owner = this.auth.user()?.id;
  readonly saved = output<void>();
  readonly saving = signal(false);
  readonly message = signal('');

  save(field: HTMLInputElement) {
    if (this.saving() || !this.auth.isAdmin() || !this.owner || this.owner !== this.auth.user()?.id) return;
    const key = field.value.trim();
    field.value = '';
    if (!/^sk-[!-~]{7,1021}$/.test(key)) {
      this.message.set('OpenAI の API キーを確認してください。');
      return;
    }
    this.saving.set(true);
    this.message.set('');
    this.api.saveOpenAIKey(key).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.saving.set(false);
        this.message.set('キーを保存しました。OpenAI への接続はまだ確認していません。');
        this.saved.emit();
      },
      error: () => {
        this.saving.set(false);
        this.message.set('保存を確認できません。キーとサーバーの保存先設定を確認してください。');
      },
    });
  }
}
