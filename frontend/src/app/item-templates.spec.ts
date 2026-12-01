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
