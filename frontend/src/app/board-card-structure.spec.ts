import { CdkDrag, CdkDragHandle } from '@angular/cdk/drag-drop';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Board } from './board';
import { BoardData, Item } from './models';
import { itemFixture } from './test/item-fixture';

// The card is `<article cdkDrag>` holding `.card-quick-actions` (command + copy) and the body link (the drag handle) as siblings.
function card(id: number, position: number): Item {
  return itemFixture({ id, columnId: 1, title: `card ${id}`, position, backlogPosition: position });
}

const board = (): BoardData => ({
  columns: [{ id: 1, name: 'Todo', position: 0 }],
  items: [card(1, 0), card(2, 1)],
  settings: { cardLayout: 'pack', activeProjectId: 1 },
});

async function setup() {
  const reorderItems = vi.fn(() => of({ items: board().items }));
  TestBed.configureTestingModule({
    imports: [Board],
    providers: [
      provideRouter([]),
      {
        provide: Api,
        useValue: {
          board: () => of(board()),
          reorderItems,
          listCommandTemplates: () => of({ templates: [] }),
          listLabels: () => of({ labels: [] }),
          listFilter: () => of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
          putListFilter: (f: { board: { query: string; statusIds: number[] }; backlog: { query: string; statusIds: number[] } }) => of(f),
        },
      },
    ],
  });
  const f = TestBed.createComponent(Board);
  f.detectChanges();
  await f.whenStable();
  const root: HTMLElement = f.nativeElement;
  const article = root.querySelector('.task-card') as HTMLElement;
  const link = article.querySelector('.task-card-body') as HTMLAnchorElement;
  const copy = article.querySelector('.copy-card-link') as HTMLButtonElement;
  return { f, root, article, link, copy, reorderItems };
}

describe('Board card structure', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('places the quick actions and the body link as siblings inside the draggable article', async () => {
    const { f, root, article, link, copy } = await setup();
    const actions = article.querySelector('.card-quick-actions') as HTMLElement;
    const drags = f.debugElement.queryAll(By.directive(CdkDrag));
    const handles = f.debugElement.queryAll(By.directive(CdkDragHandle));
    expect(drags.length).toBe(2);
    expect(handles.length).toBe(2); // the body of each card
    expect(drags[0].nativeElement).toBe(article);
    expect(handles[0].nativeElement).toBe(link);
    expect(article.tagName).toBe('ARTICLE');
    expect(article.getAttribute('data-card-id')).toBe('1');
    expect(article.querySelector('.card-drag-handle')).toBeNull();
    expect(link.tagName).toBe('A');
    expect(link.hasAttribute('data-card-id')).toBe(false);
    expect(link.hasAttribute('aria-label')).toBe(false);
    expect(link.getAttribute('aria-describedby')).toBe('card-drag-help');
    expect(link.getAttribute('href')).toBe('/items/1?project=1');
    // The quick-actions wrapper and the link are siblings. Copy stays inside quick actions, never inside the anchor.
    expect(actions.parentElement).toBe(article);
    expect(link.parentElement).toBe(article);
    expect(actions.contains(copy)).toBe(true);
    expect(link.contains(copy)).toBe(false);
    expect(root.querySelectorAll('.task-card-body [data-card-id]').length).toBe(0);
  });

  it('handles arrow keys from the card link, never from the copy button', async () => {
    const { copy, link, reorderItems } = await setup();
    const press = (el: HTMLElement) => {
      const ev = new KeyboardEvent('keydown', {
        key: 'ArrowDown',
        bubbles: true,
        cancelable: true,
      });
      el.dispatchEvent(ev);
      return ev;
    };
    const onCopy = press(copy);
    expect(onCopy.defaultPrevented).toBe(false);
    expect(reorderItems).not.toHaveBeenCalled();

    const onLink = press(link);
    expect(onLink.defaultPrevented).toBe(true);
    expect(reorderItems).toHaveBeenCalledTimes(1);
  });

  it('navigates on a plain click of the link and leaves Ctrl-click to the browser', async () => {
    const { link } = await setup();
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    const ctrl = new MouseEvent('click', { bubbles: true, cancelable: true, ctrlKey: true });
    link.dispatchEvent(ctrl);
    expect(ctrl.defaultPrevented).toBe(false);
    expect(navigate).not.toHaveBeenCalled();

    const plain = new MouseEvent('click', { bubbles: true, cancelable: true });
    link.dispatchEvent(plain);
    expect(plain.defaultPrevented).toBe(true);
    expect(navigate).toHaveBeenCalledWith(['/items', 1], { queryParams: { project: 1 } });
  });

  it('does not show comment UI or count on board cards', async () => {
    const { root } = await setup();
    expect(root.querySelector('app-item-comments')).toBeNull();
    expect(root.textContent).not.toContain('コメント');
  });

  it('copying a link neither navigates nor reorders', async () => {
    const original = navigator.clipboard;
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockResolvedValue(undefined) },
    });
    try {
      const { f, copy, reorderItems } = await setup();
      const router = TestBed.inject(Router);
      const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
      const navigateByUrl = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);
      const ev = new MouseEvent('click', { bubbles: true, cancelable: true });
      copy.dispatchEvent(ev);
      await vi.waitUntil(() => f.componentInstance.copyLinkAnnouncement() !== '');
      expect(ev.defaultPrevented).toBe(false);
      expect(navigate).not.toHaveBeenCalled();
      expect(navigateByUrl).not.toHaveBeenCalled();
      expect(reorderItems).not.toHaveBeenCalled();
    } finally {
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: original });
    }
  });
});
