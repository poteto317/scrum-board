import { CoverageRecord } from './api';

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

const WIDTH = 640;
const HEIGHT = 160;
const PAD_X = 12;
const PAD_Y = 12;

/** Pure chart geometry from coverage records (API order may be newest-first). */
export function buildCoverageChartModel(records: CoverageRecord[]): CoverageChartModel | null {
  if (!records.length) return null;
  const asc = [...records].sort((a, b) => {
    const ta = Date.parse(a.createdAt) || 0;
    const tb = Date.parse(b.createdAt) || 0;
    if (ta !== tb) return ta - tb;
    return a.id - b.id;
  });
  const n = asc.length;
  const innerW = WIDTH - PAD_X * 2;
  const innerH = HEIGHT - PAD_Y * 2;
  const points: CoverageChartPoint[] = asc.map((row, i) => {
    const x = n === 1 ? WIDTH / 2 : PAD_X + (innerW * i) / (n - 1);
    const clamped = Math.min(100, Math.max(0, row.percent));
    const y = PAD_Y + innerH * (1 - clamped / 100);
    return { id: row.id, percent: row.percent, x, y };
  });
  const polyline = points.map((p) => `${p.x},${p.y}`).join(' ');
  const latest = asc[asc.length - 1];
  const ariaLabel = `カバレッジ推移、${n}件、最新 ${formatPercent(latest.percent)}%`;
  return { width: WIDTH, height: HEIGHT, points, polyline, ariaLabel };
}

function formatPercent(p: number): string {
  const clamped = Math.min(100, Math.max(0, p));
  return (Math.round(clamped * 10) / 10).toFixed(1).replace(/\.0$/, '');
}
