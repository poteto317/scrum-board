import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  DONE_SORT_UPDATED_KEY,
  readDoneSortUpdated,
  writeDoneSortUpdated,
} from './done-sort-storage';

const failing = {
  getItem: () => {
    throw new Error('blocked');
  },
  setItem: () => {
    throw new Error('blocked');
  },
} as unknown as Storage;

describe('done sort storage', () => {
  beforeEach(() => localStorage.removeItem(DONE_SORT_UPDATED_KEY));
  afterEach(() => localStorage.removeItem(DONE_SORT_UPDATED_KEY));

  it('is off when nothing or something unknown is saved', () => {
    expect(readDoneSortUpdated()).toBe(false);
    for (const value of ['', '0', 'yes']) {
      localStorage.setItem(DONE_SORT_UPDATED_KEY, value);
      expect(readDoneSortUpdated()).toBe(false);
    }
  });

  it('reads back what was written', () => {
    writeDoneSortUpdated(true);
    expect(readDoneSortUpdated()).toBe(true);
    writeDoneSortUpdated(false);
    expect(readDoneSortUpdated()).toBe(false);
  });

  it('survives a storage that throws', () => {
    expect(readDoneSortUpdated(failing)).toBe(false);
    expect(() => writeDoneSortUpdated(true, failing)).not.toThrow();
  });
});
