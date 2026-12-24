import { describe, expect, it } from 'vitest';
import { apple, enabledOAuthProviders, github } from './oauth-provider';

describe('enabledOAuthProviders', () => {
  it('keeps the configured providers in the order they are shown', () => {
    const config = { publicOrigin: '' };
    expect(enabledOAuthProviders(config)).toEqual([]);
    expect(enabledOAuthProviders({ ...config, githubLogin: true })).toEqual([github]);
    expect(enabledOAuthProviders({ ...config, githubLogin: false, appleLogin: true })).toEqual([
      apple,
    ]);
    expect(enabledOAuthProviders({ ...config, appleLogin: true, githubLogin: true })).toEqual([
      github,
      apple,
    ]);
  });
});
