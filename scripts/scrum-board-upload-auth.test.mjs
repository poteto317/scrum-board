import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { assertSafeTransport } from './scrum-board-upload-auth.mjs';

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

describe('assertSafeTransport', () => {
  it('rejects non-loopback http', () => {
    expectDie(() => assertSafeTransport('http://example.com', die));
  });

  it('allows https', () => {
    assertSafeTransport('https://example.com', die);
  });

  it('allows loopback http hosts including [::1]', () => {
    for (const url of [
      'http://127.0.0.1:4200',
      'http://localhost:4200',
      'http://[::1]:4200',
    ]) {
      assertSafeTransport(url, die);
    }
  });

  it('rejects invalid base URL', () => {
    assert.throws(() => assertSafeTransport('not a url', die), /invalid/);
  });
});
