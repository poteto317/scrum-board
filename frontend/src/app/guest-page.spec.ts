import { describe, expect, it } from 'vitest';
import { isGuestPage } from './guest-page';

describe('isGuestPage', () => {
  it.each([
    '/login',
    '/login/',
    '/login?a=1',
    '/login#a',
    '/signup',
    '/signup/',
    '/signup?returnUrl=%2F',
    '/signup/?a=1',
  ])('%s', (url) => expect(isGuestPage(url)).toBe(true));

  it.each(['', '/', '/login-x', '/signups', '/items/1?returnUrl=/login'])('not %s', (url) =>
    expect(isGuestPage(url)).toBe(false),
  );
});
