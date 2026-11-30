/** Sunday week start as YYYY-MM-DD in local calendar (matches backend / recurring week). */
export function sundayWeekStart(d: Date = new Date()): string {
  const copy = new Date(d.getFullYear(), d.getMonth(), d.getDate());
  copy.setDate(copy.getDate() - copy.getDay());
  const y = copy.getFullYear();
  const m = String(copy.getMonth() + 1).padStart(2, '0');
  const day = String(copy.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

export function addWeeks(weekStart: string, delta: number): string {
  const [y, m, d] = weekStart.split('-').map((x) => Number(x));
  const date = new Date(y, m - 1, d);
  date.setDate(date.getDate() + delta * 7);
  return sundayWeekStart(date);
}

export function weekRangeLabel(weekStart: string): string {
  const [y, m, d] = weekStart.split('-').map((x) => Number(x));
  const start = new Date(y, m - 1, d);
  const end = new Date(start);
  end.setDate(end.getDate() + 6);
  const fmt = (dt: Date) =>
    `${dt.getFullYear()}/${String(dt.getMonth() + 1).padStart(2, '0')}/${String(dt.getDate()).padStart(2, '0')}`;
  return `${fmt(start)} – ${fmt(end)}`;
}