const format = new Intl.DateTimeFormat('ja-JP', {
  timeZone: 'Asia/Tokyo',
  month: 'long',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});

/** 日本時間の「12月26日 14:05」 */
export function dateTimeInTokyo(at: Date): string {
  return format.format(at);
}
