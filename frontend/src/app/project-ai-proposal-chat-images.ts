import type { HttpResponse } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import type { Api } from './api';

export function chatImageFileName(imageId: number, contentType: string): string {
  const base = `chat-image-${imageId}`;
  switch (contentType) {
    case 'image/png':
      return `${base}.png`;
    case 'image/jpeg':
      return `${base}.jpg`;
    case 'image/gif':
      return `${base}.gif`;
    case 'image/webp':
      return `${base}.webp`;
    default:
      return `${base}.bin`;
  }
}

/** Returns how many uploads failed (0 = all ok or nothing to attach). */
export async function attachProposalChatImages(
  api: Api,
  projectId: number,
  itemNumber: number,
  sourceImageIds: number[] | undefined,
): Promise<number> {
  if (!sourceImageIds?.length) return 0;
  let failures = 0;
  for (const imageId of sourceImageIds) {
    try {
      const res: HttpResponse<Blob> = await firstValueFrom(
        api.getProjectAIChatImageContent(projectId, imageId),
      );
      const blob = res.body;
      if (!blob) {
        failures++;
        continue;
      }
      const contentType = res.headers.get('Content-Type') ?? blob.type ?? 'application/octet-stream';
      const file = new File([blob], chatImageFileName(imageId, contentType), { type: contentType });
      await firstValueFrom(api.uploadAttachment(itemNumber, file, 'description', projectId));
    } catch {
      failures++;
    }
  }
  return failures;
}