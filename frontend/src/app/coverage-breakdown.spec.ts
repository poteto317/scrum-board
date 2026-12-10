import { describe, expect, it } from 'vitest';
import { CoveragePackage, CoverageRecord } from './api';
import {
  COVERAGE_KIND_ORDER,
  availableKinds,
  breakdownRows,
  hasBreakdown,
  needsBreakdownFetch,
  packagesLoaded,
  pickBreakdownRecord,
  pickKind,
} from './coverage-breakdown';

function record(id: number, packages: CoveragePackage[] = [], packageCount?: number): CoverageRecord {
  return {
    id,
    projectId: 1,
    percent: 80,
    branch: 'main',
    commitSha: '',
    note: '',
    packages,
    packageCount: packageCount ?? packages.length,
    createdByUserId: 1,
    createdByName: 'admin',
    createdAt: '2026-12-01T09:00:00.000Z',
  };
}

const dir = (name: string, percent = 50): CoveragePackage => ({ name, percent, kind: 'directory' });
const file = (name: string, percent = 50): CoveragePackage => ({ name, percent, kind: 'file' });
const comp = (name: string, percent = 50): CoveragePackage => ({
  name,
  percent,
  kind: 'component',
});

describe('coverage breakdown', () => {
  it('hasBreakdown requires packageCount or loaded packages', () => {
    expect(hasBreakdown(record(1))).toBe(false);
    expect(
      hasBreakdown({ ...record(1), packages: undefined as unknown as CoveragePackage[] }),
    ).toBe(false);
    expect(hasBreakdown(record(1, [dir('a')]))).toBe(true);
    expect(hasBreakdown(record(1, [], 3))).toBe(true);
    expect(packagesLoaded(record(1, [], 3))).toBe(false);
    expect(needsBreakdownFetch(record(1, [], 3))).toBe(true);
    expect(needsBreakdownFetch(record(1, [dir('a')]))).toBe(false);
  });

  it('pickBreakdownRecord keeps a listed selection and falls back to the newest with a breakdown', () => {
    const items = [record(5), record(4, [dir('a')]), record(3, [file('b')])];
    expect(pickBreakdownRecord(items, null)?.id).toBe(4);
    expect(pickBreakdownRecord(items, 3)?.id).toBe(3);
    expect(pickBreakdownRecord(items, 99)?.id).toBe(4);
    expect(pickBreakdownRecord(items, 5)?.id).toBe(4);
    expect(pickBreakdownRecord([record(1)], null)).toBeNull();
    expect(pickBreakdownRecord([], 1)).toBeNull();
  });

  it('availableKinds follows directory, file, component order', () => {
    expect(availableKinds(record(1, [comp('c'), file('f'), dir('d')]))).toEqual([
      'directory',
      'file',
      'component',
    ]);
    expect(availableKinds(record(1, [comp('c')]))).toEqual(['component']);
    expect(availableKinds(null)).toEqual([]);
  });

  it('pickKind keeps an available selection and otherwise uses the first available kind', () => {
    const r = record(1, [file('f'), comp('c')]);
    expect(pickKind(r, 'component')).toBe('component');
    expect(pickKind(r, 'directory')).toBe('file');
    expect(pickKind(r, null)).toBe('file');
    expect(pickKind(null, 'file')).toBeNull();
  });

  it('breakdownRows filters by kind and sorts by name without mutating the record', () => {
    const r = record(1, [file('b.go', 10), dir('x'), file('a.go', 20)]);
    expect(breakdownRows(r, 'file')).toEqual([file('a.go', 20), file('b.go', 10)]);
    expect(r.packages[0].name).toBe('b.go');
    expect(breakdownRows(r, null)).toEqual([]);
    expect(breakdownRows(null, 'file')).toEqual([]);
  });
});

describe('COVERAGE_KIND_ORDER', () => {
  it('lists every kind once, directory first', () => {
    expect([...COVERAGE_KIND_ORDER]).toEqual(['directory', 'file', 'component']);
  });
});
