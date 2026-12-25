import { describe, expect, it } from 'vitest';
import {
  applyCommentConfirm,
  applyDescriptionConfirm,
  todoCreatedMessage,
} from './project-ai-chat-copy';

describe('project-ai-chat-copy', () => {
  const item = { number: 12, title: 'ログインの修正' };

  it('names the target item and warns in the description confirm', () => {
    expect(applyDescriptionConfirm(item)).toBe(
      '#12 ログインの修正 の説明をこの内容で置き換えますか？ 回答には、ほかのアイテムの内容が含まれていることがあります。',
    );
  });

  it('tells why a new Todo was not proofread', () => {
    const limited = { proofreadFailed: true, proofreadLimit: 'own' as const };
    expect(todoCreatedMessage(3, limited)).toBe(
      '今日のAIでの校正の上限に達したため、原文でTodo #3 を作成しました。',
    );
    expect(todoCreatedMessage(3, limited, true)).toBe(
      'お試しで使えるAIの回数を使い切ったため、原文でTodo #3 を作成しました。',
    );
    for (const trial of [false, true]) {
      expect(
        todoCreatedMessage(3, { proofreadFailed: true, proofreadLimit: 'shared' }, trial),
      ).toBe('会員登録した人とお試しの、今日の合計の上限に達したため、原文でTodo #3 を作成しました。');
    }
    expect(todoCreatedMessage(3, { proofreadFailed: false, proofreadLimit: null }, true)).toBe(
      'Todo #3 を作成しました。',
    );
  });

  it('names the target item and warns in the comment confirm', () => {
    expect(applyCommentConfirm(item)).toBe(
      '#12 ログインの修正 にこの内容をコメントとして追加しますか？ 回答には、ほかのアイテムの内容が含まれていることがあります。',
    );
  });
});
