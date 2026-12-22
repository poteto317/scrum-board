import { describe, expect, it, vi } from 'vitest';
import type { ProjectAIProposal } from './api';
import type { Item } from './models';
import { of, throwError } from 'rxjs';
import {
  executeProposalUndo,
  ProposalUndoSlot,
  snapshotAfterCreate,
  snapshotBeforeClaim,
  undoSkipReason,
} from './project-ai-proposal-undo';

const item = {
  id: 10,
  number: 3,
  columnId: 2,
  description: '旧本文',
} as Item;

const statusProposal = {
  id: 1,
  kind: 'status_change',
  columnId: 9,
} as ProjectAIProposal;

const descProposal = {
  id: 2,
  kind: 'description_edit',
  description: '新本文',
} as ProjectAIProposal;

const createProposal = {
  id: 3,
  kind: 'item_create',
  title: '新規',
  columnId: 1,
} as ProjectAIProposal;

describe('ProposalUndoSlot', () => {
  const created = (id: number) => snapshotAfterCreate(1, { id, number: id } as Item);

  it('keeps every snapshot of one batch and replaces them with the next batch', () => {
    const slot = new ProposalUndoSlot();
    slot.set(created(1));
    slot.set(created(2));
    slot.nextBatch();
    expect(slot.peek()).toEqual(created(2));
    slot.set(created(3));
    slot.set(created(4));
    expect(slot.takeAll()).toEqual([created(3), created(4)]);
    expect(slot.peek()).toBeNull();
  });

  it('restores what was not undone, unless newer ones or a clear came in between', () => {
    const slot = new ProposalUndoSlot();
    slot.set(created(1));
    let epoch = slot.epoch();
    let taken = slot.takeAll();
    slot.restore(taken, epoch);
    expect(slot.peek()).toEqual(created(1));

    taken = slot.takeAll();
    slot.set(created(2));
    slot.restore(taken, epoch);
    expect(slot.takeAll()).toEqual([created(2)]);

    epoch = slot.epoch();
    slot.clear();
    slot.restore(taken, epoch);
    expect(slot.peek()).toBeNull();
  });
});

describe('snapshotBeforeClaim', () => {
  it('captures columnId and description before claim', () => {
    expect(snapshotBeforeClaim(statusProposal, item, 1)).toEqual({
      kind: 'status_change',
      projectId: 1,
      itemId: 10,
      itemNumber: 3,
      columnId: 2,
      appliedColumnId: 9,
    });
    expect(snapshotBeforeClaim(descProposal, item, 1)).toEqual({
      kind: 'description_edit',
      projectId: 1,
      itemId: 10,
      description: '旧本文',
    });
  });

  it('returns null for item_create until after create', () => {
    expect(snapshotBeforeClaim(createProposal, null, 1)).toBeNull();
  });
});

describe('snapshotAfterCreate', () => {
  it('uses create response id', () => {
    expect(snapshotAfterCreate(1, { id: 44, number: 12 } as Item)).toEqual({
      kind: 'item_create',
      projectId: 1,
      itemId: 44,
    });
  });
});

describe('executeProposalUndo', () => {
  it('deletes created items and patches status/description', async () => {
    const deleteItem = vi.fn(() => of(undefined));
    const updateItem = vi.fn(() => of({}));
    const deleteRecurringRule = vi.fn(() => of(undefined));
    const patchRecurringRule = vi.fn(() => of({}));
    const api = {
      item: () => of({ id: 9, columnId: 4 } as Item),
      deleteItem,
      updateItem,
      deleteRecurringRule,
      patchRecurringRule,
    };
    await executeProposalUndo(api, { kind: 'item_create', projectId: 1, itemId: 9 });
    expect(deleteItem).toHaveBeenCalledWith(9);
    await executeProposalUndo(api, {
      kind: 'status_change',
      projectId: 1,
      itemId: 2,
      columnId: 3,
      itemNumber: 3,
      appliedColumnId: 4,
    });
    expect(updateItem).toHaveBeenCalledWith(2, { columnId: 3 });
    await executeProposalUndo(api, {
      kind: 'description_edit',
      projectId: 1,
      itemId: 2,
      description: '旧',
    });
    expect(updateItem).toHaveBeenCalledWith(2, { description: '旧' });
    await executeProposalUndo(api, { kind: 'recurring_create', ruleId: 5 });
    expect(deleteRecurringRule).toHaveBeenCalledWith(5);
    await executeProposalUndo(api, { kind: 'recurring_set_enabled', ruleId: 5, enabled: true });
    expect(patchRecurringRule).toHaveBeenCalledWith(5, { enabled: true });
  });

  it('propagates API errors', async () => {
    await expect(
      executeProposalUndo(
        {
          item: () => of({} as Item),
          deleteItem: () => throwError(() => new Error('nope')),
          updateItem: () => of({}),
          deleteRecurringRule: () => of(undefined),
          patchRecurringRule: () => of({}),
        },
        { kind: 'item_create', projectId: 1, itemId: 1 },
      ),
    ).rejects.toBeTruthy();
  });
});

describe('executeProposalUndo status_change', () => {
  const snap = snapshotBeforeClaim(statusProposal, item, 1)!;
  const api = (columnId: number) => ({
    item: vi.fn(() => of({ ...item, columnId } as Item)),
    updateItem: vi.fn(() => of(item)),
    deleteItem: vi.fn(() => of(undefined)),
    deleteRecurringRule: vi.fn(() => of(undefined)),
    patchRecurringRule: vi.fn(() => of(undefined)),
  });

  it('moves the item back while it is still where it was applied', async () => {
    const stub = api(9);
    await executeProposalUndo(stub, snap);
    expect(stub.item).toHaveBeenCalledWith(10);
    expect(stub.updateItem).toHaveBeenCalledWith(10, { columnId: 2 });
  });

  it('leaves an item that was moved again afterwards, with the reason', async () => {
    const stub = api(5);
    await expect(executeProposalUndo(stub, snap)).rejects.toThrow('#3 は後から別の列へ移されたため戻しませんでした。');
    expect(stub.updateItem).not.toHaveBeenCalled();
  });

  it('skips only what can never be undone', () => {
    expect(undoSkipReason({ status: 404 }, snap)).toBe('#3 は見つからないため戻せませんでした。');
    expect(undoSkipReason({ status: 403 }, snap)).toBe('#3 は権限が無いため戻せませんでした。');
    expect(undoSkipReason({ status: 500 }, snap)).toBeNull();
    expect(undoSkipReason({ status: 409, error: { message: 'アーカイブ済みです。' } }, snap)).toBe('#3 は戻せませんでした（アーカイブ済みです。）。');
    expect(undoSkipReason({ status: 400 }, snap)).toBe('#3 は戻せませんでした。');
  });
});
