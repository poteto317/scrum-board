import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  buildProjectAIChatPostBody,
  consumeSSEForTest,
  postProjectAIChatStream,
  type ProjectAIChatStreamHandlers,
} from './project-ai-chat-stream';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('buildProjectAIChatPostBody', () => {
  it('includes stream fields', () => {
    expect(buildProjectAIChatPostBody('hi', 5, 3, undefined, true)).toEqual({
      message: 'hi',
      crossProjectSearch: true,
      focusItemNumber: 3,
      conversationId: 5,
    });
  });

  it('includes imageIds without base64 payloads', () => {
    expect(buildProjectAIChatPostBody('', 'new', undefined, undefined, false, [9, 10])).toEqual({
      message: '',
      crossProjectSearch: false,
      newConversation: true,
      imageIds: [9, 10],
    });
  });
});

describe('SSE parsing', () => {
  it('handles delta and done (handleSSEBlock smoke)', () => {
    const deltas: string[] = [];
    let done = false;
    const handlers: ProjectAIChatStreamHandlers = {
      onDelta: (t) => deltas.push(t),
      onDone: () => {
        done = true;
      },
      onError: vi.fn(),
    };
    consumeSSEForTest('event: delta\ndata: {"text":"A"}\n\n', handlers);
    consumeSSEForTest('event: done\ndata: {"conversation":{"id":1}}\n\n', handlers);
    expect(deltas).toEqual(['A']);
    expect(done).toBe(true);
  });
});

function mockReader(chunks: Uint8Array[]) {
  let i = 0;
  return {
    read: async () => {
      if (i >= chunks.length) return { done: true as const, value: undefined };
      const value = chunks[i++];
      return { done: false as const, value };
    },
  };
}

function sseResponse(chunks: Uint8Array[], status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: { get: (name: string) => (name.toLowerCase() === 'content-type' ? 'text/event-stream' : null) },
    body: { getReader: () => mockReader(chunks) },
    text: async () => '',
  };
}

function httpResponse(status: number, bodyText: string, contentType = 'application/json') {
  return {
    ok: false,
    status,
    headers: { get: (name: string) => (name.toLowerCase() === 'content-type' ? contentType : null) },
    body: null,
    text: async () => bodyText,
  };
}

function collectHandlers() {
  const deltas: string[] = [];
  const dones: unknown[] = [];
  const errors: unknown[] = [];
  const handlers: ProjectAIChatStreamHandlers = {
    onDelta: (t) => deltas.push(t),
    onDone: (r) => dones.push(r),
    onError: (e) => errors.push(e),
  };
  return { handlers, deltas, dones, errors };
}

const enc = new TextEncoder();

describe('postProjectAIChatStream', () => {
  it('reassembles UTF-8 split across chunks then done', async () => {
    const bytes = enc.encode('あ');
    expect(bytes.length).toBeGreaterThan(1);
    const mid = 1;
    const doneBlock = enc.encode('event: done\ndata: {"conversation":{"id":1}}\n\n');
    // First chunk is incomplete UTF-8 for あ; second finishes the character as a delta, then done.
    const prefix = enc.encode('event: delta\ndata: {"text":"');
    const suffix = enc.encode('"}\n\n');
    const chunks = [
      new Uint8Array([...prefix, ...bytes.slice(0, mid)]),
      new Uint8Array([...bytes.slice(mid), ...suffix, ...doneBlock]),
    ];
    vi.stubGlobal('fetch', vi.fn(async () => sseResponse(chunks)));
    const { handlers, deltas, dones, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(deltas.join('')).toBe('あ');
    expect(deltas.join('')).not.toContain('\uFFFD');
    expect(dones).toHaveLength(1);
    expect(errors).toHaveLength(0);
  });

  it('handles SSE event boundary split across chunks with ordered deltas', async () => {
    const part1 = enc.encode('event: delta\ndata: {"text":"日本"}\n');
    const part2 = enc.encode('\nevent: delta\ndata: {"text":"語"}\n\nevent: done\ndata: {"conversation":{"id":2}}\n\n');
    vi.stubGlobal('fetch', vi.fn(async () => sseResponse([part1, part2])));
    const { handlers, deltas, dones, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(deltas).toEqual(['日本', '語']);
    expect(dones).toHaveLength(1);
    expect(errors).toHaveLength(0);
  });

  it('does not emit mid-stream error after done', async () => {
    const body = enc.encode('event: done\ndata: {"conversation":{"id":3}}\n\n');
    vi.stubGlobal('fetch', vi.fn(async () => sseResponse([body])));
    const { handlers, dones, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(dones).toHaveLength(1);
    expect(errors).toHaveLength(0);
  });

  it('routes error SSE without mid-stream finished error', async () => {
    const payload = { code: 'busy', message: '混み合っています' };
    const body = enc.encode(`event: error\ndata: ${JSON.stringify(payload)}\n\n`);
    vi.stubGlobal('fetch', vi.fn(async () => sseResponse([body])));
    const { handlers, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(errors).toEqual([{ status: 0, error: payload }]);
  });

  it('routes malformed SSE data without mid-stream finished error', async () => {
    const body = enc.encode('event: delta\ndata: {not-json\n\n');
    vi.stubGlobal('fetch', vi.fn(async () => sseResponse([body])));
    const { handlers, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(errors).toEqual([
      { status: 0, error: { message: 'ストリームの解析に失敗しました。' } },
    ]);
  });

  it('emits mid-stream finished error when stream ends without terminal event', async () => {
    const body = enc.encode('event: delta\ndata: {"text":"途中"}\n\n');
    vi.stubGlobal('fetch', vi.fn(async () => sseResponse([body])));
    const { handlers, deltas, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(deltas).toEqual(['途中']);
    expect(errors).toEqual([
      { status: 0, error: { message: 'ストリームが途中で終了しました。' } },
    ]);
  });

  it('maps non-SSE JSON HTTP errors', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => httpResponse(403, '{"message":"禁止"}', 'application/json')),
    );
    const { handlers, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(errors).toEqual([{ status: 403, error: { message: '禁止' } }]);
  });

  it('maps non-SSE plain text HTTP errors', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => httpResponse(502, 'bad gateway', 'text/plain')));
    const { handlers, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(errors).toEqual([{ status: 502, error: { message: 'bad gateway' } }]);
  });

  it('maps non-SSE empty body HTTP errors', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => httpResponse(500, '', 'application/json')));
    const { handlers, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(errors).toEqual([{ status: 500, error: {} }]);
  });

  it('errors when SSE response has null body', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        ok: true,
        status: 200,
        headers: {
          get: (name: string) => (name.toLowerCase() === 'content-type' ? 'text/event-stream' : null),
        },
        body: null,
        text: async () => '',
      })),
    );
    const { handlers, errors } = collectHandlers();
    await postProjectAIChatStream(1, { message: 'x' }, handlers);
    expect(errors).toEqual([{ status: 0 }]);
  });
});
