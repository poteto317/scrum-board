import { DatePipe } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { CoveragePackage, CoverageRecord } from './api';
import { CoverageBreakdownPanel } from './coverage-breakdown-panel';
import { COVERAGE_TIME_FORMAT } from './coverage-time';

const at = (iso: string) => new DatePipe('en-US').transform(iso, COVERAGE_TIME_FORMAT) ?? '';

function record(id: number, createdAt: string, packages: CoveragePackage[]): CoverageRecord {
  return {
    id,
    projectId: 1,
    percent: 75,
    branch: 'main',
    commitSha: '',
    note: '',
    packages,
    packageCount: packages.length,
    createdByUserId: 1,
    createdByName: 'admin',
    createdAt,
  };
}

const withFiles = record(1, '2026-12-02T09:00:00.000Z', [
  { name: 'b/z.go', percent: 40, kind: 'file' },
  { name: 'b', percent: 60, kind: 'directory' },
  { name: 'a/y.go', percent: 90, kind: 'file' },
]);
const componentsOnly = record(2, '2026-12-01T09:00:00.000Z', [
  { name: 'ui/board', percent: 30, kind: 'component' },
]);

describe('CoverageBreakdownPanel', () => {
  afterEach(() => TestBed.resetTestingModule());

  function mount(input: CoverageRecord) {
    const f = TestBed.createComponent(CoverageBreakdownPanel);
    f.componentRef.setInput('record', input);
    f.detectChanges();
    const el = f.nativeElement as HTMLElement;
    const buttons = () => [
      ...el.querySelectorAll<HTMLButtonElement>('.coverage-breakdown-kinds button'),
    ];
    const rows = () =>
      [...el.querySelectorAll('.coverage-breakdown-table tbody tr')].map((tr) =>
        [...tr.querySelectorAll('td')].map((td) => td.textContent?.trim()).join(' '),
      );
    return { f, el, buttons, rows };
  }

  it('shows the first available kind and switches to another kind', () => {
    const { f, el, buttons, rows } = mount(withFiles);
    expect(buttons().map((b) => b.textContent?.trim())).toEqual(['ディレクトリ', 'ファイル']);
    expect(rows()).toEqual(['b 60%']);
    buttons()[1].click();
    f.detectChanges();
    expect(rows()).toEqual(['a/y.go 90%', 'b/z.go 40%']);
    expect(buttons().map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'true']);
    expect(el.querySelector('table')?.getAttribute('aria-label')).toBe(
      `${at(withFiles.createdAt)} のファイル別カバレッジ`,
    );
  });

  it('falls back to an available kind when the record input changes', () => {
    const { f, el, buttons, rows } = mount(withFiles);
    buttons()[1].click();
    f.detectChanges();
    f.componentRef.setInput('record', componentsOnly);
    f.detectChanges();
    expect(buttons().map((b) => b.textContent?.trim())).toEqual(['コンポーネント']);
    expect(rows()).toEqual(['ui/board 30%']);
    expect(el.querySelector('.coverage-breakdown-meta')?.textContent).toContain(
      at(componentsOnly.createdAt),
    );
  });

  it('keeps the requested kind across records and shows it again when available', () => {
    const { f, buttons, rows } = mount(withFiles);
    buttons()[1].click();
    f.detectChanges();
    f.componentRef.setInput('record', componentsOnly);
    f.detectChanges();
    expect(rows()).toEqual(['ui/board 30%']);
    f.componentRef.setInput('record', withFiles);
    f.detectChanges();
    expect(rows()).toEqual(['a/y.go 90%', 'b/z.go 40%']);
  });
});
