import { of, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import {
  ATTACHMENT_IMAGE_BATCH_MAX,
  ATTACHMENT_IMAGE_BATCH_HINT,
  ATTACHMENT_IMAGE_BUSY_HINT,
} from './attachment-image';
import {
  appendPreparedPending,
  clearPending,
  CreateItemPendingAttachments,
  remainingAttachmentSlots,
  removePendingAt,
  resolveCreateAttachProjectId,
  uploadCreateItemPendingAttachments,
} from './create-item-pending-attachments';

function file(name: string, type = 'application/pdf'): File {
  return new File([new Uint8Array(1)], name, { type });
}

describe('create-item-pending-attachments', () => {
  it('remainingAttachmentSlots respects batch max', () => {
    expect(remainingAttachmentSlots(0)).toBe(ATTACHMENT_IMAGE_BATCH_MAX);
    expect(remainingAttachmentSlots(3)).toBe(ATTACHMENT_IMAGE_BATCH_MAX - 3);
    expect(remainingAttachmentSlots(ATTACHMENT_IMAGE_BATCH_MAX + 2)).toBe(0);
  });

  it('appendPreparedPending concatenates accepted and surfaces overflow hint', () => {
    const a = file('a.png', 'image/png');
    const b = file('b.png', 'image/png');
    const next = appendPreparedPending([a], {
      accepted: [b],
      rejected: 0,
      overflow: 1,
    });
    expect(next.pending).toEqual([a, b]);
    expect(next.hint).toBe(ATTACHMENT_IMAGE_BATCH_HINT);
  });

  it('removePendingAt and clearPending', () => {
    const list = [file('a.png'), file('b.png'), file('c.png')];
    expect(removePendingAt(list, 1).map((f) => f.name)).toEqual(['a.png', 'c.png']);
    expect(clearPending()).toEqual([]);
  });

  it('resolveCreateAttachProjectId prefers card then active', () => {
    expect(resolveCreateAttachProjectId(7, 1)).toBe(7);
    expect(resolveCreateAttachProjectId(0, 3)).toBe(3);
    expect(resolveCreateAttachProjectId(undefined, null)).toBeUndefined();
  });

  it('CreateItemPendingAttachments queues, blocks busy submit, snapshots, and reports upload failure', async () => {
    const pending = new CreateItemPendingAttachments();
    await pending.queue([file('a.pdf')]);
    expect(pending.pendingFiles()).toHaveLength(1);
    pending.setBusy(true);
    expect(pending.blockSubmitIfBusy()).toBe(true);
    expect(pending.pendingHint()).toBe(ATTACHMENT_IMAGE_BUSY_HINT);
    pending.setBusy(false);
    const snap = pending.takeSnapshotAndClear();
    expect(snap).toHaveLength(1);
    expect(pending.pendingFiles()).toHaveLength(0);

    const onFailure = vi.fn();
    uploadCreateItemPendingAttachments({
      files: snap,
      upload: () => throwError(() => ({ error: { message: '失敗' } })),
      onFailure,
    });
    await vi.waitFor(() => expect(onFailure).toHaveBeenCalled());
    expect(onFailure.mock.calls[0][0]).toContain('失敗');

    uploadCreateItemPendingAttachments({
      files: [file('ok.pdf')],
      upload: () => of({ id: 1 }),
      onFailure,
    });
  });

  it('queue short-circuits at zero slots without prepare', async () => {
    const pending = new CreateItemPendingAttachments();
    pending.seedPending(
      Array.from({ length: ATTACHMENT_IMAGE_BATCH_MAX }, (_, i) => file(`f${i}.pdf`)),
    );
    await pending.queue([file('extra.pdf')]);
    expect(pending.pendingFiles()).toHaveLength(ATTACHMENT_IMAGE_BATCH_MAX);
    expect(pending.pendingHint()).toBe(ATTACHMENT_IMAGE_BATCH_HINT);
  });

  it('removeAt is ignored while busy', () => {
    const pending = new CreateItemPendingAttachments();
    pending.seedPending([file('a.pdf'), file('b.pdf')]);
    pending.setBusy(true);
    pending.removeAt(0);
    expect(pending.pendingFiles()).toHaveLength(2);
  });
});
