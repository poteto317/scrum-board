import { isNotFound } from './api-error';
import type {
  ProjectAIMessage,
  ProjectAIProposal,
  ProjectAIProposalKind,
  RecurringRule,
  RecurringRuleInput,
  RecurringRulePatch,
} from './api';
import type { Item, ItemInput, ItemPatch } from './models';

/** 提案の見出し・判断・文言（純粋な関数）。画面は project-ai-proposal-card.ts */

/** 表示時に対象のアイテムを読んだ結果 */
export type ItemCheck =
  | { kind: 'none' }
  | { kind: 'loading' }
  | { kind: 'loaded'; item: Item }
  | { kind: 'failed'; message: string };

/** 適用の直前の判断 */
export type ProposalPrecheck =
  | { kind: 'apply' }
  | { kind: 'stale'; message: string }
  | { kind: 'blocked'; message: string };

export const proposalCopy = {
  stale: '提案のあとで説明が変わりました。最新の説明との差分を表示しています。この提案は適用できません。',
  notEditable: 'このアイテムを編集する権限がありません。',
  archived: 'アーカイブ済みのため変更できません。',
  notFound: 'アイテムが見つかりません。',
  loadFailed: 'アイテムを確認できませんでした。もう一度お試しください。',
  alreadyHandled: 'この提案は既に処理されています。',
  releaseFailed: '（提案の状態を戻せませんでした。再読み込みしてください。）',
  applied: '適用しました。',
  columnCreated: '列を追加しました。',
  dismissed: '破棄しました。',
  applying: '適用中…',
  recurringActiveMismatch:
    '繰り返しの適用は、選択中のプロジェクトと同じプロジェクトのチャットでのみ行えます。',
  recurringEnabledStale:
    '繰り返しルールの有効状態が提案のあとで変わりました。この提案は適用できません。',
  recurringRuleNotFound: '繰り返しルールが見つかりません。',
  recurringListFailed: '繰り返しルールを確認できませんでした。もう一度お試しください。',
} as const;

export const RECURRING_PROPOSAL_KINDS = [
  'recurring_create',
  'recurring_set_enabled',
  'recurring_delete',
] as const satisfies readonly ProjectAIProposalKind[];

export function isRecurringProposalKind(kind: ProjectAIProposalKind): boolean {
  return (RECURRING_PROPOSAL_KINDS as readonly string[]).includes(kind);
}

function target(p: ProjectAIProposal): string {
  return `#${p.itemNumber ?? ''} ${p.itemTitle ?? ''}`.trim();
}

/** カードの見出し */
export function proposalHeading(p: ProjectAIProposal): string {
  switch (p.kind) {
    case 'status_change':
      return `ステータスの変更: ${target(p)} → ${p.columnName ?? ''}`;
    case 'description_edit':
      return `説明の編集: ${target(p)}`;
    case 'item_create':
      return `アイテムの作成（${p.columnName ?? 'Todo'}）: ${p.title ?? ''}`;
    case 'column_create':
      return `列の追加: ${p.columnName ?? ''}`;
    case 'recurring_create':
      return `繰り返し登録: ${p.recurringName ?? p.title ?? ''}`;
    case 'recurring_set_enabled':
      return `繰り返し${p.targetEnabled === false ? '停止' : '再開'}: ${p.recurringName ?? p.title ?? ''}`;
    case 'recurring_delete':
      return `繰り返し削除: ${p.recurringName ?? p.title ?? ''}`;
  }
}

function action(p: ProjectAIProposal): string {
  switch (p.kind) {
    case 'status_change':
      return `#${p.itemNumber} のステータスの変更`;
    case 'description_edit':
      return `#${p.itemNumber} の説明の編集`;
    case 'item_create':
      return `アイテム「${p.title ?? ''}」の作成`;
    case 'column_create':
      return `列「${p.columnName ?? ''}」の追加`;
    case 'recurring_create':
      return `繰り返しルール「${p.recurringName ?? p.title ?? ''}」の登録`;
    case 'recurring_set_enabled':
      return `繰り返しルール「${p.recurringName ?? p.title ?? ''}」の${p.targetEnabled === false ? '停止' : '再開'}`;
    case 'recurring_delete':
      return `繰り返しルール「${p.recurringName ?? p.title ?? ''}」の削除`;
  }
}

/** 「適用」ボタンの読み上げ（対象を含める） */
export function applyLabel(p: ProjectAIProposal): string {
  return `${action(p)}を適用`;
}

/** 「破棄」ボタンの読み上げ（対象を含める） */
export function dismissLabel(p: ProjectAIProposal): string {
  return `${action(p)}を破棄`;
}

/** 対象のアイテムを読む提案か（作成・繰り返しは対象が無い） */
export function proposalTargetsItem(p: ProjectAIProposal): boolean {
  return (
    (p.kind === 'status_change' || p.kind === 'description_edit') &&
    typeof p.itemNumber === 'number'
  );
}

/** 繰り返し API で適用する提案か */
export function proposalAppliesRecurring(p: ProjectAIProposal): boolean {
  return isRecurringProposalKind(p.kind);
}

/**
 * 応答直後に auto-apply するか（許可リスト。L-1598）。
 * #291 の item_create（Todo 起票）と #376 の status_change。他 kind は #272 どおり手動適用。
 */
export function shouldAutoApplyProposal(kind: ProjectAIProposal['kind']): boolean {
  return kind === 'item_create' || kind === 'status_change';
}

/** 回答そのものの提案のうち即時適用する ID。横断検索の回答は、番号の取り違えがあり得るので列を動かさない */
export function autoApplyTargets(assistant: Pick<ProjectAIMessage, 'proposals'>, crossProject: boolean): number[] {
  return (assistant.proposals ?? [])
    .filter(
      (p) =>
        p.state === 'pending' &&
        shouldAutoApplyProposal(p.kind) &&
        !(crossProject && p.kind === 'status_change'),
    )
    .map((p) => p.id);
}

/** URL チャットの projectId と選択中 active が一致しないときの理由 */
export function recurringActiveBlockReason(
  chatProjectId: number,
  activeProjectId: number | null,
): string | null {
  if (activeProjectId == null || activeProjectId !== chatProjectId) {
    return proposalCopy.recurringActiveMismatch;
  }
  return null;
}

/** set_enabled: 一覧の enabled と提案時の baseEnabled が違えば stale */
export function recurringSetEnabledStale(
  p: ProjectAIProposal,
  rules: readonly RecurringRule[],
): boolean {
  if (p.kind !== 'recurring_set_enabled' || p.recurringRuleId == null || p.baseEnabled === undefined) {
    return false;
  }
  const rule = rules.find((r) => r.id === p.recurringRuleId);
  if (!rule) return true;
  return rule.enabled !== p.baseEnabled;
}

/** 読んだアイテムから、適用できない理由（無ければ null）。canEdit は省略も「できない」 */
export function proposalBlockReason(p: ProjectAIProposal, item: Item): string | null {
  if (!proposalTargetsItem(p)) return null;
  if (item.canEdit !== true) return proposalCopy.notEditable;
  if (item.archivedAt) return proposalCopy.archived;
  return null;
}

/** 説明の比較では、無い説明を空文字として扱う */
function descriptionOf(value: string | null | undefined): string {
  return value ?? '';
}

/** 適用の直前の判断。説明の編集は、提案のときの説明と今の説明が違えば stale */
export function proposalPrecheck(p: ProjectAIProposal, item: Item): ProposalPrecheck {
  const blocked = proposalBlockReason(p, item);
  if (blocked) return { kind: 'blocked', message: blocked };
  if (p.kind === 'description_edit' && descriptionOf(item.description) !== descriptionOf(p.baseDescription)) {
    return { kind: 'stale', message: proposalCopy.stale };
  }
  return { kind: 'apply' };
}

/** アイテムを読めなかったときの文言（404 とそれ以外を分ける） */
export function loadFailureMessage(err: unknown): string {
  return isNotFound(err) ? proposalCopy.notFound : proposalCopy.loadFailed;
}

/** 差分の基準にする説明: 読めた今の説明、まだ読めていなければ提案のときの説明 */
export function diffBase(p: ProjectAIProposal, check: ItemCheck): string {
  return check.kind === 'loaded' ? descriptionOf(check.item.description) : descriptionOf(p.baseDescription);
}

/** 表示時の確認から、適用できない理由（無ければ null）。読み込み中は押せる（押したときに確かめる） */
export function checkBlockReason(p: ProjectAIProposal, check: ItemCheck): string | null {
  switch (check.kind) {
    case 'loaded': {
      const pre = proposalPrecheck(p, check.item);
      return pre.kind === 'apply' ? null : pre.message;
    }
    case 'failed':
      return check.message;
    default:
      return null;
  }
}

/** 作成の結果の文言のうち、番号の後ろ（画面は番号をリンクにする） */
export const createdSuffix = ' を作成しました。';

/** 繰り返し登録の結果（画面は /recurring へのリンクを前置する） */
export const createdRecurringSuffix = ' を登録しました。';

export function createdRecurringUnrecordedMessage(ruleId: number): string {
  return `繰り返しルール #${ruleId} を登録しました（結果の記録に失敗しました）。`;
}

/** 作成はできたが、結果（番号）の記録に失敗したときの文言 */
export function createdUnrecordedMessage(number: number): string {
  return `#${number} を作成しました（結果の記録に失敗しました）。`;
}

/** item_create 成功後のチャット画像添付失敗（L-001: 作成成功と分離） */
export function attachImagesFailureMessage(failed: number, total: number, reason?: string): string {
  if (failed <= 0 || total <= 0) return '';
  const prefix = reason ? `${reason} ` : '';
  if (failed === total) {
    return `${prefix}チャット画像の添付にすべて失敗しました。アイテムは作成済みです。`;
  }
  return `${prefix}チャット画像の添付に ${failed} 件失敗しました。アイテムは作成済みです。`;
}

/** messages の中の同じ ID の提案を置き換えた新しい配列（無ければそのまま） */
export function replaceProposal(messages: ProjectAIMessage[], proposal: ProjectAIProposal): ProjectAIMessage[] {
  let changed = false;
  const out = messages.map((m) => {
    if (m.id !== proposal.messageId || !m.proposals?.some((p) => p.id === proposal.id)) return m;
    changed = true;
    return { ...m, proposals: m.proposals.map((p) => (p.id === proposal.id ? proposal : p)) };
  });
  return changed ? out : messages;
}

/** 適用で呼ぶアイテムの API。更新は、適用の直前に読んだアイテムの id を使う */
export type ProposalItemRequest =
  | { kind: 'update'; itemId: number; patch: ItemPatch }
  | { kind: 'create'; input: ItemInput };

/** 提案から、適用で呼ぶアイテムの API を決める。対象を読む提案で item が無ければ null */
export function proposalItemRequest(p: ProjectAIProposal, item: Item | null, projectId: number): ProposalItemRequest | null {
  switch (p.kind) {
    case 'status_change':
      return item && p.columnId != null ? { kind: 'update', itemId: item.id, patch: { columnId: p.columnId } } : null;
    case 'description_edit':
      return item ? { kind: 'update', itemId: item.id, patch: { description: p.description ?? '' } } : null;
    case 'item_create':
      return p.columnId != null
        ? { kind: 'create', input: { title: p.title ?? '', description: p.description ?? '', columnId: p.columnId, projectId } }
        : null;
    default:
      return null;
  }
}

/** 繰り返し提案から、適用で呼ぶ API を決める */
export type ProposalRecurringRequest =
  | { kind: 'create'; input: RecurringRuleInput }
  | { kind: 'patch'; ruleId: number; patch: RecurringRulePatch }
  | { kind: 'delete'; ruleId: number };

export function proposalRecurringRequest(
  p: ProjectAIProposal,
  projectId: number,
): ProposalRecurringRequest | null {
  switch (p.kind) {
    case 'recurring_create':
      if (p.columnId == null || !p.recurringName || !p.title || !p.cron) return null;
      return {
        kind: 'create',
        input: {
          name: p.recurringName,
          title: p.title,
          description: p.description ?? '',
          cron: p.cron,
          timezone: p.timezone,
          columnId: p.columnId,
          enabled: true,
          projectId,
        },
      };
    case 'recurring_set_enabled':
      if (p.recurringRuleId == null || p.targetEnabled === undefined) return null;
      return { kind: 'patch', ruleId: p.recurringRuleId, patch: { enabled: p.targetEnabled } };
    case 'recurring_delete':
      if (p.recurringRuleId == null) return null;
      return { kind: 'delete', ruleId: p.recurringRuleId };
    default:
      return null;
  }
}

/**
 * item_create の title/description（表示ドラフト・適用ペイロード共通）。
 * 選択なし、または selectedId が一覧に無い → 提案原文（空にしない）。
 * それ以外 → candidate（テンプレ適用結果または現在の draft）。
 */
export function resolveItemCreateFields(
  p: Pick<ProjectAIProposal, 'title' | 'description'>,
  selectedId: number | null,
  listedIds: readonly number[],
  candidate: { title: string; description: string },
): { title: string; description: string } {
  const usable = selectedId != null && listedIds.includes(selectedId);
  if (!usable) {
    return { title: p.title ?? '', description: p.description ?? '' };
  }
  return candidate;
}
