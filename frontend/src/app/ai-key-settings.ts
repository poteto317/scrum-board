import { Component, DestroyRef, inject, input, output, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Api } from './api';
import { AuthSession } from './auth-session';

type KeyState = 'active' | 'invalid' | 'missing' | 'unknown' | 'disabled' | 'checking';

@Component({
  selector: 'app-ai-key-settings',
  template: `
    <p role="status">{{ message() }} {{ descriptions[state()] }}</p>
    @if (state() === 'missing' || state() === 'invalid') {
      <p>全員が使う共通のキーです。利用料はこのキーの契約先に請求されます。</p>
      <label [for]="provider() + '-key'">新しい {{ provider() === 'claude' ? 'Claude' : 'OpenAI' }} API キー</label>
      <input #field [id]="provider() + '-key'" type="password" autocomplete="new-password"
        maxlength="1024" spellcheck="false" [disabled]="saving()" (input)="message.set('')" />
      <button class="primary" [id]="'save-' + provider() + '-key'" type="button" [disabled]="saving()" (click)="save(field)">
        {{ saving() ? '保存中…' : 'キーを保存' }}
      </button>
    }
    @if (state() !== 'checking' && state() !== 'disabled') {
      <button class="secondary" type="button" [disabled]="saving()" (click)="check()">状態を再確認</button>
    }
  `,
  styles: [':host { display: block; } input { width: min(100%, 24rem); margin: .5rem 0; display: block; }'],
})
export class AIKeySettings {
  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  private readonly destroyRef = inject(DestroyRef);
  private readonly owner = this.auth.user()?.id;
  readonly provider = input.required<'claude' | 'openai'>();
  readonly saved = output<void>();
  readonly saving = signal(false);
  readonly state = signal<KeyState>('checking');
  readonly message = signal('');
  readonly descriptions: Record<KeyState, string> = {
    active: '登録済みのキーは有効です。有効な間は変更できません。',
    invalid: '登録済みのキーは期限切れまたは無効です。新しいキーを登録できます。',
    missing: '未登録です。',
    unknown: '状態を確認できないため、保存できません。時間をおいて再確認してください。',
    disabled: 'サーバーで管理されています。画面からは変更できません。',
    checking: 'キーの状態を確認中…',
  };

  ngOnInit() { this.check(); }

  private isOwner() {
    return this.auth.isAdmin() && this.owner && this.owner === this.auth.user()?.id;
  }

  check(afterSave = false) {
    if (!this.isOwner() || this.saving()) return;
    this.state.set('checking');
    this.message.set('');
    this.api.getAIKeyStatus(this.provider()).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ status }) => this.state.set(afterSave && status !== 'active' ? 'unknown' : status),
      error: () => this.state.set('unknown'),
    });
  }

  save(field: HTMLInputElement) {
    if (this.saving() || !this.isOwner() || !['missing', 'invalid'].includes(this.state())) return;
    const key = field.value.trim();
    field.value = '';
    if (!/^sk-[!-~]{7,1021}$/.test(key) || (this.provider() === 'claude') !== key.startsWith('sk-ant-')) {
      this.message.set('API キーと提供元を確認してください。');
      return;
    }
    this.saving.set(true);
    this.message.set('');
    this.api.saveAIKey(this.provider(), key).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.saving.set(false);
        this.check(true);
        this.message.set('キーを保存しました。');
        this.saved.emit();
      },
      error: (err: { status?: number }) => {
        this.saving.set(false);
        if (err.status === 409) this.state.set('active');
        else if (err.status === 400) this.message.set('新しいキーと提供元を確認してください。');
        else {
          this.state.set('unknown');
          this.message.set('保存を確認できません。');
        }
      },
    });
  }
}
