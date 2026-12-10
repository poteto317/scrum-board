import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { assertSafeBasicTransport } from './scrum-board-upload-auth.mjs';

function die(msg) {
  throw new Error(String(msg));
}

function expectDie(fn) {
  assert.throws(fn, (err) => {
    assert.ok(err instanceof Error);
    assert.doesNotMatch(err.message, /SCRUM_BOARD_AUTH_|--basic-/i);
    assert.match(err.message, /https|loopback/i);
    return true;
  });
}

describe('assertSafeBasicTransport', () => {
  it('rejects non-loopback http without basic auth', () => {
    expectDie(() => assertSafeBasicTransport('http://example.com', false, die));
  });

  it('rejects non-loopback http with basic auth', () => {
    expectDie(() => assertSafeBasicTransport('http://example.com', true, die));
  });

  it('allows https with or without basic', () => {
    assertSafeBasicTransport('https://example.com', false, die);
    assertSafeBasicTransport('https://example.com', true, die);
  });

  it('allows loopback http hosts including [::1]', () => {
    for (const url of [
      'http://127.0.0.1:4200',
      'http://localhost:4200',
      'http://[::1]:4200',
    ]) {
      assertSafeBasicTransport(url, false, die);
      assertSafeBasicTransport(url, true, die);
    }
  });

  it('rejects invalid base URL', () => {
    assert.throws(() => assertSafeBasicTransport('not a url', false, die), /invalid/);
  });
});
