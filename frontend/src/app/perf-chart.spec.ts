import { describe, expect, it } from 'vitest';
import { PerfRecord } from './api';
import { averageMedianMs, buildPerfChartModel } from './perf-chart';

function rec(partial: Partial<PerfRecord> & Pick<PerfRecord, 'id' | 'createdAt'>): PerfRecord {
  const samples = partial.samples ?? [{ path: '/api/board', medianMs: 100 }];
  return {
    projectId: 1,
    label: `run-${partial.id}`,
    note: null,
    source: null,
    samples,
    sampleCount: samples.length,
    medianMsAvg: 100,
    createdByUserId: 1,
    createdByName: 'u',
    ...partial,
  };
}

describe('perf-chart', () => {
  it('returns null for empty list', () => {
    expect(buildPerfChartModel([])).toBeNull();
  });

  it('averages medians with Math.round', () => {
    expect(
      averageMedianMs(
        rec({
          id: 1,
          createdAt: '2026-01-01T00:00:00Z',
          samples: [
            { path: '/a', medianMs: 10 },
            { path: '/b', medianMs: 11 },
          ],
        }),
      ),
    ).toBe(11);
  });

  it('sorts by createdAt then id ascending and scales Y by max', () => {
    const model = buildPerfChartModel([
      rec({ id: 2, createdAt: '2026-01-02T00:00:00Z', samples: [{ path: '/x', medianMs: 200 }] }),
      rec({ id: 1, createdAt: '2026-01-01T00:00:00Z', samples: [{ path: '/x', medianMs: 100 }] }),
      rec({ id: 3, createdAt: '2026-01-01T00:00:00Z', samples: [{ path: '/x', medianMs: 50 }] }),
    ]);
    expect(model).not.toBeNull();
    expect(model!.points.map((p) => p.id)).toEqual([1, 3, 2]);
    expect(model!.points.map((p) => p.medianMsAvg)).toEqual([100, 50, 200]);
    const top = Math.min(...model!.points.map((p) => p.y));
    const bottom = Math.max(...model!.points.map((p) => p.y));
    expect(model!.points.find((p) => p.id === 2)!.y).toBe(top);
    expect(model!.points.find((p) => p.id === 3)!.y).toBeGreaterThan(top);
    expect(bottom).toBeGreaterThan(top);
    expect(model!.polyline.split(' ').length).toBe(3);
  });

  it('draws a single point without requiring a line', () => {
    const model = buildPerfChartModel([
      rec({ id: 9, createdAt: '2026-01-01T00:00:00Z', samples: [{ path: '/x', medianMs: 0 }] }),
    ]);
    expect(model!.points).toHaveLength(1);
    expect(model!.ariaLabel).toContain('1件');
  });
});
