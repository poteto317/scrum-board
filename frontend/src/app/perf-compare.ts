import { PerfRecord, PerfSample } from './api';

export type PerfCompareCell = number | null;

export type PerfCompareRow = {
  path: string;
  method: string;
  aMedianMs: PerfCompareCell;
  bMedianMs: PerfCompareCell;
  deltaMs: PerfCompareCell;
};

export type PerfCompareModel = {
  aLabel: string;
  bLabel: string;
  aId: number;
  bId: number;
  rows: PerfCompareRow[];
};

function sampleKey(s: Pick<PerfSample, 'path' | 'method'>): string {
  return `${s.path}\0${s.method ?? ''}`;
}

/** First sample per path+method (array order). */
function medianByKey(record: PerfRecord): Map<string, { path: string; method: string; medianMs: number }> {
  const map = new Map<string, { path: string; method: string; medianMs: number }>();
  for (const s of record.samples ?? []) {
    const key = sampleKey(s);
    if (map.has(key)) continue;
    map.set(key, { path: s.path, method: s.method ?? '', medianMs: s.medianMs });
  }
  return map;
}

/** Older record must be `a`, newer `b` (caller responsibility). Δ = B − A. */
export function buildPerfCompare(a: PerfRecord, b: PerfRecord): PerfCompareModel {
  const aMap = medianByKey(a);
  const bMap = medianByKey(b);
  const keys = new Set([...aMap.keys(), ...bMap.keys()]);
  const rows: PerfCompareRow[] = [...keys]
    .sort((ka, kb) => {
      const ra = aMap.get(ka) ?? bMap.get(ka)!;
      const rb = aMap.get(kb) ?? bMap.get(kb)!;
      if (ra.path !== rb.path) return ra.path.localeCompare(rb.path);
      return ra.method.localeCompare(rb.method);
    })
    .map((key) => {
      const left = aMap.get(key);
      const right = bMap.get(key);
      const path = left?.path ?? right!.path;
      const method = left?.method ?? right!.method;
      const aMedianMs = left ? left.medianMs : null;
      const bMedianMs = right ? right.medianMs : null;
      const deltaMs = aMedianMs != null && bMedianMs != null ? bMedianMs - aMedianMs : null;
      return { path, method, aMedianMs, bMedianMs, deltaMs };
    });
  return {
    aLabel: a.label,
    bLabel: b.label,
    aId: a.id,
    bId: b.id,
    rows,
  };
}

/** Pick older as A, newer as B from two records. */
export function orderPerfComparePair(x: PerfRecord, y: PerfRecord): [PerfRecord, PerfRecord] {
  const tx = Date.parse(x.createdAt) || 0;
  const ty = Date.parse(y.createdAt) || 0;
  if (tx !== ty) return tx < ty ? [x, y] : [y, x];
  return x.id < y.id ? [x, y] : [y, x];
}
