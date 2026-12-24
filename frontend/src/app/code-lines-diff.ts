import type { CodeLineRecord } from './api';

export type CodeLineRow = CodeLineRecord & {
  total: number;
  productDiff: number | null;
  testDiff: number | null;
  totalDiff: number | null;
  /** Test lines per product line. */
  ratio: number | null;
};

/** Differences are against the previous record of the same branch in the listed records. */
export function buildCodeLineRows(newestFirst: readonly CodeLineRecord[]): CodeLineRow[] {
  const newer = new Map<string, CodeLineRecord>();
  const rows: CodeLineRow[] = new Array(newestFirst.length);
  // Walk from the oldest, so the map always holds the record that precedes the current one.
  for (let i = newestFirst.length - 1; i >= 0; i--) {
    const record = newestFirst[i];
    const previous = newer.get(record.branch);
    const total = record.productLines + record.testLines;
    rows[i] = {
      ...record,
      total,
      productDiff: previous ? record.productLines - previous.productLines : null,
      testDiff: previous ? record.testLines - previous.testLines : null,
      totalDiff: previous ? total - previous.productLines - previous.testLines : null,
      ratio: record.productLines > 0 ? record.testLines / record.productLines : null,
    };
    newer.set(record.branch, record);
  }
  return rows;
}

export function formatDiff(diff: number | null): string {
  if (diff === null) return '—';
  if (diff === 0) return '±0';
  return `${diff > 0 ? '+' : ''}${diff.toLocaleString('en-US')}`;
}
