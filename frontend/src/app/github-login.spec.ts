import { describe, expect, it } from 'vitest';
import { githubLoginUrl } from './github-login';

describe('githubLoginUrl', () => {
  it('passes only a same-app return URL', () => {
    expect(githubLoginUrl('/items/1?project=2')).toBe(
      '/api/auth/github/start?returnUrl=%2Fitems%2F1%3Fproject%3D2',
    );
    for (const raw of [null, '', '//evil.example', 'https://evil.example', '/login']) {
      expect(githubLoginUrl(raw)).toBe('/api/auth/github/start');
    }
  });
});
