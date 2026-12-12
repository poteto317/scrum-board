import { WritableSignal } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Backlog } from './backlog';
import { Board } from './board';
import { COPY_COMMAND_SUCCESS } from './command-template';
import { ProjectSession } from './project-session';

/** #326: the board's DOM wiring of the add forms and the command menu, fixed before splitting. */
const columns = [{ id: 1, name: 'Todo', position: 0 }];
const card = {
  id: 10,
  number: 5,
  projectId: 1,
  columnId: 1,
  title: 'Card',
  description: '',
  position: 0,
};
const commandTemplates = [
  { id: 1, name: 'one', template: 'a' },
  { id: 2, name: 'two', template: 'b' },
];

const makeApi = () => ({
  backlog: () => of({ items: [card] }),
  board: () => of({ columns, items: [card], settings: { cardLayout: 'pack', activeProjectId: 1 } }),
  createColumn: vi.fn(() => new Subject<never>()),
  createItem: vi.fn(() => new Subject<never>()),
  listCommandTemplates: () => of({ templates: [] }),
  listItemTemplates: () =>
    of({
      templates: [{ id: 3, name: 'bug', titleTemplate: '[bug] ', descriptionTemplate: 'steps' }],
    }),
  listItemCommandTemplatesByNumber: vi.fn(() => of({ templates: commandTemplates })),
  listLabels: vi.fn(() => of({ labels: [{ id: 7, name: 'ui', color: 'red' }] })),
  listFilter: () =>
    of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
  putListFilter: (f: unknown) => of(f),
});

describe('Board split wiring (#326)', () => {
  let api: ReturnType<typeof makeApi>;
  let f: ComponentFixture<Board>;
  let restoreDialog: () => void;

  beforeEach(() => {
    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
      showModal?: () => void;
      close?: () => void;
    };
    const { showModal, close } = proto;
    proto.showModal = function () {
      this.open = true;
    };
    proto.close = function () {
      this.open = false;
    };
    restoreDialog = () => {
      proto.showModal = showModal;
      proto.close = close;
    };
    api = makeApi();
  });

  afterEach(() => {
    f.destroy();
    TestBed.resetTestingModule();
    restoreDialog();
    vi.unstubAllGlobals();
  });

  async function settle() {
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
  }
  async function render() {
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    TestBed.inject(ProjectSession).activeId.set(1);
    f = TestBed.createComponent(Board);
    await settle();
  }
  const q = <T extends Element = HTMLElement>(selector: string) =>
    f.nativeElement.querySelector(selector) as T;
  async function type(selector: string, value: string) {
    const input = q<HTMLInputElement>(selector);
    input.value = value;
    input.dispatchEvent(new Event('input'));
    await settle();
  }
  async function submit() {
    q<HTMLFormElement>('.modal form').dispatchEvent(new Event('submit'));
    await settle();
  }
  async function openItemForm() {
    f.componentInstance.openItem();
    await settle();
  }

  it('submits the column form', async () => {
    await render();
    q<HTMLButtonElement>('.add-column-tile').click();
    await settle();
    await type('#column-name', ' Review ');
    await submit();
    expect(api.createColumn).toHaveBeenCalledWith('Review');
    expect(q('.modal .form-actions button').textContent).toContain('追加中…');
  });

  it('shows the column name error on an empty submit', async () => {
    await render();
    q<HTMLButtonElement>('.add-column-tile').click();
    await settle();
    await submit();
    expect(q('.modal .form-error').textContent).toContain('列名を1〜60文字で入力してください。');
    expect(api.createColumn).not.toHaveBeenCalled();
  });

  it('shows the title error, the save in progress and the failure of the item form', async () => {
    const pending = new Subject<never>();
    api.createItem.mockReturnValue(pending);
    await render();
    await openItemForm();
    await submit();
    expect(q('.modal .form-error').textContent).toContain(
      'タイトルを1〜200文字で入力してください。',
    );
    await type('#card-title', 'T');
    await submit();
    const button = q<HTMLButtonElement>('.modal .form-actions button');
    expect(button.disabled).toBe(true);
    expect(button.textContent).toContain('追加中…');
    pending.error({ error: { message: '失敗しました' } });
    await settle();
    expect(q('.modal [role="alert"]').textContent).toContain('失敗しました');
    expect(button.disabled).toBe(false);
  });

  it('disables the attachment controls while a file is read and shows the hint', async () => {
    await render();
    await openItemForm();
    const pending = f.componentInstance.createPending as unknown as {
      _pendingBusy: WritableSignal<boolean>;
      _pendingHint: WritableSignal<string>;
    };
    pending._pendingBusy.set(true);
    pending._pendingHint.set('読み込めません');
    await settle();
    expect(q<HTMLInputElement>('.create-pending-attach input').disabled).toBe(true);
    expect(q<HTMLButtonElement>('.modal .form-actions button').disabled).toBe(true);
    expect(q('.pending-hint').textContent).toContain('読み込めません');
  });

  it('queues pasted and selected files and removes them', async () => {
    await render();
    await openItemForm();
    const paste = new Event('paste', { bubbles: true, cancelable: true });
    Object.defineProperty(paste, 'clipboardData', {
      value: {
        getData: () => '',
        files: [new File(['x'], 'paste.pdf', { type: 'application/pdf' })],
        items: [],
        types: [],
      },
    });
    q('#card-description').dispatchEvent(paste);
    await settle();
    const input = q<HTMLInputElement>('.create-pending-attach input');
    Object.defineProperty(input, 'files', {
      configurable: true,
      value: [new File(['x'], 'pick.pdf', { type: 'application/pdf' })],
    });
    input.dispatchEvent(new Event('change'));
    await settle();
    const names = () =>
      Array.from(f.nativeElement.querySelectorAll('.create-pending-file span')).map(
        (el) => (el as HTMLElement).textContent,
      );
    expect(names()).toEqual(['paste.pdf', 'pick.pdf']);
    q<HTMLButtonElement>('.create-pending-file button').click();
    await settle();
    expect(names()).toEqual(['pick.pdf']);
  });

  it('applies the selected item template to the form, outside the form element', async () => {
    await render();
    await openItemForm();
    const select = q<HTMLSelectElement>('#item-template');
    expect(select.closest('form')).toBeNull();
    select.value = '3';
    select.dispatchEvent(new Event('change'));
    await settle();
    expect(q<HTMLInputElement>('#card-title').value).toBe('[bug] ');
    expect(q<HTMLTextAreaElement>('#card-description').value).toBe('steps');
  });

  it('sends the picked labels with the new item', async () => {
    await render();
    await openItemForm();
    await type('#card-title', 'T');
    q<HTMLButtonElement>('.picker-option').click();
    await settle();
    await submit();
    expect(api.createItem).toHaveBeenCalledWith({
      title: 'T',
      description: '',
      columnId: 1,
      labelIds: [7],
    });
  });

  it('retries loading the labels', async () => {
    api.listLabels.mockReturnValueOnce(throwError(() => ({ status: 500 })) as never);
    await render();
    await openItemForm();
    const before = api.listLabels.mock.calls.length;
    const retry = q<HTMLButtonElement>('.picker-retry');
    retry.click();
    await settle();
    expect(api.listLabels.mock.calls.length).toBe(before + 1);
    expect(q('.picker-option')).toBeTruthy();
  });

  async function openMenu() {
    q<HTMLButtonElement>('.copy-command-button').click();
    await settle();
    expect(q('.copy-command-menu')).toBeTruthy();
  }

  it.each([
    ['window resize', () => window.dispatchEvent(new Event('resize'))],
    ['window scroll', () => window.dispatchEvent(new Event('scroll'))],
    ['board scroll', () => q('.board-scroll').dispatchEvent(new Event('scroll'))],
    ['outside click', () => document.body.click()],
    ['Escape', () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))],
  ])('closes the command menu on %s', async (_, act) => {
    await render();
    await openMenu();
    act();
    await settle();
    expect(q('.copy-command-menu')).toBeNull();
  });

  it('keeps a pending clipboard write when the page scrolls before the menu opens', async () => {
    let finish!: () => void;
    const write = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)));
    vi.stubGlobal(
      'ClipboardItem',
      class {
        constructor(readonly items: Record<string, Promise<string>>) {
          void Promise.resolve(items['text/plain']).catch(() => {});
        }
      },
    );
    vi.stubGlobal('navigator', { clipboard: { write } });
    api.listItemCommandTemplatesByNumber.mockReturnValue(of({ templates: [commandTemplates[0]] }));
    await render();
    q<HTMLButtonElement>('.copy-command-button').click();
    window.dispatchEvent(new Event('scroll'));
    finish();
    await settle();
    expect(f.componentInstance.copyFeedback()).toBe(COPY_COMMAND_SUCCESS);
    expect(q('.copy-command-menu')).toBeNull();
  });

  // The computed position, not a class name, so the same assertion holds before and after the split.
  it.each([
    ['Board', Board],
    ['Backlog', Backlog],
  ] as const)('positions the %s command menu as fixed under its button', async (_, screen) => {
    TestBed.configureTestingModule({
      imports: [screen],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    TestBed.inject(ProjectSession).activeId.set(1);
    f = TestBed.createComponent(screen as typeof Board);
    document.body.appendChild(f.nativeElement);
    await settle();
    await openMenu();
    await settle();
    const menu = q<HTMLElement>('.copy-command-menu');
    expect(getComputedStyle(menu).position).toBe('fixed');
    expect(menu.style.right).toMatch(/px$/);
    expect(`${menu.style.top} ${menu.style.bottom}`).toMatch(/px/);
    f.nativeElement.remove();
  });
});
