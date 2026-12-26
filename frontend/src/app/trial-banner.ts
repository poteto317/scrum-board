import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { Router } from '@angular/router';
import { EMPTY, switchMap } from 'rxjs';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { HEADER_BAND_STYLES, addBandToHeaderHeight } from './header-band';
import { NAVIGATE_OUT } from './navigate-out';
import { dateTimeInTokyo } from './tokyo-time';
import { Trial } from './trial';
import { TrialExpiry } from './trial-expiry';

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
  styles: [
    HEADER_BAND_STYLES,
    `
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
  ],
})
export class TrialBanner {
  private readonly auth = inject(AuthSession);
  private readonly trial = inject(Trial);
  private readonly router = inject(Router);
  protected readonly signUpOpen = signal(false);
  protected readonly ending = signal(false);
  protected readonly endsAt = computed(() => {
    const end = this.trial.endsAt();
    return end === null ? '' : dateTimeInTokyo(new Date(end));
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
    addBandToHeaderHeight();
  }

  async end(destination: '/login' | '/signup') {
    if (this.ending() || !this.trial.confirmLogout()) return;
    this.ending.set(true);
    // 未保存の変更があるかは、画面を移るときに確かめられる。ログアウトの後では保存できないので、
    // 先に、確かめることの無い設定画面へ移る。取りやめたときだけ false になる。設定画面を読み込めなければ、
    // お試しを続ける（失敗は NavigationFailure が知らせる）
    const left = await this.router.navigateByUrl('/settings').catch(() => false);
    if (left === false) {
      this.ending.set(false);
      return;
    }
    // ログアウトすると帯が無くなるので、takeUntilDestroyed を付けない
    const leave = () => void this.router.navigateByUrl(destination);
    this.auth.logout().subscribe({ next: leave, error: leave });
  }
}
