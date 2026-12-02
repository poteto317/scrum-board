import {
  ATTACHMENT_IMAGE_MAX_BYTES,
  planImageUpload,
  type ImageUploadPlan,
} from './attachment-image';
import { isResizableImageType, resizeImageForUpload } from './resize-image-for-upload';

const defaultResize = (file: File) =>
  resizeImageForUpload(file, { maxBytes: ATTACHMENT_IMAGE_MAX_BYTES });

export type PrepareAttachmentUploadsOptions = {
  max?: number;
  resize?: (file: File) => Promise<File>;
};

/**
 * 必要なら jpeg/png/webp を縮小し、結果に planImageUpload を適用する。
 * GIF/PDF はそのまま。縮小失敗は plan.rejected に加算する。
 * 第2引数は従来どおり resize 関数、または `{ max?, resize? }`。
 */
export async function prepareAttachmentUploads(
  files: readonly File[],
  resizeOrOpts: ((file: File) => Promise<File>) | PrepareAttachmentUploadsOptions = defaultResize,
): Promise<ImageUploadPlan> {
  const opts: PrepareAttachmentUploadsOptions =
    typeof resizeOrOpts === 'function' ? { resize: resizeOrOpts } : resizeOrOpts;
  const resize = opts.resize ?? defaultResize;
  const prepared: File[] = [];
  let resizeRejected = 0;
  for (const file of files) {
    if (!isResizableImageType(file.type)) {
      prepared.push(file);
      continue;
    }
    try {
      prepared.push(await resize(file));
    } catch {
      resizeRejected += 1;
    }
  }
  const plan =
    opts.max === undefined ? planImageUpload(prepared) : planImageUpload(prepared, opts.max);
  if (resizeRejected > 0) {
    return {
      ...plan,
      rejected: plan.rejected + resizeRejected,
    };
  }
  return plan;
}
