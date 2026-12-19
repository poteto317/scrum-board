import type { Observable } from 'rxjs';
import type { ProjectAIChatImage, ProjectAIChatImageRef } from './api';
import { imageUploadFailureMessage } from './attachment-image';
import {
  AI_CHAT_IMAGE_BUSY_HINT,
  AI_CHAT_IMAGE_TURN_MAX,
  aiChatImagePlanNotice,
  prepareAiChatImageUploads,
} from './prepare-ai-chat-image-uploads';
import { uploadImagesInOrder } from './upload-images-in-order';

/** Compose 用の pending 画像（ローカル previewUrl を含む）。 */
export type PendingChatImage = ProjectAIChatImageRef & { previewUrl: string };

export function revokePendingPreview(img: PendingChatImage): void {
  if (img.previewUrl.startsWith('blob:')) URL.revokeObjectURL(img.previewUrl);
}

export function clearPendingChatImages(list: readonly PendingChatImage[]): PendingChatImage[] {
  for (const img of list) revokePendingPreview(img);
  return [];
}

export function removePendingChatImage(
  list: readonly PendingChatImage[],
  id: number,
): PendingChatImage[] {
  return list.filter((img) => {
    if (img.id !== id) return true;
    revokePendingPreview(img);
    return false;
  });
}

/** ストリーム仮 user 行向けに previewUrl を contentUrl として載せる。 */
export function toStreamingUserImages(
  pending: readonly PendingChatImage[],
): ProjectAIChatImageRef[] | undefined {
  if (!pending.length) return undefined;
  return pending.map((img) => ({
    id: img.id,
    contentType: img.contentType,
    contentUrl: img.previewUrl,
  }));
}

export type UploadAiChatComposeImagesDeps = {
  remainingSlots: number;
  upload: (file: File) => Observable<ProjectAIChatImage>;
  stillCurrent: () => boolean;
  /** サーバ行と元ファイル。preview URL は呼び出し側で作る（副作用を UI 側に寄せる）。 */
  onUploaded: (uploaded: ProjectAIChatImage, file: File) => void;
};

export type UploadAiChatComposeImagesResult = { message: string };

/**
 * prepare → 順次 upload。busy 判定と preview URL 生成は呼び出し側。
 */
export async function uploadAiChatComposeImages(
  files: readonly File[],
  deps: UploadAiChatComposeImagesDeps,
): Promise<UploadAiChatComposeImagesResult> {
  const plan = await prepareAiChatImageUploads(files, deps.remainingSlots);
  if (!deps.stillCurrent()) return { message: '' };
  if (!plan.accepted.length) {
    return { message: aiChatImagePlanNotice(plan) };
  }
  const notice = aiChatImagePlanNotice(plan);
  return new Promise((resolve) => {
    uploadImagesInOrder({
      files: plan.accepted,
      upload: deps.upload,
      onUploaded: (uploaded, file) => {
        if (!deps.stillCurrent()) return 'stop';
        deps.onUploaded(uploaded, file);
        return 'continue';
      },
      onDone: (outcome) => {
        if (!deps.stillCurrent()) {
          resolve({ message: '' });
          return;
        }
        if (outcome.failed) {
          resolve({
            message: imageUploadFailureMessage(outcome.added, outcome.total, outcome.error),
          });
          return;
        }
        resolve({ message: notice });
      },
    });
  });
}

export { AI_CHAT_IMAGE_BUSY_HINT, AI_CHAT_IMAGE_TURN_MAX };
