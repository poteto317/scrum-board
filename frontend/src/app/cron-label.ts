const DOW_NAMES: Record<string, number> = {
  sun: 0,
  mon: 1,
  tue: 2,
  wed: 3,
  thu: 4,
  fri: 5,
  sat: 6,
};
const DOW_CHARS = ['日', '月', '火', '水', '木', '金', '土'];
const WEEKDAYS = [1, 2, 3, 4, 5];
/** 曜日の並び（月曜始まり、日曜は最後）。「毎週」の表記はこの順に曜日名を並べる。 */
const WEEK_ORDER_MON_FIRST = [1, 2, 3, 4, 5, 6, 0];
/**
 * フィールドの区切り。ASCII の空白だけ。JS の `\s` は BOM も空白にするので使わない。
 * 全角空白・ノーブレークスペースは、サーバーが空白として受け付けても変換せず、元の式を出す（安全な側に倒す）。
 */
const FIELD_SEPARATOR = /[ \t\n\v\f\r]+/;
/** 「毎月」の表記に変換する最大の日（28）。29〜31 日は、その日のない月に実行されないので変換しない。 */
const MAX_CONVERTED_MONTH_DAY = 28;

/** `^\d+$` に一致する文字列だけを 10 進数として読む。範囲の外・数字以外は null（Number() の緩い解釈に頼らない）。 */
function parseIntInRange(text: string, min: number, max: number): number | null {
  if (!/^\d+$/.test(text)) return null;
  const n = parseInt(text, 10);
  return n >= min && n <= max ? n : null;
}

/** 曜日 1 つ（数字 0〜6 か、SUN〜SAT。大文字・小文字は区別しない）。読めなければ null。 */
function parseDow(text: string): number | null {
  const name = text.toLowerCase();
  return Object.hasOwn(DOW_NAMES, name) ? DOW_NAMES[name] : parseIntInRange(text, 0, 6);
}

/** カンマで区切った曜日の 1 要素（数字・名前、または `始点-終点` の範囲）を曜日の一覧にする。読めなければ null。 */
function dowPart(part: string): number[] | null {
  const ends = part.split('-');
  if (ends.length === 1) {
    const day = parseDow(ends[0]);
    return day === null ? null : [day];
  }
  if (ends.length !== 2) return null;
  const from = parseDow(ends[0]);
  const to = parseDow(ends[1]);
  if (from === null || to === null || from > to) return null;
  return Array.from({ length: to - from + 1 }, (_, i) => from + i);
}

/** 曜日のフィールド（数字・名前・範囲・リストの混在）を曜日の集合に直す。読めなければ null。 */
function dowSet(field: string): Set<number> | null {
  const days = new Set<number>();
  for (const part of field.split(',')) {
    const parsed = dowPart(part);
    if (parsed === null) return null;
    for (const day of parsed) days.add(day);
  }
  return days;
}

/** 読み取った実行の予定。文法（どの形か）だけを持ち、文言は持たない。 */
type Schedule =
  | { kind: 'daily'; hour: number; minute: number }
  | { kind: 'weekly'; hour: number; minute: number; days: Set<number> }
  | { kind: 'monthly'; hour: number; minute: number; dayOfMonth: number };

/** 5 フィールドの cron 式を、変換できる形に読み取る。できなければ null（式の文字列だけで決まり、現在の日付は読まない）。 */
function parseSchedule(cron: string): Schedule | null {
  const fields = cron.split(FIELD_SEPARATOR).filter((field) => field !== '');
  if (fields.length !== 5) return null;
  const [minuteField, hourField, domField, monthField, dowField] = fields;
  const minute = parseIntInRange(minuteField, 0, 59);
  const hour = parseIntInRange(hourField, 0, 23);
  if (minute === null || hour === null || monthField !== '*') return null;
  if (domField === '*' && dowField === '*') return { kind: 'daily', hour, minute };
  if (domField === '*') {
    const days = dowSet(dowField);
    return days ? { kind: 'weekly', hour, minute, days } : null;
  }
  if (dowField === '*') {
    const dayOfMonth = parseIntInRange(domField, 1, MAX_CONVERTED_MONTH_DAY);
    return dayOfMonth === null ? null : { kind: 'monthly', hour, minute, dayOfMonth };
  }
  return null;
}

/** 月〜金のちょうど 5 日なら「平日」。それ以外は「毎週」＋月〜日の順（日曜は最後）の曜日名を「・」でつなぎ、末尾に「曜」。 */
function weekLabel(days: Set<number>): string {
  if (days.size === WEEKDAYS.length && WEEKDAYS.every((day) => days.has(day))) return '平日';
  const ordered = WEEK_ORDER_MON_FIRST.filter((day) => days.has(day));
  return `毎週${ordered.map((day) => DOW_CHARS[day]).join('・')}曜`;
}

/** 予定を日本語の表記にする（文言だけを持つ）。時は 0 埋めなし、分は 2 桁。 */
function formatSchedule(schedule: Schedule): string {
  const time = `${schedule.hour}:${String(schedule.minute).padStart(2, '0')}`;
  switch (schedule.kind) {
    case 'daily':
      return `毎日 ${time}`;
    case 'weekly':
      return `${weekLabel(schedule.days)} ${time}`;
    case 'monthly':
      return `毎月${schedule.dayOfMonth}日 ${time}`;
  }
}

/**
 * cron 式（5 フィールド）を日本語の表記にする。よくある形（毎日・毎週・毎月・平日）だけを変換し、
 * できなければ null を返す（呼び出し側が元の式をそのまま出す）。
 */
export function describeCron(cron: string): string | null {
  const schedule = parseSchedule(cron);
  return schedule ? formatSchedule(schedule) : null;
}
