import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Observable, Subject, map, of, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ConditionalGetResult } from './conditional-get';
import { AuthSession } from './auth-session';
import { ItemDetail } from './item-detail';
import { BoardMeta, Column, Item, ItemPatch } from './models';
import { ProjectSession } from './project-session';
import { stubDialog } from './test/dialog-stub';
import { itemFixture } from './test/item-fixture';

const user = { id: 1, loginName: 'a', displayName: 'A', role: 'admin' as const, disabled: false };
const auth = {
  user: signal(user),
  status: signal<'authenticated'>('authenticated'),
  loadError: signal(''),
  ensureMe: () => of(user),
  isAdmin: () => true,
  clearSubject: () => undefined,
};
const LABEL = {
  1: { id: 11, name: 'Bug', color: '#111111' },
  2: { id: 22, name: 'Bug', color: '#222222' },
} as Record<number, { id: number; name: string; color: string }>;

/** The columns of each project: the same names, but ids of their own. */
const columnsOf = (projectId: number): Column[] =>
  ['Todo', 'Doing', 'Close'].map((name, i) => ({
    id: (projectId - 1) * 20 + i + 1,
    name,
    position: i,
  }));

@Component({ template: 'board' })
class OtherScreen {}

/**
 * Items are found by project and number, and a move gives the item the number 9 and the labels of
 * the new project, the way the server does once labels belong to projects (#401). Project 2 has an item number 3 of its own.
 */
function fakeServer() {
  const make = (id: number, number: number, projectId: number, title: string) =>
    itemFixture({
      id,
      number,
      projectId,
      title,
      columnId: columnsOf(projectId)[0].id,
      position: 0,
      labels: [LABEL[projectId]],
      canEdit: true,
      canManage: true,
    });
  const items = [make(18, 3, 1, 'mine'), make(99, 3, 2, 'someone else')];
  let revision = 1;
  const find = (number: number, projectId?: number) =>
    items.find((i) => i.number === number && i.projectId === (projectId ?? 1));
  const server = {
    change: (id: number, patch: Partial<Item>) => {
      revision++;
      Object.assign(
        items.find((i) => i.id === id)!,
        patch,
      );
    },
    move: (id: number, projectId: number, number = 9) =>
      server.change(id, {
        projectId,
        number,
        labels: [LABEL[projectId]],
        columnId: (items.find((i) => i.id === id)!.columnId % 20) + (projectId - 1) * 20,
        doneAt: `moved to ${projectId}`,
      }),
    columns: { 1: columnsOf(1), 2: columnsOf(2) } as Record<number, Column[]>,
  };
  const byNumber = (number: number, projectId?: number): Observable<Item> => {
    const item = find(number, projectId);
    return item ? of({ ...item }) : throwError(() => ({ status: 404, error: { message: '404' } }));
  };
  const meta = (projectId = 1) => ({
    columns: server.columns[projectId],
    settings: { cardLayout: 'pack' as const, activeProjectId: 1 },
  });
  const api = {
    history: () => of({ events: [], nextBefore: 0 }),
    listComments: () => of({ comments: [], nextBefore: 0 }),
    board: () => of({ ...meta(), items: [] }),
    boardMeta: vi.fn((projectId?: number) => of(meta(projectId))),
    // Projects with as many columns share an ETag, as two bodies that are the same do.
    boardMetaConditional: vi.fn(
      (projectId?: number, etag?: string | null): Observable<ConditionalGetResult<BoardMeta>> => {
        const now = `"${server.columns[projectId ?? 1].length}"`;
        return of(
          etag === now
            ? { status: 'notModified' as const, etag: now }
            : { status: 'ok' as const, etag: now, body: meta(projectId) },
        );
      },
    ),
    item: (id: number) => of({ ...items.find((i) => i.id === id)! }),
    itemByNumber: vi.fn(byNumber),
    itemByNumberConditional: vi.fn((number: number, projectId?: number, etag?: string | null) => {
      const now = `"${revision}"`;
      return byNumber(number, projectId).pipe(
        map((body) =>
          etag === now
            ? { status: 'notModified' as const, etag: now }
            : { status: 'ok' as const, etag: now, body },
        ),
      );
    }),
    updateItem: vi.fn((id: number, patch: ItemPatch): Observable<Item> => {
      if (patch.projectId) server.move(id, patch.projectId);
      else {
        const { labelIds, ...fields } = patch;
        const labels = labelIds && Object.values(LABEL).filter((l) => labelIds.includes(l.id));
        server.change(id, { ...(fields as Partial<Item>), ...(labels ? { labels } : {}) });
      }
      return of({ ...items.find((i) => i.id === id)! });
    }),
    patchItemAcl: (id: number) => of({ ...items.find((i) => i.id === id)! }),
    patchBoardSettings: (p: { activeProjectId: number }) =>
      of({ settings: { cardLayout: 'pack' as const, activeProjectId: p.activeProjectId } }),
    listCommandTemplates: () => of({ templates: [] }),
    listItemCommandTemplatesByNumber: vi.fn(
      (_number: number, _projectId?: number): Observable<{ templates: never[] }> =>
        of({ templates: [] }),
    ),
    replaceItemCommandTemplatesByNumber: vi.fn(() => of({ templates: [] })),
    deleteCommandTemplate: () => of(undefined),
    applyCommandTemplatesToAllItems: () => of(undefined),
    listLabels: vi.fn((projectId: number) => of({ labels: [LABEL[projectId]] })),
    listUsers: () => of([]),
    listAttachments: () => of([]),
  };
  return { server, api };
}

const POLL = 5000;

describe('ItemDetail after a move to another project', () => {
  let fake: ReturnType<typeof fakeServer>;
  let harness: RouterTestingHarness;
  let detail: ItemDetail;

  beforeEach(async () => {
    vi.useFakeTimers();
    fake = fakeServer();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          {
            path: 'items/:number',
            component: ItemDetail,
            canDeactivate: [(component: ItemDetail) => component.canLeave()], // as app.routes.ts
          },
          { path: 'other', component: OtherScreen },
        ]),
        { provide: Api, useValue: fake.api },
        { provide: AuthSession, useValue: auth },
      ],
    });
    const session = TestBed.inject(ProjectSession);
    session.projects.set([
      { id: 1, name: 'P1', position: 0 },
      { id: 2, name: 'P2', position: 1 },
    ]);
    session.activeId.set(1);
    harness = await RouterTestingHarness.create();
    detail = await harness.navigateByUrl('/items/3?project=1', ItemDetail);
    await settle();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
    vi.useRealTimers();
  });

  async function settle(ms = 0) {
    harness.detectChanges();
    await vi.advanceTimersByTimeAsync(ms);
    harness.detectChanges();
  }
  const url = () => TestBed.inject(Router).url;
  const labelIds = () => detail.item()?.labels?.map((l) => l.id);
  const title = () =>
    (harness.routeNativeElement!.querySelector('#detail-title') as HTMLInputElement | null)
      ?.value ?? detail.form.controls.title.value;

  it('shows the project of the item from the start, and after a move', async () => {
    const shown = () =>
      harness.routeNativeElement!.querySelector<HTMLSelectElement>('#detail-project')!.value;
    expect(shown()).toBe('1');
    const late = new Subject<Item>(); // so that the field is drawn anew, with the item
    fake.api.itemByNumber.mockReturnValueOnce(late);
    await harness.navigateByUrl('/items/3?project=2');
    await settle();
    late.next(
      itemFixture({ id: 99, number: 3, projectId: 2, title: 't', columnId: 21, position: 0 }),
    );
    late.complete();
    await settle();
    expect(shown()).toBe('2');
    detail.moveToProject(1);
    await settle();
    expect(shown()).toBe('1');
  });

  it('shows the labels, number and URL of the new project', async () => {
    detail.moveToProject(2);
    await settle();
    expect(labelIds()).toEqual([22]);
    expect(url()).toBe('/items/9?project=2');
    expect(fake.api.listLabels).toHaveBeenLastCalledWith(2);
    expect(fake.api.listItemCommandTemplatesByNumber).toHaveBeenLastCalledWith(9, 2);
  });

  it('does not ask before it follows a move, though the active project is still being saved', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    const late = new Subject<never>();
    fake.api.patchBoardSettings = () => late;
    detail.moveToProject(2);
    await settle();
    expect(detail.projectSaving()).toBe(true);
    expect(url()).toBe('/items/9?project=2');
    expect(confirm).not.toHaveBeenCalled();
    await TestBed.inject(Router).navigateByUrl('/other');
    expect(confirm).toHaveBeenCalledTimes(1);
  });

  it('keeps polling the moved item, not the one that has its old number there', async () => {
    detail.moveToProject(2);
    await settle();
    fake.server.change(18, { title: 'renamed later' });
    await settle(POLL);
    expect(detail.item()?.id).toBe(18);
    expect(title()).toBe('renamed later');
  });

  it('never swaps in another item that answers for the same number', async () => {
    fake.server.move(18, 2);
    fake.server.change(99, { projectId: 1 });
    await settle(POLL);
    expect(fake.api.itemByNumberConditional).toHaveBeenCalledWith(3, 1, null);
    expect(detail.item()?.id).toBe(18);
  });

  it('does not reload, so that a draft survives, and load() asks for the new number', async () => {
    const loads = fake.api.itemByNumber.mock.calls.length;
    detail.assignee.draft.setValue('half typed');
    detail.moveToProject(2);
    await settle();
    expect(fake.api.itemByNumber).toHaveBeenCalledTimes(loads);
    expect(detail.assignee.draft.value).toBe('half typed');

    detail.load();
    await settle();
    expect(fake.api.itemByNumber).toHaveBeenLastCalledWith(9, 2);
    expect(detail.item()?.id).toBe(18);
  });

  it('follows a move by someone else that a save reports', async () => {
    fake.server.move(18, 2);
    detail.form.controls.title.setValue('edited');
    await settle(700);
    expect(detail.item()).toMatchObject({ id: 18, projectId: 2, number: 9, title: 'edited' });
    expect(labelIds()).toEqual([22]);
    expect(url()).toBe('/items/9?project=2');
  });

  it('follows a move by someone else after a status of the old project is refused', async () => {
    fake.server.move(18, 2);
    fake.api.updateItem.mockReturnValueOnce(throwError(() => ({ status: 400 })));
    detail.form.patchValue({ columnId: 2, title: 'edited' });
    await settle(1300);
    expect(fake.api.updateItem.mock.calls.map(([, patch]) => patch)).toEqual([
      { columnId: 2, title: 'edited' },
      { title: 'edited' },
    ]);
    expect(detail.item()).toMatchObject({ projectId: 2, columnId: 21, title: 'edited' });
    expect(detail.form.controls.columnId.value).toBe(21);
    expect(harness.routeNativeElement!.querySelector('#detail-status-refused')).not.toBeNull();
    expect(url()).toBe('/items/9?project=2');
  });

  it('follows a move by someone else when only a status was refused', async () => {
    fake.server.move(18, 2);
    fake.api.updateItem.mockReturnValueOnce(throwError(() => ({ status: 400 })));
    status().setValue(2);
    detail.closeTransition.onStatusChange();
    await settle();
    expect(patches()).toEqual([{ columnId: 2 }]);
    expect(detail.item()).toMatchObject({ projectId: 2, number: 9, columnId: 21 });
    expect(status().value).toBe(21);
    expect(harness.routeNativeElement!.querySelector('#detail-status-refused')).not.toBeNull();
    expect(url()).toBe('/items/9?project=2');
  });

  it('follows a later move by someone else after its own', async () => {
    detail.moveToProject(2);
    await settle();
    fake.server.move(18, 1);
    detail.form.controls.title.setValue('edited');
    await settle(700);
    expect(detail.item()?.projectId).toBe(1);
    expect(labelIds()).toEqual([11]);
  });

  it('follows a move by someone else that a label save reports', async () => {
    fake.server.move(18, 2);
    detail.itemLabels.updateLabels([]);
    await settle();
    expect(detail.item()).toMatchObject({ projectId: 2, number: 9 });
    expect(labelIds()).toEqual([]);
  });

  it('does not go back to the old project when a save sent before the move answers later', async () => {
    const before = { ...detail.item()!, title: 'edited' };
    const late = new Subject<Item>();
    fake.api.updateItem.mockReturnValueOnce(late);
    detail.form.controls.title.setValue('edited');
    await settle(700);
    detail.moveToProject(2);
    await settle();
    late.next(before);
    late.complete();
    await settle();
    expect(detail.item()).toMatchObject({
      projectId: 2,
      number: 9,
      title: 'edited',
      columnId: 21,
      doneAt: 'moved to 2',
    });
    expect(status().value).toBe(21);
    expect(labelIds()).toEqual([22]);
  });

  it('says what a move does to the labels and the status, and changes nothing when the target is full', async () => {
    const properties = harness.routeNativeElement!.querySelector('.properties')!;
    expect(properties.textContent).toContain(
      'ラベルは、移動先の同じ名前のラベルに替わります（色は移動先のものになります）。無ければ、移動先に同じ名前と色で作ります。ステータスは、移動先の同じ名前のものに替わります。無ければ Todo になります。',
    );
    fake.api.updateItem.mockReturnValueOnce(
      throwError(() => ({
        status: 409,
        error: { message: '移動先のラベルが上限の200件を超える' },
      })),
    );
    detail.moveToProject(2);
    await settle();
    expect(properties.querySelector('#detail-project-error')?.textContent).toContain(
      '移動先のラベルが上限の200件を超える',
    );
    expect(detail.item()).toMatchObject({ projectId: 1, number: 3, labels: [LABEL[1]] });
  });

  it('drops a poll sent before a move that failed, and gets the change on the next one', async () => {
    const late = new Subject<{ status: 'ok'; etag: string; body: Item }>();
    fake.server.change(18, { title: 'changed' });
    const stale = {
      status: 'ok' as const,
      etag: '"2"',
      body: { ...detail.item()!, title: 'stale' },
    };
    fake.api.itemByNumberConditional.mockReturnValueOnce(late);
    fake.server.columns[1] = [...columnsOf(1), { id: 4, name: 'Review', position: 3 }];
    await settle(POLL);
    fake.api.updateItem.mockReturnValueOnce(
      throwError(() => ({ status: 409, error: { message: '移動できません' } })),
    );
    detail.moveToProject(2);
    await settle();
    late.next(stale);
    late.complete();
    await settle();
    expect(detail.item()?.title).toBe('mine');
    expect(detail.projectMoveError()).toContain('移動できません');
    expect(detail.columns().map((c) => c.name)).toEqual(['Todo', 'Doing', 'Close']);
    await settle(POLL);
    expect(detail.item()?.title).toBe('changed');
    expect(detail.columns().map((c) => c.name)).toEqual(['Todo', 'Doing', 'Close', 'Review']);
  });

  it('does not go back when a poll sent before a move by someone else answers later', async () => {
    const stale = { status: 'ok' as const, etag: '"1"', body: { ...detail.item()! } };
    const late = new Subject<typeof stale>();
    fake.api.itemByNumberConditional.mockReturnValueOnce(late);
    await settle(POLL);
    fake.server.move(18, 2);
    detail.itemLabels.updateLabels([]);
    await settle();
    late.next(stale);
    late.complete();
    await settle();
    expect(detail.item()).toMatchObject({ projectId: 2, number: 9 });
    expect(url()).toBe('/items/9?project=2');
  });

  it.each(['/items/3?project=1', '/items/3'])(
    'names the new project in %s even when the number stays the same',
    async (from) => {
      await harness.navigateByUrl(from);
      await settle();
      fake.server.change(99, { number: 50 });
      fake.server.move(18, 2, 3);
      detail.form.controls.title.setValue('edited');
      await settle(700);
      expect(url()).toBe('/items/3?project=2');
      detail.load();
      await settle();
      expect(detail.item()?.id).toBe(18);
    },
  );

  it('replaces the URL once while the replacement is still on its way', async () => {
    const navigate = vi
      .spyOn(TestBed.inject(Router), 'navigate')
      .mockReturnValue(new Promise<boolean>(() => undefined));
    detail.moveToProject(2);
    await settle();
    detail.autosave.item.update((i) => ({ ...i!, title: 'again' }));
    await settle();
    expect(navigate).toHaveBeenCalledTimes(1);
  });

  describe('with a save under way during the move', () => {
    let late: Subject<Item>;
    beforeEach(async () => {
      late = new Subject<Item>();
      fake.api.updateItem.mockReturnValueOnce(late);
      detail.form.controls.title.setValue('edited');
      await settle(700);
      detail.moveToProject(2);
      await settle();
    });
    async function saveAfterSomeoneMovesItBack() {
      fake.server.move(18, 1);
      detail.form.controls.title.setValue('edited again');
      await settle(700);
      expect(detail.item()?.projectId).toBe(1);
      expect(labelIds()).toEqual([11]);
    }

    it('follows a later move by someone else when that save was dropped', async () => {
      detail.autosave.dropInFlight();
      await saveAfterSomeoneMovesItBack();
    });

    it('follows a later move by someone else when that save failed', async () => {
      late.error({ status: 500, error: { message: 'x' } });
      await settle();
      await saveAfterSomeoneMovesItBack();
    });

    it('takes the labels of an answer that already knows the move', async () => {
      late.next({ ...detail.item()!, title: 'edited', labels: [] });
      late.complete();
      await settle();
      expect(labelIds()).toEqual([]);
    });
  });

  describe.each([
    ['deleting a command', () => detail.deleteCatalogCommand(5)],
    [
      'applying the commands to all items',
      () => {
        vi.spyOn(window, 'confirm').mockReturnValue(true);
        detail.applyCommandsToAllItems();
      },
    ],
  ])('%s', (_name, act) => {
    const read = () => fake.api.listItemCommandTemplatesByNumber;

    it('reads the commands of the item again, wherever the active project is', async () => {
      TestBed.inject(ProjectSession).activeId.set(2);
      read().mockClear();
      act();
      await settle();
      expect(read().mock.calls).toEqual([[3, 1]]);
    });

    it('stays on the item after a move by someone else, for reading and saving', async () => {
      fake.server.move(18, 2);
      detail.form.controls.title.setValue('edited');
      await settle(700);
      read().mockClear();
      act();
      await settle();
      expect(read().mock.calls).toEqual([[9, 2]]);
      detail.itemCommands.toggle(5, true);
      detail.itemCommands.save();
      expect(fake.api.replaceItemCommandTemplatesByNumber).toHaveBeenCalledWith(9, [5], 2);
    });
  });

  it('saves a status chosen before a move first, and waits for it', async () => {
    const project = () =>
      harness.routeNativeElement!.querySelector<HTMLSelectElement>('#detail-project')!;
    const note = 'ステータスを保存できると、移せるようになります。';
    const slow = new Subject<Item>();
    fake.api.updateItem.mockReturnValueOnce(slow);
    detail.form.controls.title.setValue('edited');
    await settle(700);
    detail.form.controls.columnId.setValue(2);
    await settle();
    expect(project().disabled).toBe(true);
    expect(harness.routeNativeElement!.textContent).not.toContain(note);
    detail.moveToProject(2);
    expect(fake.api.updateItem).toHaveBeenCalledTimes(1);

    fake.api.updateItem.mockReturnValueOnce(
      throwError(() => ({ status: 500, error: { message: 'x' } })),
    );
    slow.next({ ...detail.item()!, title: 'edited' });
    slow.complete();
    await settle(700);
    expect(project().disabled).toBe(true);
    expect(harness.routeNativeElement!.textContent).toContain(note);

    detail.autosave.flush();
    await settle(700);
    expect(project().disabled).toBe(false);
    detail.moveToProject(2);
    await settle();
    expect(fake.api.updateItem.mock.calls.map(([, patch]) => Object.keys(patch))).toEqual([
      ['title'],
      ['columnId'],
      ['columnId'],
      ['projectId'],
    ]);
  });

  const status = () => detail.form.controls.columnId;
  const choices = () => detail.columns().map((c) => c.id);
  const patches = () => fake.api.updateItem.mock.calls.map(([, patch]) => patch);

  it.each<[string, () => void]>([
    ['a move of our own', () => detail.moveToProject(2)],
    ['a title save', () => (fake.server.move(18, 2), detail.form.controls.title.setValue('t'))],
    ['a label save', () => (fake.server.move(18, 2), detail.itemLabels.updateLabels([]))],
    [
      'an access save',
      () => {
        fake.server.move(18, 2);
        detail.acl.save();
      },
    ],
  ])('takes the column of the new project from %s', async (_, act) => {
    act();
    await settle(700);
    expect(detail.item()).toMatchObject({ projectId: 2, columnId: 21, doneAt: 'moved to 2' });
    expect(status().value).toBe(21);
    expect(choices()).toEqual([21, 22, 23]);
    expect(status().enabled).toBe(true);
    const input = harness.routeNativeElement!.querySelector<HTMLInputElement>('#detail-title')!;
    input.value = 'later';
    input.dispatchEvent(new Event('input'));
    await settle(700);
    expect(patches().at(-1)).toEqual({ title: 'later' });
  });

  it('offers no status until the columns of the new project arrive', async () => {
    const late = new Subject<ConditionalGetResult<BoardMeta>>();
    fake.api.boardMetaConditional.mockReturnValueOnce(late);
    detail.moveToProject(2);
    await settle();
    expect(detail.projectSaving()).toBe(false);
    expect(fake.api.boardMetaConditional).toHaveBeenLastCalledWith(2, null);
    expect([choices(), status().enabled]).toEqual([[], false]);
    late.error({ status: 500 });
    await settle();
    expect([choices(), status().enabled]).toEqual([[], false]);
    await settle(POLL);
    expect([choices(), status().enabled]).toEqual([[21, 22, 23], true]);
    expect(harness.routeNativeElement!.querySelector<HTMLSelectElement>('#detail-status')!.selectedIndex).toBe(0);
  });

  it('keeps the columns of the last move when those of an earlier one answer later', async () => {
    const late = new Subject<ConditionalGetResult<BoardMeta>>();
    fake.api.boardMetaConditional.mockReturnValueOnce(late);
    detail.moveToProject(2);
    await settle();
    detail.moveToProject(1);
    await settle();
    expect(choices()).toEqual([1, 2, 3]);
    late.next({
      status: 'ok',
      etag: '"late"',
      body: { columns: columnsOf(2), settings: { cardLayout: 'pack' } },
    });
    await settle();
    expect(choices()).toEqual([1, 2, 3]);
  });

  it('reads the columns of the project of the item, not of the active one', async () => {
    expect(fake.api.boardMeta.mock.calls).toEqual([[1]]);
    TestBed.inject(ProjectSession).activeId.set(2);
    fake.api.boardMetaConditional.mockClear();
    await settle(POLL);
    expect(fake.api.boardMetaConditional.mock.calls).toEqual([[1, null]]);
    await settle(POLL);
    expect(fake.api.boardMetaConditional).toHaveBeenLastCalledWith(1, '"3"');
    expect(choices()).toEqual([1, 2, 3]);
  });

  it('drops a status of the old project chosen while a save reports a move', async () => {
    fake.server.move(18, 2);
    const moved = { ...detail.item()!, projectId: 2, number: 9, columnId: 21, title: 't' };
    const late = new Subject<Item>();
    fake.api.updateItem.mockReturnValueOnce(late);
    detail.form.controls.title.setValue('t');
    await settle(700);
    status().setValue(2);
    late.next(moved);
    late.complete();
    await settle(700);
    expect(status().value).toBe(21);
    expect(patches()).toEqual([{ title: 't' }]);
  });

  describe('while the reason for Close is asked', () => {
    let restoreDialog: () => void;
    beforeEach(() => {
      restoreDialog = stubDialog();
      status().setValue(3);
      detail.closeTransition.onStatusChange();
      expect(detail.closeTransition.open()).toBe(true);
    });
    afterEach(() => {
      TestBed.resetTestingModule(); // closes the dialog, so before it is restored
      restoreDialog();
    });

    it('sends no column of the old project after a move by someone else', async () => {
      detail.autosave.applyLabelsSave({
        ...detail.item()!,
        projectId: 2,
        number: 9,
        columnId: 21,
      });
      await settle();
      detail.closeTransition.confirm();
      await settle(700);
      expect(patches()).toEqual([]);
      expect(detail.closeTransition.open()).toBe(false);
      expect(status().value).toBe(21);
      expect(detail.error()).toBe('プロジェクトが変わりました。ステータスを選び直してください。');
    });

    it('follows a move by someone else that made the save wrong', async () => {
      fake.server.move(18, 2);
      fake.api.updateItem.mockReturnValueOnce(
        throwError(() => ({ status: 400, error: { message: '断られました' } })),
      );
      detail.closeTransition.confirm();
      await settle();
      expect(detail.item()).toMatchObject({ projectId: 2, number: 9, columnId: 21 });
      expect(status().value).toBe(21);
      expect(detail.error()).toBe('断られました');
      expect(url()).toBe('/items/9?project=2');
    });

    it('goes back to the column the item has now when the save is refused', async () => {
      const late = new Subject<Item>();
      fake.api.updateItem.mockReturnValueOnce(late);
      detail.closeTransition.confirm();
      fake.server.move(18, 2);
      detail.autosave.applyLabelsSave({
        ...detail.item()!,
        projectId: 2,
        number: 9,
        columnId: 21,
      });
      late.error({ status: 400, error: { message: '断られました' } });
      await settle();
      expect(status().value).toBe(21);
      expect(detail.error()).toBe('断られました');
    });
  });

  it('does not move while a status taken back is still being saved', async () => {
    const slow = new Subject<Item>();
    fake.api.updateItem.mockReturnValueOnce(slow);
    status().setValue(2);
    detail.closeTransition.onStatusChange();
    status().setValue(1);
    await settle();
    detail.moveToProject(2);
    expect(patches()).toEqual([{ columnId: 2 }]);
    slow.next({ ...detail.item()!, columnId: 2 });
    slow.complete();
    await settle(700);
    expect(patches().at(-1)).toEqual({ columnId: 1 });
    detail.moveToProject(2);
    await settle();
    expect(detail.item()).toMatchObject({ projectId: 2, columnId: 21 });
  });

  it('leaves the URL of another screen alone when the move ends there', async () => {
    const late = new Subject<Item>();
    fake.api.updateItem.mockReturnValueOnce(late);
    const moved = { ...detail.item()!, number: 9, projectId: 2 };
    detail.moveToProject(2);
    await TestBed.inject(Router).navigateByUrl('/other');
    await settle();
    late.next(moved);
    late.complete();
    await settle();
    expect(url()).toBe('/other');
  });

  it('hides the choice of commands on a trial, which has none', async () => {
    const picker = () => harness.routeNativeElement!.querySelector('.card-commands-picker');
    expect(picker()).not.toBeNull();
    auth.user.set({ ...user, trialEndsAt: '2099-01-01T00:00:00Z' } as typeof user);
    await settle();
    expect(picker()).toBeNull();
    auth.user.set(user);
  });

  it('keeps the item where it is, and says why, while chosen commands are not saved', async () => {
    const el = harness.routeNativeElement!;
    const note = '「このアイテムで出すコマンド」の変更を保存すると、移せるようになります。';
    expect(el.textContent).not.toContain(note);
    detail.itemCommands.toggle(5, true);
    await settle();
    expect(el.querySelector<HTMLSelectElement>('#detail-project')!.disabled).toBe(true);
    expect(el.textContent).toContain(note);
    detail.moveToProject(2);
    expect(fake.api.updateItem).not.toHaveBeenCalled();
  });

  it('turns off what would overlap, in both directions', async () => {
    const el = harness.routeNativeElement!;
    const project = () => el.querySelector<HTMLSelectElement>('#detail-project')!;
    const status = () => el.querySelector<HTMLSelectElement>('#detail-status')!;
    const access = () => el.querySelector<HTMLFieldSetElement>('.acl-fieldset')!;
    const label = () => el.querySelector<HTMLButtonElement>('.picker-option')!;
    expect([project(), status(), access(), label()].map((e) => e.disabled)).not.toContain(true);

    const move = new Subject<Item>();
    fake.api.updateItem.mockReturnValueOnce(move);
    detail.moveToProject(2);
    await settle();
    expect([status(), access(), label()].map((e) => e.disabled)).toEqual([true, true, true]);
    move.error({ error: { message: 'x' } });
    await settle();
    expect([project(), status(), access(), label()].map((e) => e.disabled)).not.toContain(true);

    const save = new Subject<Item>();
    fake.api.updateItem.mockReturnValueOnce(save);
    detail.itemLabels.updateLabels([]);
    await settle();
    expect(project().disabled).toBe(true);
    save.error({ error: { message: 'x' } });
    await settle();
    expect(project().disabled).toBe(false);

    for (const saving of [detail.acl.saving, detail.itemCommands.saving]) {
      saving.set(true);
      await settle();
      expect(project().disabled).toBe(true);
      saving.set(false);
      await settle();
      expect(project().disabled).toBe(false);
    }
  });
});
