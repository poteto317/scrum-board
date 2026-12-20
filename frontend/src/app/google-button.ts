import {
  Component,
  DestroyRef,
  ElementRef,
  inject,
  input,
  model,
  output,
  signal,
  ViewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { EMPTY, Observable, of, switchMap, tap, timeout } from 'rxjs';
import { Api } from './api';
import { AuthSession } from './auth-session';

type Identity = {
  initialize(options: {
    client_id: string;
    nonce: string;
    auto_select: false;
    callback(response: { credential?: string }): void;
  }): void;
  renderButton(element: HTMLElement, options: { type: 'standard'; text: string }): void;
};

function identity() {
  return (window as Window & { google?: { accounts?: { id?: Identity } } }).google?.accounts?.id;
}

function loadIdentity() {
  const ready = identity();
  if (ready) return of(ready);
  return new Observable<Identity>((subscriber) => {
    const script = document.createElement('script');
    script.src = 'https://accounts.google.com/gsi/client';
    script.onload = () => {
      const sdk = identity();
      if (!sdk) return subscriber.error(new Error('Missing Google Identity Services'));
      subscriber.next(sdk);
      subscriber.complete();
    };
    script.onerror = () => subscriber.error(new Error('Google Identity Services unavailable'));
    document.head.append(script);
    return () => script.remove();
  }).pipe(timeout(15000));
}

function renderIdentityButton(
  host: HTMLElement,
  clientId: string,
  nonce: string,
  link: boolean,
  onCredential: (credential?: string) => void,
) {
  return loadIdentity().pipe(
    tap((sdk) => {
      sdk.initialize({
        client_id: clientId,
        nonce,
        auto_select: false,
        callback: ({ credential }) => onCredential(credential),
      });
      sdk.renderButton(host, { type: 'standard', text: link ? 'continue_with' : 'signin_with' });
    }),
  );
}

@Component({
  selector: 'app-google-button',
  styles: ':host { display: block; margin-top: 1rem; }',
  template: `
    @if (linked()) {
      <p role="status">Google アカウント連携済み</p>
    } @else if (link()) {
      <p>
        未連携の場合は、下のボタンでご本人の Google
        アカウントを選択してください。連携後は変更できません。
      </p>
    }
    <div #button [hidden]="busy() || !!error() || linked()"></div>
    @if (error()) {
      <p role="alert">{{ error() }}</p>
      <button type="button" class="secondary" [disabled]="busy()" (click)="prepare()">
        再試行
      </button>
    }
  `,
})
export class GoogleButton {
  readonly clientId = input.required<string>();
  readonly link = input(false);
  readonly busy = model(false);
  readonly signedIn = output<void>();
  readonly linked = signal(false);
  readonly error = signal('');
  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  private readonly destroy = inject(DestroyRef);
  @ViewChild('button', { static: true }) private button!: ElementRef<HTMLElement>;
  private generation = 0;

  ngOnInit() {
    this.prepare();
  }

  prepare() {
    const generation = ++this.generation;
    this.error.set('');
    const host = this.button.nativeElement;
    host.replaceChildren();
    const challenge: Observable<{ linked?: boolean; nonce?: string }> = this.link()
      ? this.api.googleStatus()
      : this.api.googleChallenge();
    challenge
      .pipe(
        switchMap(({ linked, nonce }) => {
          if (linked) {
            this.linked.set(true);
            return EMPTY;
          }
          if (!nonce) throw new Error('Missing nonce');
          return renderIdentityButton(host, this.clientId(), nonce, this.link(), (credential) => {
            if (this.destroy.destroyed || generation !== this.generation || this.busy()) return;
            this.generation++;
            if (!credential) return this.fail();
            this.submit(credential);
          });
        }),
        takeUntilDestroyed(this.destroy),
      )
      .subscribe({ error: (err) => this.fail(err.status) });
  }

  private submit(token: string) {
    this.busy.set(true);
    const request: Observable<unknown> = this.link()
      ? this.api.linkGoogle(token)
      : this.auth.loginWithGoogle(token);
    request.pipe(takeUntilDestroyed(this.destroy)).subscribe({
      next: () => {
        this.busy.set(false);
        if (this.link()) this.linked.set(true);
        else this.signedIn.emit();
      },
      error: (err) => {
        this.busy.set(false);
        this.fail(err.status);
      },
    });
  }

  private fail(status?: number) {
    this.generation++;
    if (!this.link() && status === 401) {
      this.error.set(
        'Google ログインに失敗しました。未連携の場合は通常の方法でログインし、設定から連携してください。',
      );
    } else if (status === 409) {
      this.error.set('既に連携されたアカウントです。連携先は変更できません。');
    } else if (status === 400 || status === 401) {
      this.error.set('認証情報が無効です。再試行するか、ログインし直してください。');
    } else {
      this.error.set('Google 認証を利用できません。再試行してください。');
    }
  }
}
