import { describe, expect, it } from 'vitest';
import { apple, enabledOAuthProviders, github, x } from './oauth-provider';

describe('enabledOAuthProviders', () => {
  it('keeps the configured providers in the order they are shown', () => {
    const config = { publicOrigin: '' };
    expect(enabledOAuthProviders(config)).toEqual([]);
    expect(enabledOAuthProviders({ ...config, githubLogin: true })).toEqual([github]);
    expect(enabledOAuthProviders({ ...config, githubLogin: false, appleLogin: true })).toEqual([
      apple,
    ]);
    expect(enabledOAuthProviders({ ...config, xLogin: true })).toEqual([x]);
    const all = { ...config, xLogin: true, appleLogin: true, githubLogin: true };
    expect(enabledOAuthProviders(all)).toEqual([github, apple, x]);
  });
});
