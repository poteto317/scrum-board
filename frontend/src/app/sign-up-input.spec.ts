import { describe, expect, it } from 'vitest';
import { signUpProblems } from './sign-up-input';

const problems = (input: Partial<Parameters<typeof signUpProblems>[0]>) =>
  signUpProblems({ loginName: 'taro', password: 'correct horse', displayName: '', ...input });

describe('signUpProblems', () => {
  it('accepts what the server accepts', () => {
    const none = { loginName: null, password: null, displayName: null };
    expect(problems({})).toEqual(none);
    expect(problems({ loginName: ' Ta.ro ' })).toEqual(none);
    expect(problems({ loginName: 'abc' })).toEqual(none);
    expect(problems({ loginName: 'a'.repeat(30) })).toEqual(none);
    expect(problems({ password: 'あ'.repeat(24) })).toEqual(none);
    expect(problems({ password: '😀'.repeat(8) })).toEqual(none);
    expect(problems({ displayName: '😀'.repeat(80) })).toEqual(none);
  });

  it.each(['', 'ab', 'a'.repeat(31), '-ab', 'ab.', 'たろう', 'a b'])(
    'login name %s',
    (loginName) => {
      expect(problems({ loginName }).loginName).toContain('3〜30文字');
    },
  );

  it('password', () => {
    expect(problems({ password: '1234567' }).password).toContain('8文字以上');
    expect(problems({ password: '😀'.repeat(7) }).password).toContain('8文字以上');
    expect(problems({ password: 'a'.repeat(73) }).password).toContain('半角で72文字');
    expect(problems({ password: 'あ'.repeat(25) }).password).toContain('半角で72文字');
    expect(problems({ loginName: 'Taro.Yamada', password: 'taro.YAMADA' }).password).toContain(
      '同じ',
    );
  });

  it('display name', () => {
    expect(problems({ displayName: 'a'.repeat(81) }).displayName).toContain('80文字以内');
  });
});
