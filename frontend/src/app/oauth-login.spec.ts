import { describe, expect, it } from 'vitest';
import { oauthLoginUrl } from './oauth-login';
import { apple, github, x } from './oauth-provider';

describe('oauthLoginUrl', () => {
  it.each([
    [github, '/api/auth/github/start'],
    [apple, '/api/auth/apple/start'],
    [x, '/api/auth/x/start'],
  ])('passes only a same-app return URL ($name)', (provider, start) => {
    expect(oauthLoginUrl(provider, '/items/1?project=2')).toBe(
      `${start}?returnUrl=%2Fitems%2F1%3Fproject%3D2`,
    );
    for (const raw of [null, '', '//evil.example', 'https://evil.example', '/login']) {
      expect(oauthLoginUrl(provider, raw)).toBe(start);
    }
  });
});
