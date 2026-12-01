import { firstValueFrom, type Observable } from 'rxjs';
import type { ProjectAIProposal } from './api';
import type { Item, ItemPatch } from './models';

/** タブ内 Undo 用。claim 前（status/description）または create 成功後（item_create）に固定する */
export type ProposalUndoSnapshot =
  | {
      kind: 'status_change';
      projectId: number;
      itemId: number;
      columnId: number;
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
    };

/** 単一スロット。次の即時適用で上書き */
export class ProposalUndoSlot {
  private snap: ProposalUndoSnapshot | null = null;

  peek(): ProposalUndoSnapshot | null {
    return this.snap;
  }

  set(next: ProposalUndoSnapshot) {
    this.snap = next;
  }

  clear() {
    this.snap = null;
  }

  take(): ProposalUndoSnapshot | null {
    const cur = this.snap;
    this.snap = null;
    return cur;
  }
}

/** claim 前: status / description の旧値。item_create は null（成功後に set） */
export function snapshotBeforeClaim(
  p: ProjectAIProposal,
  item: Item | null,
  projectId: number,
): ProposalUndoSnapshot | null {
  if (p.kind === 'status_change' && item) {
    return { kind: 'status_change', projectId, itemId: item.id, columnId: item.columnId };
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

/** Undo 実行に必要な最小 API（循環 import 回避） */
export type ProposalUndoApi = {
  deleteItem(id: number): Observable<unknown>;
  updateItem(id: number, patch: ItemPatch): Observable<unknown>;
};

export function executeProposalUndo(api: ProposalUndoApi, snap: ProposalUndoSnapshot): Promise<unknown> {
  if (snap.kind === 'item_create') {
    return firstValueFrom(api.deleteItem(snap.itemId));
  }
  if (snap.kind === 'status_change') {
    return firstValueFrom(api.updateItem(snap.itemId, { columnId: snap.columnId }));
  }
  return firstValueFrom(api.updateItem(snap.itemId, { description: snap.description }));
}
