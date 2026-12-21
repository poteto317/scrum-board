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

  it('honors max via options: stops resizing once the slot is full', async () => {
    const a = new File([new Uint8Array(4)], 'a.png', { type: 'image/png' });
    const b = new File([new Uint8Array(4)], 'b.png', { type: 'image/png' });
    const resize = vi.fn(async (file: File) => file);
    const plan = await prepareAttachmentUploads([a, b], { max: 1, resize });
    expect(resize).toHaveBeenCalledTimes(1);
    expect(plan.accepted).toHaveLength(1);
    expect(plan.overflow).toBe(1);
  });
});

describe('prepareAttachmentUploads videos', () => {
  const video = (name: string, type: string, size: number) => {
    const f = new File([new Uint8Array(4)], name, { type });
    Object.defineProperty(f, 'size', { value: size });
    return f;
  };

  it('passes videos through without resizing, including 5MiB to 25MiB', async () => {
    const mp4 = video('a.mp4', 'video/mp4', 20 * 1024 * 1024);
    const resize = vi.fn(async (file: File) => file);
    const plan = await prepareAttachmentUploads([mp4], resize);
    expect(resize).not.toHaveBeenCalled();
    expect(plan.accepted).toEqual([mp4]);
  });

  it('rejects videos over 25MiB', async () => {
    const big = video('a.mp4', 'video/mp4', 25 * 1024 * 1024 + 1);
    const plan = await prepareAttachmentUploads([big], async (f) => f);
    expect(plan.accepted).toHaveLength(0);
    expect(plan.rejected).toBe(1);
  });

  it('fills the MIME of an empty-type .mov from its extension', async () => {
    const mov = video('clip.mov', '', 8);
    const plan = await prepareAttachmentUploads([mov], async (f) => f);
    expect(plan.accepted).toHaveLength(1);
    expect(plan.accepted[0].type).toBe('video/quicktime');
    expect(plan.accepted[0].name).toBe('clip.mov');
  });
});
