import { firstValueFrom, of, Subject, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import type { BoardMeta, Item } from './models';
import { createChatTodo } from './project-ai-todo';
import { TODO_COLUMN_MISSING } from './todo-column';

const meta: BoardMeta = {
  columns: [{ id: 9, name: 'Todo', position: 2 }],
  settings: { cardLayout: 'pack', activeProjectId: 1 },
};

function setup() {
  return {
    boardMeta: vi.fn(() => of(meta)),
    createItem: vi.fn(() => of({ number: 17 } as Item)),
  };
}

describe('createChatTodo', () => {
  it('uses the chat project and actual Todo column, preserving the whole message', async () => {
    const api = setup();
    const title = '🦊'.repeat(200);
    const text = title + '末尾\n詳しい説明';
    const item = await firstValueFrom(createChatTodo(api, 8, text, () => true));
    expect(item.number).toBe(17);
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith({
      projectId: 8,
      columnId: 9,
      title,
      description: text,
    });
  });

  it('trims only the title line while keeping internal newlines', async () => {
    const api = setup();
    const text = '件名  \r\n本文';
    await firstValueFrom(createChatTodo(api, 2, text, () => true));
    expect(api.createItem).toHaveBeenCalledWith(
      expect.objectContaining({ title: '件名', description: text }),
    );
  });

  it('does not fall back to another column when Todo is absent or metadata fails', async () => {
    const api = setup();
    api.boardMeta
      .mockReturnValueOnce(of({ columns: [] }))
      .mockReturnValueOnce(throwError(() => new Error('offline')));
    for (const message of [TODO_COLUMN_MISSING, 'offline']) {
      await expect(firstValueFrom(createChatTodo(api, 2, '入力', () => true))).rejects.toThrow(
        message,
      );
    }
    expect(api.createItem).not.toHaveBeenCalled();
  });

  it('checks scope after the metadata request before posting', () => {
    const api = setup();
    const pending = new Subject<BoardMeta>();
    api.boardMeta.mockReturnValue(pending);
    let current = true;
    createChatTodo(api, 1, '入力', () => current).subscribe();
    current = false;
    pending.next(meta);
    pending.complete();
    expect(api.createItem).not.toHaveBeenCalled();
  });
});
