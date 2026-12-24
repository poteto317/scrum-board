import { signal } from '@angular/core';
import { ProjectSession } from './project-session';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { HttpErrorResponse } from '@angular/common/http';
import { Observable, of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, ProjectAIProposal } from './api';
import { AuthSession } from './auth-session';
import { ITEM_TEMPLATE_LIST_LOAD_FAILURE, type ItemTemplate } from './item-template';
import type { Item } from './models';
import { ProjectAiProposalCard } from './project-ai-proposal-card';
import { attachImagesFailureMessage, proposalCopy } from './project-ai-proposal-rules';
import { ProposalUndoSlot } from './project-ai-proposal-undo';

const base = { id: 1, messageId: 2, state: 'pending', createdAt: '', updatedAt: '' } as const;
const status: ProjectAIProposal = { ...base, kind: 'status_change', itemNumber: 7, itemTitle: 'ログイン', columnId: 2, columnName: 'Doing' };
const edit: ProjectAIProposal = { ...base, kind: 'description_edit', itemNumber: 7, itemTitle: 'ログイン', description: '目的\n新しい手順', baseDescription: '目的\n古い手順' };
const create: ProjectAIProposal = { ...base, kind: 'item_create', title: '作る', columnId: 1, columnName: 'Todo', description: '本文' };
const item = (over: Partial<Item> = {}) => ({ id: 70, number: 7, description: '目的\n古い手順', canEdit: true, ...over }) as Item;
const tpl = (over: Partial<ItemTemplate> = {}): ItemTemplate => ({
  id: 5,
  projectId: 1,
  name: 'バグ',
  titleTemplate: 'バグ: x',
  descriptionTemplate: '再現\n{{url}}',
  position: 0,
  ...over,
});
const httpError = (status: number, error: unknown = {}) => throwError(() => ({ status, error }));
const flush = () => new Promise((r) => setTimeout(r, 0));

type Stub = ReturnType<typeof vi.fn>;
type Stubs = {
  itemByNumber: Stub;
  updateProjectAIProposal: Stub;
  updateItem: Stub;
  createItem: Stub;
  listItemTemplates: Stub;
  createItemTemplate: Stub;
  listRecurringRules: Stub;
  createRecurringRule: Stub;
  patchRecurringRule: Stub;
  deleteRecurringRule: Stub;
  attachmentsFromAIChatImages: Stub;
  createColumn: Stub;
};

function setup(proposal: ProjectAIProposal, api: Partial<Stubs> = {}, admin = false) {
  const stubs: Stubs = {
    itemByNumber: vi.fn(() => of(item())),
    updateProjectAIProposal: vi.fn((_p: number, _id: number, body: { state: string; createdItemNumber?: number }) =>
      of({ ...proposal, state: body.state, createdItemNumber: body.createdItemNumber }),
    ),
    updateItem: vi.fn(() => of(item())),
    createItem: vi.fn(() => of(item({ id: 90, number: 12 }))),
    listItemTemplates: vi.fn(() => of({ templates: [] })),
    createItemTemplate: vi.fn(() => of(tpl())),
    listRecurringRules: vi.fn(() => of({ rules: [] })),
    createRecurringRule: vi.fn(() =>
      of({
        id: 8,
        projectId: 1,
        name: '週次',
        title: '点検',
        description: '',
        cron: '0 9 * * 6',
        timezone: 'Asia/Tokyo',
        columnId: 1,
        enabled: true,
        lastFiredAt: null,
        createdAt: '',
        updatedAt: '',
      }),
    ),
    patchRecurringRule: vi.fn(() => of({ id: 3, enabled: false })),
    deleteRecurringRule: vi.fn(() => of(undefined)),
    attachmentsFromAIChatImages: vi.fn(() => of({ attached: 1, failed: 0 })),
    createColumn: vi.fn(() => of({ id: 9, name: '保留' })),
    ...api,
  };
  const activeId = signal<number | null>(1);
  TestBed.configureTestingModule({
    imports: [ProjectAiProposalCard],
    providers: [
      provideRouter([]),
      { provide: Api, useValue: stubs },
      { provide: AuthSession, useValue: { user: signal({ id: 1 }), isAdmin: () => admin } },
      { provide: ProjectSession, useValue: { activeId } },
    ],
  });
  const f = TestBed.createComponent(ProjectAiProposalCard);
  const changed: ProjectAIProposal[] = [];
  let itemsChanged = 0;
  // 親（ProjectAiChat）と同じく、受け取った提案で入力を置き換える
  f.componentInstance.changed.subscribe((p) => {
    changed.push(p);
    f.componentRef.setInput('proposal', p);
  });
  f.componentInstance.itemsChanged.subscribe(() => itemsChanged++);
  f.componentRef.setInput('proposal', proposal);
  f.componentRef.setInput('projectId', 1);
  f.detectChanges();
  return {
    f,
    c: f.componentInstance,
    api: stubs,
    changed,
    activeId,
    itemsChangedCount: () => itemsChanged,
  };
}

const el = (f: { nativeElement: HTMLElement }) => f.nativeElement;
const applyButton = (f: { nativeElement: HTMLElement }) => el(f).querySelector<HTMLButtonElement>('.ai-proposal-apply')!;

afterEach(() => TestBed.resetTestingModule());

describe('ProjectAiProposalCard', () => {
  it('shows the line diff against the current description, with the target in the labels', () => {
    const { f, api } = setup(edit);
    expect(api.itemByNumber).toHaveBeenCalledWith(7, 1);
    const lines = Array.from(el(f).querySelectorAll('.ai-proposal-diff-line')).map((l) => l.getAttribute('data-kind'));
    expect(lines).toEqual(['same', 'del', 'add']);
    expect(applyButton(f).getAttribute('aria-label')).toBe('#7 の説明の編集を適用');
    expect(el(f).querySelector('[role="status"]')!.getAttribute('aria-live')).toBe('polite');
  });

  it('disables apply for an item the user cannot edit', () => {
    const { f } = setup(status, { itemByNumber: vi.fn(() => of(item({ canEdit: undefined }))) });
    expect(applyButton(f).disabled).toBe(true);
    expect(el(f).textContent).toContain(proposalCopy.notEditable);
  });

  it('disables apply when the item cannot be read, with a reason for 404 and others', () => {
    const notFound = setup(status, { itemByNumber: vi.fn(() => httpError(404)) });
    expect(applyButton(notFound.f).disabled).toBe(true);
    expect(el(notFound.f).textContent).toContain(proposalCopy.notFound);
    TestBed.resetTestingModule();
    const broken = setup(status, { itemByNumber: vi.fn(() => httpError(500)) });
    expect(el(broken.f).textContent).toContain(proposalCopy.loadFailed);
  });

  it('applies a status change: reads with the project, claims once, patches that item id', async () => {
    const { f, c, api, itemsChangedCount } = setup(status);
    const claim = new Subject<ProjectAIProposal>();
    api.updateProjectAIProposal.mockReturnValueOnce(claim);
    void c.apply();
    void c.apply();
    await flush();
    f.detectChanges();
    expect(applyButton(f).disabled).toBe(true);
    expect(api.updateProjectAIProposal).toHaveBeenCalledTimes(1);
    expect(api.updateProjectAIProposal).toHaveBeenCalledWith(1, 1, { state: 'applied' });
    claim.next({ ...status, state: 'applied' });
    claim.complete();
    await flush();
    expect(api.itemByNumber).toHaveBeenLastCalledWith(7, 1);
    expect(api.updateItem).toHaveBeenCalledWith(70, { columnId: 2 });
    expect(itemsChangedCount()).toBe(1);
    f.detectChanges();
    expect(el(f).textContent).toContain(proposalCopy.applied);
  });

  it('does not apply a stale description edit and shows the diff against the latest', async () => {
    const { f, c, api } = setup(edit);
    api.itemByNumber.mockReturnValue(of(item({ description: '目的\n別の人の手順' })));
    await c.apply();
    f.detectChanges();
    expect(api.updateProjectAIProposal).not.toHaveBeenCalled();
    expect(api.updateItem).not.toHaveBeenCalled();
    expect(el(f).textContent).toContain('提案のあとで説明が変わりました');
    expect(el(f).textContent).toContain('別の人の手順');
    expect(applyButton(f).disabled).toBe(true);
  });

  it('does not claim when the check read fails', async () => {
    const { c, api } = setup(status);
    api.itemByNumber.mockReturnValue(httpError(500));
    await c.apply();
    expect(api.updateProjectAIProposal).not.toHaveBeenCalled();
    expect(c.failure()).toBe(proposalCopy.loadFailed);
  });

  it('creates in the proposal Todo column with the project and records the number', async () => {
    const { c, api, changed, itemsChangedCount } = setup(create);
    expect(api.itemByNumber).not.toHaveBeenCalled();
    await c.apply();
    expect(api.createItem).toHaveBeenCalledWith({ title: '作る', description: '本文', columnId: 1, projectId: 1 });
    expect(api.updateProjectAIProposal).toHaveBeenLastCalledWith(1, 1, { state: 'applied', createdItemNumber: 12 });
    expect(changed.at(-1)!.createdItemNumber).toBe(12);
    expect(itemsChangedCount()).toBe(1);
  });

  it('applies the selected template draft ({{url}} cleared) on item_create', async () => {
    const { f, c, api } = setup(create, { listItemTemplates: vi.fn(() => of({ templates: [tpl()] })) });
    await flush();
    f.detectChanges();
    c.itemTemplates.onSelect('5');
    c.onItemTemplateApplied(c.itemTemplates.appliedFields());
    f.detectChanges();
    expect(c.draftTitle()).toBe('バグ: x');
    expect(c.draftDescription()).toBe('再現\n');
    await c.apply();
    expect(api.createItem).toHaveBeenCalledWith({ title: 'バグ: x', description: '再現\n', columnId: 1, projectId: 1 });
  });

  it('applyFromAuto creates from proposal fields and ignores the template draft', async () => {
    const slot = new ProposalUndoSlot();
    const { f, c, api } = setup(create, { listItemTemplates: vi.fn(() => of({ templates: [tpl()] })) });
    f.componentRef.setInput('undoSlot', slot);
    await flush();
    c.itemTemplates.onSelect('5');
    c.onItemTemplateApplied(c.itemTemplates.appliedFields());
    f.detectChanges();
    expect(await c.applyFromAuto()).toBe(true);
    expect(api.createItem).toHaveBeenCalledWith({ title: '作る', description: '本文', columnId: 1, projectId: 1 });
    expect(slot.peek()).toEqual({ kind: 'item_create', projectId: 1, itemId: 90 });
  });

  it('applyFromAuto snapshots columnId before claim for status_change', async () => {
    const slot = new ProposalUndoSlot();
    const { f, c, api } = setup(status, {
      itemByNumber: vi.fn(() => of(item({ columnId: 3 }))),
    });
    f.componentRef.setInput('undoSlot', slot);
    f.detectChanges();
    expect(await c.applyFromAuto()).toBe(true);
    expect(api.updateItem).toHaveBeenCalledWith(70, { columnId: 2 });
    expect(slot.peek()).toEqual({
      kind: 'status_change',
      projectId: 1,
      itemId: 70,
      itemNumber: 7,
      columnId: 3,
      appliedColumnId: 2,
    });
  });

  it('applyFromAuto snapshots description before claim for description_edit', async () => {
    const slot = new ProposalUndoSlot();
    const { f, c, api } = setup(edit, {
      itemByNumber: vi.fn(() => of(item({ description: '目的\n古い手順' }))),
    });
    f.componentRef.setInput('undoSlot', slot);
    f.detectChanges();
    expect(await c.applyFromAuto()).toBe(true);
    expect(api.updateItem).toHaveBeenCalledWith(70, { description: '目的\n新しい手順' });
    expect(slot.peek()).toEqual({
      kind: 'description_edit',
      projectId: 1,
      itemId: 70,
      description: '目的\n古い手順',
    });
  });

  it('restores proposal text when none is selected after a template', async () => {
    const { f, c, api } = setup(create, { listItemTemplates: vi.fn(() => of({ templates: [tpl()] })) });
    await flush();
    c.itemTemplates.onSelect('5');
    c.onItemTemplateApplied(c.itemTemplates.appliedFields());
    c.itemTemplates.onSelect('');
    c.onItemTemplateApplied(c.itemTemplates.appliedFields());
    f.detectChanges();
    expect(c.draftTitle()).toBe('作る');
    expect(c.draftDescription()).toBe('本文');
    await c.apply();
    expect(api.createItem).toHaveBeenCalledWith({ title: '作る', description: '本文', columnId: 1, projectId: 1 });
  });

  it('keeps apply with proposal text when the template list fails (L-002)', async () => {
    const { f, c, api } = setup(create, { listItemTemplates: vi.fn(() => httpError(500)) });
    await flush();
    f.detectChanges();
    expect(el(f).textContent).toContain(ITEM_TEMPLATE_LIST_LOAD_FAILURE);
    await c.apply();
    expect(api.createItem).toHaveBeenCalledWith({ title: '作る', description: '本文', columnId: 1, projectId: 1 });
  });

  it('falls back to proposal text when selectedId is missing from the list', async () => {
    const { c, api } = setup(create, { listItemTemplates: vi.fn(() => of({ templates: [tpl()] })) });
    await flush();
    c.itemTemplates.onSelect('5');
    c.onItemTemplateApplied(c.itemTemplates.appliedFields());
    expect(c.draftTitle()).toBe('バグ: x');
    c.itemTemplates.templates.set([]);
    await c.apply();
    expect(c.draftTitle()).toBe('作る');
    expect(c.draftDescription()).toBe('本文');
    expect(api.createItem).toHaveBeenCalledWith({ title: '作る', description: '本文', columnId: 1, projectId: 1 });
  });

  it('restores proposal draft when the selected template is removed from the list', async () => {
    const { f, c } = setup(create, { listItemTemplates: vi.fn(() => of({ templates: [tpl()] })) });
    await flush();
    c.itemTemplates.onSelect('5');
    c.onItemTemplateApplied(c.itemTemplates.appliedFields());
    expect(c.draftTitle()).toBe('バグ: x');
    c.itemTemplates.selectedId.set(null);
    c.itemTemplates.templates.set([]);
    f.detectChanges();
    await flush();
    expect(c.draftTitle()).toBe('作る');
    expect(c.draftDescription()).toBe('本文');
  });

  it('ignores a second apply while busy on item_create', async () => {
    const claim = new Subject<ProjectAIProposal>();
    const { c, api } = setup(create, {
      updateProjectAIProposal: vi.fn(() => claim as Observable<ProjectAIProposal>),
    });
    void c.apply();
    void c.apply();
    await flush();
    expect(api.updateProjectAIProposal).toHaveBeenCalledTimes(1);
    claim.next({ ...create, state: 'applied' });
    claim.complete();
    await flush();
  });

  it('keeps template selection after create fails and claim is released', async () => {
    const { f, c, api } = setup(create, {
      listItemTemplates: vi.fn(() => of({ templates: [tpl()] })),
      createItem: vi.fn(() => httpError(500, { message: '作成失敗' })),
    });
    await flush();
    c.itemTemplates.onSelect('5');
    c.onItemTemplateApplied(c.itemTemplates.appliedFields());
    expect(c.draftTitle()).toBe('バグ: x');
    await c.apply();
    f.detectChanges();
    expect(api.updateProjectAIProposal).toHaveBeenLastCalledWith(1, 1, { state: 'pending' });
    expect(c.itemTemplates.selectedId()).toBe(5);
    expect(c.draftTitle()).toBe('バグ: x');
  });

  it('blocks panel create while apply is busy (L-653)', async () => {
    const claim = new Subject<ProjectAIProposal>();
    const { c, api } = setup(
      create,
      {
        listItemTemplates: vi.fn(() => of({ templates: [] })),
        updateProjectAIProposal: vi.fn(() => claim as Observable<ProjectAIProposal>),
      },
      true,
    );
    await flush();
    void c.apply();
    await flush();
    expect(c.busy()).toBe(true);
    c.itemTemplates.createForm.setValue({
      name: 'n',
      titleTemplate: 't',
      descriptionTemplate: 'd',
    });
    c.itemTemplates.create(1, c.saving);
    expect(api.createItemTemplate).not.toHaveBeenCalled();
    claim.next({ ...create, state: 'applied' });
    claim.complete();
    await flush();
  });

  it('shows manage UI only for admin', async () => {
    const nonAdmin = setup(create);
    await flush();
    nonAdmin.f.detectChanges();
    expect(el(nonAdmin.f).textContent).not.toContain('テンプレート管理');
    TestBed.resetTestingModule();
    const admin = setup(create, {}, true);
    await flush();
    admin.f.detectChanges();
    expect(el(admin.f).textContent).not.toContain('テンプレート管理');
  });

  it('keeps a created proposal applied when recording the number fails', async () => {
    const calls: unknown[] = [];
    const { c } = setup(create, {
      updateProjectAIProposal: vi.fn((_p: number, _id: number, body: { state: string; createdItemNumber?: number }) => {
        calls.push(body);
        return body.createdItemNumber ? httpError(500) : of({ ...create, state: body.state });
      }),
    });
    await c.apply();
    expect(calls).toEqual([{ state: 'applied' }, { state: 'applied', createdItemNumber: 12 }]);
    expect(c.status()).toBe('#12 を作成しました（結果の記録に失敗しました）。');
  });

  it('releases the claim when the item API fails, and says so when releasing fails too', async () => {
    const failing = setup(status, { updateItem: vi.fn(() => httpError(403, { message: '権限がありません。' })) });
    await failing.c.apply();
    expect(failing.api.updateProjectAIProposal).toHaveBeenLastCalledWith(1, 1, { state: 'pending' });
    expect(failing.c.failure()).toBe('権限がありません。');
    expect(failing.itemsChangedCount()).toBe(0);
    TestBed.resetTestingModule();
    const both = setup(status, {
      updateItem: vi.fn(() => httpError(403, { message: '権限がありません。' })),
      updateProjectAIProposal: vi.fn((_p: number, _id: number, body: { state: string }) =>
        body.state === 'pending' ? httpError(500) : of({ ...status, state: body.state }),
      ),
    });
    await both.c.apply();
    expect(both.c.failure()).toBe(`権限がありません。${proposalCopy.releaseFailed}`);
  });

  it('takes the server proposal on 409 and does not call the item API on other claim failures', async () => {
    const taken = setup(status, {
      updateProjectAIProposal: vi.fn(() => httpError(409, { proposal: { ...status, state: 'dismissed' } })),
    });
    await taken.c.apply();
    expect(taken.changed.at(-1)!.state).toBe('dismissed');
    expect(taken.c.failure()).toBe(proposalCopy.alreadyHandled);
    expect(taken.api.updateItem).not.toHaveBeenCalled();
    TestBed.resetTestingModule();
    const broken = setup(status, { updateProjectAIProposal: vi.fn(() => httpError(500)) });
    await broken.c.apply();
    expect(broken.api.updateItem).not.toHaveBeenCalled();
    expect(broken.c.proposal().state).toBe('pending');
  });

  it('stops when the project changes during the apply (L-571)', async () => {
    const check = new Subject<Item>();
    const first = setup(status);
    first.api.itemByNumber.mockReturnValue(check as Observable<Item>);
    const done = first.c.apply();
    first.f.componentRef.setInput('projectId', 2);
    first.f.detectChanges();
    check.next(item());
    check.complete();
    await done;
    expect(first.api.updateProjectAIProposal).not.toHaveBeenCalled();
    TestBed.resetTestingModule();

    const body = new Subject<Item>();
    const second = setup(status, { updateItem: vi.fn(() => body as Observable<Item>) });
    const running = second.c.apply();
    await flush();
    second.f.componentRef.setInput('projectId', 2);
    second.f.detectChanges();
    body.error({ status: 500 });
    await running;
    expect(second.api.updateProjectAIProposal).toHaveBeenCalledTimes(1);
    expect(second.itemsChangedCount()).toBe(0);
  });

  it('dismisses', async () => {
    const { f, c, api } = setup(create);
    await c.dismiss();
    f.detectChanges();
    expect(api.updateProjectAIProposal).toHaveBeenCalledWith(1, 1, { state: 'dismissed' });
    expect(el(f).textContent).toContain(proposalCopy.dismissed);
    expect(el(f).querySelector('.ai-proposal-apply')).toBeNull();
  });

  it('blocks recurring apply when active project differs from chat project', async () => {
    const activeId = signal<number | null>(2);
    TestBed.resetTestingModule();
    const recurring: ProjectAIProposal = {
      ...base,
      kind: 'recurring_create',
      recurringName: '週次',
      title: '点検',
      cron: '0 9 * * 6',
      timezone: 'Asia/Tokyo',
      columnId: 1,
      columnName: 'Todo',
    };
    const stubs = {
      itemByNumber: vi.fn(() => of(item())),
      updateProjectAIProposal: vi.fn(() => of(recurring)),
      updateItem: vi.fn(() => of(item())),
      createItem: vi.fn(() => of(item({ id: 90, number: 12 }))),
      listItemTemplates: vi.fn(() => of({ templates: [] })),
      createItemTemplate: vi.fn(() => of(tpl())),
      listRecurringRules: vi.fn(() => of({ rules: [] })),
      createRecurringRule: vi.fn(() => of({ id: 8 })),
      patchRecurringRule: vi.fn(() => of({ id: 3 })),
      deleteRecurringRule: vi.fn(() => of(undefined)),
    };
    TestBed.configureTestingModule({
      imports: [ProjectAiProposalCard],
      providers: [
        provideRouter([]),
        { provide: Api, useValue: stubs },
        { provide: AuthSession, useValue: { user: signal({ id: 1 }), isAdmin: () => false } },
        { provide: ProjectSession, useValue: { activeId } },
      ],
    });
    const f = TestBed.createComponent(ProjectAiProposalCard);
    f.componentRef.setInput('proposal', recurring);
    f.componentRef.setInput('projectId', 1);
    f.detectChanges();
    await f.componentInstance.apply();
    expect(stubs.createRecurringRule).not.toHaveBeenCalled();
    expect(el(f).textContent).toContain(proposalCopy.recurringActiveMismatch);
  });

  it('auto-applies recurring_create with undo and records createdRecurringRuleId', async () => {
    const recurring: ProjectAIProposal = {
      ...base,
      kind: 'recurring_create',
      recurringName: '週次',
      title: '点検',
      cron: '0 9 * * 6',
      timezone: 'Asia/Tokyo',
      columnId: 1,
      columnName: 'Todo',
    };
    const slot = new ProposalUndoSlot();
    const { f, c, api, changed } = setup(recurring, {
      updateProjectAIProposal: vi.fn((_p: number, _id: number, body: { state: string; createdRecurringRuleId?: number }) =>
        of({ ...recurring, state: body.state, createdRecurringRuleId: body.createdRecurringRuleId }),
      ),
    });
    f.componentRef.setInput('undoSlot', slot);
    f.detectChanges();
    expect(await c.applyFromAuto()).toBe(true);
    expect(api.createRecurringRule).toHaveBeenCalledWith({
      name: '週次',
      title: '点検',
      description: '',
      cron: '0 9 * * 6',
      timezone: 'Asia/Tokyo',
      columnId: 1,
      enabled: true,
      projectId: 1,
    });
    expect(api.updateProjectAIProposal).toHaveBeenLastCalledWith(1, 1, {
      state: 'applied',
      createdRecurringRuleId: 8,
    });
    expect(slot.peek()).toEqual({ kind: 'recurring_create', ruleId: 8 });
    expect(changed.at(-1)!.createdRecurringRuleId).toBe(8);
  });

  it('does not apply stale recurring_set_enabled', async () => {
    const recurring: ProjectAIProposal = {
      ...base,
      kind: 'recurring_set_enabled',
      recurringName: '週次',
      title: '点検',
      recurringRuleId: 3,
      targetEnabled: false,
      baseEnabled: true,
    };
    const { f, c, api } = setup(recurring, {
      listRecurringRules: vi.fn(() =>
        of({
          rules: [
            {
              id: 3,
              projectId: 1,
              name: '週次',
              title: '点検',
              description: '',
              cron: '0 9 * * 6',
              timezone: 'Asia/Tokyo',
              columnId: 1,
              enabled: false,
              lastFiredAt: null,
              createdAt: '',
              updatedAt: '',
            },
          ],
        }),
      ),
    });
    await c.apply();
    f.detectChanges();
    expect(api.updateProjectAIProposal).not.toHaveBeenCalled();
    expect(el(f).textContent).toContain(proposalCopy.recurringEnabledStale);
  });

  it('copies each sourceImageId via server after item_create (manual apply)', async () => {
    const proposal: ProjectAIProposal = { ...create, sourceImageIds: [11, 22] };
    const { c, api } = setup(proposal, {
      attachmentsFromAIChatImages: vi.fn(() => of({ attached: 2, failed: 0 })),
    });
    await c.apply();
    expect(api.attachmentsFromAIChatImages).toHaveBeenCalledTimes(1);
    expect(api.attachmentsFromAIChatImages).toHaveBeenCalledWith(12, [11, 22], 1);
  });

  it('does not copy when sourceImageIds is empty', async () => {
    const { c, api } = setup(create);
    await c.apply();
    expect(api.attachmentsFromAIChatImages).not.toHaveBeenCalled();
  });

  it('keeps the item and shows attach failure separately (L-001)', async () => {
    const proposal: ProjectAIProposal = { ...create, sourceImageIds: [11] };
    const { c, api, f } = setup(proposal, {
      attachmentsFromAIChatImages: vi.fn(() => throwError(() => new Error('fail'))),
    });
    await c.apply();
    f.detectChanges();
    expect(api.createItem).toHaveBeenCalled();
    expect(c.failure()).toBe(attachImagesFailureMessage(1, 1));
    expect(c.status()).not.toContain('失敗');
  });

  it('shows the server reason when the whole attach request is rejected', async () => {
    const proposal: ProjectAIProposal = { ...create, sourceImageIds: [11] };
    const rejected = new HttpErrorResponse({ status: 503, error: { message: '添付ストレージが設定されていません。' } });
    const { c, f } = setup(proposal, {
      attachmentsFromAIChatImages: vi.fn(() => throwError(() => rejected)),
    });
    await c.apply();
    f.detectChanges();
    expect(c.failure()).toBe(
      '添付ストレージが設定されていません。 チャット画像の添付にすべて失敗しました。アイテムは作成済みです。',
    );
  });

  it('applyFromAuto uses the same chat image server-copy path', async () => {
    const proposal: ProjectAIProposal = { ...create, sourceImageIds: [5] };
    const { c, api } = setup(proposal);
    expect(await c.applyFromAuto()).toBe(true);
    expect(api.attachmentsFromAIChatImages).toHaveBeenCalledTimes(1);
    expect(api.attachmentsFromAIChatImages).toHaveBeenCalledWith(12, [5], 1);
  });

  it('does nothing more after it is destroyed during the apply', async () => {
    const claim = new Subject<ProjectAIProposal>();
    const { f, c, api, changed } = setup(status, { updateProjectAIProposal: vi.fn(() => claim as Observable<ProjectAIProposal>) });
    const running = c.apply();
    await flush();
    f.destroy();
    claim.next({ ...status, state: 'applied' });
    claim.complete();
    await running;
    expect(changed).toEqual([]);
    expect(api.updateItem).not.toHaveBeenCalled();
  });
});

describe('ProjectAiProposalCard: 列の追加', () => {
  afterEach(() => TestBed.resetTestingModule());
  const column: ProjectAIProposal = { ...base, kind: 'column_create', columnName: '保留' };

  it('このプロジェクトに追加され削除できないことを出す', () => {
    const { f } = setup(column);
    expect(f.nativeElement.textContent).toContain('列の追加: 保留');
    expect(f.nativeElement.textContent).toContain('このプロジェクトに追加されます。追加した列は削除できません。');
  });

  it('適用すると、確保してから列を作る。アイテムは読まない', async () => {
    const { f, c, api } = setup(column);
    await c.apply();
    f.detectChanges();
    expect(api.updateProjectAIProposal).toHaveBeenCalledExactlyOnceWith(1, 1, { state: 'applied' });
    expect(api.createColumn).toHaveBeenCalledExactlyOnceWith('保留', 1);
    expect(api.updateProjectAIProposal.mock.invocationCallOrder[0]).toBeLessThan(api.createColumn.mock.invocationCallOrder[0]);
    expect(api.itemByNumber).not.toHaveBeenCalled();
    expect(f.nativeElement.textContent).toContain('列を追加しました。');
  });

  it('列の API が失敗したら、pending に戻して理由を出す', async () => {
    const { f, c, api } = setup(column, {
      createColumn: vi.fn(() =>
        throwError(() => new HttpErrorResponse({ status: 409, error: { message: '同じ名前の列がすでにあります。' } })),
      ),
    });
    await c.apply();
    f.detectChanges();
    expect(api.updateProjectAIProposal).toHaveBeenLastCalledWith(1, 1, { state: 'pending' });
    expect(f.nativeElement.textContent).toContain('同じ名前の列がすでにあります。');
  });

  it('確保できなければ列を作らない', async () => {
    const { c, api } = setup(column, {
      updateProjectAIProposal: vi.fn(() => httpError(409, { proposal: { ...column, state: 'applied' } })),
    });
    await c.apply();
    expect(api.createColumn).not.toHaveBeenCalled();
  });
});

describe('ProjectAiProposalCard: 適用中の中断と取り消しの記録', () => {
  afterEach(() => TestBed.resetTestingModule());

  async function applyWhileInterrupted(interrupt: (slot: ProposalUndoSlot, destroy: () => void) => void) {
    const slot = new ProposalUndoSlot();
    const done = new Subject<Item>();
    const { f, c, api } = setup(status, { updateItem: vi.fn(() => done) });
    f.componentRef.setInput('undoSlot', slot);
    f.detectChanges();
    const applied = c.applyFromAuto();
    await flush();
    expect(api.updateItem).toHaveBeenCalled();
    interrupt(slot, () => f.destroy());
    done.next(item());
    done.complete();
    await applied;
    return slot;
  }

  it('API が成功した分は、カードが破棄された後でも記録する', async () => {
    const slot = await applyWhileInterrupted((_slot, destroy) => destroy());
    expect(slot.peek()?.kind).toBe('status_change');
  });

  it('取り消し対象を空にした後は記録しない', async () => {
    const slot = await applyWhileInterrupted((s) => s.clear());
    expect(slot.peek()).toBeNull();
  });
});
