import { describe, expect, it, vi, afterEach } from 'vitest';
import { createHttpClient } from './http.js';

afterEach(() => vi.unstubAllGlobals());

describe('createHttpClient', () => {
  it('returns data on 2xx JSON', async () => {
    vi.stubGlobal('fetch', vi.fn(async () =>
      new Response(JSON.stringify({ id: 1 }), { status: 200, headers: { 'content-type': 'application/json' } }),
    ));
    const client = createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: null });
    const res = await client.request<{ id: number }>('GET', '/api/projects');
    expect(res).toEqual({ ok: true, status: 200, data: { id: 1 } });
  });

  it('maps non-2xx to fixed reason without body text', async () => {
    vi.stubGlobal('fetch', vi.fn(async () =>
      new Response('secret-token-in-body', { status: 401 }),
    ));
    const res = await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: null })
      .request('GET', '/api/board');
    expect(res.ok).toBe(false);
    if (!res.ok) {
      expect(res.reason).toBe('HTTP 401');
      expect(JSON.stringify(res)).not.toContain('secret');
    }
  });

  it('maps network failure to network_error', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => { throw new Error('ECONNREFUSED secret'); }));
    const res = await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: null })
      .request('GET', '/api/board');
    expect(res).toEqual({ ok: false, status: null, reason: 'network_error' });
  });

  it('maps 2xx non-JSON to invalid_json', async () => {
    vi.stubGlobal('fetch', vi.fn(async () =>
      new Response('not-json', { status: 200, headers: { 'content-type': 'text/plain' } }),
    ));
    const res = await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: null })
      .request('GET', '/api/board');
    expect(res).toEqual({ ok: false, status: 200, reason: 'invalid_json' });
  });

  it('sends Authorization when configured', async () => {
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await createHttpClient({ baseUrl: 'http://x', authHeader: 'Basic abc', apiKey: null })
      .request('GET', '/api/board');
    const init = fetchMock.mock.calls[0]![1] as RequestInit;
    expect((init.headers as Record<string, string>).Authorization).toBe('Basic abc');
  });

  it('omits Authorization when authHeader is null', async () => {
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: null }).request('GET', '/api/board');
    const init = fetchMock.mock.calls[0]![1] as RequestInit;
    expect((init.headers as Record<string, string>).Authorization).toBeUndefined();
  });

  const sentHeaders = (fetchMock: ReturnType<typeof vi.fn>): Record<string, string> =>
    (fetchMock.mock.calls[0]![1] as RequestInit).headers as Record<string, string>;
  const headerNames = (h: Record<string, string>) => Object.keys(h).map((k) => k.toLowerCase());

  it('sends only X-Api-Key when an API key is configured and there is no Basic header', async () => {
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: 'sbk_abc' })
      .request('GET', '/api/board');
    expect(sentHeaders(fetchMock)).toEqual({ 'X-Api-Key': 'sbk_abc' });
  });

  it('sends no X-Api-Key when there is no API key', async () => {
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await createHttpClient({ baseUrl: 'http://x', authHeader: 'Basic abc', apiKey: null })
      .request('GET', '/api/board');
    expect(headerNames(sentHeaders(fetchMock))).not.toContain('x-api-key');
  });

  it('sends no Authorization header when only an API key is configured', async () => {
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: 'sbk_abc' })
      .request('GET', '/api/board');
    expect(headerNames(sentHeaders(fetchMock))).not.toContain('authorization');
  });

  it('sends both headers when a Config carries both (loadConfig never builds that)', async () => {
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await createHttpClient({ baseUrl: 'http://x', authHeader: 'Basic abc', apiKey: 'sbk_abc' })
      .request('GET', '/api/board');
    expect(sentHeaders(fetchMock)).toEqual({ Authorization: 'Basic abc', 'X-Api-Key': 'sbk_abc' });
  });

  it('does not follow redirects, so the key never reaches another host', async () => {
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: 'sbk_abc' })
      .request('GET', '/api/board');
    expect((fetchMock.mock.calls[0]![1] as RequestInit).redirect).toBe('manual');
  });

  it.each([301, 302, 307, 308])('returns a %i redirect as a failure without a body', async (status) => {
    vi.stubGlobal('fetch', vi.fn(async () =>
      new Response(null, { status, headers: { location: 'https://evil.example/' } }),
    ));
    const res = await createHttpClient({ baseUrl: 'http://x', authHeader: null, apiKey: 'sbk_abc' })
      .request('GET', '/api/board');
    expect(res).toEqual({ ok: false, status, reason: `HTTP ${status}` });
  });
});
