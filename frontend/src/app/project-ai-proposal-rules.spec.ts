import { describe, expect, it } from 'vitest';
import type { ProjectAIMessage, ProjectAIProposal } from './api';
import type { Item } from './models';
import {
  applyLabel,
  attachImagesFailureMessage,
  checkBlockReason,
  createdSuffix,
  createdUnrecordedMessage,
  diffBase,
  dismissLabel,
  loadFailureMessage,
  proposalBlockReason,
  resolveItemCreateFields,
  proposalCopy,
  proposalHeading,
  proposalItemRequest,
  proposalPrecheck,
  replaceProposal,
  shouldAutoApplyProposal,
  proposalTargetsItem,
  autoApplyTargets,
} from './project-ai-proposal-rules';

const base = { id: 1, messageId: 2, state: 'pending', createdAt: '', updatedAt: '' } as const;
const status: ProjectAIProposal = { ...base, kind: 'status_change', itemNumber: 7, itemTitle: 'ログイン', columnId: 2, columnName: 'Doing' };
const edit: ProjectAIProposal = { ...base, kind: 'description_edit', itemNumber: 7, itemTitle: 'ログイン', description: '新', baseDescription: '' };
const create: ProjectAIProposal = { ...base, kind: 'item_create', title: '作る', columnId: 1, columnName: 'Todo', description: '' };
const item = (over: Partial<Item> = {}) => ({ id: 70, number: 7, description: '', canEdit: true, ...over }) as Item;

describe('attachImagesFailureMessage', () => {
  it('keeps the old wording without a reason', () => {
    expect(attachImagesFailureMessage(2, 2)).toBe('チャット画像の添付にすべて失敗しました。アイテムは作成済みです。');
    expect(attachImagesFailureMessage(1, 3)).toBe('チャット画像の添付に 1 件失敗しました。アイテムは作成済みです。');
    expect(attachImagesFailureMessage(0, 3)).toBe('');
  });

  it('puts the server reason in front when there is one', () => {
    expect(attachImagesFailureMessage(2, 2, '添付ストレージが設定されていません。')).toBe(
      '添付ストレージが設定されていません。 チャット画像の添付にすべて失敗しました。アイテムは作成済みです。',
    );
  });
});

describe('project-ai-proposal-rules', () => {
  it('names the target in headings and button labels', () => {
    expect(proposalHeading(status)).toBe('ステータスの変更: #7 ログイン → Doing');
    expect(proposalHeading(edit)).toBe('説明の編集: #7 ログイン');
    expect(proposalHeading(create)).toBe('アイテムの作成（Todo）: 作る');
    expect(applyLabel(edit)).toBe('#7 の説明の編集を適用');
    expect(dismissLabel(status)).toBe('#7 のステータスの変更を破棄');
    expect(applyLabel(create)).toBe('アイテム「作る」の作成を適用');
  });

  it('blocks items the user cannot edit, also when canEdit is left out', () => {
    expect(proposalBlockReason(status, item({ canEdit: false }))).toBe(proposalCopy.notEditable);
    expect(proposalBlockReason(status, item({ canEdit: undefined }))).toBe(proposalCopy.notEditable);
    expect(proposalBlockReason(status, item({ archivedAt: '2026-11-01T00:00:00Z' }))).toBe(proposalCopy.archived);
    expect(proposalBlockReason(status, item())).toBeNull();
    expect(proposalBlockReason(create, item({ canEdit: false }))).toBeNull();
  });

  it('calls a description edit stale when the description changed after the proposal', () => {
    expect(proposalPrecheck(edit, item({ description: '' }))).toEqual({ kind: 'apply' });
    expect(proposalPrecheck(edit, item({ description: null as unknown as string }))).toEqual({ kind: 'apply' });
    expect(proposalPrecheck(edit, item({ description: '別の人が書いた' }))).toEqual({ kind: 'stale', message: proposalCopy.stale });
    expect(proposalPrecheck(status, item({ description: '何でも' }))).toEqual({ kind: 'apply' });
  });

  it('separates not found from other load failures', () => {
    expect(loadFailureMessage({ status: 404 })).toBe(proposalCopy.notFound);
    expect(loadFailureMessage({ status: 500 })).toBe(proposalCopy.loadFailed);
  });

  it('uses the loaded description as the diff base, the proposal base before that', () => {
    const p = { ...edit, baseDescription: '提案のとき' };
    expect(diffBase(p, { kind: 'loading' })).toBe('提案のとき');
    expect(diffBase(p, { kind: 'loaded', item: item({ description: '今' }) })).toBe('今');
  });

  it('blocks on a failed load but not while loading', () => {
    expect(checkBlockReason(status, { kind: 'loading' })).toBeNull();
    expect(checkBlockReason(status, { kind: 'failed', message: 'x' })).toBe('x');
    expect(checkBlockReason(edit, { kind: 'loaded', item: item({ description: '変わった' }) })).toBe(proposalCopy.stale);
  });

  it('words the created result', () => {
    expect(`#12${createdSuffix}`).toBe('#12 を作成しました。');
    expect(createdUnrecordedMessage(12)).toBe('#12 を作成しました（結果の記録に失敗しました）。');
  });

  it('replaces the proposal of the same id only', () => {
    const msgs = [{ id: 2, proposals: [status, { ...create, id: 3 }] }, { id: 4 }] as ProjectAIMessage[];
    const out = replaceProposal(msgs, { ...status, state: 'applied' });
    expect(out[0].proposals!.map((p) => p.state)).toEqual(['applied', 'pending']);
    expect(out[1]).toBe(msgs[1]);
    expect(replaceProposal(msgs, { ...status, id: 99 })).toBe(msgs);
  });

  it('decides the item request from the proposal and the item read just before', () => {
    expect(proposalItemRequest(status, item({ id: 71 }), 1)).toEqual({ kind: 'update', itemId: 71, patch: { columnId: 2 } });
    expect(proposalItemRequest(edit, item({ id: 72 }), 1)).toEqual({ kind: 'update', itemId: 72, patch: { description: '新' } });
    expect(proposalItemRequest(create, null, 3)).toEqual({
      kind: 'create', input: { title: '作る', description: '', columnId: 1, projectId: 3 },
    });
    expect(proposalItemRequest(status, null, 1)).toBeNull();
    expect(proposalItemRequest({ ...create, columnId: undefined }, null, 1)).toBeNull();
  });

  it('resolves item_create fields from template selection and list membership', () => {
    const p = { title: '作る', description: '本文' };
    const applied = { title: '雛形題', description: '雛形本文' };
    expect(resolveItemCreateFields(p, null, [5], applied)).toEqual(p);
    expect(resolveItemCreateFields(p, 5, [5], applied)).toEqual(applied);
    expect(resolveItemCreateFields(p, 5, [], applied)).toEqual(p);
    expect(resolveItemCreateFields(p, null, [], { title: '', description: '' })).toEqual(p);
  });

  it('auto-applies item_create and status_change; other kinds stay manual (#291 / #376)', () => {
    expect(shouldAutoApplyProposal('item_create')).toBe(true);
    expect(shouldAutoApplyProposal('status_change')).toBe(true);
    expect(shouldAutoApplyProposal('description_edit')).toBe(false);
    expect(shouldAutoApplyProposal('recurring_create')).toBe(false);
    expect(shouldAutoApplyProposal('recurring_set_enabled')).toBe(false);
    expect(shouldAutoApplyProposal('recurring_delete')).toBe(false);
  });
});

describe('conflictBody', () => {
  it('gives the body of a 409 only', async () => {
    const { conflictBody } = await import('./api-error');
    expect(conflictBody<{ proposal: number }>({ status: 409, error: { proposal: 1 } })).toEqual({ proposal: 1 });
    expect(conflictBody({ status: 500, error: { proposal: 1 } })).toBeNull();
    expect(conflictBody(null)).toBeNull();
  });
});

describe('列の追加の提案', () => {
  const column = { id: 1, messageId: 2, kind: 'column_create', state: 'pending', columnName: '保留', createdAt: '', updatedAt: '' } as const;

  it('見出しと読み上げに列の名前を含める', () => {
    expect(proposalHeading(column)).toBe('列の追加: 保留');
    expect(applyLabel(column)).toBe('列「保留」の追加を適用');
    expect(dismissLabel(column)).toBe('列「保留」の追加を破棄');
  });

  it('アイテムを対象にせず、自動では適用しない', () => {
    expect(proposalTargetsItem(column)).toBe(false);
    expect(shouldAutoApplyProposal('column_create')).toBe(false);
  });
});

describe('autoApplyTargets', () => {
  const proposal = (id: number, kind: ProjectAIProposal['kind'], state: ProjectAIProposal['state'] = 'pending') =>
    ({ ...base, id, kind, state });
  const assistant = {
    proposals: [proposal(1, 'item_create'), proposal(2, 'status_change'), proposal(3, 'description_edit'), proposal(4, 'status_change', 'applied')],
  };

  it('picks the pending auto-apply proposals of the answer', () => {
    expect(autoApplyTargets(assistant, false)).toEqual([1, 2]);
    expect(autoApplyTargets({}, false)).toEqual([]);
  });

  it('leaves status_change manual after a cross-project search', () => {
    expect(autoApplyTargets(assistant, true)).toEqual([1]);
  });
});
