import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { Board } from './board';
import { BoardData, Item } from './models';

// The board treats only `Done` as done: the summary count, the column style and the empty-column text.
// `Close` sits before `Done` so that counting the first matching column would pick the wrong one.
const columns = [
  { id: 2, name: 'Close', position: 0 },
  { id: 3, name: 'Done', position: 1 },
];

function card(id: number, columnId: number, position: number): Item {
  return {
    id,
    projectId: 1,
    number: id,
    columnId,
    title: `card ${id}`,
    description: '',
    position,
    backlogPosition: position,
    offsetY: 0,
    prUrls: [],
    relatedItems: [],
    assignee: '',
    closeReason: '',
    solution: '',
    favorite: false,
    dueAt: null,
    createdAt: '',
    updatedAt: '',
  };
}

async function setup(items: Item[]) {
  const board: BoardData = { columns, items, settings: { cardLayout: 'pack', activeProjectId: 1 } };
  TestBed.configureTestingModule({
    imports: [Board],
    providers: [
      provideRouter([]),
      {
        provide: Api,
        useValue: {
          board: () => of(board),
          listCommandTemplates: () => of({ templates: [] }),
          listLabels: () => of({ labels: [] }),
          listFilter: () =>
            of({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } }),
        },
      },
    ],
  });
  const f = TestBed.createComponent(Board);
  f.detectChanges();
  await f.whenStable();
  const root: HTMLElement = f.nativeElement;
  const column = (id: number) =>
    root.querySelector(`.kanban-column[data-column-id="${id}"]`) as HTMLElement;
  return { root, close: column(2), done: column(3) };
}

describe('Board column roles', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('counts and styles only the Done column as done', async () => {
    const { root, close, done } = await setup([card(1, 2, 0), card(2, 3, 0), card(3, 3, 1)]);

    expect(root.querySelector('.board-summary')?.textContent).toContain('2 完了');
    expect(done.classList.contains('done')).toBe(true);
    expect(close.classList.contains('done')).toBe(false);
  });

  it('shows the done empty state only in the empty Done column', async () => {
    const { close, done } = await setup([]);

    expect(done.querySelector('.empty-symbol')?.textContent?.trim()).toBe('✓');
    expect(done.querySelector('.empty-column')?.textContent).toContain(
      '完了したタスクがここに並びます',
    );
    expect(close.querySelector('.empty-symbol')?.textContent?.trim()).toBe('＋');
    expect(close.querySelector('.empty-column')?.textContent).toContain(
      '最初のタスクを追加しましょう',
    );
  });
});
