import { describe, expect, it, vi } from 'vitest';
import {
  buildProjectAIChatPostBody,
  consumeSSEForTest,
  type ProjectAIChatStreamHandlers,
} from './project-ai-chat-stream';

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
  it('handles delta and done', () => {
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