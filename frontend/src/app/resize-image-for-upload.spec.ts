import { describe, expect, it } from 'vitest';
import {
  fitWithinMaxEdge,
  isResizableImageType,
  shouldPassthroughImage,
} from './resize-image-for-upload';

describe('fitWithinMaxEdge', () => {
  it('does not upscale', () => {
    expect(fitWithinMaxEdge(800, 600, 1920)).toEqual({ width: 800, height: 600 });
  });

  it('scales the long edge to max', () => {
    expect(fitWithinMaxEdge(3840, 2160, 1920)).toEqual({ width: 1920, height: 1080 });
    expect(fitWithinMaxEdge(1080, 3840, 1920)).toEqual({ width: 540, height: 1920 });
  });
});

describe('shouldPassthroughImage', () => {
  it('requires both small dimensions and size', () => {
    const small = new File([new Uint8Array(10)], 'a.png', { type: 'image/png' });
    expect(shouldPassthroughImage(small, 100, 100)).toBe(true);
    const heavy = new File([new Uint8Array(6 * 1024 * 1024)], 'b.png', { type: 'image/png' });
    expect(shouldPassthroughImage(heavy, 100, 100)).toBe(false);
    expect(shouldPassthroughImage(small, 3000, 2000)).toBe(false);
  });
});

describe('isResizableImageType', () => {
  it('includes jpeg png webp only', () => {
    expect(isResizableImageType('image/png')).toBe(true);
    expect(isResizableImageType('image/gif')).toBe(false);
    expect(isResizableImageType('application/pdf')).toBe(false);
  });
});
