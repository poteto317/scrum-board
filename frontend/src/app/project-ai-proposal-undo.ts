import { firstValueFrom, type Observable } from 'rxjs';
import type { ProjectAIProposal, RecurringRulePatch } from './api';
import { errorMessage, serverErrorMessage } from './api-error';
import type { Item, ItemPatch } from './models';

/** タブ内 Undo 用。claim 前（status/description）または create 成功後（item_create）に固定する */
export type ProposalUndoSnapshot =
  | {
      kind: 'status_change';
      projectId: number;
      itemId: number;
      itemNumber: number;
      columnId: number;
      /** 適用で移した先。取り消す前に、まだそこにあるかを確かめる */
      appliedColumnId: number;
    }
  | {
      kind: 'description_edit';
      projectId: number;
      itemId: number;
      description: string;
    }
  | {
      kind: 'item_create';
      projectId: number;
      itemId: number;
    }
  | {
      kind: 'recurring_create';
      ruleId: number;
    }
  | {
      kind: 'recurring_set_enabled';
      ruleId: number;
      enabled: boolean;
    };

/** 1 回の回答の即時適用でできた取り消し対象。次の回の適用があれば置き換わる */
export class ProposalUndoSlot {
  private snaps: ProposalUndoSnapshot[] = [];
  private fresh = true;
  private generation = 0;

  /** 次の set から新しい回にする（それまでは今の対象を残す） */
  nextBatch() {
    this.fresh = true;
  }

  /** clear のたびに変わる。前の世代の適用や取り消しの結果は、記録しない */
  epoch(): number {
    return this.generation;
  }

  peek(): ProposalUndoSnapshot | null {
    return this.snaps.at(-1) ?? null;
  }

  set(next: ProposalUndoSnapshot) {
    this.snaps = this.fresh ? [next] : [...this.snaps, next];
    this.fresh = false;
  }

  clear() {
    this.snaps = [];
    this.fresh = true;
    this.generation++;
  }

  /** 適用した順の全件を取り出す */
  takeAll(): ProposalUndoSnapshot[] {
    const taken = this.snaps;
    this.snaps = [];
    this.fresh = true;
    return taken;
  }

  /** 戻せなかった分を返す。その間に新しい記録や clear があれば、捨てる */
  restore(snaps: ProposalUndoSnapshot[], epoch: number) {
    if (epoch === this.generation && this.snaps.length === 0) this.snaps = snaps;
  }
}

/** claim 前: status / description の旧値。item_create は null（成功後に set） */
export function snapshotBeforeClaim(
  p: ProjectAIProposal,
  item: Item | null,
  projectId: number,
): ProposalUndoSnapshot | null {
  if (p.kind === 'status_change' && item) {
    return {
      kind: 'status_change',
      projectId,
      itemId: item.id,
      itemNumber: item.number,
      columnId: item.columnId,
      appliedColumnId: p.columnId!,
    };
  }
  if (p.kind === 'description_edit' && item) {
    return {
      kind: 'description_edit',
      projectId,
      itemId: item.id,
      description: item.description ?? '',
    };
  }
  return null;
}

export function snapshotAfterCreate(projectId: number, created: Item): ProposalUndoSnapshot {
  return { kind: 'item_create', projectId, itemId: created.id };
}

export function snapshotAfterRecurringCreate(ruleId: number): ProposalUndoSnapshot {
  return { kind: 'recurring_create', ruleId };
}

export function snapshotBeforeRecurringSetEnabled(
  p: ProjectAIProposal,
): ProposalUndoSnapshot | null {
  if (p.kind !== 'recurring_set_enabled' || p.recurringRuleId == null || p.baseEnabled === undefined) {
    return null;
  }
  return { kind: 'recurring_set_enabled', ruleId: p.recurringRuleId, enabled: p.baseEnabled };
}

/** Undo 実行に必要な最小 API（循環 import 回避） */
export type ProposalUndoApi = {
  item(id: number): Observable<Item>;
  deleteItem(id: number): Observable<unknown>;
  updateItem(id: number, patch: ItemPatch): Observable<unknown>;
  deleteRecurringRule(id: number): Observable<unknown>;
  patchRecurringRule(id: number, patch: RecurringRulePatch): Observable<unknown>;
};

export function executeProposalUndo(api: ProposalUndoApi, snap: ProposalUndoSnapshot): Promise<unknown> {
  if (snap.kind === 'item_create') {
    return firstValueFrom(api.deleteItem(snap.itemId));
  }
  if (snap.kind === 'recurring_create') {
    return firstValueFrom(api.deleteRecurringRule(snap.ruleId));
  }
  if (snap.kind === 'recurring_set_enabled') {
    return firstValueFrom(api.patchRecurringRule(snap.ruleId, { enabled: snap.enabled }));
  }
  if (snap.kind === 'status_change') {
    return undoStatusChange(api, snap);
  }
  return firstValueFrom(api.updateItem(snap.itemId, { description: snap.description }));
}

/** 取り消さないと決めたもの。message は画面に出す理由 */
export class ProposalUndoSkipped extends Error {}

/** 後から別の場所で移した列は、上書きしない */
async function undoStatusChange(
  api: ProposalUndoApi,
  snap: Extract<ProposalUndoSnapshot, { kind: 'status_change' }>,
): Promise<unknown> {
  const current = await firstValueFrom(api.item(snap.itemId));
  if (current.columnId !== snap.appliedColumnId) {
    throw new ProposalUndoSkipped(`#${snap.itemNumber} は後から別の列へ移されたため戻しませんでした。`);
  }
  return firstValueFrom(api.updateItem(snap.itemId, { columnId: snap.columnId }));
}

/** この失敗を飛ばすときの理由。もう一度試せる失敗は null */
export function undoSkipReason(error: unknown, snap: ProposalUndoSnapshot): string | null {
  if (error instanceof ProposalUndoSkipped) return error.message;
  const status = (error as { status?: unknown } | null)?.status;
  const target = snap.kind === 'status_change' ? `#${snap.itemNumber} ` : '対象';
  if (status === 404) return `${target}は見つからないため戻せませんでした。`;
  if (status === 403) return `${target}は権限が無いため戻せませんでした。`;
  // アーカイブ済み（409）や、戻し先の列がこのプロジェクトで使えない（400）も、繰り返しても戻せない
  if (status === 400 || status === 409) {
    const message = serverErrorMessage(error);
    return message ? `${target}は戻せませんでした（${message}）。` : `${target}は戻せませんでした。`;
  }
  return null;
}

/** 適用した順の逆に戻す。戻せないものは理由を残して飛ばし、一時的な失敗は残りを remaining に残す */
export async function executeProposalUndoAll(
  api: ProposalUndoApi,
  snaps: readonly ProposalUndoSnapshot[],
): Promise<{ remaining: ProposalUndoSnapshot[]; reasons: string[]; undone: boolean }> {
  const remaining = [...snaps];
  const reasons: string[] = [];
  let undone = false;
  while (remaining.length > 0) {
    const snap = remaining[remaining.length - 1];
    try {
      await executeProposalUndo(api, snap);
      undone = true;
    } catch (err) {
      const reason = undoSkipReason(err, snap);
      if (!reason) {
        reasons.push(errorMessage(err) || 'Undo できませんでした');
        break;
      }
      reasons.push(reason);
    }
    remaining.pop();
  }
  return { remaining, reasons, undone };
}
