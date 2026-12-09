import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, PerfRecord } from './api';
import { authGuard } from './auth.guard';
import { PerfPage } from './perf';
import { ProjectSession } from './project-session';

function perfRecord(partial: Partial<PerfRecord> = {}): PerfRecord {
  return {
    id: 1,
    projectId: 1,
    label: 'run',
    note: null,
    source: 'curl-bench',
    samples: [{ path: '/api/board', medianMs: 100 }],
    createdByUserId: 1,
    createdByName: 'Ada',
    createdAt: '2026-12-09T12:00:00.000Z',
    ...partial,
  };
}

describe('Perf page', () => {
  function setup(apiOverrides: Record<string, unknown> = {}) {
    const api = {
      listPerfRecords: vi.fn(() => of({ items: [perfRecord()] })),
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
    f.destroy();
  });

  it('expands samples in-row', () => {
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
