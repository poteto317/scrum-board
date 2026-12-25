import { describe, expect, it } from 'vitest';
import { selfSignUpDailyNotice } from './ai-credits-settings-copy';

describe('selfSignUpDailyNotice', () => {
  const notice = (used: number, limit = 11) =>
    selfSignUpDailyNotice({ limit, used, remaining: Math.max(0, limit - used) });
  const near = '会員登録した人とお試しの、今日のAI利用が上限に近づいています。';
  const reached =
    '会員登録した人とお試しの、今日のAI利用が上限に達しました。0時（日本時間）まで、会員登録した人とお試しの人は AI を使えません。管理者と、管理者が追加した人は、この上限では止まりません。';

  it('starts at 80% and changes when nothing is left', () => {
    expect([0, 8, 9, 10, 11, 12].map((used) => notice(used))).toEqual([
      '',
      '',
      near,
      near,
      reached,
      reached,
    ]);
    expect([159, 160].map((used) => notice(used, 200))).toEqual(['', near]);
    expect([0, 1].map((used) => notice(used, 1))).toEqual(['', reached]);
  });

  it('is empty without a count', () => {
    expect(selfSignUpDailyNotice(null)).toBe('');
    expect(selfSignUpDailyNotice(undefined)).toBe('');
  });
});
