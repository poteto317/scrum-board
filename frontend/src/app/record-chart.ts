export type RecordChartRow = { id: number; createdAt: string };

export type RecordChartGeometry<T> = {
  width: number;
  height: number;
  /** Ascending by creation time, then id. */
  rows: { record: T; x: number; y: number }[];
  polyline: string;
};

const WIDTH = 640;
const HEIGHT = 160;
const PAD_X = 12;
const PAD_Y = 12;

/**
 * Pure geometry of a trend chart over records (API order may be newest-first).
 * `heightRatio` gives one record's height from 0 to 1. Null when there is no record.
 */
export function buildRecordChart<T extends RecordChartRow>(
  records: readonly T[],
  heightRatio: (record: T) => number,
): RecordChartGeometry<T> | null {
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
  const rows = asc.map((record, i) => {
    const x = n === 1 ? WIDTH / 2 : PAD_X + (innerW * i) / (n - 1);
    const y = PAD_Y + innerH * (1 - heightRatio(record));
    return { record, x, y };
  });
  const polyline = rows.map((p) => `${p.x},${p.y}`).join(' ');
  return { width: WIDTH, height: HEIGHT, rows, polyline };
}
