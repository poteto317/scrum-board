import { describe, expect, it } from 'vitest';
import type { CodeLineRecord } from './api';
import { buildCodeLineRows, formatDiff } from './code-lines-diff';

function record(
  id: number,
  branch: string,
  productLines: number,
  testLines: number,
): CodeLineRecord {
  return {
    id,
    projectId: 1,
    productLines,
    testLines,
    branch,
    commitSha: '',
    note: '',
    createdByUserId: 1,
    createdByName: 'admin',
    createdAt: '2026-12-01T09:00:00.000Z',
  };
}

describe('buildCodeLineRows', () => {
  it('compares each record with the next older one of the same branch', () => {
    const rows = buildCodeLineRows([
      record(3, 'main', 100, 50),
      record(2, 'topic', 999, 1),
      record(1, 'main', 130, 40),
    ]);
    expect(
      rows.map((r) => [r.id, r.total, r.productDiff, r.testDiff, r.totalDiff, r.ratio]),
    ).toEqual([
      [3, 150, -30, 10, -20, 0.5],
      [2, 1000, null, null, null, 1 / 999],
      [1, 170, null, null, null, 40 / 130],
    ]);
  });

  it('has no ratio without product code', () => {
    expect(buildCodeLineRows([record(1, 'main', 0, 5)])[0].ratio).toBeNull();
  });
});

describe('formatDiff', () => {
  it('always shows the direction in text', () => {
    expect([1200, -30, 0, null].map(formatDiff)).toEqual(['+1,200', '-30', '±0', '—']);
  });
});
