import type { AIDaily, AIDailyQuota } from './api';

/** 件数を数える種類。format は校正と AI での起票 */
export type AIDailyKind = 'chat' | 'format';

const WITHOUT_PROOFREADING = '原文のまま作成します。';

const dayInTokyo = new Intl.DateTimeFormat('ja-JP', {
  timeZone: 'Asia/Tokyo',
  month: 'long',
  day: 'numeric',
});

/** 件数が 0 に戻る時刻（いつも日本時間の 0 時） */
function dailyResetLabel(resetAt: string): string {
  return `${dayInTokyo.format(new Date(resetAt))}0時（日本時間）`;
}

/** 今日の分を使い切ったか。上限が無い、または分からないときは false */
export function isDailyQuotaUsedUp(daily: AIDaily | null | undefined, kind: AIDailyKind): boolean {
  return daily?.[kind]?.remaining === 0;
}

/** お試しの残り。「AIに聞く」と校正を合わせて数え、日が変わっても戻らない */
function trialQuotaMessage(quota: AIDailyQuota, kind: AIDailyKind): string {
  if (quota.remaining > 0) return `お試しで使えるAI: あと${quota.remaining}回`;
  const used = `お試しで使えるAIの${quota.limit}回は使い切りました。`;
  return kind === 'chat' ? used : `${used}${WITHOUT_PROOFREADING}`;
}

/** 「AIに聞く」と校正の、今日の残り。上限が無い、または分からないときは空文字 */
export function dailyQuotaMessage(daily: AIDaily | null | undefined, kind: AIDailyKind): string {
  const quota = daily?.[kind];
  if (!daily || !quota) return '';
  // 戻る時刻が無いのは、お試しの人だけ
  if (!daily.resetAt) return trialQuotaMessage(quota, kind);
  const label = kind === 'chat' ? 'AIに聞く' : 'AIでの校正';
  if (!isDailyQuotaUsedUp(daily, kind)) return `${label}: 今日はあと${quota.remaining}件`;
  const next =
    kind === 'chat'
      ? `${dailyResetLabel(daily.resetAt)}から、また使えます。`
      : WITHOUT_PROOFREADING;
  return `${label}: 今日の${quota.limit}件は使い切りました。${next}`;
}

/** サーバーが 1 人ごとの 1 日の上限で断ったか */
export function isDailyLimitError(err: unknown): boolean {
  const { status, error } = (err ?? {}) as { status?: number; error?: { code?: string } | null };
  return status === 429 && error?.code === 'ai_daily_limit';
}
