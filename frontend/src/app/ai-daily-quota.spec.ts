import { describe, expect, it } from 'vitest';
import {
  dailyLimitOf,
  dailyQuotaMessage,
  dailyQuotaSummary,
  isDailyQuotaUsedUp,
} from './ai-daily-quota';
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

  it('tells that the shared limit is reached, unless their own is', () => {
    const shared = (d: AIDaily): AIDaily => ({ ...d, sharedUsedUp: true });
    const reached = '今日は、会員登録した人とお試しの合計の上限に達しました。';
    const again = '12月25日0時（日本時間）から、また使えます。';
    const none = { ...daily(0, 0), chat: null, format: null };
    for (const d of [daily(17, 20), none]) {
      expect(dailyQuotaMessage(shared(d), 'chat')).toBe(`AIに聞く: ${reached}${again}`);
      expect(dailyQuotaMessage(shared(d), 'format')).toBe(
        `AIでの校正: ${reached}原文のまま作成します。`,
      );
    }
    for (const kind of ['chat', 'format'] as const) {
      expect(dailyQuotaMessage(shared(daily(0, 0)), kind)).toBe(
        dailyQuotaMessage(daily(0, 0), kind),
      );
      expect(dailyQuotaMessage({ ...daily(3, 3), sharedUsedUp: false }, kind)).toContain('あと3件');
    }

    const trial = (remaining: number): AIDaily => {
      const quota = { limit: 3, used: 3 - remaining, remaining };
      return { resetAt: '', chat: quota, format: quota, sharedUsedUp: true };
    };
    expect(dailyQuotaMessage(trial(2), 'chat')).toBe(`AIに聞く: ${reached}`);
    expect(dailyQuotaMessage(trial(2), 'format')).toBe(
      `AIでの校正: ${reached}原文のまま作成します。`,
    );
    expect(dailyQuotaMessage(trial(0), 'chat')).toBe('お試しで使えるAIの3回は使い切りました。');
  });

  it('is empty without a limit or an answer', () => {
    expect(dailyQuotaMessage(null, 'chat')).toBe('');
    expect(dailyQuotaMessage(undefined, 'format')).toBe('');
    expect(dailyQuotaMessage({ ...daily(1, 1), chat: null }, 'chat')).toBe('');
  });
});

describe('dailyQuotaSummary', () => {
  it('has a line for each kind, with or without a limit', () => {
    expect(dailyQuotaSummary({ daily: daily(17, 5) })).toEqual([
      'AIに聞く: 今日はあと17件',
      'AIでの校正: 今日はあと5件',
    ]);
    expect(dailyQuotaSummary({ daily: { ...daily(17, 5), format: null } })).toEqual([
      'AIに聞く: 今日はあと17件',
      'AIでの校正: 1日の上限なし',
    ]);
    expect(dailyQuotaSummary({ daily: null, formatConfigured: true })).toEqual([
      'AIに聞く: 1日の上限なし',
      'AIでの校正: 1日の上限なし',
    ]);
  });

  it('gives the reason instead of what is left once the shared limit is reached', () => {
    const lines = dailyQuotaSummary({ daily: { ...daily(17, 5), sharedUsedUp: true } });
    expect(lines).toHaveLength(2);
    for (const line of lines) {
      expect(line).toContain('会員登録した人とお試しの合計の上限に達しました');
      expect(line).not.toContain('あと');
    }
  });

  it('leaves proofreading out where the server has none', () => {
    expect(dailyQuotaSummary({ daily: daily(17, 5), formatConfigured: false })).toEqual([
      'AIに聞く: 今日はあと17件',
    ]);
  });
});

describe('isDailyQuotaUsedUp', () => {
  it('is true only for a known limit with nothing left', () => {
    expect(isDailyQuotaUsedUp(daily(0, 1), 'chat')).toBe(true);
    expect(isDailyQuotaUsedUp(daily(0, 1), 'format')).toBe(false);
    expect(isDailyQuotaUsedUp({ ...daily(0, 0), chat: null }, 'chat')).toBe(false);
    expect(isDailyQuotaUsedUp(null, 'chat')).toBe(false);
  });

  it('is true for every kind once the shared limit is reached', () => {
    const shared = { ...daily(5, 5), format: null, sharedUsedUp: true };
    expect(isDailyQuotaUsedUp(shared, 'chat')).toBe(true);
    expect(isDailyQuotaUsedUp(shared, 'format')).toBe(true);
    expect(isDailyQuotaUsedUp({ ...shared, sharedUsedUp: false }, 'chat')).toBe(false);
  });
});

describe('dailyLimitOf', () => {
  it('needs both the status and the code', () => {
    expect(dailyLimitOf({ status: 429, error: { code: 'ai_daily_limit' } })).toBe('own');
    expect(dailyLimitOf({ status: 429, error: { code: 'ai_shared_daily_limit' } })).toBe('shared');
    for (const err of [
      { status: 429, error: { code: 'ai_busy' } },
      { status: 429, error: null },
      { status: 500, error: { code: 'ai_daily_limit' } },
      { status: 500, error: { code: 'ai_shared_daily_limit' } },
      new Error('x'),
      null,
    ]) {
      expect(dailyLimitOf(err)).toBeNull();
    }
  });
});
