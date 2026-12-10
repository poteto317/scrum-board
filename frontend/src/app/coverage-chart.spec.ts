import { describe, expect, it } from 'vitest';
import { CoverageRecord } from './api';
import { buildCoverageChartModel } from './coverage-chart';

function rec(partial: Partial<CoverageRecord> & Pick<CoverageRecord, 'id' | 'percent' | 'createdAt'>): CoverageRecord {
  return {
    projectId: 1,
    branch: 'main',
    commitSha: '',
    note: '',
    packages: [],
    packageCount: 0,
    createdByUserId: 1,
    createdByName: 'A',
    ...partial,
  };
}

describe('buildCoverageChartModel', () => {
  it('returns null for empty', () => {
    expect(buildCoverageChartModel([])).toBeNull();
  });

  it('places a single point', () => {
    const m = buildCoverageChartModel([rec({ id: 1, percent: 50, createdAt: '2026-01-02T00:00:00Z' })]);
    expect(m?.points).toHaveLength(1);
    expect(m?.points[0].x).toBe(m!.width / 2);
    expect(m?.ariaLabel).toContain('1件');
  });

  it('sorts ascending and builds a polyline', () => {
    const m = buildCoverageChartModel([
      rec({ id: 2, percent: 80, createdAt: '2026-01-03T00:00:00Z' }),
      rec({ id: 1, percent: 40, createdAt: '2026-01-01T00:00:00Z' }),
    ]);
    expect(m?.points.map((p) => p.id)).toEqual([1, 2]);
    expect(m?.polyline.split(' ')).toHaveLength(2);
    expect(m?.ariaLabel).toContain('最新 80%');
  });
});
