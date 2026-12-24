/** 添付ファイルの規則（種類・サイズ・件数）と、利用者に出す文言。貼り付け・ドロップ・ファイル選択で共有する。 */

import type { ImageUploadOutcome } from './upload-images-in-order';

/** 画像としてインライン表示する種類（サーバーの画像許可集合と同じ）。 */
const ATTACHMENT_IMAGE_TYPES: ReadonlySet<string> = new Set([
  'image/jpeg',
  'image/png',
  'image/gif',
  'image/webp',
]);

/** 動画として添付できる種類（サーバーの動画許可集合と同じ。縮小はしない）。 */
const ATTACHMENT_VIDEO_TYPES: ReadonlySet<string> = new Set([
  'video/mp4',
  'video/webm',
  'video/quicktime',
]);

/** `File.type` が空のときに拡張子から補う動画の MIME（動画だけ。他の種類は補わない）。 */
const VIDEO_MIME_BY_EXTENSION: Readonly<Record<string, string>> = {
  mp4: 'video/mp4',
  webm: 'video/webm',
  mov: 'video/quicktime',
};

/** アップロード許可（画像 + PDF + 動画）。種類ごとの集合から導出する。 */
const ATTACHMENT_FILE_TYPES: ReadonlySet<string> = new Set([
  ...ATTACHMENT_IMAGE_TYPES,
  'application/pdf',
  ...ATTACHMENT_VIDEO_TYPES,
]);

/** ファイル選択の `accept` に渡す並び。 */
export const ATTACHMENT_IMAGE_ACCEPT = [...ATTACHMENT_FILE_TYPES].join(',');
/** 画像・PDF の 1 件あたりの上限（サーバーと同値）。 */
export const ATTACHMENT_IMAGE_MAX_BYTES = 5 * 1024 * 1024;
/** 動画の 1 件あたりの上限（サーバーと同値）。 */
export const ATTACHMENT_VIDEO_MAX_BYTES = 25 * 1024 * 1024;
/** 1 回の貼り付け・ドロップ・選択で追加できる添付の数（累積 pending の上限にも使う）。 */
export const ATTACHMENT_IMAGE_BATCH_MAX = 10;

export const ATTACHMENT_IMAGE_HINT =
  'JPEG / PNG / GIF / WebP / PDF / MP4 / WebM / MOV。大きい画像はアップロード前に縮小します。送れるのは、画像・PDFは5MiB以下、動画は25MiB以下です。';
export const ATTACHMENT_IMAGE_BATCH_HINT = `一度に追加できる添付は${ATTACHMENT_IMAGE_BATCH_MAX}件までです。`;
/** アップロード・削除のどちらかが進んでいる間に、次の添付が来たとき。 */
export const ATTACHMENT_IMAGE_BUSY_HINT = '添付の処理中です。終わってから追加してください。';

export function isImageAttachmentType(contentType: string): boolean {
  return ATTACHMENT_IMAGE_TYPES.has(contentType.trim().toLowerCase());
}

export function isVideoAttachmentType(contentType: string): boolean {
  return ATTACHMENT_VIDEO_TYPES.has(contentType.trim().toLowerCase());
}

/** AI チャットに添付できる種類か（画像と動画。PDF は不可）。 */
export function isAiChatAttachableType(contentType: string): boolean {
  return isImageAttachmentType(contentType) || isVideoAttachmentType(contentType);
}

/** 種類ごとの 1 件あたりの上限バイト数。動画は 25MiB、画像・PDF は 5MiB。 */
export function maxBytesFor(contentType: string): number {
  return isVideoAttachmentType(contentType) ? ATTACHMENT_VIDEO_MAX_BYTES : ATTACHMENT_IMAGE_MAX_BYTES;
}

/** アップロード結果の Content-Type から本文記法の種別を決める。 */
export function attachmentMarkupKind(contentType: string): 'image' | 'video' | 'file' {
  if (isVideoAttachmentType(contentType)) return 'video';
  return isImageAttachmentType(contentType) ? 'image' : 'file';
}

/**
 * `File.type` が空の `.mp4` / `.webm` / `.mov` に、拡張子から動画の MIME を補った `File` を返す。
 * 動画だけが対象で、種類が入っているファイルや他の拡張子はそのまま返す。
 */
export function withVideoMimeFromExtension(file: File): File {
  if (file.type !== '') return file;
  const ext = file.name.match(/\.([^.]+)$/)?.[1]?.toLowerCase();
  const type = ext ? VIDEO_MIME_BY_EXTENSION[ext] : undefined;
  return type ? new File([file], file.name, { type, lastModified: file.lastModified }) : file;
}

/** 添付として許可するファイルか（関数名は互換のため image のまま）。上限は種類別。 */
export function isAllowedImageFile(file: File): boolean {
  return (
    ATTACHMENT_FILE_TYPES.has(file.type) && file.size > 0 && file.size <= maxBytesFor(file.type)
  );
}

export type ImageUploadPlan = {
  /** アップロードする添付（先頭から上限まで）。 */
  accepted: File[];
  /** 種類・サイズが合わずに外した数。 */
  rejected: number;
  /** 上限を超えたために外した数。 */
  overflow: number;
};

export function planImageUpload(
  files: readonly File[],
  max: number = ATTACHMENT_IMAGE_BATCH_MAX,
): ImageUploadPlan {
  const allowed = files.filter(isAllowedImageFile);
  const accepted = allowed.slice(0, Math.max(0, max));
  return {
    accepted,
    rejected: files.length - allowed.length,
    overflow: allowed.length - accepted.length,
  };
}

/** 外したファイルがあるときに出す文言。無ければ空文字。 */
export function imageUploadPlanNotice(plan: ImageUploadPlan): string {
  if (plan.rejected > 0) return ATTACHMENT_IMAGE_HINT;
  if (plan.overflow > 0) return ATTACHMENT_IMAGE_BATCH_HINT;
  return '';
}

/**
 * 失敗したときの文言。サーバーが理由（枚数・容量の上限など）を返していればそれを使い、
 * 途中まで入っていれば、その件数も伝える。
 */
export function imageUploadFailureMessage(added: number, total: number, error?: unknown): string {
  const reason = (error as { error?: { message?: unknown } } | null | undefined)?.error?.message;
  const base =
    typeof reason === 'string' && reason.trim() !== ''
      ? reason.trim().replace(/。$/, '')
      : '添付のアップロードに失敗しました';
  return added > 0 ? `${base}（${total}件中${added}件を追加）。` : `${base}。`;
}

/**
 * アップロードが終わったときに出す文言（無ければ空文字）。
 * 失敗 → 途中で止めた理由（上限など）→ 外したファイルの案内、の順に選ぶ。
 */
export function imageUploadDoneMessage(
  outcome: ImageUploadOutcome,
  plan: ImageUploadPlan,
  stopReason = '',
): string {
  if (outcome.failed) return imageUploadFailureMessage(outcome.added, outcome.total, outcome.error);
  return stopReason || imageUploadPlanNotice(plan);
}
