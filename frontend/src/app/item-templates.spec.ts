import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { ItemTemplatesPage } from './item-templates';
import { ProjectSession } from './project-session';

afterEach(() => TestBed.resetTestingModule());

describe('ItemTemplatesPage', () => {
  it('loads templates and shows manage UI for admin', async () => {
    const templates = [
      { id: 3, projectId: 1, name: 'バグ', titleTemplate: '[バグ] ', descriptionTemplate: '', position: 0 },
      { id: 4, projectId: 1, name: '機能', titleTemplate: '[機能] ', descriptionTemplate: '', position: 1 },
    ];
    const createItemTemplate = vi.fn(() =>
      of({
        id: 9,
        projectId: 1,
        name: '新',
        titleTemplate: 't',
        descriptionTemplate: '',
        position: 2,
      }),
    );
    const reorderItemTemplates = vi.fn(() => of({ templates: templates.slice().reverse() }));
    TestBed.configureTestingModule({
      imports: [ItemTemplatesPage],
      providers: [
        provideRouter([]),
        { provide: AuthSession, useValue: { isAdmin: () => true, user: signal({ role: 'admin' }) } },
        {
          provide: Api,
          useValue: {
            listItemTemplates: vi.fn(() => of({ templates })),
            createItemTemplate,
            updateItemTemplate: vi.fn(),
            deleteItemTemplate: vi.fn(),
            reorderItemTemplates,
            listProjects: () => of({ projects: [{ id: 1, name: 'P', position: 0 }] }),
            board: () => of({ columns: [], items: [], settings: { activeProjectId: 1 } }),
          },
        },
      ],
    });
    TestBed.inject(ProjectSession).activeId.set(1);
    const f = TestBed.createComponent(ItemTemplatesPage);
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('テンプレート管理');
    expect(f.nativeElement.textContent).toContain('バグ');
    expect(f.nativeElement.querySelector('#item-template-name')).toBeTruthy();
    f.componentInstance.session.createForm.setValue({
      name: '新',
      titleTemplate: 't',
      descriptionTemplate: '',
    });
    f.componentInstance.create();
    expect(createItemTemplate).toHaveBeenCalled();
    f.componentInstance.move(0, 1);
    expect(reorderItemTemplates).toHaveBeenCalled();
  });

  it('shows read-only list for non-admin without create form', async () => {
    TestBed.configureTestingModule({
      imports: [ItemTemplatesPage],
      providers: [
        provideRouter([]),
        { provide: AuthSession, useValue: { isAdmin: () => false, user: signal({ role: 'member' }) } },
        {
          provide: Api,
          useValue: {
            listItemTemplates: vi.fn(() =>
              of({
                templates: [
                  {
                    id: 1,
                    projectId: 1,
                    name: '参照',
                    titleTemplate: 't',
                    descriptionTemplate: '',
                    position: 0,
                  },
                ],
              }),
            ),
            listProjects: () => of({ projects: [{ id: 1, name: 'P', position: 0 }] }),
            board: () => of({ columns: [], items: [], settings: { activeProjectId: 1 } }),
          },
        },
      ],
    });
    TestBed.inject(ProjectSession).activeId.set(1);
    const f = TestBed.createComponent(ItemTemplatesPage);
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('管理者のみ');
    expect(f.nativeElement.textContent).toContain('参照');
    expect(f.nativeElement.querySelector('#item-template-name')).toBeNull();
  });
});

const layoutTemplates = [
  {
    id: 3,
    projectId: 1,
    name: 'バグ',
    titleTemplate: '[バグ] ',
    descriptionTemplate: '',
    position: 0,
  },
  {
    id: 4,
    projectId: 1,
    name: '機能',
    titleTemplate: '[機能] ',
    descriptionTemplate: '',
    position: 1,
  },
];
const renderPage = async (isAdmin: boolean) => {
  TestBed.configureTestingModule({
    imports: [ItemTemplatesPage],
    providers: [
      provideRouter([]),
      {
        provide: AuthSession,
        useValue: {
          isAdmin: () => isAdmin,
          user: signal({ role: isAdmin ? 'admin' : 'member' }),
        },
      },
      {
        provide: Api,
        useValue: {
          listItemTemplates: vi.fn(() => of({ templates: layoutTemplates })),
          listProjects: () => of({ projects: [{ id: 1, name: 'P', position: 0 }] }),
          board: () => of({ columns: [], items: [], settings: { activeProjectId: 1 } }),
        },
      },
    ],
  });
  TestBed.inject(ProjectSession).activeId.set(1);
  const f = TestBed.createComponent(ItemTemplatesPage);
  f.detectChanges();
  await f.whenStable();
  f.detectChanges();
  const root = f.nativeElement as HTMLElement;
  return {
    root,
    rows: Array.from(root.querySelectorAll<HTMLElement>('.item-template-manage-list li')),
  };
};

describe('item template list layout', () => {
  it('the add button is the shared primary button with its own class', async () => {
    const { root } = await renderPage(true);
    const add = root.querySelector('.item-template-add') as HTMLButtonElement;
    expect(add).toBeTruthy();
    expect(add.classList.contains('primary')).toBe(true);
    expect(add.textContent?.trim()).toBe('追加');
  });

  it('each row has a drag handle and four shared secondary buttons in the actions group', async () => {
    const { rows } = await renderPage(true);
    expect(rows.length).toBe(2);
    for (const row of rows) {
      expect(row.querySelector('.drag-handle')).toBeTruthy();
      const buttons = Array.from(
        row.querySelectorAll<HTMLButtonElement>('.item-template-actions button'),
      );
      expect(buttons.map((b) => b.textContent?.trim()).sort()).toEqual(
        ['↑', '↓', '削除', '編集'].sort(),
      );
      expect(buttons.every((b) => b.classList.contains('secondary'))).toBe(true);
    }
  });

  it('the first row cannot move up and the last row cannot move down', async () => {
    const { rows } = await renderPage(true);
    const move = (row: HTMLElement, label: '上へ' | '下へ') =>
      row.querySelector<HTMLButtonElement>(`.item-template-actions button[aria-label="${label}"]`)!;
    expect(move(rows[0], '上へ').disabled).toBe(true);
    expect(move(rows[0], '下へ').disabled).toBe(false);
    expect(move(rows[1], '上へ').disabled).toBe(false);
    expect(move(rows[1], '下へ').disabled).toBe(true);
  });

  it('the name is its own element with the full name as the title', async () => {
    const { rows } = await renderPage(true);
    const names = rows.map((r) => r.querySelector<HTMLElement>('.item-template-name'));
    expect(names.map((n) => n?.textContent?.trim())).toEqual(['バグ', '機能']);
    expect(names.map((n) => n?.title)).toEqual(['バグ', '機能']);
  });

  it('the read-only list for non-admin uses the same name element and title', async () => {
    const { rows } = await renderPage(false);
    const names = rows.map((r) => r.querySelector<HTMLElement>('.item-template-name'));
    expect(names.map((n) => n?.textContent?.trim())).toEqual(['バグ', '機能']);
    expect(names.map((n) => n?.title)).toEqual(['バグ', '機能']);
  });
});

describe('item template move keys', () => {
  it('a held Enter on the move buttons is still prevented', async () => {
    const { rows } = await renderPage(true);
    const held = (button: HTMLButtonElement) => {
      const event = new KeyboardEvent('keydown', {
        key: 'Enter',
        repeat: true,
        bubbles: true,
        cancelable: true,
      });
      button.dispatchEvent(event);
      return event.defaultPrevented;
    };
    const up = rows[1].querySelector<HTMLButtonElement>(
      '.item-template-actions button[aria-label="上へ"]',
    )!;
    const down = rows[0].querySelector<HTMLButtonElement>(
      '.item-template-actions button[aria-label="下へ"]',
    )!;
    expect(held(up)).toBe(true);
    expect(held(down)).toBe(true);
  });
});
