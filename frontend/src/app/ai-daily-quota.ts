import type { AICredits, AIDaily, AIDailyQuota } from './api';

/** 件数を数える種類。format は校正と AI での起票 */
export type AIDailyKind = 'chat' | 'format';

/** どちらの上限で使えないか。shared は、会員登録した人とお試しの人の合計の上限 */
export type AIDailyLimit = 'own' | 'shared';

const KIND_LABELS: Record<AIDailyKind, string> = { chat: 'AIに聞く', format: 'AIでの校正' };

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

/** 今日はもう使えないか。どちらの上限によるかは問わない。上限が無い、または分からないときは false */
export function isDailyQuotaUsedUp(daily: AIDaily | null | undefined, kind: AIDailyKind): boolean {
  return daily?.[kind]?.remaining === 0 || daily?.sharedUsedUp === true;
}

/** お試しの残り。「AIに聞く」と校正を合わせて数え、日が変わっても戻らない */
function trialQuotaMessage(quota: AIDailyQuota, kind: AIDailyKind): string {
  if (quota.remaining > 0) return `お試しで使えるAI: あと${quota.remaining}回`;
  const used = `お試しで使えるAIの${quota.limit}回は使い切りました。`;
  return kind === 'chat' ? used : `${used}${WITHOUT_PROOFREADING}`;
}

/** 「AIに聞く」と校正の、今日の残り。上限が無い、または分からないときは空文字 */
export function dailyQuotaMessage(daily: AIDaily | null | undefined, kind: AIDailyKind): string {
  if (!daily) return '';
  const quota = daily[kind];
  const label = KIND_LABELS[kind];
  // 自分の分が残っていても使えないときは、残りの代わりに理由を出す
  if (daily.sharedUsedUp && quota?.remaining !== 0) {
    return `${label}: 今日は、会員登録した人とお試しの合計の上限に達しました。${afterUsedUp(daily, kind)}`;
  }
  if (!quota) return '';
  // 戻る時刻が無いのは、お試しの人だけ
  if (!daily.resetAt) return trialQuotaMessage(quota, kind);
  if (quota.remaining > 0) return `${label}: 今日はあと${quota.remaining}件`;
  return `${label}: 今日の${quota.limit}件は使い切りました。${afterUsedUp(daily, kind)}`;
}

/** 種類ごとの、今日の残り。校正が使えない構成では、校正を含めない */
export function dailyQuotaSummary(
  credits: Pick<AICredits, 'daily' | 'formatConfigured'>,
): string[] {
  const kinds: AIDailyKind[] = credits.formatConfigured === false ? ['chat'] : ['chat', 'format'];
  return kinds.map(
    (kind) => dailyQuotaMessage(credits.daily, kind) || `${KIND_LABELS[kind]}: 1日の上限なし`,
  );
}

/** 使えない間どうなるか。お試しは次の 0 時より先に終わることがあるので、いつ戻るかは書かない */
function afterUsedUp(daily: AIDaily, kind: AIDailyKind): string {
  if (kind === 'format') return WITHOUT_PROOFREADING;
  return daily.resetAt ? `${dailyResetLabel(daily.resetAt)}から、また使えます。` : '';
}

/** サーバーが 1 日の上限で断ったなら、どちらの上限か */
export function dailyLimitOf(err: unknown): AIDailyLimit | null {
  const { status, error } = (err ?? {}) as { status?: number; error?: { code?: string } | null };
  if (status !== 429) return null;
  if (error?.code === 'ai_daily_limit') return 'own';
  return error?.code === 'ai_shared_daily_limit' ? 'shared' : null;
}
