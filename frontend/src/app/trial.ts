import { Injectable, computed, inject } from '@angular/core';
import { AuthSession } from './auth-session';

/** お試し中に、ファイルを選ぶ・貼り付ける・落とすのを断る文 */
export const TRIAL_NO_FILES = 'お試しでは、ファイルを添付できません。';

const TRIAL_END_CONFIRM =
  'お試しを終えますか？この環境には戻れません。お試しのデータは引き継がれません。';

/** お試しの一時アカウントで使っているか */
@Injectable({ providedIn: 'root' })
export class Trial {
  private readonly auth = inject(AuthSession);

  /** 期限（RFC 3339）。お試しでなければ null */
  readonly endsAt = computed(() => this.auth.user()?.trialEndsAt ?? null);
  readonly active = computed(() => this.endsAt() !== null);

  /** ログアウトしてよいか。お試し中は、戻れないことを確かめてもらう */
  confirmLogout(): boolean {
    return !this.active() || window.confirm(TRIAL_END_CONFIRM);
  }
}
