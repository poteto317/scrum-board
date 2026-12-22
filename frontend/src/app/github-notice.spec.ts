import { describe, expect, it } from 'vitest';
import { githubNotice } from './github-notice';

describe('githubNotice', () => {
  it('maps the callback result for each page', () => {
    expect(githubNotice('failed', 'login')).toMatchObject({ error: true });
    expect(githubNotice('failed', 'login')!.text).toContain('GitHub ログインに失敗');
    expect(githubNotice('failed', 'settings')!.text).toContain('連携に失敗');
    expect(githubNotice('limited', 'login')!.text).toContain('上限');
    expect(githubNotice('linked', 'settings')).toMatchObject({ error: false });
    expect(githubNotice('conflict', 'settings')).toMatchObject({ error: true });
  });

  it('ignores anything else', () => {
    for (const code of [null, '', 'x', 'toString', '__proto__']) {
      expect(githubNotice(code, 'login')).toBeNull();
    }
    expect(githubNotice('linked', 'login')).toBeNull();
    expect(githubNotice('conflict', 'login')).toBeNull();
  });
});
