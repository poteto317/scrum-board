import { describe, expect, it } from 'vitest';
import { sprintPresetEndDate } from './sprint-duration';

describe('sprintPresetEndDate', () => {
  it('computes inclusive 2-week end from start', () => {
    expect(sprintPresetEndDate('2026-01-05', 2)).toBe('2026-01-18');
  });
});