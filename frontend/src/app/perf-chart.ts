import { PerfRecord } from './api';
import { buildRecordChart } from './record-chart';

export type PerfChartPoint = {
  id: number;
  medianMsAvg: number;
  x: number;
  y: number;
};

export type PerfChartModel = {
  width: number;
  height: number;
  points: PerfChartPoint[];
  polyline: string;
  ariaLabel: string;
};

/** Average of sample medianMs for one run, rounded to integer ms. Prefers list summary when samples empty. */
export function averageMedianMs(record: PerfRecord): number {
  const samples = record.samples ?? [];
  if (!samples.length) {
    if (typeof record.medianMsAvg === 'number' && Number.isFinite(record.medianMsAvg)) {
      return Math.round(record.medianMsAvg);
    }
    return 0;
  }
  let sum = 0;
  for (const s of samples) sum += s.medianMs;
  return Math.round(sum / samples.length);
}

/** Perf chart: the Y axis goes up to the largest average. */
export function buildPerfChartModel(records: PerfRecord[]): PerfChartModel | null {
  const maxY = Math.max(0, ...records.map(averageMedianMs));
  const scaleMax = maxY === 0 ? 1 : maxY;
  const chart = buildRecordChart(records, (row) => averageMedianMs(row) / scaleMax);
  if (!chart) return null;
  const points: PerfChartPoint[] = chart.rows.map(({ record, x, y }) => ({
    id: record.id,
    medianMsAvg: averageMedianMs(record),
    x,
    y,
  }));
  const latest = points[points.length - 1];
  const ariaLabel = `計測推移、${records.length}件、最新平均 ${latest.medianMsAvg} ms`;
  const { width, height, polyline } = chart;
  return { width, height, points, polyline, ariaLabel };
}
