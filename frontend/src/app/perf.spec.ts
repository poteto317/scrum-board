import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, PerfRecord } from './api';
import { authGuard } from './auth.guard';
import { PerfPage } from './perf';
import { ProjectSession } from './project-session';

function perfRecord(partial: Partial<PerfRecord> = {}): PerfRecord {
  const samples = partial.samples ?? [{ path: '/api/board', medianMs: 100 }];
  return {
    id: 1,
    projectId: 1,
    label: 'run',
    note: null,
    source: 'curl-bench',
    samples,
    sampleCount: samples.length,
    medianMsAvg: 100,
    createdByUserId: 1,
    createdByName: 'Ada',
    createdAt: '2026-12-09T12:00:00.000Z',
    ...partial,
  };
}

function listRow(partial: Partial<PerfRecord> = {}): PerfRecord {
  const full = perfRecord(partial);
  return { ...full, samples: [], sampleCount: full.sampleCount || 1, medianMsAvg: full.medianMsAvg };
}

describe('Perf page', () => {
  function setup(apiOverrides: Record<string, unknown> = {}) {
    const api = {
      listPerfRecords: vi.fn(() => of({ items: [listRow()] })),
      getPerfRecord: vi.fn((id: number) => of(perfRecord({ id }))),
      deletePerfRecord: vi.fn(() => of(undefined)),
      ...apiOverrides,
    };
    TestBed.configureTestingModule({
      imports: [PerfPage],
      providers: [
        provideRouter([{ path: 'perf', component: PerfPage }]),
        { provide: Api, useValue: api },
      ],
    });
    const f = TestBed.createComponent(PerfPage);
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    session.bootstrapped.set(true);
    f.detectChanges();
    return {
      f,
      listPerfRecords: api.listPerfRecords as ReturnType<typeof vi.fn>,
      deletePerfRecord: api.deletePerfRecord as ReturnType<typeof vi.fn>,
    };
  }

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('lists records without a create form', () => {
    const { f } = setup();
    const el = f.nativeElement as HTMLElement;
    expect(el.querySelector('form')).toBeNull();
    expect(el.querySelector('.perf-table')?.textContent).toContain('run');
    expect(el.textContent).toContain('計測ツールから自動登録');
    expect(el.querySelector('.perf-chart-svg')).toBeTruthy();
    f.destroy();
  });

  it('compares two selected runs and ignores a third', () => {
    const older = perfRecord({
      id: 1,
      label: 'old',
      createdAt: '2026-12-01T00:00:00.000Z',
      samples: [{ path: '/api/board', medianMs: 100 }],
    });
    const newer = perfRecord({
      id: 2,
      label: 'new',
      createdAt: '2026-12-02T00:00:00.000Z',
      samples: [{ path: '/api/board', medianMs: 140 }],
    });
    const third = perfRecord({
      id: 3,
      label: 'third',
      createdAt: '2026-12-03T00:00:00.000Z',
      samples: [{ path: '/api/board', medianMs: 90 }],
    });
    const { f } = setup({
      listPerfRecords: vi.fn(() =>
        of({
          items: [listRow(newer), listRow(older), listRow(third)],
        }),
      ),
      getPerfRecord: vi.fn((id: number) =>
        of([newer, older, third].find((r) => r.id === id) ?? newer),
      ),
    });
    const el = f.nativeElement as HTMLElement;
    const byLabel = (label: string) =>
      [...el.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].find((b) =>
        (b.getAttribute('aria-label') || '').startsWith(label),
      )!;
    byLabel('old').click();
    f.detectChanges();
    byLabel('new').click();
    f.detectChanges();
    expect(f.componentInstance.selectedIds()).toEqual([1, 2]);
    expect(byLabel('third').disabled).toBe(true);
    expect(byLabel('third').checked).toBe(false);
    byLabel('third').click();
    f.detectChanges();
    expect(f.componentInstance.selectedIds()).toEqual([1, 2]);
    expect(el.querySelector('.perf-compare-table')?.textContent).toContain('40');
    expect(byLabel('old').getAttribute('aria-label')).toContain('比較は2件まで');
    f.destroy();
  });

  it('drops only the deleted id from selection', () => {
    const a = perfRecord({ id: 1, label: 'a', createdAt: '2026-12-01T00:00:00.000Z' });
    const b = perfRecord({ id: 2, label: 'b', createdAt: '2026-12-02T00:00:00.000Z' });
    const { f } = setup({
      listPerfRecords: vi.fn(() => of({ items: [listRow(b), listRow(a)] })),
      getPerfRecord: vi.fn((id: number) => of(id === 1 ? a : b)),
    });
    f.componentInstance.toggleSelect(1);
    f.componentInstance.toggleSelect(2);
    f.componentInstance.remove(a);
    f.detectChanges();
    expect(f.componentInstance.selectedIds()).toEqual([2]);
    expect(f.nativeElement.querySelector('.perf-compare-table')).toBeNull();
    f.destroy();
  });

  it('clears selection on project switch but keeps expand unrelated', () => {
    const { f, listPerfRecords } = setup({
      listPerfRecords: vi.fn(() =>
        of({
          items: [
            perfRecord({ id: 1 }),
            perfRecord({ id: 2, label: 'run-2', createdAt: '2026-12-10T00:00:00.000Z' }),
          ],
        }),
      ),
    });
    f.componentInstance.toggleSelect(1);
    f.componentInstance.toggleExpand(1);
    f.detectChanges();
    listPerfRecords.mockReturnValueOnce(of({ items: [perfRecord({ id: 9, label: 'switched' })] }));
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    expect(f.componentInstance.selectedIds()).toEqual([]);
    expect(f.componentInstance.expandedId()).toBeNull();
    f.destroy();
  });

  it('expands samples in-row after detail fetch', () => {
    const { f } = setup();
    const el = f.nativeElement as HTMLElement;
    (el.querySelector('.perf-actions .secondary') as HTMLButtonElement).click();
    f.detectChanges();
    expect(el.querySelector('.perf-samples')?.textContent).toContain('/api/board');
    f.destroy();
  });

  it('keeps rows when delete fails (L-001)', () => {
    const { f, deletePerfRecord } = setup({
      deletePerfRecord: vi.fn(() => throwError(() => ({ status: 500 }))),
    });
    f.componentInstance.remove(perfRecord({ id: 1 }));
    f.detectChanges();
    expect(deletePerfRecord).toHaveBeenCalled();
    expect(f.nativeElement.querySelector('.perf-table')?.textContent).toContain('run');
    f.destroy();
  });

  it('shows empty only when ready', () => {
    const { f } = setup({ listPerfRecords: vi.fn(() => of({ items: [] })) });
    expect(f.nativeElement.textContent).toContain('計測記録はまだありません');
    f.destroy();
  });

  it('registers /perf with authGuard', async () => {
    const routes = (await import('./app.routes')).routes;
    const route = routes.find((r) => r.path === 'perf');
    expect(route).toBeTruthy();
    expect(route?.canActivate).toEqual([authGuard]);
  });

  it('ignores a delayed delete response after switching projects', () => {
    const pending = new Subject<void>();
    const { f, listPerfRecords, deletePerfRecord } = setup({
      deletePerfRecord: vi.fn(() => pending.asObservable()),
    });
    const session = TestBed.inject(ProjectSession);
    f.componentInstance.remove(perfRecord({ id: 1 }));
    expect(deletePerfRecord).toHaveBeenCalledWith(1, 1);

    listPerfRecords.mockReturnValueOnce(
      of({
        items: [
          perfRecord({
            id: 9,
            label: 'other-run',
            note: 'other-project',
            source: 'other-src',
          }),
        ],
      }),
    );
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    pending.next();
    pending.complete();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('other-project');
    expect(f.nativeElement.textContent).toContain('other-run');
    expect(f.nativeElement.textContent).not.toContain('curl-bench');
    f.destroy();
  });
});
