import { DatePipe } from '@angular/common';
import { provideRouter } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api, CoveragePackage, CoverageRecord } from './api';
import { ProjectSession } from './project-session';
import { CoveragePage } from './coverage';
import { COVERAGE_TIME_FORMAT } from './coverage-time';

const at = (iso: string) => new DatePipe('en-US').transform(iso, COVERAGE_TIME_FORMAT) ?? '';
const dir = (name: string, percent: number): CoveragePackage => ({
  name,
  percent,
  kind: 'directory',
});
const file = (name: string, percent: number): CoveragePackage => ({ name, percent, kind: 'file' });

function coverageRecord(
  partial: Partial<CoverageRecord> & Pick<CoverageRecord, 'id' | 'branch'>,
): CoverageRecord {
  return {
    projectId: 1,
    percent: 80,
    commitSha: '',
    note: '',
    packages: [],
    packageCount: 0,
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
      getCoverageRecord: vi.fn((id: number) =>
        of(coverageRecord({ id, branch: 'main', packages: [], packageCount: 0 })),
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
      deleteCoverageRecord: api.deleteCoverageRecord as ReturnType<typeof vi.fn>,
    };
  }

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  it('lists records without a manual input form or a branch column', () => {
    const { f } = setup();
    const el = f.nativeElement as HTMLElement;
    expect(el.textContent).toContain('88.5');
    expect(el.querySelector('form')).toBeNull();
    expect(el.querySelector('input, textarea')).toBeNull();
    const headers = [...el.querySelectorAll('.coverage-table th')].map((th) =>
      th.textContent?.trim(),
    );
    expect(headers).not.toContain('ブランチ');
    expect(el.querySelector('.coverage-table')?.textContent).not.toContain('main');
    f.destroy();
  });

  it('shows an empty state only when the list succeeds with no items', () => {
    const { f } = setup({ listCoverageRecords: vi.fn(() => of({ items: [] })) });
    expect(f.nativeElement.textContent).toContain('カバレッジ記録はまだありません');
    expect(f.nativeElement.querySelector('.coverage-chart-svg')).toBeNull();
    f.destroy();
  });

  function breakdownItems() {
    return [
      coverageRecord({ id: 5, branch: 'main', percent: 70, createdAt: '2026-12-03T09:00:00.000Z' }),
      coverageRecord({
        id: 4,
        branch: 'main',
        percent: 80,
        createdAt: '2026-12-02T09:00:00.000Z',
        packages: [
          file('pkg/b/z.go', 40),
          dir('pkg/b', 60),
          file('pkg/a/y.go', 90),
          dir('pkg/a', 85),
        ],
      }),
      coverageRecord({
        id: 3,
        branch: 'main',
        percent: 60,
        createdAt: '2026-12-01T09:00:00.000Z',
        packages: [dir('old/pkg', 55)],
      }),
    ];
  }

  function rowTexts(el: HTMLElement) {
    return [...el.querySelectorAll('.coverage-breakdown-table tbody tr')].map((tr) =>
      [...tr.querySelectorAll('td')].map((td) => td.textContent?.trim()).join(' '),
    );
  }

  function kindButtons(el: HTMLElement) {
    return [...el.querySelectorAll<HTMLButtonElement>('.coverage-breakdown-kinds button')];
  }

  it('shows the newest breakdown and switches kinds and records', () => {
    const { f } = setup({ listCoverageRecords: vi.fn(() => of({ items: breakdownItems() })) });
    const el = f.nativeElement as HTMLElement;
    const section = el.querySelector('.coverage-breakdown') as HTMLElement;
    expect(section.textContent).toContain(at('2026-12-02T09:00:00.000Z'));
    expect(kindButtons(el).map((b) => b.textContent?.trim())).toEqual(['ディレクトリ', 'ファイル']);
    expect(kindButtons(el).map((b) => b.getAttribute('aria-pressed'))).toEqual(['true', 'false']);
    expect(rowTexts(el)).toEqual(['pkg/a 85%', 'pkg/b 60%']);
    expect(el.querySelector('.coverage-breakdown-table')?.getAttribute('aria-label')).toBe(
      `${at('2026-12-02T09:00:00.000Z')} のディレクトリ別カバレッジ`,
    );

    kindButtons(el)[1].click();
    f.detectChanges();
    expect(rowTexts(el)).toEqual(['pkg/a/y.go 90%', 'pkg/b/z.go 40%']);
    expect(kindButtons(el).map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'true']);

    const show = el.querySelector(
      `button[aria-label="${at('2026-12-01T09:00:00.000Z')} の内訳を表示"]`,
    ) as HTMLButtonElement;
    expect(show.getAttribute('aria-pressed')).toBe('false');
    show.click();
    f.detectChanges();
    expect(show.getAttribute('aria-pressed')).toBe('true');
    expect(kindButtons(el).map((b) => b.textContent?.trim())).toEqual(['ディレクトリ']);
    expect(rowTexts(el)).toEqual(['old/pkg 55%']);
    f.destroy();
  });

  it('offers breakdown and delete buttons labelled by record time', () => {
    const { f } = setup({ listCoverageRecords: vi.fn(() => of({ items: breakdownItems() })) });
    const el = f.nativeElement as HTMLElement;
    const newest = at('2026-12-03T09:00:00.000Z');
    const middle = at('2026-12-02T09:00:00.000Z');
    expect(el.querySelector(`button[aria-label="${newest} の内訳を表示"]`)).toBeNull();
    expect(el.querySelector(`button[aria-label="${newest} の記録を削除"]`)).toBeTruthy();
    expect(
      el.querySelector(`button[aria-label="${middle} の内訳を表示"]`)?.getAttribute('aria-pressed'),
    ).toBe('true');
    f.destroy();
  });

  it('re-picks the breakdown when the selected record is deleted', () => {
    const { f } = setup({ listCoverageRecords: vi.fn(() => of({ items: breakdownItems() })) });
    const el = f.nativeElement as HTMLElement;
    f.componentInstance.remove(breakdownItems()[1]);
    f.detectChanges();
    expect(el.querySelector('.coverage-breakdown')?.textContent).toContain(
      at('2026-12-01T09:00:00.000Z'),
    );
    expect(rowTexts(el)).toEqual(['old/pkg 55%']);
    f.destroy();
  });

  it('keeps the list and breakdown and shows an alert when delete fails', () => {
    const { f } = setup({
      listCoverageRecords: vi.fn(() => of({ items: breakdownItems() })),
      deleteCoverageRecord: vi.fn(() => throwError(() => new Error('削除に失敗しました'))),
    });
    const el = f.nativeElement as HTMLElement;
    f.componentInstance.remove(breakdownItems()[1]);
    f.detectChanges();
    expect(el.querySelector('[role="alert"]')).toBeTruthy();
    expect(f.componentInstance.actionError()).not.toBe('');
    expect(el.querySelector('.coverage-breakdown')).toBeTruthy();
    expect(el.querySelectorAll('.coverage-table tbody tr').length).toBe(3);
    f.destroy();
  });

  it('hides the breakdown when no record has one, while loading, and on list errors', () => {
    const none = setup();
    expect(none.f.nativeElement.querySelector('.coverage-breakdown')).toBeNull();
    none.f.destroy();
    TestBed.resetTestingModule();

    const pending = new Subject<{ items: CoverageRecord[] }>();
    const loading = setup({ listCoverageRecords: vi.fn(() => pending.asObservable()) });
    expect(loading.f.nativeElement.querySelector('.coverage-breakdown')).toBeNull();
    loading.f.destroy();
    TestBed.resetTestingModule();

    const failed = setup({
      listCoverageRecords: vi.fn(() => throwError(() => new Error('読み込みに失敗しました'))),
    });
    const el = failed.f.nativeElement as HTMLElement;
    expect(el.querySelector('.coverage-breakdown')).toBeNull();
    expect(el.querySelector('[role="alert"] button')?.textContent).toContain('再読み込み');
    failed.f.destroy();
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
      of({
        items: [coverageRecord({ id: 9, branch: 'other', percent: 10, note: 'other-project' })],
      }),
    );
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    pending.next();
    pending.complete();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('other-project');
    expect(f.nativeElement.textContent).not.toContain('88.5');
    f.destroy();
  });

  function listBreakdownItems() {
    return [
      coverageRecord({ id: 5, branch: 'main', percent: 70, createdAt: '2026-12-03T09:00:00.000Z' }),
      coverageRecord({
        id: 4,
        branch: 'main',
        percent: 80,
        createdAt: '2026-12-02T09:00:00.000Z',
        packages: [],
        packageCount: 4,
      }),
      coverageRecord({
        id: 3,
        branch: 'main',
        percent: 60,
        createdAt: '2026-12-01T09:00:00.000Z',
        packages: [],
        packageCount: 1,
      }),
    ];
  }

  function detailById(id: number): CoverageRecord {
    if (id === 4) {
      return coverageRecord({
        id: 4,
        branch: 'main',
        percent: 80,
        createdAt: '2026-12-02T09:00:00.000Z',
        packages: [
          file('pkg/b/z.go', 40),
          dir('pkg/b', 60),
          file('pkg/a/y.go', 90),
          dir('pkg/a', 85),
        ],
        packageCount: 4,
      });
    }
    return coverageRecord({
      id: 3,
      branch: 'main',
      percent: 60,
      createdAt: '2026-12-01T09:00:00.000Z',
      packages: [dir('old/pkg', 55)],
      packageCount: 1,
    });
  }

  it('fetches breakdown after list auto-select and on explicit select', () => {
    const getCoverageRecord = vi.fn((id: number) => of(detailById(id)));
    const { f } = setup({
      listCoverageRecords: vi.fn(() => of({ items: listBreakdownItems() })),
      getCoverageRecord,
    });
    const el = f.nativeElement as HTMLElement;
    expect(getCoverageRecord).toHaveBeenCalledWith(4, 1);
    f.detectChanges();
    expect(rowTexts(el)).toEqual(['pkg/a 85%', 'pkg/b 60%']);

    const show = el.querySelector(
      `button[aria-label="${at('2026-12-01T09:00:00.000Z')} の内訳を表示"]`,
    ) as HTMLButtonElement;
    show.click();
    f.detectChanges();
    expect(getCoverageRecord).toHaveBeenCalledWith(3, 1);
    expect(rowTexts(el)).toEqual(['old/pkg 55%']);
    f.destroy();
  });

  it('does not merge a stale detail after switching selection', () => {
    const slow = new Subject<CoverageRecord>();
    const getCoverageRecord = vi.fn((id: number) =>
      id === 4 ? slow.asObservable() : of(detailById(id)),
    );
    const { f } = setup({
      listCoverageRecords: vi.fn(() => of({ items: listBreakdownItems() })),
      getCoverageRecord,
    });
    f.componentInstance.selectRecord(3);
    f.detectChanges();
    slow.next(detailById(4));
    slow.complete();
    f.detectChanges();
    expect(rowTexts(f.nativeElement as HTMLElement)).toEqual(['old/pkg 55%']);
    f.destroy();
  });

  it('fetches breakdown again after project switch reload', () => {
    const getCoverageRecord = vi.fn((id: number) => of(detailById(id)));
    const { f, session, listCoverageRecords } = setup({
      listCoverageRecords: vi.fn(() => of({ items: listBreakdownItems() })),
      getCoverageRecord,
    });
    expect(getCoverageRecord).toHaveBeenCalledWith(4, 1);
    getCoverageRecord.mockClear();
    listCoverageRecords.mockReturnValueOnce(of({ items: listBreakdownItems() }));
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    expect(getCoverageRecord).toHaveBeenCalledWith(4, 1);
    f.destroy();
  });

  it('cancels loading when switching to an already-fetched breakdown', () => {
    const slow = new Subject<CoverageRecord>();
    const items = listBreakdownItems();
    const getCoverageRecord = vi.fn((id: number) =>
      id === 3 ? slow.asObservable() : of(detailById(id)),
    );
    const { f } = setup({
      listCoverageRecords: vi.fn(() => of({ items })),
      getCoverageRecord,
    });
    f.detectChanges();
    expect(rowTexts(f.nativeElement as HTMLElement)).toEqual(['pkg/a 85%', 'pkg/b 60%']);
    f.componentInstance.selectRecord(3);
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('内訳を読み込み中');
    f.componentInstance.selectRecord(4);
    f.detectChanges();
    expect(f.nativeElement.textContent).not.toContain('内訳を読み込み中');
    expect(rowTexts(f.nativeElement as HTMLElement)).toEqual(['pkg/a 85%', 'pkg/b 60%']);
    slow.next(detailById(3));
    slow.complete();
    f.detectChanges();
    expect(rowTexts(f.nativeElement as HTMLElement)).toEqual(['pkg/a 85%', 'pkg/b 60%']);
    f.destroy();
  });

  it('shows loading then error without an empty breakdown panel', () => {
    const pending = new Subject<CoverageRecord>();
    const { f } = setup({
      listCoverageRecords: vi.fn(() => of({ items: listBreakdownItems() })),
      getCoverageRecord: vi.fn(() => pending.asObservable()),
    });
    expect(f.nativeElement.textContent).toContain('内訳を読み込み中');
    expect(f.nativeElement.querySelector('.coverage-breakdown')).toBeNull();
    pending.error(new Error('内訳の取得に失敗しました'));
    f.detectChanges();
    expect(f.nativeElement.querySelector('.coverage-breakdown')).toBeNull();
    expect(f.componentInstance.actionError()).toContain('内訳の取得に失敗しました');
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
