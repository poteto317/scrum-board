import { describe, expect, it } from 'vitest';
import { PerfRecord } from './api';
import { buildPerfCompare, orderPerfComparePair } from './perf-compare';

function rec(partial: Partial<PerfRecord> & Pick<PerfRecord, 'id' | 'createdAt' | 'label'>): PerfRecord {
  const samples = partial.samples ?? [];
  return {
    projectId: 1,
    note: null,
    source: null,
    samples,
    sampleCount: samples.length,
    medianMsAvg: 0,
    createdByUserId: 1,
    createdByName: 'u',
    ...partial,
  };
}

describe('perf-compare', () => {
  it('orders older as A', () => {
    const older = rec({ id: 1, createdAt: '2026-01-01T00:00:00Z', label: 'old' });
    const newer = rec({ id: 2, createdAt: '2026-01-02T00:00:00Z', label: 'new' });
    expect(orderPerfComparePair(newer, older).map((r) => r.id)).toEqual([1, 2]);
  });

  it('aligns by path+method, first-wins duplicates, delta B-A', () => {
    const a = rec({
      id: 1,
      createdAt: '2026-01-01T00:00:00Z',
      label: 'A',
      samples: [
        { path: '/board', method: 'GET', medianMs: 100 },
        { path: '/board', method: 'GET', medianMs: 999 },
        { path: '/only-a', medianMs: 40 },
      ],
    });
    const b = rec({
      id: 2,
      createdAt: '2026-01-02T00:00:00Z',
      label: 'B',
      samples: [
        { path: '/board', method: 'GET', medianMs: 120 },
        { path: '/only-b', method: 'POST', medianMs: 5 },
      ],
    });
    const model = buildPerfCompare(a, b);
    expect(model.aId).toBe(1);
    expect(model.bId).toBe(2);
    const board = model.rows.find((r) => r.path === '/board' && r.method === 'GET')!;
    expect(board.aMedianMs).toBe(100);
    expect(board.bMedianMs).toBe(120);
    expect(board.deltaMs).toBe(20);
    const onlyA = model.rows.find((r) => r.path === '/only-a')!;
    expect(onlyA.aMedianMs).toBe(40);
    expect(onlyA.bMedianMs).toBeNull();
    expect(onlyA.deltaMs).toBeNull();
    const onlyB = model.rows.find((r) => r.path === '/only-b')!;
    expect(onlyB.method).toBe('POST');
    expect(onlyB.aMedianMs).toBeNull();
    expect(onlyB.bMedianMs).toBe(5);
  });
});
