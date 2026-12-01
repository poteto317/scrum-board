import { describe, expect, it, vi } from 'vitest';
import type { ProjectAIProposal } from './api';
import type { Item } from './models';
import { of, throwError } from 'rxjs';
import {
  executeProposalUndo,
  ProposalUndoSlot,
  snapshotAfterCreate,
  snapshotBeforeClaim,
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
  it('keeps a single snapshot and overwrites on set', () => {
    const slot = new ProposalUndoSlot();
    slot.set(snapshotBeforeClaim(statusProposal, item, 1)!);
    expect(slot.peek()?.kind).toBe('status_change');
    slot.set(snapshotAfterCreate(1, { id: 99, number: 8 } as Item));
    expect(slot.peek()).toEqual({ kind: 'item_create', projectId: 1, itemId: 99 });
    expect(slot.take()).toEqual({ kind: 'item_create', projectId: 1, itemId: 99 });
    expect(slot.peek()).toBeNull();
  });
});

describe('snapshotBeforeClaim', () => {
  it('captures columnId and description before claim', () => {
    expect(snapshotBeforeClaim(statusProposal, item, 1)).toEqual({
      kind: 'status_change',
      projectId: 1,
      itemId: 10,
      columnId: 2,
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
    const api = { deleteItem, updateItem, deleteRecurringRule, patchRecurringRule };
    await executeProposalUndo(api, { kind: 'item_create', projectId: 1, itemId: 9 });
    expect(deleteItem).toHaveBeenCalledWith(9);
    await executeProposalUndo(api, {
      kind: 'status_change',
      projectId: 1,
      itemId: 2,
      columnId: 3,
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
