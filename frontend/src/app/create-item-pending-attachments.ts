import { signal } from '@angular/core';
import type { Observable } from 'rxjs';
import {
  ATTACHMENT_IMAGE_BATCH_HINT,
  ATTACHMENT_IMAGE_BATCH_MAX,
  ATTACHMENT_IMAGE_BUSY_HINT,
  imageUploadFailureMessage,
  imageUploadPlanNotice,
  type ImageUploadPlan,
} from './attachment-image';
import { prepareAttachmentUploads } from './prepare-attachment-uploads';
import { uploadImagesInOrder } from './upload-images-in-order';

export function remainingAttachmentSlots(pendingLength: number): number {
  return Math.max(0, ATTACHMENT_IMAGE_BATCH_MAX - pendingLength);
}

export function appendPreparedPending(
  pending: readonly File[],
  plan: ImageUploadPlan,
): { pending: File[]; hint: string } {
  return {
    pending: [...pending, ...plan.accepted],
    hint: imageUploadPlanNotice(plan),
  };
}

export function removePendingAt(pending: readonly File[], index: number): File[] {
  if (index < 0 || index >= pending.length) return [...pending];
  return pending.filter((_, i) => i !== index);
}

export function clearPending(): File[] {
  return [];
}

/** create 結果と active project から upload 用 projectId を決める（board/backlog 共通）。 */
export function resolveCreateAttachProjectId(
  cardProjectId: number | undefined,
  activeId: number | null | undefined,
): number | undefined {
  if (typeof cardProjectId === 'number' && cardProjectId > 0) return cardProjectId;
  if (typeof activeId === 'number' && activeId > 0) return activeId;
  return undefined;
}

/** Snapshot 済み File[] を順次 upload。pending 状態とは独立（L-1610: 失敗は常に onFailure）。 */
export function uploadCreateItemPendingAttachments(opts: {
  files: readonly File[];
  upload: (file: File) => Observable<unknown>;
  onFailure: (message: string) => void;
}): void {
  if (!opts.files.length) return;
  uploadImagesInOrder({
    files: opts.files,
    upload: opts.upload,
    onUploaded: () => 'continue',
    onDone: (outcome) => {
      if (!outcome.failed) return;
      opts.onFailure(imageUploadFailureMessage(outcome.added, outcome.total, outcome.error));
    },
  });
}

/**
 * 作成モーダル用の pending 添付状態と prepare。
 * board / backlog が同じ流れを共有する（画面は UI 配線のみ）。
 */
export class CreateItemPendingAttachments {
  private readonly _pendingFiles = signal<File[]>([]);
  private readonly _pendingHint = signal('');
  private readonly _pendingBusy = signal(false);
  readonly pendingFiles = this._pendingFiles.asReadonly();
  readonly pendingHint = this._pendingHint.asReadonly();
  readonly pendingBusy = this._pendingBusy.asReadonly();
  private prepareGeneration = 0;

  clear() {
    this.prepareGeneration += 1;
    this._pendingFiles.set(clearPending());
    this._pendingHint.set('');
    this._pendingBusy.set(false);
  }

  removeAt(index: number, saving = false) {
    if (saving || this._pendingBusy()) return;
    this._pendingFiles.set(removePendingAt(this._pendingFiles(), index));
    this._pendingHint.set('');
  }

  /** create 成功直前に snapshot し、続けて pending だけ消す（alert 世代は進めない）。 */
  takeSnapshotAndClear(): File[] {
    const files = this._pendingFiles().slice();
    this.prepareGeneration += 1;
    this._pendingFiles.set(clearPending());
    this._pendingHint.set('');
    this._pendingBusy.set(false);
    return files;
  }

  async queue(files: readonly File[], saving = false): Promise<void> {
    if (saving || this._pendingBusy()) {
      this._pendingHint.set(ATTACHMENT_IMAGE_BUSY_HINT);
      return;
    }
    const slots = remainingAttachmentSlots(this._pendingFiles().length);
    if (slots === 0) {
      this._pendingHint.set(ATTACHMENT_IMAGE_BATCH_HINT);
      return;
    }
    const generation = this.prepareGeneration;
    this._pendingBusy.set(true);
    this._pendingHint.set('');
    try {
      const plan = await prepareAttachmentUploads(files, { max: slots });
      if (generation !== this.prepareGeneration) return;
      const next = appendPreparedPending(this._pendingFiles(), plan);
      this._pendingFiles.set(next.pending);
      this._pendingHint.set(next.hint);
    } finally {
      if (generation === this.prepareGeneration) {
        this._pendingBusy.set(false);
      }
    }
  }

  /** busy 中の作成を拒否するなら true（ヒントもセット）。 */
  blockSubmitIfBusy(): boolean {
    if (!this._pendingBusy()) return false;
    this._pendingHint.set(ATTACHMENT_IMAGE_BUSY_HINT);
    return true;
  }

  /** テスト用: prepare を通さず pending を置く。 */
  seedPending(files: readonly File[]) {
    this._pendingFiles.set([...files]);
    this._pendingHint.set('');
  }

  /** テスト用: busy を直接立てる。 */
  setBusy(busy: boolean) {
    this._pendingBusy.set(busy);
  }

  /** テスト用: hint を直接置く。 */
  setHint(hint: string) {
    this._pendingHint.set(hint);
  }
}
