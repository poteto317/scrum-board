import {
  ATTACHMENT_IMAGE_BATCH_MAX,
  ATTACHMENT_IMAGE_MAX_BYTES,
  isAllowedImageFile,
  planImageUpload,
  withVideoMimeFromExtension,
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
 * GIF/PDF/動画はそのまま（動画は縮小せず、`File.type` が空なら拡張子から MIME を補う）。縮小失敗は plan.rejected に加算する。
 * 第2引数は従来どおり resize 関数、または `{ max?, resize? }`。
 * `max` があるときは、受け入れる枠が埋まったあとのファイルは resize しない。
 */
export async function prepareAttachmentUploads(
  files: readonly File[],
  resizeOrOpts: ((file: File) => Promise<File>) | PrepareAttachmentUploadsOptions = defaultResize,
): Promise<ImageUploadPlan> {
  const opts: PrepareAttachmentUploadsOptions =
    typeof resizeOrOpts === 'function' ? { resize: resizeOrOpts } : resizeOrOpts;
  const resize = opts.resize ?? defaultResize;
  const max = opts.max ?? ATTACHMENT_IMAGE_BATCH_MAX;
  const prepared: File[] = [];
  let resizeRejected = 0;
  let skippedOverflow = 0;
  let typeRejected = 0;
  for (const original of files) {
    const file = withVideoMimeFromExtension(original);
    if (!isAllowedImageFile(file)) {
      typeRejected += 1;
      continue;
    }
    if (prepared.length >= max) {
      skippedOverflow += 1;
      continue;
    }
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
  const plan = planImageUpload(prepared, max);
  return {
    accepted: plan.accepted,
    rejected: plan.rejected + typeRejected + resizeRejected,
    overflow: plan.overflow + skippedOverflow,
  };
}
