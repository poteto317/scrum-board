import { afterEach, describe, expect, it, vi } from 'vitest';
import { describeCron } from './cron-label';

describe('describeCron', () => {
  it.each([
    ['0 9 * * 1', '毎週月曜 9:00'],
    ['30 18 1 * *', '毎月1日 18:30'],
    ['0 9 * * *', '毎日 9:00'],
    ['0 0 * * *', '毎日 0:00'],
    ['59 23 * * *', '毎日 23:59'],
    ['05 09 * * *', '毎日 9:05'],
    ['0 0 1 * *', '毎月1日 0:00'],
    ['0 0 28 * *', '毎月28日 0:00'],
    ['0 9 01 * *', '毎月1日 9:00'],
  ])('converts the common form %s → %s', (cron, label) => {
    expect(describeCron(cron)).toBe(label);
  });

  it.each([
    ['0 9 * * 0', '毎週日曜 9:00'],
    ['0 9 * * SUN', '毎週日曜 9:00'],
    ['0 9 * * sun', '毎週日曜 9:00'],
    ['0 9 * * 00', '毎週日曜 9:00'],
    ['0 9 * * 6', '毎週土曜 9:00'],
    ['0 9 * * 1,3,5', '毎週月・水・金曜 9:00'],
    ['0 9 * * 5,1', '毎週月・金曜 9:00'],
    ['0 9 * * 1,1', '毎週月曜 9:00'],
    ['0 9 * * 0,6', '毎週土・日曜 9:00'],
    ['0 9 * * 0-6', '毎週月・火・水・木・金・土・日曜 9:00'],
    ['0 9 * * MON,3,fri', '毎週月・水・金曜 9:00'],
    ['0 9 * * 1-3', '毎週月・火・水曜 9:00'],
  ])('lists the weekdays of %s → %s', (cron, label) => {
    expect(describeCron(cron)).toBe(label);
  });

  it.each(['1-5', '1,2,3,4,5', '5,4,3,2,1', 'MON-FRI', '1-FRI', 'mon-5'])(
    'collapses Monday to Friday written as %s into 平日',
    (dow) => {
      expect(describeCron(`0 9 * * ${dow}`)).toBe('平日 9:00');
    },
  );

  it.each([
    [' 0 9 * * 1 ', '毎週月曜 9:00'],
    ['0  9 * * 1', '毎週月曜 9:00'],
    ['0\t9 * * 1', '毎週月曜 9:00'],
  ])('ignores surrounding and repeated whitespace in %j', (cron, label) => {
    expect(describeCron(cron)).toBe(label);
  });

  const itReturnsNull = (cases: [string, string][]) => {
    it.each(cases)('does not convert %s (%j) so the raw expression is shown', (_name, cron) => {
      expect(describeCron(cron)).toBeNull();
    });
  };

  describe('shape of the expression', () => {
    itReturnsNull([
      ['descriptor', '@daily'],
      ['every descriptor', '@every 1h'],
      ['timezone prefix', 'CRON_TZ=Asia/Tokyo 0 9 * * 1'],
      ['four fields', '0 9 * *'],
      ['six fields', '0 9 * * 1 2'],
      ['byte order mark before the expression', '\uFEFF0 9 * * 1'],
      ['byte order mark between fields', '0 9\uFEFF* * 1'],
      ['ideographic space between fields', '0\u30009 * * 1'],
      ['no-break space between fields', '0\u00A09 * * 1'],
      ['empty', ''],
      ['blank', '   '],
    ]);
  });

  describe('minute and hour', () => {
    itReturnsNull([
      ['minute step', '*/5 * * * *'],
      ['minute list', '0,30 9 * * *'],
      ['hour wildcard', '0 * * * *'],
      ['hour range', '0 9-17 * * *'],
      ['minute 60', '60 9 * * *'],
      ['hour 24', '0 24 * * *'],
      ['minute with trailing text', '1abc 9 * * *'],
      ['minute in exponent form', '1e1 9 * * *'],
      ['hour in hex form', '0 0x9 * * *'],
      ['minute with a plus sign', '+5 9 * * *'],
      ['minute with a minus sign', '-1 9 * * *'],
      ['minute with a decimal point', '1.5 9 * * *'],
    ]);
  });

  describe('day of month and month', () => {
    itReturnsNull([
      ['both day and weekday', '0 9 1 * 1'],
      ['month number', '0 9 * 1 *'],
      ['month name', '0 9 * JAN *'],
      ['day list', '0 9 1,15 * *'],
      ['day range', '0 9 1-5 * *'],
      ['day step', '0 9 */2 * *'],
      ['day 0', '0 9 0 * *'],
      ['day 29 (skipped in some months)', '0 9 29 * *'],
      ['day 30 (skipped in some months)', '0 9 30 * *'],
      ['day 31 (skipped in some months)', '0 0 31 * *'],
      ['day 32', '0 9 32 * *'],
      ['question mark in day', '0 9 ? * *'],
      ['question mark in month', '0 9 * ? *'],
    ]);
  });

  describe('day of week', () => {
    itReturnsNull([
      ['weekday 7', '0 9 * * 7'],
      ['weekday step', '0 9 * * 1-5/2'],
      ['weekday range backwards', '0 9 * * FRI-MON'],
      ['weekday with an empty list item', '0 9 * * 1,,3'],
      ['weekday with an open range', '0 9 * * 1-'],
      ['weekday with a three-part range', '0 9 * * 1-3-5'],
      ['weekday that is an inherited property name', '0 9 * * constructor'],
      ['question mark in weekday', '0 9 * * ?'],
    ]);
  });

  describe('without reading the clock', () => {
    afterEach(() => {
      vi.useRealTimers();
    });

    it('gives the same label whatever the current date is', () => {
      vi.useFakeTimers();
      const resultsPerDate = [
        '2026-01-31T00:00:00Z',
        '2028-02-29T12:00:00Z',
        '2030-12-31T23:59:59Z',
      ].map((now) => {
        vi.setSystemTime(new Date(now));
        return [describeCron('0 9 * * 1'), describeCron('30 18 28 * *')];
      });
      expect(resultsPerDate).toEqual(Array(3).fill(['毎週月曜 9:00', '毎月28日 18:30']));
    });
  });
});
