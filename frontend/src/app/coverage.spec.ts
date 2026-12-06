import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, CoverageRecord } from './api';
import { ProjectSession } from './project-session';
import { CoveragePage } from './coverage';

function coverageRecord(partial: Partial<CoverageRecord> & Pick<CoverageRecord, 'id' | 'branch'>): CoverageRecord {
  return {
    projectId: 1,
    percent: 80,
    commitSha: '',
    note: '',
    packages: [],
    createdByUserId: 1,
    createdByName: 'admin',
    createdAt: '2026-12-01T09:00:00.000Z',
    ...partial,
  };
}

describe('Coverage page', () => {
  function setup(apiOverrides: Record<string, unknown> = {}) {
    const api = {
      listCoverageRecords: vi.fn(() =>
        of({ items: [coverageRecord({ id: 3, branch: 'main', percent: 88.5 })] }),
      ),
      createCoverageRecord: vi.fn(() =>
        of(coverageRecord({ id: 4, branch: 'develop', percent: 55 })),
      ),
      deleteCoverageRecord: vi.fn(() => of(undefined)),
      ...apiOverrides,
    };
    TestBed.configureTestingModule({
      imports: [CoveragePage],
      providers: [
        provideRouter([{ path: 'coverage', component: CoveragePage }]),
        { provide: Api, useValue: api },
      ],
    });
    const f = TestBed.createComponent(CoveragePage);
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    session.bootstrapped.set(true);
    f.detectChanges();
    return {
      f,
      session,
      listCoverageRecords: api.listCoverageRecords as ReturnType<typeof vi.fn>,
      createCoverageRecord: api.createCoverageRecord as ReturnType<typeof vi.fn>,
      deleteCoverageRecord: api.deleteCoverageRecord as ReturnType<typeof vi.fn>,
    };
  }

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('loads records and submits the add form with the active project', () => {
    const { f, createCoverageRecord } = setup();
    expect(f.nativeElement.textContent).toContain('88.5');
    expect(f.nativeElement.textContent).toContain('main');

    f.componentInstance.form.setValue({
      percent: 55,
      branch: 'develop',
      commitSha: 'abc',
      note: 'note',
    });
    f.componentInstance.add();
    expect(createCoverageRecord).toHaveBeenCalledWith(1, {
      percent: 55,
      branch: 'develop',
      commitSha: 'abc',
      note: 'note',
    });
    f.destroy();
  });

  it('shows an empty state only when the list succeeds with no items', () => {
    const { f } = setup({ listCoverageRecords: vi.fn(() => of({ items: [] })) });
    expect(f.nativeElement.textContent).toContain('カバレッジ記録はまだありません');
    expect(f.nativeElement.querySelector('.coverage-chart-svg')).toBeNull();
    f.destroy();
  });

  it('shows package breakdown rows when packages are present', () => {
    const { f } = setup({
      listCoverageRecords: vi.fn(() =>
        of({
          items: [
            coverageRecord({
              id: 3,
              branch: 'main',
              percent: 88.5,
              packages: [
                { name: 'pkg/a', percent: 90, kind: 'directory' },
                { name: 'pkg/b', percent: 70, kind: 'directory' },
              ],
            }),
          ],
        }),
      ),
    });
    const pkgTable = f.nativeElement.querySelector('.coverage-packages') as HTMLElement;
    expect(pkgTable).toBeTruthy();
    expect(pkgTable.textContent).toContain('pkg/a');
    expect(pkgTable.textContent).toContain('90');
    f.destroy();
  });

  it('renders a coverage chart with aria-label when records exist', () => {
    const { f } = setup();
    const svg = f.nativeElement.querySelector('.coverage-chart-svg') as SVGElement | null;
    expect(svg).toBeTruthy();
    expect(svg?.getAttribute('aria-label')).toContain('カバレッジ推移');
    f.destroy();
  });

  it('ignores a delayed delete response after switching projects', () => {
    const pending = new Subject<void>();
    const { f, session, listCoverageRecords, deleteCoverageRecord } = setup({
      deleteCoverageRecord: vi.fn(() => pending.asObservable()),
    });
    f.componentInstance.remove(coverageRecord({ id: 3, branch: 'main' }));
    expect(deleteCoverageRecord).toHaveBeenCalledWith(3, 1);

    listCoverageRecords.mockReturnValueOnce(
      of({ items: [coverageRecord({ id: 9, branch: 'other', percent: 10 })] }),
    );
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    pending.next();
    pending.complete();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('other');
    expect(f.nativeElement.textContent).not.toContain('main');
    f.destroy();
  });
});

describe('Coverage route', () => {
  it('registers /coverage', async () => {
    const { routes } = await import('./app.routes');
    expect(routes.some((route) => route.path === 'coverage')).toBe(true);
  });

  it('guards /coverage with authGuard', async () => {
    const { routes } = await import('./app.routes');
    expect(routes.find((route) => route.path === 'coverage')?.canActivate).toBeTruthy();
  });
});
