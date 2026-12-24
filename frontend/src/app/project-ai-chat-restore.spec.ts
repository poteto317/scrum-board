import { describe, expect, it } from 'vitest';
import type { PendingChatImage } from './project-ai-chat-compose-images';
import { restoreRefusedSends, type RefusedSend } from './project-ai-chat-restore';

const image = (id: number): PendingChatImage => ({
  id,
  contentType: 'image/png',
  contentUrl: `/api/x/${id}`,
  previewUrl: `blob:${id}`,
});
const send = (text: string, over: Partial<RefusedSend> = {}): RefusedSend => ({
  text,
  replaceFrom: null,
  images: [],
  ...over,
});
const empty = { draft: '', images: [] };

describe('restoreRefusedSends', () => {
  it('puts the texts back in the order they were sent, before what is being typed', () => {
    const restored = restoreRefusedSends([send('一'), send('二')], { draft: '三', images: [] }, 4);
    expect(restored).toEqual({ draft: '一\n二\n三', images: [], dropped: [], editingFrom: null });
  });

  it('adds no empty line for a message that had only an image', () => {
    const sends = [send('', { images: [image(1)] }), send('二')];
    expect(restoreRefusedSends(sends, empty, 4).draft).toBe('二');
  });

  it('keeps the first images and reports the ones over the limit', () => {
    const sends = [
      send('一', { images: [image(1), image(2)] }),
      send('二', { images: [image(3)] }),
    ];
    const restored = restoreRefusedSends(sends, { draft: '', images: [image(4), image(5)] }, 4);
    expect(restored.images.map((i) => i.id)).toEqual([1, 2, 3, 4]);
    expect(restored.dropped.map((i) => i.id)).toEqual([5]);
  });

  it('goes back to editing only when nothing else is restored', () => {
    const edit = send('直した', { replaceFrom: 7 });
    expect(restoreRefusedSends([edit], empty, 4).editingFrom).toBe(7);
    expect(restoreRefusedSends([edit, send('次')], empty, 4).editingFrom).toBeNull();
    expect(restoreRefusedSends([edit], { draft: '次', images: [] }, 4).editingFrom).toBeNull();
    expect(
      restoreRefusedSends([edit], { draft: '', images: [image(1)] }, 4).editingFrom,
    ).toBeNull();
  });
});
