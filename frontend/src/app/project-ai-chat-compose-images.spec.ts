import { EMPTY } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import {
  clearPendingChatImages,
  uploadAiChatComposeImages,
  removePendingChatImage,
  toStreamingUserImages,
  type PendingChatImage,
} from './project-ai-chat-compose-images';

const sample = (id: number): PendingChatImage => ({
  id,
  contentType: 'image/png',
  contentUrl: `/api/projects/1/ai-chat-images/${id}/content`,
  previewUrl: `blob:preview-${id}`,
});

describe('project-ai-chat-compose-images', () => {
  it('does not upload when the scope changed during preparation', async () => {
    const upload = vi.fn(() => EMPTY);
    const image = new File(['gif'], 'image.gif', { type: 'image/gif' });
    let current = true;
    const pending = uploadAiChatComposeImages([image], {
      remainingSlots: 1, upload, stillCurrent: () => current, onUploaded: vi.fn(),
    });
    current = false;
    await pending;
    expect(upload).not.toHaveBeenCalled();
  });

  it('removes one pending image', () => {
    const next = removePendingChatImage([sample(1), sample(2)], 1);
    expect(next.map((i) => i.id)).toEqual([2]);
  });

  it('clears all pending images', () => {
    expect(clearPendingChatImages([sample(1), sample(2)])).toEqual([]);
  });

  it('maps pending previews for streaming placeholders', () => {
    expect(toStreamingUserImages([sample(9)])).toEqual([
      {
        id: 9,
        contentType: 'image/png',
        contentUrl: 'blob:preview-9',
      },
    ]);
    expect(toStreamingUserImages([])).toBeUndefined();
  });
});
