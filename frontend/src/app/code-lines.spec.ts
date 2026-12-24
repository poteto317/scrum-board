import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, CodeLineRecord } from './api';
import { ProjectSession } from './project-session';
import { CodeLinesPage } from './code-lines';

function record(id: number, productLines: number, projectId = 1): CodeLineRecord {
  return {
    id,
    projectId,
    productLines,
    testLines: 500,
    branch: 'main',
    commitSha: 'abcdef0123456789',
    note: '',
    createdByUserId: 1,
    createdByName: 'admin',
    createdAt: `2026-12-0${id}T09:00:00.000Z`,
  };
}

describe('Code lines page', () => {
  const items = () => [record(3, 1300), record(2, 1100), record(1, 1000)];

  function setup(apiOverrides: Record<string, unknown> = {}) {
    const api = {
      listCodeLineRecords: vi.fn(() => of({ items: items() })),
      deleteCodeLineRecord: vi.fn(() => of(undefined)),
      ...apiOverrides,
    };
    TestBed.configureTestingModule({
      imports: [CodeLinesPage],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    const f = TestBed.createComponent(CodeLinesPage);
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    session.bootstrapped.set(true);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    const productCells = () =>
      [...el.querySelectorAll('tbody tr td:nth-child(3)')].map((td) =>
        td.textContent?.replace(/\s+/g, ' ').trim(),
      );
    return { f, el, session, productCells };
  }

  afterEach(() => TestBed.resetTestingModule());

  it('lists counts with the difference from the previous record', () => {
    const { el, productCells } = setup();
    expect(productCells()).toEqual(['1,300 (+200)', '1,100 (+100)', '1,000 (—)']);
    expect(el.textContent).toContain('abcdef0');
    expect(el.textContent).not.toContain('abcdef01');
    expect(el.querySelector('form, input, textarea')).toBeNull();
  });

  it('recomputes the differences after a delete', () => {
    const { f, productCells } = setup();
    f.componentInstance.remove(items()[1]);
    f.detectChanges();
    expect(productCells()).toEqual(['1,300 (+300)', '1,000 (—)']);
  });

  it('keeps the list and shows an alert when delete fails', () => {
    const { f, el, productCells } = setup({
      deleteCodeLineRecord: vi.fn(() => throwError(() => new Error('失敗'))),
    });
    f.componentInstance.remove(items()[0]);
    f.detectChanges();
    expect(el.querySelector('[role="alert"]')).toBeTruthy();
    expect(productCells().length).toBe(3);
  });

  it('ignores a delete that answers after a project switch', () => {
    const answer = new Subject<void>();
    const remove = vi.fn(() => answer);
    const list = vi
      .fn()
      .mockReturnValueOnce(of({ items: items() }))
      .mockReturnValue(of({ items: [record(5, 20, 2)] }));
    const { f, session, productCells } = setup({
      listCodeLineRecords: list,
      deleteCodeLineRecord: remove,
    });
    f.componentInstance.remove(items()[0]);
    f.componentInstance.remove(items()[1]);
    expect(remove).toHaveBeenCalledTimes(1);
    session.activeId.set(2);
    f.componentInstance.load();
    answer.error(new Error('失敗'));
    f.detectChanges();
    expect(productCells()).toEqual(['20 (—)']);
    expect(f.componentInstance.actionError()).toBe('');
    expect(f.componentInstance.busyId()).toBeNull();
  });

  it('loads once the session learns the active project after the page was opened', () => {
    const list = vi.fn(() => of({ items: items() }));
    TestBed.configureTestingModule({
      imports: [CodeLinesPage],
      providers: [provideRouter([]), { provide: Api, useValue: { listCodeLineRecords: list } }],
    });
    const f = TestBed.createComponent(CodeLinesPage);
    const session = TestBed.inject(ProjectSession);
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('読み込み中');
    expect(list).not.toHaveBeenCalled();

    session.error.set('プロジェクトを読み込めません');
    f.detectChanges();
    expect(f.nativeElement.querySelector('[role="alert"]')?.textContent).toContain(
      'プロジェクトを読み込めません',
    );

    session.error.set('');
    session.activeId.set(1);
    session.bootstrapped.set(true);
    f.detectChanges();
    expect(list).toHaveBeenCalledTimes(1);
    expect(f.nativeElement.querySelectorAll('tbody tr').length).toBe(3);
  });

  it('reloads for the new project on a switch and ends the switch', () => {
    const list = vi.fn((projectId: number) =>
      of({ items: projectId === 1 ? items() : [record(5, 20, 2)] }),
    );
    const { f, session, productCells } = setup({
      listCodeLineRecords: list,
      patchBoardSettings: vi.fn(() => of({ settings: { activeProjectId: 2 } })),
    });
    session.switchTo(2).subscribe();
    f.detectChanges();
    expect(productCells()).toEqual(['20 (—)']);
    expect(session.switching()).toBe(false);
  });

  it('shows the empty state', () => {
    const { el } = setup({ listCodeLineRecords: vi.fn(() => of({ items: [] })) });
    expect(el.textContent).toContain('コード行数の記録はまだありません');
  });

  it('shows the list error and reloads on demand', () => {
    const list = vi
      .fn()
      .mockReturnValueOnce(throwError(() => new Error('失敗')))
      .mockReturnValue(of({ items: items() }));
    const { f, el, productCells } = setup({ listCodeLineRecords: list });
    expect(el.textContent).not.toContain('まだありません');
    (el.querySelector('[role="alert"] button') as HTMLButtonElement).click();
    f.detectChanges();
    expect(productCells().length).toBe(3);
  });

  it('drops the answer for the previous project after a switch', () => {
    const first = new Subject<{ items: CodeLineRecord[] }>();
    const second = new Subject<{ items: CodeLineRecord[] }>();
    const list = vi.fn().mockReturnValueOnce(first).mockReturnValue(second);
    const { f, session, productCells } = setup({ listCodeLineRecords: list });
    session.activeId.set(2);
    f.componentInstance.load();
    second.next({ items: [record(5, 20, 2)] });
    first.next({ items: items() });
    f.detectChanges();
    expect(productCells()).toEqual(['20 (—)']);
  });
});
