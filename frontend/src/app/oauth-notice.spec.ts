import { describe, expect, it } from 'vitest';
import { oauthNotice } from './oauth-notice';
import { apple, github, x } from './oauth-provider';

describe('oauthNotice', () => {
  it.each([
    [github, 'GitHub ログインに失敗', 'GitHub との連携に失敗', 'GitHub アカウントを連携しました'],
    [apple, 'Apple ログインに失敗', 'Apple との連携に失敗', 'Apple アカウントを連携しました'],
    [x, 'X ログインに失敗', 'X との連携に失敗', 'X アカウントを連携しました'],
  ])('maps the callback result for each page ($name)', (provider, login, settings, linked) => {
    expect(oauthNotice(provider, 'failed', 'login')).toMatchObject({ error: true });
    expect(oauthNotice(provider, 'failed', 'login')!.text).toContain(login);
    expect(oauthNotice(provider, 'failed', 'settings')!.text).toContain(settings);
    expect(oauthNotice(provider, 'limited', 'login')!.text).toContain('上限');
    expect(oauthNotice(provider, 'linked', 'settings')).toMatchObject({ error: false });
    expect(oauthNotice(provider, 'linked', 'settings')!.text).toContain(linked);
    expect(oauthNotice(provider, 'conflict', 'settings')).toMatchObject({ error: true });
  });

  it('ignores anything else', () => {
    for (const code of [null, '', 'x', 'toString', '__proto__']) {
      expect(oauthNotice(github, code, 'login')).toBeNull();
    }
    expect(oauthNotice(github, 'linked', 'login')).toBeNull();
    expect(oauthNotice(github, 'conflict', 'login')).toBeNull();
  });
});
