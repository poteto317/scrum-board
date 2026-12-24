import { CoverageRecord } from './api';
import { buildRecordChart } from './record-chart';

export type CoverageChartPoint = {
  id: number;
  percent: number;
  x: number;
  y: number;
};

export type CoverageChartModel = {
  width: number;
  height: number;
  points: CoverageChartPoint[];
  polyline: string;
  ariaLabel: string;
};

/** Coverage chart: the Y axis is fixed to 0-100. */
export function buildCoverageChartModel(records: CoverageRecord[]): CoverageChartModel | null {
  const chart = buildRecordChart(records, (row) => Math.min(100, Math.max(0, row.percent)) / 100);
  if (!chart) return null;
  const points: CoverageChartPoint[] = chart.rows.map(({ record, x, y }) => ({
    id: record.id,
    percent: record.percent,
    x,
    y,
  }));
  const latest = chart.rows[chart.rows.length - 1].record;
  const ariaLabel = `カバレッジ推移、${records.length}件、最新 ${formatPercent(latest.percent)}%`;
  const { width, height, polyline } = chart;
  return { width, height, points, polyline, ariaLabel };
}

function formatPercent(p: number): string {
  const clamped = Math.min(100, Math.max(0, p));
  return (Math.round(clamped * 10) / 10).toFixed(1).replace(/\.0$/, '');
}
