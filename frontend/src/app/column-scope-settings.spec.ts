import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import { ColumnScopeSettings } from './column-scope-settings';
import { ProjectBoardCache } from './project-board-cache';

function setup() {
  const intake = { id: 12, name: '受付', position: 1, projectIds: [8] };
  const api = {
    boardMeta: () => of({ columns: [{ id: 1, name: 'Todo', position: 0 }, intake] }),
    listProjects: () =>
      of({
        projects: [
          { id: 1, name: 'scrum-board' },
          { id: 8, name: 'daily-routine' },
        ],
      }),
    setColumnProjects: vi.fn((id: number, projectIds: number[]) =>
      of({ ...intake, id, projectIds }),
    ),
  };
  TestBed.configureTestingModule({
    imports: [ColumnScopeSettings],
    providers: [{ provide: Api, useValue: api }],
  });
  const cache = TestBed.inject(ProjectBoardCache);
  cache.putBacklog(8, [], [intake]);
  const clear = vi.spyOn(TestBed.inject(BoardConditionalFetcher), 'clear');
  const f = TestBed.createComponent(ColumnScopeSettings);
  f.detectChanges();
  const root: HTMLElement = f.nativeElement;
  const click = (selector: string) => {
    root.querySelector<HTMLElement>(selector)!.click();
    f.detectChanges();
  };
  click('button');
  return { api, cache, clear, root, click };
}

describe('ColumnScopeSettings', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('keeps Todo shared, loads current scope and invalidates snapshots after saving', () => {
    const { api, cache, clear, root, click } = setup();
    expect([...root.querySelectorAll('option')].map((o) => o.textContent?.trim())).toEqual([
      '受付',
    ]);
    expect(root.querySelector<HTMLInputElement>('#scope-project-8')!.checked).toBe(true);
    click('#scope-project-1');
    click('button.primary');
    expect(api.setColumnProjects).toHaveBeenCalledWith(12, [8, 1]);
    expect(cache.getBacklogView(8)).toBeUndefined();
    expect(clear).toHaveBeenCalledOnce();
    click('#scope-shared');
    click('button.primary');
    expect(api.setColumnProjects).toHaveBeenLastCalledWith(12, []);
  });

  it('prevents empty restricted scopes and keeps edits on conflict', () => {
    const { api, cache, root, click } = setup();
    click('#scope-project-8');
    expect(root.querySelector<HTMLButtonElement>('button.primary')!.disabled).toBe(true);
    click('#scope-project-1');
    api.setColumnProjects.mockReturnValueOnce(
      throwError(() => ({ error: { message: '使用中です' } })),
    );
    click('button.primary');
    expect(root.querySelector('[role=alert]')?.textContent).toContain('使用中です');
    expect(root.querySelector<HTMLInputElement>('#scope-project-1')!.checked).toBe(true);
    expect(cache.getBacklogView(8)).toBeDefined();
  });
});
