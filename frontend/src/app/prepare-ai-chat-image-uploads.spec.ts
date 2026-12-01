import { describe, expect, it, vi } from 'vitest';
import {
  AI_CHAT_IMAGE_BATCH_HINT,
  AI_CHAT_IMAGE_HINT,
  AI_CHAT_IMAGE_TURN_MAX,
  aiChatImagePlanNotice,
  prepareAiChatImageUploads,
} from './prepare-ai-chat-image-uploads';

function png(name = 'a.png', size = 16): File {
  return new File([new Uint8Array(size)], name, { type: 'image/png' });
}

describe('prepareAiChatImageUploads', () => {
  it('rejects PDF and non-images', async () => {
    const plan = await prepareAiChatImageUploads(
      [new File(['%PDF'], 'a.pdf', { type: 'application/pdf' }), png()],
      AI_CHAT_IMAGE_TURN_MAX,
      async (f) => f,
    );
    expect(plan.accepted).toHaveLength(1);
    expect(plan.rejected).toBe(1);
    expect(aiChatImagePlanNotice(plan)).toBe(AI_CHAT_IMAGE_HINT);
  });

  it('caps at remaining slots', async () => {
    const files = [png('1.png'), png('2.png'), png('3.png')];
    const plan = await prepareAiChatImageUploads(files, 2, async (f) => f);
    expect(plan.accepted).toHaveLength(2);
    expect(plan.overflow).toBe(1);
    expect(aiChatImagePlanNotice(plan)).toBe(AI_CHAT_IMAGE_BATCH_HINT);
  });

  it('counts resize failures as rejected', async () => {
    const resize = vi.fn(async () => {
      throw new Error('too big');
    });
    const plan = await prepareAiChatImageUploads([png()], 4, resize);
    expect(plan.accepted).toHaveLength(0);
    expect(plan.rejected).toBe(1);
  });
});
