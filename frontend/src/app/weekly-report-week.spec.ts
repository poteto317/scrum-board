import { describe, expect, it } from 'vitest';
import { addWeeks, sundayWeekStart } from './weekly-report-week';

describe('sundayWeekStart', () => {
  it('returns Sunday for a Wednesday', () => {
    expect(sundayWeekStart(new Date(2026, 11, 2))).toBe('2026-11-29');
  });

  it('addWeeks shifts by 7 days', () => {
    expect(addWeeks('2026-11-29', -1)).toBe('2026-11-22');
  });
});