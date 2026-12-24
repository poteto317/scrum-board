import { describe, expect, it } from 'vitest';
import { dailyQuotaMessage, isDailyLimitError, isDailyQuotaUsedUp } from './ai-daily-quota';
import type { AIDaily } from './api';

const daily = (chat: number, format: number): AIDaily => ({
  resetAt: '2026-12-25T00:00:00+09:00',
  chat: { limit: 20, used: 20 - chat, remaining: chat },
  format: { limit: 20, used: 20 - format, remaining: format },
});

describe('dailyQuotaMessage', () => {
  it('tells what is left today', () => {
    expect(dailyQuotaMessage(daily(17, 20), 'chat')).toBe('AIに聞く: 今日はあと17件');
    expect(dailyQuotaMessage(daily(17, 20), 'format')).toBe('AIでの校正: 今日はあと20件');
  });

  it('tells when it starts again, or what happens instead', () => {
    expect(dailyQuotaMessage(daily(0, 0), 'chat')).toBe(
      'AIに聞く: 今日の20件は使い切りました。12月25日0時（日本時間）から、また使えます。',
    );
    expect(dailyQuotaMessage(daily(0, 0), 'format')).toBe(
      'AIでの校正: 今日の20件は使い切りました。原文のまま作成します。',
    );
  });

  it('shows the day in Tokyo whatever the offset of the time is', () => {
    const utc = { ...daily(0, 0), resetAt: '2026-12-31T15:00:00Z' };
    expect(dailyQuotaMessage(utc, 'chat')).toContain('1月1日0時（日本時間）');
  });

  it('counts the uses of a trial, which do not come back', () => {
    const trial = (used: number): AIDaily => {
      const quota = { limit: 3, used, remaining: 3 - used };
      return { resetAt: '', chat: quota, format: quota };
    };
    expect(dailyQuotaMessage(trial(1), 'chat')).toBe('お試しで使えるAI: あと2回');
    expect(dailyQuotaMessage(trial(1), 'format')).toBe('お試しで使えるAI: あと2回');
    expect(dailyQuotaMessage(trial(3), 'chat')).toBe('お試しで使えるAIの3回は使い切りました。');
    expect(dailyQuotaMessage(trial(3), 'format')).toBe(
      'お試しで使えるAIの3回は使い切りました。原文のまま作成します。',
    );
  });

  it('is empty without a limit or an answer', () => {
    expect(dailyQuotaMessage(null, 'chat')).toBe('');
    expect(dailyQuotaMessage(undefined, 'format')).toBe('');
    expect(dailyQuotaMessage({ ...daily(1, 1), chat: null }, 'chat')).toBe('');
  });
});

describe('isDailyQuotaUsedUp', () => {
  it('is true only for a known limit with nothing left', () => {
    expect(isDailyQuotaUsedUp(daily(0, 1), 'chat')).toBe(true);
    expect(isDailyQuotaUsedUp(daily(0, 1), 'format')).toBe(false);
    expect(isDailyQuotaUsedUp({ ...daily(0, 0), chat: null }, 'chat')).toBe(false);
    expect(isDailyQuotaUsedUp(null, 'chat')).toBe(false);
  });
});

describe('isDailyLimitError', () => {
  it('needs both the status and the code', () => {
    expect(isDailyLimitError({ status: 429, error: { code: 'ai_daily_limit' } })).toBe(true);
    for (const err of [
      { status: 429, error: { code: 'ai_busy' } },
      { status: 429, error: null },
      { status: 500, error: { code: 'ai_daily_limit' } },
      new Error('x'),
      null,
    ]) {
      expect(isDailyLimitError(err)).toBe(false);
    }
  });
});
