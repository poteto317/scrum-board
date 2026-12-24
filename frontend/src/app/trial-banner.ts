import { DOCUMENT } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  computed,
  inject,
  signal,
} from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { Router } from '@angular/router';
import { EMPTY, switchMap } from 'rxjs';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { NAVIGATE_OUT } from './navigate-out';
import { Trial } from './trial';
import { TrialExpiry } from './trial-expiry';

const endInTokyo = new Intl.DateTimeFormat('ja-JP', {
  timeZone: 'Asia/Tokyo',
  month: 'long',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});

/** ヘッダーの下に、お試しの期限と、終えるボタンを出す。お試し中だけ置く */
@Component({
  selector: 'app-trial-banner',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span>お試し中: {{ endsAt() }}（日本時間）に消えます</span>
    <div class="actions">
      @if (signUpOpen()) {
        <button type="button" class="secondary" [disabled]="ending()" (click)="end('/signup')">
          アカウントを作る
        </button>
      }
      <button type="button" class="secondary" [disabled]="ending()" (click)="end('/login')">
        お試しを終える
      </button>
    </div>
  `,
  host: { role: 'region', 'aria-label': 'お試し' },
  styles: `
    :host {
      position: sticky;
      top: var(--app-bar-height);
      z-index: 4;
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: center;
      gap: 4px 16px;
      padding: 6px 10px;
      border-bottom: 1px solid var(--line);
      background: #e9ede7;
      font-size: 13px;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
    }
    button {
      padding: 4px 10px;
      font-size: 13px;
    }
  `,
})
export class TrialBanner {
  private readonly auth = inject(AuthSession);
  private readonly trial = inject(Trial);
  private readonly router = inject(Router);
  protected readonly signUpOpen = signal(false);
  protected readonly ending = signal(false);
  protected readonly endsAt = computed(() => {
    const end = this.trial.endsAt();
    return end === null ? '' : endInTokyo.format(new Date(end));
  });

  constructor() {
    const expiry = inject(TrialExpiry);
    const navigateOut = inject(NAVIGATE_OUT);
    toObservable(this.trial.endsAt)
      .pipe(
        switchMap((end) => (end === null ? EMPTY : expiry.ended(end))),
        takeUntilDestroyed(),
      )
      .subscribe(() => navigateOut('/login?trial=ended'));
    inject(Api)
      .publicConfig()
      .pipe(takeUntilDestroyed())
      .subscribe({
        next: (config) => this.signUpOpen.set(config.signup === true),
        error: () => {
          /* 終えるボタンだけを出す */
        },
      });
    this.addHeightToHeader();
  }

  async end(destination: '/login' | '/signup') {
    if (this.ending() || !this.trial.confirmLogout()) return;
    this.ending.set(true);
    // 未保存の変更があるかは、画面を移るときに確かめられる。ログアウトの後では保存できないので、
    // 先に、確かめることの無い設定画面へ移る。取りやめたときだけ false になる
    if ((await this.router.navigateByUrl('/settings')) === false) {
      this.ending.set(false);
      return;
    }
    // ログアウトすると帯が無くなるので、takeUntilDestroyed を付けない
    const leave = () => void this.router.navigateByUrl(destination);
    this.auth.logout().subscribe({ next: leave, error: leave });
  }

  /** AI チャットのドックなどが、ヘッダーと帯の下から始まるようにする */
  private addHeightToHeader() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    const root = inject(DOCUMENT).documentElement.style;
    const observer = new ResizeObserver(() =>
      root.setProperty(
        '--app-header-height',
        `calc(var(--app-bar-height) + ${host.offsetHeight}px)`,
      ),
    );
    observer.observe(host);
    inject(DestroyRef).onDestroy(() => {
      observer.disconnect();
      root.removeProperty('--app-header-height');
    });
  }
}
