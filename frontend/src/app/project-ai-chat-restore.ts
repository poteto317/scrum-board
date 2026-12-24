import type { PendingChatImage } from './project-ai-chat-compose-images';

/** 送れなかった 1 件（受け付けたときに入力欄から消えている） */
export type RefusedSend = {
  text: string;
  /** 編集の再送信なら、置き換える対象のメッセージ */
  replaceFrom: number | null;
  images: readonly PendingChatImage[];
};

export type RestoredCompose = {
  draft: string;
  images: PendingChatImage[];
  /** 1 回に付けられる数を超えて、戻せなかった画像 */
  dropped: PendingChatImage[];
  editingFrom: number | null;
};

/** 送れなかった文と画像を、入力欄の中身の前に戻す。sends は送った順 */
export function restoreRefusedSends(
  sends: readonly RefusedSend[],
  current: { draft: string; images: readonly PendingChatImage[] },
  maxImages: number,
): RestoredCompose {
  const images = [...sends.flatMap((send) => send.images), ...current.images];
  const texts = [...sends.map((send) => send.text), current.draft].filter((t) => t.trim() !== '');
  // ほかの文や画像と混ざると、もう元のメッセージの編集ではない
  const onlyEdit = sends.length === 1 && texts.length === 1 && images.length === 0;
  return {
    draft: texts.join('\n'),
    images: images.slice(0, maxImages),
    dropped: images.slice(maxImages),
    editingFrom: onlyEdit ? sends[0].replaceFrom : null,
  };
}
