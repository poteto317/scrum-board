import { describe, expect, it } from 'vitest';
import {
  isAllowedRepositoryUrl,
  normalizeRepositoryUrlInput,
} from './project-repository-url';

describe('project-repository-url', () => {
  it('allows https repository hosts without allowlist', () => {
    expect(isAllowedRepositoryUrl('https://github.com/org/repo')).toBe(true);
    expect(isAllowedRepositoryUrl('https://gitlab.example.com/g/r')).toBe(true);
  });

  it('rejects http, userinfo, empty host, and WHATWG-normalized https forms', () => {
    expect(isAllowedRepositoryUrl('http://github.com/o/r')).toBe(false);
    expect(isAllowedRepositoryUrl('HTTPS://github.com/o/r')).toBe(false);
    expect(isAllowedRepositoryUrl('https://u:p@github.com/o/r')).toBe(false);
    expect(isAllowedRepositoryUrl('https://@github.com/o/r')).toBe(false);
    expect(isAllowedRepositoryUrl('https:///evil.com')).toBe(false);
    expect(isAllowedRepositoryUrl('https:/evil.com')).toBe(false);
    expect(isAllowedRepositoryUrl('https:evil.com')).toBe(false);
    expect(isAllowedRepositoryUrl('not-a-url')).toBe(false);
  });

  it('normalizes empty to clear and invalid to null', () => {
    expect(normalizeRepositoryUrlInput('  ')).toBe('');
    expect(normalizeRepositoryUrlInput('https://github.com/a/b')).toBe(
      'https://github.com/a/b',
    );
    expect(normalizeRepositoryUrlInput('http://github.com/a/b')).toBeNull();
  });
});
