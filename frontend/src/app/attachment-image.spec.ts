import { describe, expect, it } from 'vitest';
import {
  ATTACHMENT_IMAGE_ACCEPT,
  ATTACHMENT_IMAGE_BATCH_HINT,
  ATTACHMENT_IMAGE_BUSY_HINT,
  ATTACHMENT_IMAGE_HINT,
  ATTACHMENT_IMAGE_MAX_BYTES,
  ATTACHMENT_VIDEO_MAX_BYTES,
  attachmentMarkupKind,
  imageUploadDoneMessage,
  imageUploadFailureMessage,
  imageUploadPlanNotice,
  isAllowedImageFile,
  isVideoAttachmentType,
  maxBytesFor,
  planImageUpload,
  withVideoMimeFromExtension,
} from './attachment-image';

function file(name: string, type: string, size = 3): File {
  const f = new File([new Uint8Array([1, 2, 3])], name, { type });
  Object.defineProperty(f, 'size', { value: size });
  return f;
}

describe('isAllowedImageFile', () => {
  it('accepts the four image types and PDF up to 5 MiB', () => {
    for (const type of ['image/jpeg', 'image/png', 'image/gif', 'image/webp', 'application/pdf']) {
      expect(isAllowedImageFile(file('a', type))).toBe(true);
    }
    expect(isAllowedImageFile(file('a.png', 'image/png', ATTACHMENT_IMAGE_MAX_BYTES))).toBe(true);
  });

  it('rejects other types, empty files, and files over the limit', () => {
    expect(isAllowedImageFile(file('a.html', 'text/html'))).toBe(false);
    expect(isAllowedImageFile(file('a.svg', 'image/svg+xml'))).toBe(false);
    expect(isAllowedImageFile(file('a.png', 'image/png', 0))).toBe(false);
    expect(isAllowedImageFile(file('a.png', 'image/png', ATTACHMENT_IMAGE_MAX_BYTES + 1))).toBe(
      false,
    );
  });
});

describe('ATTACHMENT_IMAGE_ACCEPT', () => {
  it('lists the allowed types for the file picker', () => {
    expect(ATTACHMENT_IMAGE_ACCEPT).toContain('application/pdf');
    expect(ATTACHMENT_IMAGE_ACCEPT).toContain('image/png');
  });
});

describe('hints', () => {
  it('mentions PDF and busy attachments', () => {
    expect(ATTACHMENT_IMAGE_HINT).toContain('PDF');
    expect(ATTACHMENT_IMAGE_HINT).toContain('5MiB');
    expect(ATTACHMENT_IMAGE_BUSY_HINT).toContain('添付');
  });
});

describe('planImageUpload', () => {
  it('keeps allowed files in order and counts the rest', () => {
    const a = file('a.png', 'image/png');
    const b = file('b.html', 'text/html');
    const c = file('c.pdf', 'application/pdf');
    const plan = planImageUpload([a, b, c]);
    expect(plan.accepted).toEqual([a, c]);
    expect(plan.rejected).toBe(1);
    expect(plan.overflow).toBe(0);
    expect(imageUploadPlanNotice(plan)).toBe(ATTACHMENT_IMAGE_HINT);
  });

  it('cuts the batch at the limit', () => {
    const files = Array.from({ length: 12 }, (_, i) => file(`${i}.png`, 'image/png'));
    const plan = planImageUpload(files);
    expect(plan.accepted).toEqual(files.slice(0, 10));
    expect(plan.overflow).toBe(2);
    expect(imageUploadPlanNotice(plan)).toBe(ATTACHMENT_IMAGE_BATCH_HINT);
  });

  it('has no notice when every file is accepted', () => {
    expect(imageUploadPlanNotice(planImageUpload([file('a.png', 'image/png')]))).toBe('');
  });
});

describe('imageUploadFailureMessage', () => {
  it('mentions the count only when some files were added', () => {
    expect(imageUploadFailureMessage(0, 3)).toBe('添付のアップロードに失敗しました。');
    expect(imageUploadFailureMessage(2, 3)).toContain('3件中2件');
  });

  it('uses the reason from the server when there is one', () => {
    const error = { error: { message: '添付はアイテムあたり20枚までです。' } };
    expect(imageUploadFailureMessage(0, 3, error)).toBe('添付はアイテムあたり20枚までです。');
    expect(imageUploadFailureMessage(2, 3, error)).toBe(
      '添付はアイテムあたり20枚までです（3件中2件を追加）。',
    );
    expect(imageUploadFailureMessage(0, 1, { error: { message: ' ' } })).toBe(
      '添付のアップロードに失敗しました。',
    );
    expect(imageUploadFailureMessage(0, 1, new Error('x'))).toBe('添付のアップロードに失敗しました。');
  });
});

describe('imageUploadDoneMessage', () => {
  const clean = planImageUpload([file('a.png', 'image/png')]);
  const mixed = planImageUpload([file('a.png', 'image/png'), file('a.html', 'text/html')]);

  it('prefers the failure, then the stop reason, then the notice about skipped files', () => {
    expect(imageUploadDoneMessage({ added: 0, total: 1, failed: true }, mixed, 'limit')).toBe(
      '添付のアップロードに失敗しました。',
    );
    expect(imageUploadDoneMessage({ added: 0, total: 1, failed: false }, mixed, 'limit')).toBe(
      'limit',
    );
    expect(imageUploadDoneMessage({ added: 1, total: 1, failed: false }, mixed)).toBe(
      ATTACHMENT_IMAGE_HINT,
    );
    expect(imageUploadDoneMessage({ added: 1, total: 1, failed: false }, clean)).toBe('');
  });
});

describe('video attachments', () => {
  const MIB = 1024 * 1024;

  it('accepts mp4/webm/mov up to 25 MiB, and larger-than-5MiB videos pass while images do not', () => {
    for (const type of ['video/mp4', 'video/webm', 'video/quicktime']) {
      expect(isAllowedImageFile(file('a', type, 6 * MIB))).toBe(true);
      expect(isAllowedImageFile(file('a', type, 25 * MIB))).toBe(true);
      expect(isAllowedImageFile(file('a', type, 25 * MIB + 1))).toBe(false);
    }
    expect(isAllowedImageFile(file('a.png', 'image/png', 6 * MIB))).toBe(false);
    expect(isAllowedImageFile(file('a.pdf', 'application/pdf', 6 * MIB))).toBe(false);
    expect(isAllowedImageFile(file('a.mp4', 'video/mp4', 0))).toBe(false);
    expect(isAllowedImageFile(file('a.avi', 'video/x-msvideo'))).toBe(false);
  });

  it('has per-kind limits', () => {
    expect(ATTACHMENT_VIDEO_MAX_BYTES).toBe(25 * MIB);
    expect(maxBytesFor('video/mp4')).toBe(25 * MIB);
    expect(maxBytesFor('video/quicktime')).toBe(25 * MIB);
    expect(maxBytesFor('image/png')).toBe(ATTACHMENT_IMAGE_MAX_BYTES);
    expect(maxBytesFor('application/pdf')).toBe(ATTACHMENT_IMAGE_MAX_BYTES);
  });

  it('classifies video types and markup kind', () => {
    expect(isVideoAttachmentType('video/webm')).toBe(true);
    expect(isVideoAttachmentType(' Video/MP4 ')).toBe(true);
    expect(isVideoAttachmentType('image/png')).toBe(false);
    expect(attachmentMarkupKind('video/mp4')).toBe('video');
    expect(attachmentMarkupKind('image/png')).toBe('image');
    expect(attachmentMarkupKind('application/pdf')).toBe('file');
  });

  it('lists videos in accept and mentions both limits in the hint', () => {
    expect(ATTACHMENT_IMAGE_ACCEPT).toContain('video/mp4');
    expect(ATTACHMENT_IMAGE_ACCEPT).toContain('video/webm');
    expect(ATTACHMENT_IMAGE_ACCEPT).toContain('video/quicktime');
    expect(ATTACHMENT_IMAGE_HINT).toContain('画像・PDFは5MiB以下、動画は25MiB以下');
  });
});

describe('withVideoMimeFromExtension', () => {
  it('fills the MIME for an empty-type video by extension', () => {
    const cases: [string, string][] = [
      ['a.mp4', 'video/mp4'],
      ['a.WEBM', 'video/webm'],
      ['a.mov', 'video/quicktime'],
    ];
    for (const [name, type] of cases) {
      const src = new File([new Uint8Array([1, 2])], name, { type: '' });
      const out = withVideoMimeFromExtension(src);
      expect(out.type).toBe(type);
      expect(out.name).toBe(name);
      expect(out.size).toBe(2);
    }
  });

  it('leaves other files untouched', () => {
    const typed = new File([new Uint8Array(1)], 'a.mp4', { type: 'video/mp4' });
    expect(withVideoMimeFromExtension(typed)).toBe(typed);
    const png = new File([new Uint8Array(1)], 'a.png', { type: '' });
    expect(withVideoMimeFromExtension(png)).toBe(png);
    const wrong = new File([new Uint8Array(1)], 'a.mp4', { type: 'text/plain' });
    expect(withVideoMimeFromExtension(wrong)).toBe(wrong);
  });
});
