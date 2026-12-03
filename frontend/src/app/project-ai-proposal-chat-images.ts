import { firstValueFrom } from 'rxjs';
import type { Api } from './api';

/** Returns how many uploads failed (0 = all ok or nothing to attach). Server copies bytes. */
export async function attachProposalChatImages(
  api: Api,
  projectId: number,
  itemNumber: number,
  sourceImageIds: number[] | undefined,
): Promise<number> {
  if (!sourceImageIds?.length) return 0;
  try {
    const res = await firstValueFrom(
      api.attachmentsFromAIChatImages(itemNumber, sourceImageIds, projectId),
    );
    return res.failed ?? 0;
  } catch {
    return sourceImageIds.length;
  }
}
