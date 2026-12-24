import { signal } from '@angular/core';
import { FormControl } from '@angular/forms';
import { TestBed } from '@angular/core/testing';
import { NEVER, Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ItemCloseTransition } from './item-close-transition';
import { Column, Item } from './models';
import { itemFixture } from './test/item-fixture';

const column = (id: number, name: string): Column => ({ id, name, position: id });

describe('ItemCloseTransition', () => {
  const columnId = new FormControl(1, { nonNullable: true });
  const item = signal<Item | null>(null);
  const columns = signal<Column[]>([]);
  const errors: string[] = [];
  let answer: Subject<Item>;
  let updateItem: ReturnType<typeof vi.fn>;
  let suspendFlush: ReturnType<typeof vi.fn<(active: boolean) => void>>;
  let close: ItemCloseTransition;

  beforeEach(() => {
    answer = new Subject();
    updateItem = vi.fn(() => answer);
    suspendFlush = vi.fn();
    errors.length = 0;
    item.set(itemFixture({ id: 5, title: 't', columnId: 1, position: 0, projectId: 1 }));
    columns.set([column(1, 'Todo'), column(3, 'Close')]);
    TestBed.configureTestingModule({
      providers: [ItemCloseTransition, { provide: Api, useValue: { updateItem } }],
    });
    close = TestBed.inject(ItemCloseTransition);
    close.bind({
      item,
      columns,
      columnId,
      suspendFlush,
      dropInFlight: () => undefined,
      flush: () => undefined,
      applyCloseSave: (updated) => item.set(updated),
      onError: (message) => errors.push(message),
      findMovedItem: () => undefined,
      cancel$: NEVER,
    });
    columnId.setValue(3);
    close.onStatusChange();
  });
  afterEach(() => TestBed.resetTestingModule());

  it('sends the chosen column with the reason', () => {
    close.draft.set(' 重複 ');
    close.confirm();
    expect(updateItem).toHaveBeenCalledExactlyOnceWith(5, { columnId: 3, closeReason: '重複' });
  });

  it.each([
    ['belongs to another project', [column(21, 'Todo'), column(23, 'Close')]],
    ['is not known yet', []],
  ])('sends nothing when the chosen column %s', (_, now) => {
    item.update((i) => ({ ...i!, projectId: 2, columnId: 21 }));
    columns.set(now);
    close.confirm();
    expect(updateItem).not.toHaveBeenCalled();
    expect([close.open(), close.saving(), columnId.value]).toEqual([false, false, 21]);
    expect(suspendFlush).toHaveBeenLastCalledWith(false);
    expect(errors.at(-1)).toBe('プロジェクトが変わりました。ステータスを選び直してください。');
  });

  it('goes back to the column the item has when the answer comes', () => {
    close.confirm();
    item.update((i) => ({ ...i!, projectId: 2, columnId: 21 }));
    answer.error({ error: { message: '断られました' } });
    expect(columnId.value).toBe(21);
    expect(errors.at(-1)).toBe('断られました');
  });
});
