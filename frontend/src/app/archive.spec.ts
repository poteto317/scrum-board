import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ProjectSession } from './project-session';
import { Archive } from './archive';
import { Item } from './models';
import { itemFixture } from './test/item-fixture';

function archivedItem(partial: Partial<Item> & Pick<Item, 'id' | 'title'>): Item {
  return itemFixture({
    columnId: 3,
    position: 0,
    doneAt: '2026-11-01T00:00:00.000Z',
    archivedAt: '2026-11-12T12:00:00.000Z',
    canEdit: true,
    ...partial,
  });
}

describe('Archive page', () => {
  function setup(apiOverrides: Record<string, unknown> = {}) {
    const api = {
      listLabels: vi.fn(() => of({ labels: [] })),
      listArchivedItems: vi.fn(() =>
        of({ items: [archivedItem({ id: 7, title: 'Archived task' })], nextBefore: 0 }),
      ),
      restoreArchivedItem: vi.fn(() => of(archivedItem({ id: 7, title: 'Archived task', archivedAt: null }))),
      ...apiOverrides,
    };
    TestBed.configureTestingModule({
      imports: [Archive],
      providers: [
        provideRouter([{ path: 'archive', component: Archive }]),
        { provide: Api, useValue: api },
      ],
    });
    const f = TestBed.createComponent(Archive);
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    session.bootstrapped.set(true);
    f.detectChanges();
    return {
      f,
      session,
      listArchivedItems: api.listArchivedItems as ReturnType<typeof vi.fn>,
      restoreArchivedItem: api.restoreArchivedItem as ReturnType<typeof vi.fn>,
    };
  }

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('renders the archived item and restores it using the active project', () => {
    const { f, listArchivedItems, restoreArchivedItem } = setup();
    listArchivedItems.mockReturnValue(of({ items: [], nextBefore: 0 }));
    expect(f.nativeElement.textContent).toContain('ITEM-007');
    expect(f.nativeElement.textContent).toContain('Archived task');
    expect(f.nativeElement.textContent).toMatch(/アーカイブ:/);

    (f.nativeElement.querySelector('[aria-label="ITEM-007 をアーカイブ解除"]') as HTMLButtonElement).click();
    f.detectChanges();
    expect(restoreArchivedItem).toHaveBeenCalledWith(7, 1);
    expect(f.nativeElement.textContent).toContain('アーカイブは空です');
    f.destroy();
  });

  describe('after a restore', () => {
    const page = (ids: number[], nextBefore = 0) =>
      of({ items: ids.map((id) => archivedItem({ id, title: `Task ${id}` })), nextBefore });
    const shown = (f: ReturnType<typeof setup>['f']) => f.componentInstance.items().map((item) => item.id);

    it('shows the item that Done pushed out in exchange, and keeps the pages already loaded', () => {
      const { f, listArchivedItems } = setup({ listArchivedItems: vi.fn(() => page([9, 8], 8)) });
      const archive = f.componentInstance;
      listArchivedItems.mockReturnValueOnce(page([7, 6], 6));
      archive.loadMore();
      listArchivedItems.mockReturnValueOnce(page([10, 8], 8));
      archive.restore(archive.items()[0]);
      expect(shown(f)).toEqual([10, 8, 7, 6]);
      expect(archive.nextBefore()).toBe(6);
      f.destroy();
    });

    it('takes the cursor of the first page when nothing beyond it is loaded', () => {
      const { f, listArchivedItems } = setup({ listArchivedItems: vi.fn(() => page([9, 8], 8)) });
      const archive = f.componentInstance;
      listArchivedItems.mockReturnValueOnce(page([8, 7], 7));
      archive.restore(archive.items()[0]);
      expect(shown(f)).toEqual([8, 7]);
      expect(archive.nextBefore()).toBe(7);
      f.destroy();
    });

    it('does not repeat a row that a slower "load more" brings again', () => {
      const { f, listArchivedItems } = setup({ listArchivedItems: vi.fn(() => page([9, 8], 8)) });
      const archive = f.componentInstance;
      const more = new Subject<{ items: Item[]; nextBefore: number }>();
      listArchivedItems.mockReturnValueOnce(more);
      archive.loadMore();
      listArchivedItems.mockReturnValueOnce(page([8, 7], 7));
      archive.restore(archive.items()[0]);
      more.next({ items: [7, 6].map((id) => archivedItem({ id, title: `Task ${id}` })), nextBefore: 0 });
      more.complete();
      expect(shown(f)).toEqual([8, 7, 6]);
      expect(archive.nextBefore()).toBe(0);
      f.destroy();
    });

    it('starts over from the first page when so much was archived that rows may be missing in between', () => {
      const { f, listArchivedItems } = setup({ listArchivedItems: vi.fn(() => page([9, 8], 8)) });
      const archive = f.componentInstance;
      const more = new Subject<{ items: Item[]; nextBefore: number }>();
      listArchivedItems.mockReturnValueOnce(more);
      archive.loadMore();
      listArchivedItems.mockReturnValueOnce(page([20, 19], 19));
      archive.restore(archive.items()[0]);
      expect(shown(f)).toEqual([20, 19]);

      // The page after the old rows no longer fits.
      more.next({ items: [7, 6].map((id) => archivedItem({ id, title: `Task ${id}` })), nextBefore: 0 });
      more.complete();
      expect(shown(f)).toEqual([20, 19]);
      expect(archive.loadingMore()).toBe(false);

      archive.loadMore();
      expect(listArchivedItems).toHaveBeenLastCalledWith(1, { before: 19 });
      f.destroy();
    });

    it('ignores a refresh that a later restore overtook', () => {
      const { f, listArchivedItems } = setup({ listArchivedItems: vi.fn(() => page([9, 8, 7])) });
      const archive = f.componentInstance;
      const slow = new Subject<{ items: Item[]; nextBefore: number }>();
      listArchivedItems.mockReturnValueOnce(slow);
      archive.restore(archive.items()[0]);
      listArchivedItems.mockReturnValueOnce(page([7]));
      archive.restore(archive.items()[0]);
      slow.next({ items: [8, 7].map((id) => archivedItem({ id, title: `Task ${id}` })), nextBefore: 0 });
      expect(shown(f)).toEqual([7]);
      f.destroy();
    });

    it('stays quiet when only the refresh fails', () => {
      const { f, listArchivedItems } = setup({ listArchivedItems: vi.fn(() => page([9, 8])) });
      const archive = f.componentInstance;
      listArchivedItems.mockReturnValueOnce(throwError(() => ({ status: 500 })));
      archive.restore(archive.items()[0]);
      expect(shown(f)).toEqual([8]);
      expect(archive.actionError()).toBe('');
      f.destroy();
    });
  });

  it('says what brings an item here: ten days in Done or Close, or more than 30 items in Done', () => {
    const { f } = setup();
    const text = (f.nativeElement as HTMLElement).querySelector('.page-heading p:not(.eyebrow)')?.textContent;
    expect(text).toContain('Done・Close になってから10日経過したアイテムと、Done が30件を超えたときの古いアイテムです。');
    f.destroy();
  });

  it('shows an empty state only when the list request succeeds with no items', () => {
    const { f } = setup({ listArchivedItems: vi.fn(() => of({ items: [], nextBefore: 0 })) });
    expect(f.nativeElement.textContent).toContain('アーカイブは空です');
    f.destroy();
  });

  it('shows a load error instead of the empty state when the request fails', () => {
    const { f } = setup({ listArchivedItems: vi.fn(() => throwError(() => ({ status: 500 }))) });
    expect(f.nativeElement.textContent).not.toContain('アーカイブは空です');
    expect(f.nativeElement.querySelector('[role="alert"]')).toBeTruthy();
    f.destroy();
  });

  it('ignores a delayed restore response after switching projects', () => {
    const pending = new Subject<Item>();
    const { f, session, listArchivedItems, restoreArchivedItem } = setup({
      restoreArchivedItem: vi.fn(() => pending.asObservable()),
    });
    (f.nativeElement.querySelector('[aria-label="ITEM-007 をアーカイブ解除"]') as HTMLButtonElement).click();
    expect(restoreArchivedItem).toHaveBeenCalled();

    listArchivedItems.mockReturnValueOnce(
      of({
        items: [archivedItem({ id: 9, title: 'Other project', number: 9, projectId: 2 })],
        nextBefore: 0,
      }),
    );
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    pending.next(archivedItem({ id: 7, title: 'Archived task', archivedAt: null }));
    pending.complete();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('Other project');
    expect(f.nativeElement.textContent).not.toContain('Archived task');
    f.destroy();
  });
});

describe('Archive route', () => {
  it('registers /archive', async () => {
    const { routes } = await import('./app.routes');
    expect(routes.some((route) => route.path === 'archive')).toBe(true);
  });

  it('guards /archive with authGuard (the sidebar is its only entry)', async () => {
    const { routes } = await import('./app.routes');
    expect(routes.find((route) => route.path === 'archive')?.canActivate).toBeTruthy();
  });
});

describe('Archive label badges', () => {
  it('displays label badges and updates when LabelsSession broadcasts changes', async () => {
    const { LabelsSession } = await import('./labels-session');
    const api = {
      listArchivedItems: vi.fn(() =>
        of({
          items: [
            archivedItem({
              id: 7,
              title: 'Archived task',
              labels: [{ id: 10, name: 'Bug', color: '#ef4444' }],
            }),
          ],
        }),
      ),
      restoreArchivedItem: vi.fn(),
      updateLabel: vi.fn(() => of({ id: 10, name: 'Defect', color: '#22c55e' })),
      deleteLabel: vi.fn(() => of(undefined)),
    };
    TestBed.configureTestingModule({
      imports: [Archive],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    const labelsSession = TestBed.inject(LabelsSession);
    const f = TestBed.createComponent(Archive);
    TestBed.inject(ProjectSession).activeId.set(1);
    f.detectChanges();

    expect(f.nativeElement.textContent).toContain('Bug');

    labelsSession.update(10, { name: 'Defect', color: '#22c55e' }).subscribe();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('Defect');
    expect(f.nativeElement.textContent).not.toContain('Bug');

    labelsSession.remove(10).subscribe();
    f.detectChanges();
    expect(f.nativeElement.textContent).not.toContain('Defect');
    f.destroy();
  });
});
