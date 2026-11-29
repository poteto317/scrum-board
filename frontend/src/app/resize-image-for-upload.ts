export const ATTACHMENT_IMAGE_MAX_EDGE = 1920;

/** Fallback when the caller does not inject the upload policy byte limit. */
const DEFAULT_MAX_BYTES = 5 * 1024 * 1024;

const RESIZE_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp']);

export type ResizeImageLimits = {
  maxEdge?: number;
  maxBytes?: number;
};

export function isResizableImageType(type: string): boolean {
  return RESIZE_TYPES.has(type.trim().toLowerCase());
}

/** Scale so the longer side is at most maxEdge (never upscale). */
export function fitWithinMaxEdge(
  width: number,
  height: number,
  maxEdge: number = ATTACHMENT_IMAGE_MAX_EDGE,
): { width: number; height: number } {
  if (width <= 0 || height <= 0 || maxEdge <= 0) {
    return { width: Math.max(0, width), height: Math.max(0, height) };
  }
  const long = Math.max(width, height);
  if (long <= maxEdge) return { width, height };
  const scale = maxEdge / long;
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale)),
  };
}

export function shouldPassthroughImage(
  file: File,
  width: number,
  height: number,
  maxEdge: number = ATTACHMENT_IMAGE_MAX_EDGE,
  maxBytes: number = DEFAULT_MAX_BYTES,
): boolean {
  return Math.max(width, height) <= maxEdge && file.size > 0 && file.size <= maxBytes;
}

function outputName(original: string, mime: string): string {
  const base = original.replace(/\.[^.]+$/, '') || 'image';
  if (mime === 'image/webp') return `${base}.webp`;
  if (mime === 'image/jpeg') return `${base}.jpg`;
  return original;
}

async function loadBitmap(file: File): Promise<ImageBitmap> {
  if (typeof createImageBitmap !== 'function') {
    throw new Error('createImageBitmap unsupported');
  }
  return createImageBitmap(file);
}

function canvasToBlob(canvas: HTMLCanvasElement, type: string, quality: number): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob);
      else reject(new Error('toBlob failed'));
    }, type, quality);
  });
}

/**
 * Shrink / recompress jpeg|png|webp for upload. Caller must not pass gif/pdf.
 * Encode failure rejects. Decode failure keeps the original when it already fits the byte limit.
 * Pass `limits.maxBytes` from the upload policy module so this layer stays policy-agnostic.
 */
export async function resizeImageForUpload(
  file: File,
  limits: ResizeImageLimits = {},
): Promise<File> {
  if (!isResizableImageType(file.type)) {
    return file;
  }
  const maxEdge = limits.maxEdge ?? ATTACHMENT_IMAGE_MAX_EDGE;
  const maxBytes = limits.maxBytes ?? DEFAULT_MAX_BYTES;
  // No decoder in this environment (e.g. unit tests): keep the original when under the byte limit.
  if (typeof createImageBitmap !== 'function') {
    if (file.size > 0 && file.size <= maxBytes) return file;
    throw new Error('createImageBitmap unsupported');
  }
  let bitmap: ImageBitmap;
  try {
    bitmap = await loadBitmap(file);
  } catch {
    // Corrupt / undecodable image — do not fall back to the original.
    throw new Error('image decode failed');
  }
  try {
    if (shouldPassthroughImage(file, bitmap.width, bitmap.height, maxEdge, maxBytes)) {
      return file;
    }
    const size = fitWithinMaxEdge(bitmap.width, bitmap.height, maxEdge);
    const canvas = document.createElement('canvas');
    canvas.width = size.width;
    canvas.height = size.height;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('canvas unsupported');
    ctx.drawImage(bitmap, 0, 0, size.width, size.height);
    let blob: Blob;
    let mime = 'image/webp';
    try {
      blob = await canvasToBlob(canvas, 'image/webp', 0.82);
    } catch {
      mime = 'image/jpeg';
      blob = await canvasToBlob(canvas, 'image/jpeg', 0.85);
    }
    return new File([blob], outputName(file.name, mime), { type: mime, lastModified: Date.now() });
  } finally {
    bitmap.close();
  }
}
