import { ATTACHMENT_IMAGE_MAX_BYTES, planImageUpload, type ImageUploadPlan } from './attachment-image';
import { isResizableImageType, resizeImageForUpload } from './resize-image-for-upload';

const defaultResize = (file: File) =>
  resizeImageForUpload(file, { maxBytes: ATTACHMENT_IMAGE_MAX_BYTES });

/**
 * Resize jpeg/png/webp when needed, then apply planImageUpload on the results.
 * GIF/PDF are left as-is. Resize failures count toward plan.rejected.
 */
export async function prepareAttachmentUploads(
  files: readonly File[],
  resize: (file: File) => Promise<File> = defaultResize,
): Promise<ImageUploadPlan> {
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
  const plan = planImageUpload(prepared);
  if (resizeRejected > 0) {
    return {
      ...plan,
      rejected: plan.rejected + resizeRejected,
    };
  }
  return plan;
}
