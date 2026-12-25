import { dailyUsageLevel } from './ai-credits-state';
import type { AIDailyQuota } from './api';

/** settings「AIクレジット」セクション用の文言 */
export const AI_CREDITS_APPROXIMATE_NOTE =
  'トークン数は概算で、Claude と OpenAI の合計です。各社の請求と一致しない場合があります。';

export const AI_CREDITS_EXHAUSTED_ADMIN =
  'AI の利用上限に達しています。下の上限を変更できます。';

export const AI_CREDITS_EXHAUSTED_MEMBER =
  'AI の利用上限に達しています。管理者に上限の変更を依頼してください。';

export const AI_CREDITS_LIMIT_INVALID =
  '上限は 0 以上の整数で入力してください。';

export const SELF_SIGNUP_DAILY_LABEL = '会員登録した人とお試しの、今日のAI利用（合計）';

/** 会員登録した人とお試しの合計が、上限に近づいたか達したときの案内 */
export function selfSignUpDailyNotice(quota: AIDailyQuota | null | undefined): string {
  switch (dailyUsageLevel(quota)) {
    case 'near':
      return '会員登録した人とお試しの、今日のAI利用が上限に近づいています。';
    case 'reached':
      return (
        '会員登録した人とお試しの、今日のAI利用が上限に達しました。' +
        '0時（日本時間）まで、会員登録した人とお試しの人は AI を使えません。' +
        '管理者と、管理者が追加した人は、この上限では止まりません。'
      );
    default:
      return '';
  }
}
