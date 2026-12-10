import { PerfRecord } from './api';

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

const WIDTH = 640;
const HEIGHT = 160;
const PAD_X = 12;
const PAD_Y = 12;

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

/** Pure chart geometry from perf records (API order may be newest-first). */
export function buildPerfChartModel(records: PerfRecord[]): PerfChartModel | null {
  if (!records.length) return null;
  const asc = [...records].sort((a, b) => {
    const ta = Date.parse(a.createdAt) || 0;
    const tb = Date.parse(b.createdAt) || 0;
    if (ta !== tb) return ta - tb;
    return a.id - b.id;
  });
  const values = asc.map(averageMedianMs);
  const maxY = Math.max(0, ...values);
  const scaleMax = maxY === 0 ? 1 : maxY;
  const n = asc.length;
  const innerW = WIDTH - PAD_X * 2;
  const innerH = HEIGHT - PAD_Y * 2;
  const points: PerfChartPoint[] = asc.map((row, i) => {
    const x = n === 1 ? WIDTH / 2 : PAD_X + (innerW * i) / (n - 1);
    const v = values[i];
    const y = PAD_Y + innerH * (1 - v / scaleMax);
    return { id: row.id, medianMsAvg: v, x, y };
  });
  const polyline = points.map((p) => `${p.x},${p.y}`).join(' ');
  const latest = points[points.length - 1];
  const ariaLabel = `計測推移、${n}件、最新平均 ${latest.medianMsAvg} ms`;
  return { width: WIDTH, height: HEIGHT, points, polyline, ariaLabel };
}
