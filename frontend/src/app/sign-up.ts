import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  ElementRef,
  OnInit,
  inject,
  signal,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { injectAfterLogin, injectReturnUrlParams } from './login-flow';
import { Api } from './api';
import { errorMessage } from './api-error';
import { AuthSession } from './auth-session';
import { SignUpProblems, signUpProblems } from './sign-up-input';

/** loading: 登録できるか確認中 / closed: 受け付けていない / failed: 確認できなかった */
type SignUpState = 'loading' | 'open' | 'closed' | 'failed';

const NO_PROBLEMS: SignUpProblems = { loginName: null, password: null, displayName: null };

@Component({
  selector: 'app-sign-up',
  imports: [ReactiveFormsModule, RouterLink],
  templateUrl: './sign-up.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './login.css',
})
export class SignUp implements OnInit {
  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly changes = inject(ChangeDetectorRef);
  private readonly afterLogin = injectAfterLogin();

  readonly loginParams = injectReturnUrlParams();
  readonly state = signal<SignUpState>('loading');
  readonly submitting = signal(false);
  readonly showPassword = signal(false);
  readonly problems = signal(NO_PROBLEMS);
  readonly error = signal('');

  readonly form = new FormGroup({
    loginName: new FormControl('', { nonNullable: true }),
    password: new FormControl('', { nonNullable: true }),
    displayName: new FormControl('', { nonNullable: true }),
  });

  ngOnInit() {
    this.loadConfig();
  }

  loadConfig() {
    this.state.set('loading');
    this.api.publicConfig().subscribe({
      next: (config) => this.state.set(config.signup === true ? 'open' : 'closed'),
      error: () => this.state.set('failed'),
    });
  }

  submit() {
    if (this.submitting()) return;
    const input = this.form.getRawValue();
    const problems = signUpProblems(input);
    this.problems.set(problems);
    this.error.set('');
    const invalid = (['loginName', 'password', 'displayName'] as const).find(
      (key) => problems[key],
    );
    if (invalid) {
      this.error.set('入力内容を確認してください。');
      // 欄へ移る前に、読み上げる説明（aria-describedby）を直し方の文にしておく
      this.changes.detectChanges();
      this.host.nativeElement
        .querySelector<HTMLInputElement>(`[formControlName="${invalid}"]`)
        ?.focus();
      return;
    }
    this.submitting.set(true);
    this.auth.signUp(input).subscribe({
      next: () => this.afterLogin(),
      error: (err: unknown) => {
        this.error.set(signUpErrorMessage(err));
        this.submitting.set(false);
      },
    });
  }
}

function signUpErrorMessage(err: unknown): string {
  const status = (err as { status?: unknown } | null)?.status;
  // nginx の 429 には文が無い
  if (status === 429) {
    return errorMessage(err, '混み合っています。少し待ってから、もう一度お試しください。');
  }
  // code の無い 503 は、処理の途中の時間切れ
  const code = (err as { error?: { code?: unknown } | null } | null)?.error?.code;
  const refused =
    typeof status === 'number' &&
    ((status >= 400 && status < 500) || (status === 503 && code === 'signup_busy'));
  if (refused) return errorMessage(err);
  // 応答が無いときと、登録した後の失敗では、アカウントができていることがある
  return '登録を確認できませんでした。登録できている場合があるので、先にログインを試してください。';
}
