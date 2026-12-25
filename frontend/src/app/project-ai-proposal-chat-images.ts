import { firstValueFrom } from 'rxjs';
import type { Api } from './api';
import { serverErrorMessage } from './api-error';

export type AttachChatImagesResult = {
  /** How many uploads failed (0 = all ok or nothing to attach). */
  failed: number;
  /** The server's own explanation, for the whole request or for the first image it refused. */
  reason?: string;
};

/** Asks the server to copy the chat images onto the item (the server copies the bytes). */
export async function attachProposalChatImages(
  api: Api,
  projectId: number,
  itemNumber: number,
  sourceImageIds: number[] | undefined,
): Promise<AttachChatImagesResult> {
  if (!sourceImageIds?.length) return { failed: 0 };
  try {
    const res = await firstValueFrom(
      api.attachmentsFromAIChatImages(itemNumber, sourceImageIds, projectId),
    );
    return { failed: res.failed ?? 0, reason: res.message };
  } catch (err) {
    return { failed: sourceImageIds.length, reason: serverErrorMessage(err) };
  }
}
