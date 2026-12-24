import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api, RecurringRule } from './api';
import type { UserPublic } from './auth';
import { AuthSession } from './auth-session';
import { resolvePageKind } from './header-menu';
import { ProjectSession } from './project-session';
import { RecurringPage } from './recurring';
import { RecurringSession } from './recurring-session';
import { stubDialog } from './test/dialog-stub';

function rule(partial: Partial<RecurringRule> & Pick<RecurringRule, 'id' | 'name'>): RecurringRule {
  return {
    projectId: 1,
    title: partial.title ?? partial.name,
    description: '',
    cron: '0 9 * * 1',
    timezone: 'Asia/Tokyo',
    columnId: 1,
    enabled: true,
    lastFiredAt: null,
    createdAt: '2026-11-01T00:00:00.000Z',
    updatedAt: '2026-11-01T00:00:00.000Z',
    intervalWeeks: 1,
    intervalStart: null,
    ...partial,
  };
}

describe('Api recurring-rules client', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
  });

  it('uses list/create/patch/delete paths and bodies', async () => {
    const { provideHttpClient } = await import('@angular/common/http');
    const { provideHttpClientTesting, HttpTestingController } = await import(
      '@angular/common/http/testing'
    );
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    const api = TestBed.inject(Api);
    const http = TestBed.inject(HttpTestingController);

    api.listRecurringRules().subscribe();
    const list = http.expectOne('/api/recurring-rules');
    expect(list.request.method).toBe('GET');
    list.flush({ rules: [] });

    api
      .createRecurringRule({
        name: '週次',
        title: 'ライブラリのアップデート',
        cron: '0 9 * * 1',
        columnId: 2,
      })
      .subscribe();
    const create = http.expectOne('/api/recurring-rules');
    expect(create.request.method).toBe('POST');
    expect(create.request.body).toEqual({
      name: '週次',
      title: 'ライブラリのアップデート',
      cron: '0 9 * * 1',
      columnId: 2,
    });
    create.flush(rule({ id: 1, name: '週次' }), { status: 201, statusText: 'Created' });

    api.patchRecurringRule(1, { enabled: false }).subscribe();
    const patch = http.expectOne('/api/recurring-rules/1');
    expect(patch.request.method).toBe('PATCH');
    expect(patch.request.body).toEqual({ enabled: false });
    patch.flush(rule({ id: 1, name: '週次', enabled: false }));

    api.deleteRecurringRule(1).subscribe();
    const del = http.expectOne('/api/recurring-rules/1');
    expect(del.request.method).toBe('DELETE');
    del.flush(null);
    http.verify();
  });
});

describe('Recurring page', () => {
  let restoreDialog: () => void;

  beforeEach(() => {
    restoreDialog = stubDialog();
  });

  afterEach(() => {
    restoreDialog();
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(apiOverrides: Record<string, unknown> = {}) {
    const api = {
      listRecurringRules: vi.fn(() =>
        of({ rules: [rule({ id: 7, name: '週次ライブラリ', title: 'ライブラリのアップデート' })] }),
      ),
      createRecurringRule: vi.fn((body: unknown) =>
        of(rule({ id: 8, name: '新規', ...(body as object) })),
      ),
      patchRecurringRule: vi.fn((id: number, patch: Partial<RecurringRule>) =>
        of(rule({ id, name: '週次ライブラリ', title: 'ライブラリのアップデート', ...patch })),
      ),
      deleteRecurringRule: vi.fn(() => of(undefined)),
      board: vi.fn(() =>
        of({
          columns: [
            { id: 1, name: 'Todo', position: 0 },
            { id: 2, name: 'Doing', position: 1 },
          ],
          items: [],
          settings: { cardLayout: 'pack', activeProjectId: 1 },
        }),
      ),
      ...apiOverrides,
    };
    TestBed.configureTestingModule({
      imports: [RecurringPage],
      providers: [
        provideRouter([{ path: 'recurring', component: RecurringPage }]),
        { provide: Api, useValue: api },
        RecurringSession,
      ],
    });
    const f = TestBed.createComponent(RecurringPage);
    const projectSession = TestBed.inject(ProjectSession);
    projectSession.activeId.set(1);
    projectSession.bootstrapped.set(true);
    f.detectChanges();
    return {
      f,
      projectSession,
      listRecurringRules: api.listRecurringRules as ReturnType<typeof vi.fn>,
      patchRecurringRule: api.patchRecurringRule as ReturnType<typeof vi.fn>,
      deleteRecurringRule: api.deleteRecurringRule as ReturnType<typeof vi.fn>,
      createRecurringRule: api.createRecurringRule as ReturnType<typeof vi.fn>,
    };
  }

  it('loads columns from boardMeta and never requests the full board (#118)', () => {
    const board = vi.fn(() => {
      throw new Error('GET /api/board must not be used by the recurring page');
    });
    const boardMeta = vi.fn(() =>
      of({
        columns: [
          { id: 1, name: 'Todo', position: 0 },
          { id: 2, name: 'Doing', position: 1 },
        ],
        settings: { cardLayout: 'pack', activeProjectId: 1 },
      }),
    );
    const { f } = setup({ board, boardMeta });
    expect(boardMeta).toHaveBeenCalled();
    expect(board).not.toHaveBeenCalled();
    f.destroy();
  });

  it('asks for the columns of the project on screen, and offers none of the project before', () => {
    const held = new Subject<{ columns: { id: number; name: string; position: number }[] }>();
    const boardMeta = vi.fn((projectId?: number) =>
      projectId === 1 ? of({ columns: [{ id: 1, name: 'Todo', position: 0 }] }) : held,
    );
    const { f, projectSession } = setup({ boardMeta });
    expect(boardMeta.mock.calls).toEqual([[1]]);
    expect(f.componentInstance.columns().map((c) => c.id)).toEqual([1]);
    projectSession.activeId.set(2);
    f.componentInstance.reloadForProjectSwitch();
    expect(boardMeta).toHaveBeenLastCalledWith(2);
    expect(f.componentInstance.columns()).toEqual([]);
    held.next({ columns: [{ id: 21, name: 'Todo', position: 0 }] });
    expect(f.componentInstance.columns().map((c) => c.id)).toEqual([21]);
    f.destroy();
  });

  it('styles only the add-rule and save buttons as primary (#256)', () => {
    const { f } = setup();
    const primary = () =>
      [...f.nativeElement.querySelectorAll('button.primary')].map((b) =>
        (b as HTMLButtonElement).textContent?.trim(),
      );
    expect(primary()).toEqual(['ルールを追加']);
    const add = [...f.nativeElement.querySelectorAll('button.primary')].find(
      (b) => (b as HTMLButtonElement).textContent?.trim() === 'ルールを追加',
    ) as HTMLButtonElement;
    add.click();
    f.detectChanges();
    // The editor form (with the save button) is rendered only while it is open.
    expect(primary()).toEqual(['ルールを追加', '保存']);
    f.destroy();
  });

  it('toggles the enabled control when the label text is clicked (#257)', () => {
    const { f } = setup();
    const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('ルールを追加'),
    ) as HTMLButtonElement;
    addBtn.click();
    f.detectChanges();
    const label = f.nativeElement.querySelector('label.checkbox-row') as HTMLLabelElement;
    // The checkbox sits inside the label, so clicking the "有効" text toggles it.
    expect(label.querySelectorAll('input[type="checkbox"]')).toHaveLength(1);
    expect(f.componentInstance.form.controls.enabled.value).toBe(true);
    label.click();
    f.detectChanges();
    expect(f.componentInstance.form.controls.enabled.value).toBe(false);
    label.click();
    f.detectChanges();
    expect(f.componentInstance.form.controls.enabled.value).toBe(true);
    f.destroy();
  });

  it('says on a trial that rules are not run', () => {
    const { f } = setup();
    const text = () => (f.nativeElement as HTMLElement).querySelector('.page-heading')!.textContent;
    expect(text()).toContain('自動起票します');
    TestBed.inject(AuthSession).user.set({ id: 9, trialEndsAt: '2099-01-01T00:00:00Z' } as UserPublic);
    f.detectChanges();
    expect(text()).toContain('お試しでは、自動起票されません。');
    expect(text()).not.toContain('自動起票します');
  });

  describe('cron label (#260)', () => {
    const metas = (f: { nativeElement: HTMLElement }) =>
      [...f.nativeElement.querySelectorAll('.recurring-row .recurring-meta')] as HTMLElement[];
    const text = (el: Element) => (el.textContent ?? '').replace(/\s+/g, ' ').trim();

    it('shows a Japanese label with the timezone and column, and keeps the raw cron in the tooltip', () => {
      const { f } = setup({
        listRecurringRules: vi.fn(() =>
          of({ rules: [rule({ id: 1, name: '週次', cron: '0 9 * * 1' })] }),
        ),
      });
      const [meta] = metas(f);
      expect(text(meta)).toBe('毎週月曜 9:00 · Asia/Tokyo · Todo');
      expect(meta.textContent).not.toContain('0 9 * * 1');
      expect(meta.querySelector('[title]')?.getAttribute('title')).toBe('0 9 * * 1');
      f.destroy();
    });

    it('shows the raw cron without a tooltip when it cannot be converted', () => {
      const { f } = setup({
        listRecurringRules: vi.fn(() =>
          of({ rules: [rule({ id: 2, name: '五分', cron: '*/5 * * * *' })] }),
        ),
      });
      const [meta] = metas(f);
      expect(text(meta)).toBe('*/5 * * * * · Asia/Tokyo · Todo');
      expect(meta.querySelector('[title]')).toBeNull();
      f.destroy();
    });

    it('shows the week interval after the cron label (隔週)', () => {
      const { f } = setup({
        listRecurringRules: vi.fn(() =>
          of({
            rules: [
              rule({ id: 1, name: '隔週', cron: '0 9 * * 6', intervalWeeks: 2, intervalStart: '2026-12-21' }),
              rule({ id: 2, name: '3週', cron: '0 9 * * 6', intervalWeeks: 3 }),
            ],
          }),
        ),
      });
      expect(metas(f).map(text)).toEqual([
        '毎週土曜 9:00 · 隔週（2026-12-21 の週から） · Asia/Tokyo · Todo',
        '毎週土曜 9:00 · 3週ごと · Asia/Tokyo · Todo',
      ]);
      f.destroy();
    });

    it('converts each row on its own', () => {
      const { f } = setup({
        listRecurringRules: vi.fn(() =>
          of({
            rules: [
              rule({ id: 1, name: '週次', cron: '0 9 * * 1' }),
              rule({ id: 2, name: '五分', cron: '*/5 * * * *' }),
              rule({ id: 3, name: '月次', cron: '30 18 1 * *', timezone: 'UTC', columnId: 2 }),
            ],
          }),
        ),
      });
      expect(metas(f).map(text)).toEqual([
        '毎週月曜 9:00 · Asia/Tokyo · Todo',
        '*/5 * * * * · Asia/Tokyo · Todo',
        '毎月1日 18:30 · UTC · Doing',
      ]);
      expect(
        metas(f).map((m) => m.querySelector('[title]')?.getAttribute('title') ?? null),
      ).toEqual(['0 9 * * 1', null, '30 18 1 * *']);
      f.destroy();
    });
  });

  it('keeps the raw cron in the edit dialog input even when the list shows a Japanese label (#260)', () => {
    const { f } = setup({
      listRecurringRules: vi.fn(() =>
        of({ rules: [rule({ id: 1, name: '週次', cron: '0 9 * * 1' })] }),
      ),
    });
    const edit = [...f.nativeElement.querySelectorAll('button')].find(
      (b: HTMLButtonElement) => b.textContent?.trim() === '編集',
    ) as HTMLButtonElement;
    edit.click();
    f.detectChanges();
    const input = f.nativeElement.querySelector('#recurring-cron') as HTMLInputElement;
    expect(input.value).toBe('0 9 * * 1');
    f.destroy();
  });

  it('shows empty only on successful zero-rule GET', () => {
    const { f } = setup({ listRecurringRules: vi.fn(() => of({ rules: [] })) });
    expect(f.nativeElement.textContent).toContain('繰り返しルールはまだありません');
    f.destroy();
  });

  it('merges a created rule onto an empty list after successful save', () => {
    const { f } = setup({
      listRecurringRules: vi.fn(() => of({ rules: [] })),
      createRecurringRule: vi.fn(() =>
        of(rule({ id: 99, name: '追加ルール', title: '追加タイトル' })),
      ),
    });
    const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('ルールを追加'),
    ) as HTMLButtonElement;
    addBtn.click();
    f.detectChanges();
    f.componentInstance.form.setValue({
      name: '追加ルール',
      title: '追加タイトル',
      description: '',
      cron: '0 9 * * 1',
      timezone: 'Asia/Tokyo',
      columnId: 1,
      enabled: true,
      intervalWeeks: 1,
      intervalStart: '',
    });
    f.componentInstance.save();
    f.detectChanges();
    const text = f.nativeElement.textContent as string;
    expect(text).not.toContain('繰り返しルールはまだありません');
    expect(text).toContain('追加ルール');
    expect(text).toContain('追加タイトル');
    expect(f.componentInstance.editorOpen()).toBe(false);
    f.destroy();
  });

  it('shows error and not empty copy when GET fails', () => {
    const { f } = setup({
      listRecurringRules: vi.fn(() => throwError(() => ({ status: 500 }))),
    });
    const text = f.nativeElement.textContent as string;
    expect(text).not.toContain('繰り返しルールはまだありません');
    expect(text).toMatch(/失敗|エラー|読み込み|通信/);
    f.destroy();
  });

  it('shows weekStart and date placeholders in create editor hints', () => {
    const { f } = setup({ listRecurringRules: vi.fn(() => of({ rules: [] })) });
    const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('ルールを追加'),
    ) as HTMLButtonElement;
    addBtn.click();
    f.detectChanges();
    const hints = [...f.nativeElement.querySelectorAll('.recurring-date-hint')]
      .map((el) => el.textContent ?? '')
      .join('\n');
    expect(hints).toContain('{{weekStart}}');
    expect(hints).toContain('{{date}}');
    expect(hints.split('{{weekStart}}').length).toBeGreaterThan(2);
    f.destroy();
  });

  describe('date placeholder hint (#261)', () => {
    const squash = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();
    const openCreate = () => {
      const { f } = setup({ listRecurringRules: vi.fn(() => of({ rules: [] })) });
      const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
        b.textContent?.includes('ルールを追加'),
      ) as HTMLButtonElement;
      addBtn.click();
      f.detectChanges();
      const dialog = f.nativeElement.querySelector('dialog[open]') as HTMLElement | null;
      expect(dialog).not.toBeNull();
      const hints = dialog!.querySelectorAll('.recurring-date-hint');
      return { f, hints: [...hints] as HTMLElement[] };
    };

    it('has two .recurring-date-hint elements in the dialog', () => {
      const { f, hints } = openCreate();
      expect(hints).toHaveLength(2);
      f.destroy();
    });

    it('lists the four items in the title hint', () => {
      const { f, hints } = openCreate();
      expect([...hints[0].querySelectorAll('ul > li')].map((li) => squash(li.textContent))).toEqual(
        [
          '{{weekStart}}：その週の日曜日',
          '{{date}}：起票日',
          '例：週次レビュー {{weekStart}}',
          '未知の {{...}} はそのまま残ります',
        ],
      );
      f.destroy();
    });

    it('does not put the title hint inside a paragraph', () => {
      const { f, hints } = openCreate();
      expect(hints[0].closest('p')).toBeNull();
      f.destroy();
    });

    it('shows the heading outside the list in the title hint', () => {
      const { f, hints } = openCreate();
      const withoutList = hints[0].cloneNode(true) as HTMLElement;
      withoutList.querySelector('ul')?.remove();
      expect(squash(withoutList.textContent)).toBe(
        '日付プレースホルダ（起票時にルールのタイムゾーンで展開）',
      );
      f.destroy();
    });

    it('wraps each placeholder and the example in <code>', () => {
      const { f, hints } = openCreate();
      const codes = [...hints[0].querySelectorAll('li')].map((li) =>
        [...li.querySelectorAll('code')].map((c) => squash(c.textContent)),
      );
      expect(codes).toEqual([
        ['{{weekStart}}'],
        ['{{date}}'],
        ['週次レビュー {{weekStart}}'],
        ['{{...}}'],
      ]);
      f.destroy();
    });

    it('does not keep the old sentence in the title hint', () => {
      const { f, hints } = openCreate();
      const text = squash(hints[0].textContent);
      expect(text).not.toContain('ルール TZ');
      expect(text).not.toContain('（その週の日曜）');
      f.destroy();
    });

    it('keeps the description hint text and has no list', () => {
      const { f, hints } = openCreate();
      const description = hints[1];
      expect(description.querySelector('ul')).toBeNull();
      expect(squash(description.textContent)).toBe(
        '説明でも {{weekStart}}・ {{date}} が使えます（run 時のみ・ルール TZ。未知の {{...}} はそのまま残ります）。',
      );
      f.destroy();
    });
  });

  it('applies textLimit on name/title/description like board forms', () => {
    const { f } = setup({ listRecurringRules: vi.fn(() => of({ rules: [] })) });
    const form = f.componentInstance.form;
    form.controls.name.setValue('x'.repeat(81));
    expect(form.controls.name.invalid).toBe(true);
    form.controls.title.setValue('y'.repeat(201));
    expect(form.controls.title.invalid).toBe(true);
    form.controls.description.setValue('z'.repeat(10001));
    expect(form.controls.description.invalid).toBe(true);
    form.controls.name.setValue('ok');
    form.controls.title.setValue('ok');
    form.controls.description.setValue('ok');
    expect(form.controls.name.valid).toBe(true);
    expect(form.controls.title.valid).toBe(true);
    expect(form.controls.description.valid).toBe(true);
    f.destroy();
  });

  it('disables add when list failed (rules null)', () => {
    const { f } = setup({
      listRecurringRules: vi.fn(() => throwError(() => ({ status: 500 }))),
    });
    const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('ルールを追加'),
    ) as HTMLButtonElement;
    expect(addBtn.disabled).toBe(true);
    f.destroy();
  });

  it('shows actionError inside editor dialog on save failure (L-001)', () => {
    const { f } = setup({
      listRecurringRules: vi.fn(() => of({ rules: [] })),
      createRecurringRule: vi.fn(() => throwError(() => ({ status: 400 }))),
    });
    const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('ルールを追加'),
    ) as HTMLButtonElement;
    addBtn.click();
    f.detectChanges();
    f.componentInstance.form.setValue({
      name: 'n',
      title: 't',
      description: '',
      cron: '0 9 * * 1',
      timezone: 'Asia/Tokyo',
      columnId: 1,
      enabled: true,
      intervalWeeks: 1,
      intervalStart: '',
    });
    f.componentInstance.save();
    f.detectChanges();
    expect(f.componentInstance.editorOpen()).toBe(true);
    const dialog = f.nativeElement.querySelector('dialog[open], dialog.modal-backdrop');
    expect(dialog?.textContent ?? '').toMatch(/失敗|エラー|保存|通信|できません/);
    f.destroy();
  });

  it('documents card examples in help without seeding rules', () => {
    const { f } = setup({ listRecurringRules: vi.fn(() => of({ rules: [] })) });
    const text = f.nativeElement.textContent as string;
    expect(text).toContain('ライブラリのアップデート');
    expect(text).toContain('リファクタリング');
    expect(text).toContain('API Doc');
    expect(text).toContain('0 9 * * 1');
    expect(text).toContain('繰り返しルールはまだありません');
    f.destroy();
  });

  it('toggles enabled via PATCH and reflects success; failure keeps prior state', () => {
    const { f, patchRecurringRule } = setup();
    const toggle = f.nativeElement.querySelector(
      '[aria-label="週次ライブラリ の有効／無効を切替"]',
    ) as HTMLButtonElement;
    toggle.click();
    f.detectChanges();
    expect(patchRecurringRule).toHaveBeenCalledWith(7, { enabled: false });
    expect(f.nativeElement.textContent).toContain('無効');
    f.destroy();
  });

  it('edits a rule via PATCH and reflects the new name/title on the list (#312)', () => {
    const { f, patchRecurringRule } = setup();
    const edit = [...f.nativeElement.querySelectorAll('button')].find(
      (b: HTMLButtonElement) => b.textContent?.trim() === '編集',
    ) as HTMLButtonElement;
    edit.click();
    f.detectChanges();
    expect(f.componentInstance.form.controls.intervalWeeks.value).toBe(1);
    expect(f.componentInstance.form.controls.intervalStart.value).toBe('');
    f.componentInstance.form.patchValue({
      name: '編集後名称',
      title: '編集後タイトル',
      intervalWeeks: 2,
      intervalStart: '2026-12-21',
    });
    f.componentInstance.save();
    f.detectChanges();
    expect(patchRecurringRule).toHaveBeenCalledWith(
      7,
      expect.objectContaining({
        name: '編集後名称',
        title: '編集後タイトル',
        intervalWeeks: 2,
        intervalStart: '2026-12-21',
      }),
    );
    const text = f.nativeElement.textContent as string;
    expect(text).toContain('編集後名称');
    expect(text).toContain('編集後タイトル');
    expect(f.componentInstance.editorOpen()).toBe(false);
    f.destroy();
  });

  it('does not treat failed enabled toggle as success', () => {
    const pending = new Subject<RecurringRule>();
    const { f, patchRecurringRule } = setup({
      patchRecurringRule: vi.fn(() => pending.asObservable()),
      listRecurringRules: vi.fn(() =>
        of({ rules: [rule({ id: 7, name: '週次ライブラリ', enabled: true })] }),
      ),
    });
    (
      f.nativeElement.querySelector(
        '[aria-label="週次ライブラリ の有効／無効を切替"]',
      ) as HTMLButtonElement
    ).click();
    expect(patchRecurringRule).toHaveBeenCalledWith(7, { enabled: false });
    pending.error({ status: 500 });
    f.detectChanges();
    const session = TestBed.inject(RecurringSession);
    expect(session.rules()?.[0]?.enabled).toBe(true);
    expect(
      (
        f.nativeElement.querySelector(
          '[aria-label="週次ライブラリ の有効／無効を切替"]',
        ) as HTMLButtonElement
      ).textContent,
    ).toContain('無効化');
    f.destroy();
  });

  it('disables editor controls while busy (L-879)', () => {
    const pending = new Subject<RecurringRule>();
    const { f } = setup({
      createRecurringRule: vi.fn(() => pending.asObservable()),
      listRecurringRules: vi.fn(() => of({ rules: [] })),
    });
    (f.nativeElement.querySelector('button') as HTMLButtonElement).click(); // ルールを追加 — first primary may vary
    const addBtn = [...f.nativeElement.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('ルールを追加'),
    ) as HTMLButtonElement;
    addBtn.click();
    f.detectChanges();
    f.componentInstance.form.setValue({
      name: 'n',
      title: 't',
      description: '',
      cron: '0 9 * * 1',
      timezone: 'Asia/Tokyo',
      columnId: 1,
      enabled: true,
      intervalWeeks: 1,
      intervalStart: '',
    });
    f.componentInstance.save();
    f.detectChanges();
    expect(f.componentInstance.busy()).toBe(true);
    const submit = f.nativeElement.querySelector(
      'button[type="submit"]',
    ) as HTMLButtonElement;
    expect(submit.disabled).toBe(true);
    const fieldset = f.nativeElement.querySelector('fieldset') as HTMLFieldSetElement;
    expect(fieldset.disabled).toBe(true);
    pending.next(rule({ id: 9, name: 'n' }));
    pending.complete();
    f.destroy();
  });

  it('blocks re-entrant save/delete/toggle with sync lock (L-653)', () => {
    const pending = new Subject<RecurringRule>();
    const { f, patchRecurringRule } = setup({
      patchRecurringRule: vi.fn(() => pending.asObservable()),
    });
    const c = f.componentInstance;
    c.toggleEnabled(rule({ id: 7, name: '週次ライブラリ' }));
    c.toggleEnabled(rule({ id: 7, name: '週次ライブラリ' }));
    c.save();
    expect(patchRecurringRule).toHaveBeenCalledTimes(1);
    pending.next(rule({ id: 7, name: '週次ライブラリ', enabled: false }));
    pending.complete();
    f.destroy();
  });

  it('ignores key repeat and double-click on delete confirm (L-408)', () => {
    const { f, deleteRecurringRule } = setup();
    (
      f.nativeElement.querySelector('[aria-label="週次ライブラリ を削除"]') as HTMLButtonElement
    ).click();
    f.detectChanges();
    expect(f.nativeElement.querySelector('#recurring-delete-title')).toBeTruthy();

    const confirmBtn = f.nativeElement.querySelector(
      '[aria-label="週次ライブラリ を削除する"]',
    ) as HTMLButtonElement;
    confirmBtn.dispatchEvent(
      new MouseEvent('click', { bubbles: true, cancelable: true, detail: 2 }),
    );
    f.detectChanges();
    expect(deleteRecurringRule).not.toHaveBeenCalled();

    confirmBtn.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, repeat: true }),
    );
    f.detectChanges();
    expect(deleteRecurringRule).not.toHaveBeenCalled();

    confirmBtn.click();
    f.detectChanges();
    expect(deleteRecurringRule).toHaveBeenCalledWith(7);
    f.destroy();
  });

  it('replaces list on project switch and ignores stale mutations', () => {
    const pending = new Subject<RecurringRule>();
    const { f, projectSession, listRecurringRules, patchRecurringRule } = setup({
      patchRecurringRule: vi.fn(() => pending.asObservable()),
    });
    (
      f.nativeElement.querySelector(
        '[aria-label="週次ライブラリ の有効／無効を切替"]',
      ) as HTMLButtonElement
    ).click();
    expect(patchRecurringRule).toHaveBeenCalled();

    listRecurringRules.mockReturnValueOnce(
      of({ rules: [rule({ id: 9, name: '他PJ', title: '他' })] }),
    );
    projectSession.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    pending.next(rule({ id: 7, name: '週次ライブラリ', enabled: false }));
    pending.complete();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('他PJ');
    expect(f.nativeElement.textContent).not.toContain('週次ライブラリ');
    f.destroy();
  });
});

describe('Recurring page entry', () => {
  it('resolvePageKind(/recurring) is board (card142)', () => {
    expect(resolvePageKind('/recurring')).toBe('board');
  });

  it('has /recurring route with authGuard', async () => {
    const { routes } = await import('./app.routes');
    const route = routes.find((r) => r.path === 'recurring');
    expect(route).toBeTruthy();
    expect(route?.canActivate).toBeTruthy();
  });
});
