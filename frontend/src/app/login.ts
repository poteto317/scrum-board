import { GoogleButton } from './google-button';
import { Component, inject, signal, ChangeDetectionStrategy, OnInit } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { AuthSession } from './auth-session';
import { safeReturnUrl } from './auth';
import { errorMessage } from './api-error';
import { Api, FirebasePublicConfig } from './api';
import { ProjectSession } from './project-session';
import { HeaderMenuSession } from './header-menu-session';
import { signInWithEmailPassword } from './firebase-sign-in';
import { githubLoginUrl } from './github-login';
import { githubNotice } from './github-notice';
import { NAVIGATE_OUT } from './navigate-out';
import { from, switchMap } from 'rxjs';

@Component({
  selector: 'app-login',
  imports: [GoogleButton, ReactiveFormsModule],
  templateUrl: './login.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './login.css',
})
export class Login implements OnInit {
  private readonly auth = inject(AuthSession);
  private readonly api = inject(Api);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly projects = inject(ProjectSession);
  private readonly headerMenu = inject(HeaderMenuSession);
  private readonly navigateOut = inject(NAVIGATE_OUT);

  readonly submitting = signal(false);
  readonly error = signal('');
  readonly firebase = signal<FirebasePublicConfig | null>(null);
  readonly configLoaded = signal(false);

  readonly form = new FormGroup({
    loginName: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    password: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
  });

  readonly googleClientId = signal('');

  readonly githubLogin = signal(false);

  ngOnInit() {
    const result = githubNotice(this.route.snapshot.queryParamMap.get('github'), 'login');
    if (result) this.error.set(result.text);
    this.api.publicConfig().subscribe({
      next: (cfg) => {
        this.googleClientId.set(cfg.googleClientId?.trim() ?? '');
        this.githubLogin.set(cfg.githubLogin === true);
        this.firebase.set(cfg.firebase ?? null);
        this.configLoaded.set(true);
      },
      error: () => {
        this.firebase.set(null);
        this.configLoaded.set(true);
      },
    });
  }

  get useFirebase(): boolean {
    return this.firebase() != null;
  }

  finishLogin() {
    this.projects.load();
    this.headerMenu.load({ force: true });
    const dest = safeReturnUrl(this.route.snapshot.queryParamMap.get('returnUrl')) ?? '/';
    void this.router.navigateByUrl(dest);
    this.submitting.set(false);
  }

  loginWithGitHub() {
    this.navigateOut(githubLoginUrl(this.route.snapshot.queryParamMap.get('returnUrl')));
  }

  submit() {
    if (this.submitting()) return;
    this.syncAutofillFromDom();
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      this.error.set(
        this.useFirebase
          ? 'メールアドレスとパスワードを入力してください。'
          : 'ログイン名とパスワードを入力してください。',
      );
      return;
    }
    this.submitting.set(true);
    this.error.set('');
    const { loginName, password } = this.form.getRawValue();
    const cfg = this.firebase();
    const afterAuth = {
      next: () => {
        this.finishLogin();
      },
      error: (err: unknown) => {
        this.error.set(errorMessage(err));
        this.submitting.set(false);
      },
    };
    if (cfg) {
      from(signInWithEmailPassword(cfg, loginName.trim(), password))
        .pipe(switchMap((idToken) => this.auth.loginWithFirebase(idToken)))
        .subscribe(afterAuth);
      return;
    }
    this.auth.login(loginName.trim(), password).subscribe(afterAuth);
  }

  /** Pull native input values when password managers skip control updates. */
  private syncAutofillFromDom() {
    const nameEl = document.getElementById('login-name') as HTMLInputElement | null;
    const passEl = document.getElementById('login-password') as HTMLInputElement | null;
    if (nameEl && nameEl.value !== this.form.controls.loginName.value) {
      this.form.controls.loginName.setValue(nameEl.value);
    }
    if (passEl && passEl.value !== this.form.controls.password.value) {
      this.form.controls.password.setValue(passEl.value);
    }
  }
}
