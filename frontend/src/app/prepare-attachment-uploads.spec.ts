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
});
