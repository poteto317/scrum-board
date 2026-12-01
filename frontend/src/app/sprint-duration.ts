/**
 * Inclusive sprint range: start + (weeks×7 − 1) civil calendar days.
 * Uses UTC Date only as a calendar arithmetic vehicle (same civil result as Tokyo DATE math).
 */
export function sprintPresetEndDate(startDate: string, weeks: number): string {
  const parts = startDate.split('-').map((p) => Number(p));
  if (parts.length !== 3 || parts.some((n) => !Number.isFinite(n))) {
    return '';
  }
  const [y, m, d] = parts;
  const dt = new Date(Date.UTC(y, m - 1, d + weeks * 7 - 1));
  return dt.toISOString().slice(0, 10);
}

export type SprintCreateDuration = '1' | '2' | '3' | '4' | 'custom' | 'weekly';