import { TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ConditionalGetResult } from './conditional-get';
import { ItemAutosave } from './item-autosave';
import { ItemColumns } from './item-columns';
import { BoardMeta } from './models';
import { itemFixture } from './test/item-fixture';

describe('ItemColumns', () => {
  const answers: Subject<ConditionalGetResult<BoardMeta>>[] = [];
  const boardMetaConditional = vi.fn((_projectId?: number, _etag?: string | null) => {
    answers.push(new Subject());
    return answers.at(-1)!;
  });
  let columns: ItemColumns;

  beforeEach(() => {
    answers.length = 0;
    boardMetaConditional.mockClear();
    TestBed.configureTestingModule({
      providers: [ItemAutosave, ItemColumns, { provide: Api, useValue: { boardMetaConditional } }],
    });
    columns = TestBed.inject(ItemColumns);
  });
  afterEach(() => TestBed.resetTestingModule());

  function show(projectId: number) {
    TestBed.inject(ItemAutosave).item.set(
      itemFixture({ id: 1, title: 't', columnId: 1, position: 0, projectId }),
    );
    TestBed.tick();
  }
  const column = (id: number, projectIds?: number[]) => ({ id, name: `C${id}`, position: id, projectIds });
  const ok = (id: number, etag = '"e"') => ({
    status: 'ok' as const,
    etag,
    body: { columns: [column(id)], settings: { cardLayout: 'pack' as const } },
  });
  const ids = () => columns.columns().map((c) => c.id);

  it('asks for nothing while there is no item, or when its columns are here', () => {
    TestBed.tick();
    columns.set(1, [column(1), column(2, [2])]);
    show(1);
    expect(boardMetaConditional).not.toHaveBeenCalled();
    expect([columns.ready(), ids()]).toEqual([true, [1]]);
  });

  it('is ready for an item without a project', () => {
    columns.set(0, [column(1)]);
    show(0);
    expect([columns.ready(), ids()]).toEqual([true, [1]]);
    expect(boardMetaConditional).not.toHaveBeenCalled();
  });

  it('asks without the ETag of the project before, and again with its own', () => {
    columns.set(1, [column(1)], '"one"');
    show(1);
    columns.poll(1);
    expect(boardMetaConditional).toHaveBeenLastCalledWith(1, '"one"');
    show(2);
    expect(boardMetaConditional).toHaveBeenLastCalledWith(2, null);
    expect([columns.ready(), ids()]).toEqual([false, []]);
    answers.at(-1)!.next(ok(21, '"two"'));
    expect([columns.ready(), ids()]).toEqual([true, [21]]);
    columns.poll(2);
    expect(boardMetaConditional).toHaveBeenLastCalledWith(2, '"two"');
  });

  it('drops an answer for a project the item has left, also when it went back', () => {
    columns.set(1, [column(1)]);
    show(1);
    show(2);
    const late = answers.at(-1)!;
    show(1);
    expect(late.observed).toBe(false);
    late.next(ok(21));
    expect([columns.ready(), ids()]).toEqual([true, [1]]);
  });

  it('stays without columns after a failure, until set() brings them', () => {
    show(2);
    answers.at(-1)!.error({ status: 500 });
    TestBed.tick();
    expect([columns.ready(), boardMetaConditional.mock.calls.length]).toEqual([false, 1]);
    columns.set(2, [column(21)]);
    expect(ids()).toEqual([21]);
  });

  it('drops its request on reset and when the screen closes', () => {
    show(2);
    columns.reset();
    expect(answers.at(-1)!.observed).toBe(false);
    show(3);
    expect(answers.at(-1)!.observed).toBe(true);
    TestBed.resetTestingModule();
    expect(answers.at(-1)!.observed).toBe(false);
  });
});
