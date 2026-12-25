import { ChangeDetectionStrategy, Component, inject, model, signal } from '@angular/core';
import { errorMessage } from './api-error';
import { AuthSession } from './auth-session';
import { TOO_MANY_REQUESTS, injectAfterLogin } from './login-flow';

/** ログイン画面の「登録せずに試す」 */
@Component({
  selector: 'app-trial-start',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button type="button" class="primary" [disabled]="busy()" (click)="start()">
      登録せずに試す
    </button>
    <p>見本のデータが入った、あなた専用の環境です。24時間で消えます。</p>
    <p role="status">{{ starting() ? '見本を準備しています…' : '' }}</p>
    @if (error()) {
      <p class="form-error" role="alert">{{ error() }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
      margin-bottom: 1.5rem;
      padding-bottom: 1rem;
      border-bottom: 1px solid var(--line);
    }
    button {
      width: 100%;
    }
    p {
      margin: 0.5rem 0 0;
      font-size: 0.85rem;
      color: var(--muted);
    }
    p:empty {
      margin: 0;
    }
  `,
})
export class TrialStart {
  private readonly auth = inject(AuthSession);
  // 元の画面（returnUrl）は、お試しの人には見られない
  private readonly afterLogin = injectAfterLogin('/');
  /** ほかのログインと、互いに押せなくする */
  readonly busy = model(false);
  protected readonly starting = signal(false);
  protected readonly error = signal('');

  start() {
    if (this.busy()) return;
    this.setStarting(true);
    this.error.set('');
    this.auth.startTrial().subscribe({
      next: () => {
        this.afterLogin();
        this.setStarting(false);
      },
      error: (err: unknown) => {
        const tooMany = (err as { status?: unknown } | null)?.status === 429;
        this.error.set(errorMessage(err, tooMany ? TOO_MANY_REQUESTS : undefined));
        this.setStarting(false);
      },
    });
  }

  private setStarting(starting: boolean) {
    this.starting.set(starting);
    this.busy.set(starting);
  }
}
