import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { loadConfig } from './config.js';

const keys = [
  'SCRUM_BOARD_BASE_URL',
  'SCRUM_BOARD_AUTH_USER',
  'SCRUM_BOARD_AUTH_PASSWORD',
  'SCRUM_BOARD_API_KEY',
] as const;

// Clear before too: a developer's own SCRUM_BOARD_API_KEY must not change what these tests see.
beforeEach(() => {
  for (const k of keys) delete process.env[k];
});
afterEach(() => {
  for (const k of keys) delete process.env[k];
});

describe('loadConfig', () => {
  it('defaults baseUrl and strips trailing slash', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'http://example.test/board/';
    expect(loadConfig().baseUrl).toBe('http://example.test/board');
  });

  it('builds Basic auth only when both user and password are set', () => {
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    process.env.SCRUM_BOARD_AUTH_PASSWORD = 'p';
    const h = loadConfig().authHeader;
    expect(h).toBe(`Basic ${Buffer.from('u:p').toString('base64')}`);
  });

  it('omits auth when only user is set', () => {
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    expect(loadConfig().authHeader).toBeNull();
  });

  it('rejects non-http(s) base URLs', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'file:///etc/passwd';
    expect(() => loadConfig()).toThrow('invalid_base_url');
  });

  it('rejects Basic auth over http to non-loopback hosts', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'http://evil.example/board';
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    process.env.SCRUM_BOARD_AUTH_PASSWORD = 'p';
    expect(() => loadConfig()).toThrow('insecure_auth_transport');
  });

  it('allows http to non-loopback hosts when Basic is unset', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'http://evil.example/board';
    const cfg = loadConfig();
    expect(cfg.baseUrl).toBe('http://evil.example/board');
    expect(cfg.authHeader).toBeNull();
  });

  it('allows Basic auth over http to loopback hosts', () => {
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    process.env.SCRUM_BOARD_AUTH_PASSWORD = 'p';
    for (const host of ['127.0.0.1', 'localhost', '[::1]']) {
      process.env.SCRUM_BOARD_BASE_URL = `http://${host}:4200`;
      expect(loadConfig().authHeader).toContain('Basic ');
    }
  });

  it('allows Basic auth over https to remote hosts', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'https://scrum-board.example.run.app';
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    process.env.SCRUM_BOARD_AUTH_PASSWORD = 'p';
    expect(loadConfig().authHeader).toContain('Basic ');
  });
});

describe('loadConfig with an API key', () => {
  it('sends the key and no Basic header, even when Basic credentials are also set', () => {
    process.env.SCRUM_BOARD_API_KEY = 'sbk_abc123';
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    process.env.SCRUM_BOARD_AUTH_PASSWORD = 'p';
    const cfg = loadConfig();
    expect(cfg.apiKey).toBe('sbk_abc123');
    expect(cfg.authHeader).toBeNull();
  });

  it('has no key by default', () => {
    expect(loadConfig().apiKey).toBeNull();
  });

  it('trims surrounding whitespace and newlines', () => {
    process.env.SCRUM_BOARD_API_KEY = '  sbk_abc123\n';
    expect(loadConfig().apiKey).toBe('sbk_abc123');
  });

  it('treats an empty or blank key as unset, so Basic still applies', () => {
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    process.env.SCRUM_BOARD_AUTH_PASSWORD = 'p';
    for (const blank of ['', '   ', '\n']) {
      process.env.SCRUM_BOARD_API_KEY = blank;
      const cfg = loadConfig();
      expect(cfg.apiKey).toBeNull();
      expect(cfg.authHeader).toContain('Basic ');
    }
  });

  it('does not reject a blank key over plain http to a remote host (it is unset)', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'http://evil.example/board';
    process.env.SCRUM_BOARD_API_KEY = '   ';
    expect(loadConfig().apiKey).toBeNull();
  });

  it('still rejects Basic over plain http to a remote host when the key is blank', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'http://evil.example/board';
    process.env.SCRUM_BOARD_API_KEY = '   ';
    process.env.SCRUM_BOARD_AUTH_USER = 'u';
    process.env.SCRUM_BOARD_AUTH_PASSWORD = 'p';
    expect(() => loadConfig()).toThrowError(new Error('insecure_auth_transport'));
  });

  it('rejects keys that cannot be a header value, with a fixed message', () => {
    for (const bad of ['abc def', 'ab\ncd', 'ab\tcd', 'ab\x00cd', 'ab\x7fcd', 'キー-key']) {
      // An env object, not process.env: assigning a NUL to process.env truncates the value.
      expect(() => loadConfig({ SCRUM_BOARD_API_KEY: bad }), JSON.stringify(bad)).toThrowError(
        new Error('invalid_api_key'),
      );
    }
  });

  it('accepts the whole printable ASCII range, including the boundary characters', () => {
    process.env.SCRUM_BOARD_API_KEY = 'sbk_!~Az09';
    expect(loadConfig().apiKey).toBe('sbk_!~Az09');
  });

  it('rejects the key over plain http to a remote host, without the value in the message', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'http://evil.example/board';
    process.env.SCRUM_BOARD_API_KEY = 'sbk_secretvalue';
    expect(() => loadConfig()).toThrowError(new Error('insecure_auth_transport'));
  });

  it('allows the key over https and over http to loopback hosts', () => {
    process.env.SCRUM_BOARD_API_KEY = 'sbk_abc123';
    process.env.SCRUM_BOARD_BASE_URL = 'https://scrum-board.example.run.app';
    expect(loadConfig().apiKey).toBe('sbk_abc123');
    for (const host of ['127.0.0.1', 'localhost', '[::1]']) {
      process.env.SCRUM_BOARD_BASE_URL = `http://${host}:4200`;
      expect(loadConfig().apiKey).toBe('sbk_abc123');
    }
  });

  it('reports a bad key before the plain-http problem', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'http://evil.example/board';
    process.env.SCRUM_BOARD_API_KEY = 'abc def';
    expect(() => loadConfig()).toThrowError(new Error('invalid_api_key'));
  });

  it('reports a bad base URL before a bad key', () => {
    process.env.SCRUM_BOARD_BASE_URL = 'file:///x';
    process.env.SCRUM_BOARD_API_KEY = 'abc def';
    expect(() => loadConfig()).toThrowError(new Error('invalid_base_url'));
  });
});
