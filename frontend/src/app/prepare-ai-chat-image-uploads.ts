import {
  ATTACHMENT_IMAGE_MAX_BYTES,
  isAiChatAttachableType,
  planImageUpload,
  withVideoMimeFromExtension,
  type ImageUploadPlan,
} from './attachment-image';
import { isResizableImageType, resizeImageForUpload } from './resize-image-for-upload';

/** 1 送信ターンに載せられる画像の上限（OpenAPI maxItems / BE projectAIChatImageMaxCount と同値）。 */
export const AI_CHAT_IMAGE_TURN_MAX = 4;

/** ファイル選択の accept（画像と動画。PDF 不可）。 */
export const AI_CHAT_IMAGE_ACCEPT =
  'image/jpeg,image/png,image/gif,image/webp,video/mp4,video/webm,video/quicktime';

export const AI_CHAT_IMAGE_HINT =
  'JPEG / PNG / GIF / WebP / MP4 / WebM / MOV。大きい画像はアップロード前に縮小します。送れるのは、画像は5MiB以下、動画は25MiB以下です（PDF は送れません）。';

/** 空の File.type を拡張子で補ってから、AI チャットに添付できる種類（画像・動画）だけに絞る。 */
export function filterAiChatAttachable(files: readonly File[]): File[] {
  return files.map(withVideoMimeFromExtension).filter((f) => isAiChatAttachableType(f.type));
}

export const AI_CHAT_IMAGE_BATCH_HINT = `一度に追加できる画像・動画は${AI_CHAT_IMAGE_TURN_MAX}件までです。`;

export const AI_CHAT_IMAGE_BUSY_HINT = '画像・動画の処理中です。終わってから追加してください。';

const defaultResize = (file: File) =>
  resizeImageForUpload(file, { maxBytes: ATTACHMENT_IMAGE_MAX_BYTES });

/**
 * AI チャット用: 画像と動画のみ（PDF 除外）を対象に、画像だけ縮小し（動画は縮小しない）、残り枠数で上限を切る。
 */
export async function prepareAiChatImageUploads(
  files: readonly File[],
  remainingSlots: number,
  resize: (file: File) => Promise<File> = defaultResize,
): Promise<ImageUploadPlan> {
  const images = filterAiChatAttachable(files);
  const nonImageRejected = files.length - images.length;
  const prepared: File[] = [];
  let resizeRejected = 0;
  for (const file of images) {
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
  const slots = Math.max(0, remainingSlots);
  const plan = planImageUpload(prepared, slots);
  return {
    accepted: plan.accepted,
    rejected: nonImageRejected + plan.rejected + resizeRejected,
    overflow: plan.overflow,
  };
}

/** 外したファイルがあるときに出す文言。無ければ空文字。 */
export function aiChatImagePlanNotice(plan: ImageUploadPlan): string {
  if (plan.rejected > 0) return AI_CHAT_IMAGE_HINT;
  if (plan.overflow > 0) return AI_CHAT_IMAGE_BATCH_HINT;
  return '';
}
