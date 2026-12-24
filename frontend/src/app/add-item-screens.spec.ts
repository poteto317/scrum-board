import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ATTACHMENT_IMAGE_BUSY_HINT } from './attachment-image';
import { Backlog } from './backlog';
import { Board } from './board';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';
import { stubDialog } from './test/dialog-stub';

/** #386: what both add-item dialogs do, fixed before the two screens share one implementation. */
const columns = [{ id: 1, name: 'Todo', position: 0 }];
const createdCard = {
  id: 10,
  number: 5,
  projectId: 1,
  columnId: 1,
  title: 'New',
  description: '',
  position: 0,
};

const makeApi = () => ({
  backlog: () => of({ items: [] }),
  board: () => of({ columns, items: [], settings: { cardLayout: 'pack', activeProjectId: 1 } }),
  createItem: vi.fn(),
  uploadAttachment: vi.fn(),
  listCommandTemplates: () => of({ templates: [] }),
  listItemTemplates: vi.fn(() =>
    of({
      templates: [{ id: 3, name: 'bug', titleTemplate: '[bug] ', descriptionTemplate: 'steps' }],
    }),
  ),
  listItemCommandTemplatesByNumber: () => of({ templates: [] }),
  listLabels: vi.fn((_projectId: number) => of({ labels: [{ id: 7, name: 'ui', color: 'red' }] })),
  listFilter: () =>
    of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
  putListFilter: (f: unknown) => of(f),
});

const screens = [
  {
    name: 'Board',
    component: Board,
    prefix: '',
    listed: (c: Board | Backlog) => (c as Board).data().items,
    cached: (cache: ProjectBoardCache) => cache.getBoardSnapshot(1)?.items,
  },
  {
    name: 'Backlog',
    component: Backlog,
    prefix: 'backlog-',
    listed: (c: Board | Backlog) => (c as Backlog).items(),
    cached: (cache: ProjectBoardCache) => cache.getBacklog(1),
  },
];

const pdf = (name: string) => new File(['x'], name, { type: 'application/pdf' });

function pasteEvent(files: File[]): Event {
  const event = new Event('paste', { bubbles: true, cancelable: true });
  Object.defineProperty(event, 'clipboardData', {
    value: { getData: () => 'text', files, items: [], types: [] },
  });
  return event;
}

describe.each(screens)(
  '$name add-item dialog (#386)',
  ({ name, component, prefix, listed, cached }) => {
    let api: ReturnType<typeof makeApi>;
    let f: ComponentFixture<Board | Backlog>;
    let restoreDialog: () => void;

    beforeEach(() => {
      restoreDialog = stubDialog();
      api = makeApi();
    });

    afterEach(() => {
      TestBed.resetTestingModule();
      restoreDialog();
    });

    async function settle() {
      f.detectChanges();
      await f.whenStable();
      f.detectChanges();
    }
    async function open() {
      TestBed.configureTestingModule({
        imports: [component],
        providers: [provideRouter([]), { provide: Api, useValue: api }],
      });
      TestBed.inject(ProjectSession).activeId.set(1);
      f = TestBed.createComponent<Board | Backlog>(component);
      await settle();
      f.componentInstance.openItem();
      await settle();
    }
    const q = <T extends Element = HTMLElement>(selector: string) =>
      f.nativeElement.querySelector(selector) as T;
    const title = () => q<HTMLInputElement>(`#${prefix}card-title`);
    const description = () => q<HTMLTextAreaElement>(`#${prefix}card-description`);
    const template = () => q<HTMLSelectElement>(`#${prefix}item-template`);
    const fileInput = () => q<HTMLInputElement>('.create-pending-attach input');
    async function type(input: HTMLInputElement | HTMLTextAreaElement, value: string) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
      await settle();
    }
    async function selectFile(file: File) {
      Object.defineProperty(fileInput(), 'files', { configurable: true, value: [file] });
      fileInput().dispatchEvent(new Event('change'));
      await settle();
    }
    /** Opens with a title, a label and an attachment, and a createItem that is still pending. */
    async function openFilled() {
      const pending = new Subject<typeof createdCard>();
      api.createItem.mockReturnValue(pending);
      await open();
      await type(title(), 'New');
      q<HTMLButtonElement>('.modal .picker-option').click();
      await selectFile(pdf('a.pdf'));
      return pending;
    }

    it('ties the three ids to their labels', async () => {
      await open();
      for (const id of ['item-template', 'card-title', 'card-description']) {
        expect(q(`.modal #${prefix}${id}`)).toBeTruthy();
        expect(q(`.modal label[for="${prefix}${id}"]`)).toBeTruthy();
      }
    });

    it('cannot be closed while saving', async () => {
      const pending = await openFilled();
      f.componentInstance.addItem();
      await settle();
      const closeButton = q<HTMLButtonElement>('.modal-header button');
      expect(closeButton.disabled).toBe(true);
      f.componentInstance.close();
      await settle();
      expect(q('dialog')).toBeTruthy();
      expect(f.componentInstance.newItemLabelIds()).toEqual([7]);
      pending.complete();
    });

    it('reflects the created item into the list and the cache, and closes the dialog', async () => {
      api.createItem.mockReturnValue(of(createdCard));
      await open();
      await type(title(), 'New');
      f.componentInstance.addItem();
      await settle();
      const cache = TestBed.inject(ProjectBoardCache);
      expect(listed(f.componentInstance).map((c) => c.number)).toEqual([5]);
      expect(cached(cache)?.map((c) => c.number)).toEqual([5]);
      expect(q('dialog')).toBeNull();
    });

    it('uploads the attachment even when the screen is destroyed before the answer', async () => {
      api.uploadAttachment.mockReturnValue(of({ id: 1 }));
      const pending = await openFilled();
      f.componentInstance.addItem();
      f.destroy();
      pending.next(createdCard);
      pending.complete();
      await vi.waitFor(() =>
        expect(api.uploadAttachment).toHaveBeenCalledWith(5, expect.any(File), 'description', 1),
      );
    });

    it('clears the labels and the attachment before the upload, and ends saving after it starts', async () => {
      const pending = await openFilled();
      const seen: unknown[] = [];
      api.uploadAttachment.mockImplementation(() => {
        const c = f.componentInstance;
        seen.push([
          c.saving(),
          c.itemForm.disabled,
          c.newItemLabelIds(),
          c.pendingFiles(),
          c.modal(),
        ]);
        return of({ id: 1 });
      });
      f.componentInstance.addItem();
      pending.next(createdCard);
      expect(seen).toEqual([[true, true, [], [], null]]);
      pending.complete();
      expect(f.componentInstance.saving()).toBe(false);
      expect(f.componentInstance.itemForm.enabled).toBe(true);
    });

    it('does not create while the project is switching', async () => {
      await open();
      await type(title(), 'New');
      TestBed.inject(ProjectSession).switching.set(true);
      f.componentInstance.addItem();
      expect(api.createItem).not.toHaveBeenCalled();
    });

    it(`${name === 'Board' ? 'does not create' : 'still creates'} while a reorder is being saved`, async () => {
      api.createItem.mockReturnValue(new Subject<never>());
      await open();
      await type(title(), 'New');
      f.componentInstance.reordering.set(true);
      f.componentInstance.addItem();
      expect(api.createItem).toHaveBeenCalledTimes(name === 'Board' ? 0 : 1);
    });

    it('adds to the project on screen, not to the one the server has as the active one', async () => {
      api.createItem.mockReturnValue(new Subject<never>());
      await open();
      TestBed.inject(ProjectSession).activeId.set(2);
      await type(title(), 'New');
      f.componentInstance.addItem();
      expect(api.createItem).toHaveBeenCalledWith(expect.objectContaining({ projectId: 2 }));
    });

    it('looks at the projects again when the project on screen is refused', async () => {
      api.createItem.mockReturnValue(
        throwError(() => ({ status: 400, error: { message: 'プロジェクトを確認してください。' } })),
      );
      await open();
      const recheck = vi.spyOn(TestBed.inject(ProjectSession), 'recheck');
      await type(title(), 'New');
      f.componentInstance.addItem();
      expect(recheck).toHaveBeenCalledTimes(1);
      expect(f.componentInstance.formError()).toBe('プロジェクトを確認してください。');
    });

    it('reads the labels of the project on screen, once for each', async () => {
      await open();
      expect(api.listLabels.mock.calls).toEqual([[1]]);
      TestBed.inject(ProjectSession).activeId.set(2);
      await settle();
      expect(api.listLabels.mock.calls).toEqual([[1], [2]]);
    });

    it('drops the chosen labels when the project changes, and says so until opened again', async () => {
      const notice = 'プロジェクトを切り替えたため、ラベルの選択を外しました。';
      await openFilled();
      TestBed.inject(ProjectSession).activeId.set(2);
      await settle();
      expect(f.componentInstance.newItemLabelIds()).toEqual([]);
      expect(q('.modal [role="status"]').textContent).toContain(notice);
      f.componentInstance.chooseNewItemLabels([5]);
      await settle();
      expect(f.componentInstance.newItemLabelIds()).toEqual([5]);
      expect(q('.modal').textContent).not.toContain(notice);

      TestBed.inject(ProjectSession).activeId.set(1);
      await settle();
      expect(q('.modal').textContent).toContain(notice);
      f.componentInstance.openItem();
      await settle();
      expect(q('.modal').textContent).not.toContain(notice);

      // Nothing chosen, nothing to say.
      TestBed.inject(ProjectSession).activeId.set(2);
      await settle();
      expect(q('.modal').textContent).not.toContain(notice);
    });

    it('forgets everything of the previous time when opened again', async () => {
      api.createItem.mockReturnValue(new Subject<never>());
      await open();
      template().value = '3';
      template().dispatchEvent(new Event('change'));
      await settle();
      q<HTMLButtonElement>('.modal .picker-option').click();
      await selectFile(pdf('a.pdf'));
      f.componentInstance.createPending.setHint('hint');
      f.componentInstance.formError.set('失敗');
      await type(title(), '');
      f.componentInstance.addItem();
      await settle();
      expect(f.nativeElement.querySelectorAll('.modal .form-error')).toHaveLength(2);
      await type(title(), 'x');

      f.componentInstance.close();
      await settle();
      // close() empties the labels itself: put one back so that only the reopening can clear it.
      f.componentInstance.newItemLabelIds.set([7]);
      api.listItemTemplates.mockClear();
      f.componentInstance.openItem();
      await settle();

      expect(api.listItemTemplates).toHaveBeenCalledTimes(1);
      expect(f.componentInstance.itemTemplates.selectedId()).toBeNull();
      expect(template().value).toBe('');
      expect(title().value).toBe('');
      expect(description().value).toBe('');
      expect(q('.modal .form-error')).toBeNull();
      expect(q('.modal .pending-hint')).toBeNull();
      expect(q('.modal .create-pending-file')).toBeNull();
      expect(f.componentInstance.newItemLabelIds()).toEqual([]);
      expect(q('.modal .picker-option').getAttribute('aria-pressed')).not.toBe('true');
    });

    it('leaves a text-only paste to the browser', async () => {
      await open();
      const event = pasteEvent([]);
      description().dispatchEvent(event);
      expect(event.defaultPrevented).toBe(false);
    });

    it('empties the file input so that the same file can be selected again', async () => {
      await open();
      Object.defineProperty(fileInput(), 'value', {
        configurable: true,
        writable: true,
        value: 'C:\\fakepath\\a.pdf',
      });
      await selectFile(pdf('a.pdf'));
      expect(fileInput().value).toBe('');
    });

    it('accepts no paste, selection or removal while saving', async () => {
      const pending = await openFilled();
      f.componentInstance.addItem();
      await settle();
      description().dispatchEvent(pasteEvent([pdf('b.pdf')]));
      await selectFile(pdf('c.pdf'));
      f.componentInstance.removeCreatePendingAt(0);
      expect(f.componentInstance.pendingFiles().map((file) => file.name)).toEqual(['a.pdf']);
      expect(f.componentInstance.pendingHint()).toBe(ATTACHMENT_IMAGE_BUSY_HINT);
      pending.complete();
    });
  },
);

describe('Board add-item order (#386)', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('closes the dialog, then measures the cards, then starts the upload', () => {
    const api = makeApi();
    api.createItem.mockReturnValue(of(createdCard));
    const order: string[] = [];
    api.uploadAttachment.mockImplementation(() => {
      order.push('upload');
      return of({ id: 1 });
    });
    TestBed.configureTestingModule({
      imports: [Board],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    const board = TestBed.createComponent(Board).componentInstance;
    board.data.set({ ...board.data(), columns });
    board.loading.set(false);
    board.openItem();
    board.itemForm.setValue({ title: 'New', description: '' });
    board.createPending.seedPending([pdf('a.pdf')]);
    vi.spyOn(
      board as unknown as { scheduleCardHeightMeasure(): void },
      'scheduleCardHeightMeasure',
    ).mockImplementation(() => order.push(`measure:${board.modal()}`));
    board.addItem();
    expect(order).toEqual(['measure:null', 'upload']);
  });
});
