import { Type } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Backlog } from './backlog';
import { Board } from './board';

/** #255: the add-item title error appears only after the submit button is pressed, never on blur. */
const TITLE_ERROR = 'タイトルを1〜200文字で入力してください。';

const columns = [
  { id: 1, name: 'Todo', position: 0 },
  { id: 2, name: 'Doing', position: 1 },
];

const api = {
  backlog: () => of({ items: [] }),
  board: () => of({ columns, items: [], settings: { cardLayout: 'pack', activeProjectId: 1 } }),
  createItem: vi.fn(),
  listCommandTemplates: () => of({ templates: [] }),
  listItemTemplates: () => of({ templates: [] }),
  listItemCommandTemplatesByNumber: () => of({ templates: [] }),
  listLabels: () => of({ labels: [] }),
  listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
  putListFilter: (f: unknown) => of(f),
};

type Screen = { openItem(): void };

const screens: { name: string; component: Type<Screen>; titleId: string }[] = [
  { name: 'Board', component: Board, titleId: 'card-title' },
  { name: 'Backlog', component: Backlog, titleId: 'backlog-card-title' },
];

describe.each(screens)('$name add-item validation timing (#255)', ({ component, titleId }) => {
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
  });

  afterEach(() => {
    api.createItem.mockReset();
    TestBed.resetTestingModule();
    restoreDialog();
  });

  async function openAddForm(): Promise<ComponentFixture<Screen>> {
    TestBed.configureTestingModule({
      imports: [component],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    const f = TestBed.createComponent(component);
    f.detectChanges();
    await f.whenStable();
    f.componentInstance.openItem();
    f.detectChanges();
    return f;
  }

  const titleInput = (f: ComponentFixture<unknown>) =>
    f.nativeElement.querySelector(`#${titleId}`) as HTMLInputElement;
  const errors = (f: ComponentFixture<unknown>) =>
    Array.from(f.nativeElement.querySelectorAll('.form-error') as NodeListOf<HTMLElement>).map((e) =>
      (e.textContent ?? '').trim(),
    );
  const submit = (f: ComponentFixture<unknown>) =>
    titleInput(f).closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));

  it('shows no error when the empty title loses focus', async () => {
    const f = await openAddForm();
    titleInput(f).dispatchEvent(new Event('focus'));
    titleInput(f).dispatchEvent(new Event('blur'));
    f.detectChanges();
    expect(errors(f)).toEqual([]);
  });

  it('shows the title error when the add button is pressed with an empty title', async () => {
    const f = await openAddForm();
    titleInput(f).dispatchEvent(new Event('blur'));
    submit(f);
    f.detectChanges();
    expect(errors(f)).toEqual([TITLE_ERROR]);
  });

  it('keeps showing the error after a failed submit and hides it once the title is valid', async () => {
    const f = await openAddForm();
    submit(f);
    f.detectChanges();
    titleInput(f).dispatchEvent(new Event('blur'));
    f.detectChanges();
    expect(errors(f)).toEqual([TITLE_ERROR]);
    titleInput(f).value = '新しいタスク';
    titleInput(f).dispatchEvent(new Event('input'));
    f.detectChanges();
    expect(errors(f)).toEqual([]);
    titleInput(f).value = '';
    titleInput(f).dispatchEvent(new Event('input'));
    f.detectChanges();
    expect(errors(f)).toEqual([TITLE_ERROR]);
  });

  it('does not arm the error when a valid form is rejected only because it is saving', async () => {
    const pending = new Subject<never>();
    api.createItem.mockReturnValue(pending);
    const f = await openAddForm();
    titleInput(f).value = '有効なタイトル';
    titleInput(f).dispatchEvent(new Event('input'));
    submit(f); // starts saving: createItem is still pending
    submit(f); // valid but rejected because it is saving
    pending.error({ error: { message: '失敗' } });
    f.detectChanges();
    titleInput(f).value = '';
    titleInput(f).dispatchEvent(new Event('input'));
    f.detectChanges();
    expect(api.createItem).toHaveBeenCalledTimes(1);
    expect(errors(f)).not.toContain(TITLE_ERROR);
  });

  it('does not arm the title error when the submit failed only because of the description length', async () => {
    const f = await openAddForm();
    titleInput(f).value = '有効なタイトル';
    titleInput(f).dispatchEvent(new Event('input'));
    const description = f.nativeElement.querySelector('textarea[formControlName="description"]') as HTMLTextAreaElement;
    description.value = 'a'.repeat(10001);
    description.dispatchEvent(new Event('input'));
    submit(f);
    titleInput(f).value = '';
    titleInput(f).dispatchEvent(new Event('input'));
    f.detectChanges();
    expect(errors(f)).toEqual(['説明は10000文字以内で入力してください。']);
  });

  it('shows the title error when the real add button is clicked with an empty title', async () => {
    const f = await openAddForm();
    const button = titleInput(f).closest('form')!.querySelector('button[type="submit"]') as HTMLButtonElement;
    expect(button.disabled).toBe(false);
    titleInput(f).dispatchEvent(new Event('blur'));
    f.detectChanges();
    expect(errors(f)).toEqual([]);
    button.click();
    f.detectChanges();
    expect(errors(f)).toEqual([TITLE_ERROR]);
  });

  it('does not carry a previous failed submit over to the next time the dialog opens', async () => {
    const f = await openAddForm();
    submit(f);
    f.detectChanges();
    expect(errors(f)).toEqual([TITLE_ERROR]);
    f.componentInstance.openItem();
    f.detectChanges();
    expect(errors(f)).toEqual([]);
  });

  it('still shows the description length error as soon as it is exceeded (not a blur error)', async () => {
    const f = await openAddForm();
    const description = f.nativeElement.querySelector('textarea[formControlName="description"]') as HTMLTextAreaElement;
    description.value = 'a'.repeat(10001);
    description.dispatchEvent(new Event('input'));
    f.detectChanges();
    expect(errors(f)).toEqual(['説明は10000文字以内で入力してください。']);
  });
});
