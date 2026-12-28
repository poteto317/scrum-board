import type { AIProvider, ProjectAIChatPostResponse } from './api-ai';

/** Negative ids for in-flight turn placeholders (match server unstored ids). */
export const STREAMING_USER_MESSAGE_ID = -2;
export const STREAMING_ASSISTANT_MESSAGE_ID = -1;

export type ProjectAIChatStreamHandlers = {
  onDelta: (text: string) => void;
  onDone: (res: ProjectAIChatPostResponse) => void;
  onError: (err: unknown) => void;
};

/** SSE event bodies from POST /api/projects/{id}/ai-chat?stream=1 */
type StreamErrorPayload = { code?: string; message?: string };

export function buildProjectAIChatPostBody(
  message: string,
  conversation: number | 'new',
  focusItemNumber?: number,
  replaceFromMessageId?: number,
  crossProjectSearch = false,
  imageIds?: number[],
  provider?: AIProvider,
  model?: string,
): Record<string, unknown> {
  return {
    message,
    crossProjectSearch: !!crossProjectSearch,
    ...(focusItemNumber != null && focusItemNumber > 0 ? { focusItemNumber } : {}),
    ...(conversation === 'new' ? { newConversation: true } : { conversationId: conversation }),
    ...(replaceFromMessageId != null && replaceFromMessageId > 0
      ? { replaceFromMessageId }
      : {}),
    ...(imageIds != null && imageIds.length > 0 ? { imageIds } : {}),
    ...(provider ? { provider } : {}),
    ...(provider && model ? { model } : {}),
  };
}

export async function postProjectAIChatStream(
  projectId: number,
  body: Record<string, unknown>,
  handlers: ProjectAIChatStreamHandlers,
  signal?: AbortSignal,
): Promise<void> {
  const res = await fetch(`/api/projects/${projectId}/ai-chat?stream=1`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
    },
    credentials: 'include',
    body: JSON.stringify(body),
    signal,
  });
  const contentType = res.headers.get('Content-Type') ?? '';
  if (!res.ok || !contentType.includes('text/event-stream')) {
    let data: unknown = {};
    try {
      data = await readJsonBody(res);
    } catch {
      data = {};
    }
    handlers.onError({ status: res.status, error: data });
    return;
  }
  const reader = res.body?.getReader();
  if (!reader) {
    handlers.onError({ status: 0 });
    return;
  }
  const decoder = new TextDecoder();
  let settled = false;
  const streamHandlers: ProjectAIChatStreamHandlers = {
    onDelta: handlers.onDelta,
    onDone: (res) => {
      settled = true;
      handlers.onDone(res);
    },
    onError: (err) => {
      settled = true;
      handlers.onError(err);
    },
  };
  let buf = '';
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    buf = consumeSSE(buf, streamHandlers);
  }
  buf += decoder.decode();
  buf = consumeSSE(buf, streamHandlers);
  if (!settled) {
    handlers.onError({ status: 0, error: { message: 'ストリームが途中で終了しました。' } });
  }
}

async function readJsonBody(res: Response): Promise<unknown> {
  const text = await res.text();
  if (!text) return {};
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return { message: text };
  }
}

/** @internal test helper */
export function consumeSSEForTest(block: string, handlers: ProjectAIChatStreamHandlers) {
  handleSSEBlock(block, handlers);
}

function consumeSSE(buf: string, handlers: ProjectAIChatStreamHandlers): string {
  let sep: number;
  while ((sep = buf.indexOf('\n\n')) >= 0) {
    const block = buf.slice(0, sep);
    buf = buf.slice(sep + 2);
    handleSSEBlock(block, handlers);
  }
  return buf;
}

function handleSSEBlock(block: string, handlers: ProjectAIChatStreamHandlers) {
  block = block.trim();
  if (!block) return;
  let event = 'message';
  let data = '';
  for (const line of block.split('\n')) {
    if (line.startsWith('event: ')) event = line.slice(7).trim();
    else if (line.startsWith('data: ')) data = line.slice(6);
  }
  if (!data) return;
  let payload: unknown;
  try {
    payload = JSON.parse(data) as unknown;
  } catch {
    handlers.onError({ status: 0, error: { message: 'ストリームの解析に失敗しました。' } });
    return;
  }
  switch (event) {
    case 'delta': {
      const text = (payload as { text?: string }).text ?? '';
      if (text) handlers.onDelta(text);
      break;
    }
    case 'done':
      handlers.onDone(payload as ProjectAIChatPostResponse);
      break;
    case 'error': {
      const err = payload as StreamErrorPayload;
      handlers.onError({ status: 0, error: err });
      break;
    }
    default:
      break;
  }
}