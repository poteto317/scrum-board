import { HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom, of, Subject, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import type { BoardMeta, Item } from './models';
import { createChatTodo, createChatTodoWithImages } from './project-ai-todo';
import { TODO_COLUMN_MISSING } from './todo-column';

const meta: BoardMeta = {
  columns: [{ id: 9, name: 'Todo', position: 2 }],
  settings: { cardLayout: 'pack', activeProjectId: 1 },
};

function setup() {
  return {
    proofreadItem: vi.fn((draft: { title: string; description: string }) => of(draft)),
    boardMeta: vi.fn((_projectId?: number) => of(meta)),
    createItem: vi.fn(() => of({ number: 17 } as Item)),
  };
}

describe('createChatTodo', () => {
  it('uses the chat project and actual Todo column, preserving the whole message', async () => {
    const api = setup();
    const title = '🦊'.repeat(200);
    const text = title + '末尾\n詳しい説明';
    const { item } = await firstValueFrom(createChatTodo(api, 8, text, () => true));
    expect(api.boardMeta).toHaveBeenCalledExactlyOnceWith(8);
    expect(api.proofreadItem).toHaveBeenCalledExactlyOnceWith({ title, description: text });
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
    expect(api.proofreadItem).not.toHaveBeenCalled();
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
    expect(api.proofreadItem).not.toHaveBeenCalled();
    expect(api.createItem).not.toHaveBeenCalled();
  });
});

describe('createChatTodoWithImages', () => {
  function withImages() {
    return { ...setup(), attachmentsFromAIChatImages: vi.fn(() => of({ attached: 2, failed: 0 })) };
  }

  it('creates once with both proofread fields and copies images separately', async () => {
    const api = withImages();
    api.proofreadItem.mockReturnValue(of({ title: '件名', description: '説明' }));
    const result = await firstValueFrom(createChatTodoWithImages(api, 8, '元文', [3], () => true));
    expect(api.proofreadItem).toHaveBeenCalledExactlyOnceWith({ title: '元文', description: '元文' });
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith({
      projectId: 8, columnId: 9, title: '件名', description: '説明',
    });
    expect(api.attachmentsFromAIChatImages).toHaveBeenCalledExactlyOnceWith(17, [3], 8);
    expect(result.proofreadFailed).toBe(false);
  });

  it('uses the original draft exactly once when proofreading fails', async () => {
    const api = withImages();
    api.proofreadItem.mockReturnValue(throwError(() => ({ status: 502 })));
    const result = await firstValueFrom(createChatTodoWithImages(api, 8, '元文', [], () => true));
    expect(result.proofreadFailed).toBe(true);
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith({
      projectId: 8, columnId: 9, title: '元文', description: '元文',
    });
  });

  it.each([
    ['ai_daily_limit', 'own'],
    ['ai_shared_daily_limit', 'shared'],
    ['ai_busy', null],
  ])('tells which limit %s is', async (code, proofreadLimit) => {
    const api = withImages();
    api.proofreadItem.mockReturnValue(throwError(() => ({ status: 429, error: { code } })));
    const result = await firstValueFrom(createChatTodoWithImages(api, 8, '元文', [], () => true));
    expect(result).toMatchObject({ proofreadFailed: true, proofreadLimit });
  });

  it.each([401, 403])('does not create after proofreading returns %i', async (status) => {
    const api = withImages();
    api.proofreadItem.mockReturnValue(throwError(() => ({ status })));
    await expect(firstValueFrom(createChatTodoWithImages(api, 8, '元文', [], () => true)))
      .rejects.toMatchObject({ status });
    expect(api.createItem).not.toHaveBeenCalled();
  });

  it('does not create after scope changes during proofreading', () => {
    const api = withImages();
    const pending = new Subject<{ title: string; description: string }>();
    api.proofreadItem.mockReturnValue(pending);
    let current = true;
    createChatTodoWithImages(api, 8, '元文', [], () => current).subscribe();
    current = false;
    pending.next({ title: '件名', description: '説明' });
    expect(api.createItem).not.toHaveBeenCalled();
  });

  it('copies the selected images to the created Todo and uses a title for an image-only draft', async () => {
    const api = withImages();
    const result = await firstValueFrom(createChatTodoWithImages(api, 8, '', [3, 7], () => true));
    expect(api.createItem).toHaveBeenCalledExactlyOnceWith({
      projectId: 8, columnId: 9, title: '画像付きTodo', description: '',
    });
    expect(api.attachmentsFromAIChatImages).toHaveBeenCalledExactlyOnceWith(17, [3, 7], 8);
    expect(api.proofreadItem).not.toHaveBeenCalled();
    expect(result).toEqual({ item: { number: 17 }, proofreadFailed: false, proofreadLimit: null, failed: 0 });
  });

  it('skips the copy for text alone and if creation fails', async () => {
    const api = withImages();
    await firstValueFrom(createChatTodoWithImages(api, 8, '本文', [], () => true));
    api.createItem.mockReturnValue(throwError(() => new Error('failed')));
    await expect(firstValueFrom(createChatTodoWithImages(api, 8, '本文', [3], () => true)))
      .rejects.toThrow('failed');
    expect(api.createItem).toHaveBeenCalledTimes(2);
    expect(api.attachmentsFromAIChatImages).not.toHaveBeenCalled();
  });

  it('keeps the created item on partial copy failure and network errors', async () => {
    const api = withImages();
    api.attachmentsFromAIChatImages
      .mockReturnValueOnce(of({ attached: 1, failed: 1 }))
      .mockReturnValueOnce(throwError(() => new Error('offline')));
    for (const failed of [1, 2]) {
      const created = await firstValueFrom(createChatTodoWithImages(api, 8, '本文', [3, 7], () => true));
      expect(created).toEqual({ item: { number: 17 }, proofreadFailed: false, proofreadLimit: null, failed });
    }
    expect(api.createItem).toHaveBeenCalledTimes(2);
  });

  it('passes on why the server did not copy the images', async () => {
    const api = withImages();
    api.attachmentsFromAIChatImages
      .mockReturnValueOnce(of({ attached: 1, failed: 1, message: '上限です。' }))
      .mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 503, error: { message: '混雑しています。' } })));
    for (const reason of ['上限です。', '混雑しています。']) {
      expect(await firstValueFrom(createChatTodoWithImages(api, 8, '本文', [3, 7], () => true))).toMatchObject({ reason });
    }
  });

  it('does not copy after switching projects while the Todo was being created', () => {
    const api = withImages();
    const pending = new Subject<Item>();
    api.createItem.mockReturnValue(pending);
    let current = true;
    const next = vi.fn();
    createChatTodoWithImages(api, 8, '本文', [3], () => current).subscribe(next);
    current = false;
    pending.next({ number: 17 } as Item);
    pending.complete();
    expect(api.attachmentsFromAIChatImages).not.toHaveBeenCalled();
    expect(next).not.toHaveBeenCalled();
  });
});
