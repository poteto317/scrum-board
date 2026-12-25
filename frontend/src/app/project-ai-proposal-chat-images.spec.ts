import { HttpErrorResponse } from '@angular/common/http';
import { of, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import type { Api } from './api';
import { attachProposalChatImages } from './project-ai-proposal-chat-images';

function apiWith(result: unknown): Api {
  return { attachmentsFromAIChatImages: vi.fn(() => result) } as unknown as Api;
}

describe('attachProposalChatImages', () => {
  it('does not call the server when there is nothing to attach', async () => {
    const api = apiWith(of({ attached: 0, failed: 0 }));
    expect(await attachProposalChatImages(api, 1, 7, undefined)).toEqual({ failed: 0 });
    expect(await attachProposalChatImages(api, 1, 7, [])).toEqual({ failed: 0 });
    expect(api.attachmentsFromAIChatImages).not.toHaveBeenCalled();
  });

  it('returns the failed count from the server and no reason', async () => {
    const api = apiWith(of({ attached: 1, failed: 1 }));
    expect(await attachProposalChatImages(api, 1, 7, [11, 22])).toEqual({ failed: 1 });
    expect(api.attachmentsFromAIChatImages).toHaveBeenCalledWith(7, [11, 22], 1);
  });

  it('returns why the server refused an image', async () => {
    const api = apiWith(of({ attached: 1, failed: 1, message: '上限です。' }));
    expect(await attachProposalChatImages(api, 1, 7, [11, 22])).toEqual({ failed: 1, reason: '上限です。' });
  });

  it('counts every image as failed and keeps the server reason when the request is rejected', async () => {
    const rejected = new HttpErrorResponse({
      status: 503,
      error: { message: '添付ストレージが設定されていません。' },
    });
    const api = apiWith(throwError(() => rejected));
    expect(await attachProposalChatImages(api, 1, 7, [11, 22])).toEqual({
      failed: 2,
      reason: '添付ストレージが設定されていません。',
    });
  });

  it('keeps the server reason for other HTTP errors too (not only 503)', async () => {
    const forbidden = new HttpErrorResponse({
      status: 403,
      error: { message: '権限がありません。' },
    });
    const api = apiWith(throwError(() => forbidden));
    expect(await attachProposalChatImages(api, 1, 7, [11])).toEqual({
      failed: 1,
      reason: '権限がありません。',
    });
  });

  it('has no reason for a network error or a response without a message', async () => {
    const network = apiWith(throwError(() => new HttpErrorResponse({ status: 0 })));
    expect(await attachProposalChatImages(network, 1, 7, [11])).toEqual({
      failed: 1,
      reason: undefined,
    });
    const noBody = apiWith(throwError(() => new HttpErrorResponse({ status: 500, error: {} })));
    expect(await attachProposalChatImages(noBody, 1, 7, [11])).toEqual({
      failed: 1,
      reason: undefined,
    });
  });
});
