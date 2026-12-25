import type { AiChatFocusItem } from './ai-chat-target';
import type { AIDailyLimit } from './ai-daily-quota';

export const PROJECT_AI_CHAT_EMPTY_MESSAGE = 'このプロジェクトについて質問できます。';
export const PROJECT_AI_CHAT_SENDING_MESSAGE = '調べています…';
export const PROJECT_AI_CONVERSATION_DELETE_CONFIRM = 'この会話を削除しますか？';
export const PROJECT_AI_CONVERSATION_NOT_FOUND = '会話が見つかりません。';
/** 表示中の会話が、別のタブでの削除や上限の刈り込みで消えていたとき */
export const PROJECT_AI_CONVERSATION_GONE_ON_SEND =
  'この会話は見つかりませんでした。新しい会話として送り直せます。';
export const PROJECT_AI_CONVERSATIONS_EMPTY_MESSAGE = '会話はまだありません。';
/** 空の新しい会話を始めるボタン */
export const PROJECT_AI_NEW_CONVERSATION_LABEL = '新しい会話';
/** 編集再送信なのに会話 ID が無いとき（通常は起きない） */
export const PROJECT_AI_EDIT_NEEDS_CONVERSATION = '編集のやり直しには会話が必要です。';
/** 待機中の送信を会話切替などで破棄したとき */
export const PROJECT_AI_QUEUED_SEND_DROPPED_SWITCH =
  '会話が切り替わったため、待機中の送信を取り消しました。';
/** 待機中の送信を破棄したとき（credits / apply / unsettled 等。詳細は blockedMessage 優先） */
export const PROJECT_AI_QUEUED_SEND_DROPPED_BLOCKED = '送信できません。';

/** Todo の作成の前に出す、校正の案内 */
export const PROJECT_AI_TODO_PROOFREAD_HINT =
  'タイトルと説明をAIで校正します。校正できない場合は原文で作成します。';
export const PROJECT_AI_TODO_NO_PROOFREAD_HINT = '校正は使えないため、入力したまま作ります。';

/** 戻した画像が 1 回に付けられる数を超えたとき（断られた理由の後に続ける） */
export function droppedAttachmentsMessage(max: number, dropped: number): string {
  return `添付は${max}件までのため、${dropped}件を外しました。`;
}

/** Todo を作ったとき。校正できなかった理由が上限なら、どの上限かを書く */
export function todoCreatedMessage(
  number: number,
  proofread: { proofreadFailed: boolean; proofreadLimit: AIDailyLimit | null },
  trial = false,
): string {
  const created = `Todo #${number} を作成しました。`;
  if (proofread.proofreadLimit) {
    return `${limitReason(proofread.proofreadLimit, trial)}、原文で${created}`;
  }
  return proofread.proofreadFailed ? `AI校正ができなかったため、原文で${created}` : created;
}

function limitReason(limit: AIDailyLimit, trial: boolean): string {
  if (limit === 'shared') return '会員登録した人とお試しの、今日の合計の上限に達したため';
  return trial ? 'お試しで使えるAIの回数を使い切ったため' : '今日のAIでの校正の上限に達したため';
}

/** 待機キュー件数（N≥1 のとき表示） */
export function queuedSendCountMessage(count: number): string {
  return `待機中 ${count} 件`;
}

/** 履歴はプロジェクト全体なので、別のアイテムについての回答にも反映のボタンが出る */
const OTHER_ITEMS_NOTICE = '回答には、ほかのアイテムの内容が含まれていることがあります。';

function itemLabel(item: Pick<AiChatFocusItem, 'number' | 'title'>): string {
  return `#${item.number} ${item.title}`;
}

export function applyDescriptionConfirm(item: Pick<AiChatFocusItem, 'number' | 'title'>): string {
  return `${itemLabel(item)} の説明をこの内容で置き換えますか？ ${OTHER_ITEMS_NOTICE}`;
}

export function applyCommentConfirm(item: Pick<AiChatFocusItem, 'number' | 'title'>): string {
  return `${itemLabel(item)} にこの内容をコメントとして追加しますか？ ${OTHER_ITEMS_NOTICE}`;
}
