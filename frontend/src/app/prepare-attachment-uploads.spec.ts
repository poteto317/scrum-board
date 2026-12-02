import { describe, expect, it, vi } from 'vitest';
import { prepareAttachmentUploads } from './prepare-attachment-uploads';

describe('prepareAttachmentUploads', () => {
  it('resizes jpeg/png/webp and leaves gif/pdf alone', async () => {
    const png = new File([new Uint8Array(4)], 'a.png', { type: 'image/png' });
    const gif = new File([new Uint8Array(4)], 'a.gif', { type: 'image/gif' });
    const pdf = new File([new Uint8Array(4)], 'a.pdf', { type: 'application/pdf' });
    const resize = vi.fn(async (file: File) => file);
    const plan = await prepareAttachmentUploads([png, gif, pdf], resize);
    expect(resize).toHaveBeenCalledTimes(1);
    expect(resize).toHaveBeenCalledWith(png);
    expect(plan.accepted).toHaveLength(3);
  });

  it('counts resize failures as rejected', async () => {
    const png = new File([new Uint8Array(4)], 'a.png', { type: 'image/png' });
    const plan = await prepareAttachmentUploads([png], async () => {
      throw new Error('boom');
    });
    expect(plan.accepted).toHaveLength(0);
    expect(plan.rejected).toBe(1);
  });

  it('honors max via options: resizes inputs then truncates accepted to max', async () => {
    const a = new File([new Uint8Array(4)], 'a.png', { type: 'image/png' });
    const b = new File([new Uint8Array(4)], 'b.png', { type: 'image/png' });
    const resize = vi.fn(async (file: File) => file);
    const plan = await prepareAttachmentUploads([a, b], { max: 1, resize });
    expect(resize).toHaveBeenCalledTimes(2);
    expect(plan.accepted).toHaveLength(1);
    expect(plan.overflow).toBe(1);
  });
});
