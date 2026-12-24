import { describe, expect, it, vi } from 'vitest';
import { isAiChatAttachableType } from './attachment-image';
import {
  AI_CHAT_IMAGE_ACCEPT,
  AI_CHAT_IMAGE_BATCH_HINT,
  AI_CHAT_IMAGE_HINT,
  AI_CHAT_IMAGE_TURN_MAX,
  aiChatImagePlanNotice,
  filterAiChatAttachable,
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

describe('isAiChatAttachableType and videos', () => {
  const video = (name: string, type: string, size = 16) => {
    const f = new File([new Uint8Array(4)], name, { type });
    Object.defineProperty(f, 'size', { value: size });
    return f;
  };

  it('allows images and videos but not PDF', () => {
    expect(isAiChatAttachableType('image/png')).toBe(true);
    expect(isAiChatAttachableType('video/mp4')).toBe(true);
    expect(isAiChatAttachableType('video/webm')).toBe(true);
    expect(isAiChatAttachableType('video/quicktime')).toBe(true);
    expect(isAiChatAttachableType('application/pdf')).toBe(false);
  });

  it('accepts a 20 MiB video without resizing and rejects over 25 MiB', async () => {
    const resize = vi.fn(async (f: File) => f);
    const ok = video('a.mp4', 'video/mp4', 20 * 1024 * 1024);
    const big = video('b.mp4', 'video/mp4', 25 * 1024 * 1024 + 1);
    const plan = await prepareAiChatImageUploads([ok, big], AI_CHAT_IMAGE_TURN_MAX, resize);
    expect(resize).not.toHaveBeenCalled();
    expect(plan.accepted).toEqual([ok]);
    expect(plan.rejected).toBe(1);
  });

  it('fills the MIME for an empty-type .webm and still rejects PDF', async () => {
    const webm = video('a.webm', '');
    const pdf = new File(['%PDF'], 'a.pdf', { type: 'application/pdf' });
    const plan = await prepareAiChatImageUploads([webm, pdf], AI_CHAT_IMAGE_TURN_MAX, async (f) => f);
    expect(plan.accepted).toHaveLength(1);
    expect(plan.accepted[0].type).toBe('video/webm');
    expect(plan.rejected).toBe(1);
  });

  it('lists videos in accept and uses the shared numbers in the hint', () => {
    expect(AI_CHAT_IMAGE_ACCEPT).toContain('video/mp4');
    expect(AI_CHAT_IMAGE_ACCEPT).toContain('video/quicktime');
    expect(AI_CHAT_IMAGE_ACCEPT).not.toContain('pdf');
    expect(AI_CHAT_IMAGE_HINT).toContain('画像は5MiB以下、動画は25MiB以下');
  });
});

describe('filterAiChatAttachable', () => {
  it('keeps videos, drops PDF, and fills an empty-type .mp4', () => {
    const mp4 = new File([new Uint8Array(4)], 'a.mp4', { type: 'video/mp4' });
    const pdf = new File([new Uint8Array(4)], 'a.pdf', { type: 'application/pdf' });
    const bare = new File([new Uint8Array(4)], 'b.mp4', { type: '' });
    const out = filterAiChatAttachable([mp4, pdf, bare]);
    expect(out.map((f) => f.name)).toEqual(['a.mp4', 'b.mp4']);
    expect(out[1].type).toBe('video/mp4');
  });
});
