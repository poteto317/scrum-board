import { describe, expect, it } from 'vitest';
import { CoverageRecord, PerfRecord } from './api';
import { buildCoverageChartModel } from './coverage-chart';
import { buildPerfChartModel } from './perf-chart';

/** #387: the geometry of both trend charts, fixed by value before they share one function. */
const base = { projectId: 1, createdByUserId: 1, createdByName: 'u' };

function coverage(id: number, percent: number, createdAt: string): CoverageRecord {
  return {
    ...base,
    id,
    percent,
    createdAt,
    branch: 'main',
    commitSha: '',
    note: '',
    packages: [],
    packageCount: 0,
  };
}

function perf(id: number, medianMs: number, createdAt: string): PerfRecord {
  return {
    ...base,
    id,
    createdAt,
    label: `run-${id}`,
    note: null,
    source: null,
    samples: [{ path: '/api/board', medianMs }],
    sampleCount: 1,
    medianMsAvg: medianMs,
  };
}

// Newest first, two records at the same time, and one time that cannot be parsed (counts as 0).
const day = '2026-01-02T00:00:00Z';

describe('record charts (#387)', () => {
  it('18: coverage points, order, clamping and label', () => {
    const records = [coverage(3, 120, day), coverage(2, 50, day), coverage(1, -5, 'unknown')];
    expect(buildCoverageChartModel(records)).toEqual({
      width: 640,
      height: 160,
      points: [
        { id: 1, percent: -5, x: 12, y: 148 },
        { id: 2, percent: 50, x: 320, y: 80 },
        { id: 3, percent: 120, x: 628, y: 12 },
      ],
      polyline: '12,148 320,80 628,12',
      ariaLabel: 'カバレッジ推移、3件、最新 100%',
    });
    expect(records.map((r) => r.id)).toEqual([3, 2, 1]);
  });

  it('18: perf points, order, scale by the largest value and label', () => {
    const records = [perf(3, 50, day), perf(2, 200, day), perf(1, 100, 'unknown')];
    expect(buildPerfChartModel(records)).toEqual({
      width: 640,
      height: 160,
      points: [
        { id: 1, medianMsAvg: 100, x: 12, y: 80 },
        { id: 2, medianMsAvg: 200, x: 320, y: 12 },
        { id: 3, medianMsAvg: 50, x: 628, y: 114 },
      ],
      polyline: '12,80 320,12 628,114',
      ariaLabel: '計測推移、3件、最新平均 50 ms',
    });
    expect(records.map((r) => r.id)).toEqual([3, 2, 1]);
  });

  it('18: all zero stays on the baseline', () => {
    const model = buildPerfChartModel([perf(1, 0, day), perf(2, 0, day)]);
    expect(model?.points.map((p) => p.y)).toEqual([148, 148]);
  });

  it('18: one record is centred', () => {
    expect(buildCoverageChartModel([coverage(1, 50, day)])?.points).toEqual([
      { id: 1, percent: 50, x: 320, y: 80 },
    ]);
    expect(buildPerfChartModel([perf(1, 100, day)])?.points).toEqual([
      { id: 1, medianMsAvg: 100, x: 320, y: 12 },
    ]);
  });

  it('18: no record gives no chart', () => {
    expect(buildCoverageChartModel([])).toBeNull();
    expect(buildPerfChartModel([])).toBeNull();
  });
});
