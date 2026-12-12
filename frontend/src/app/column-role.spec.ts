import { describe, expect, it } from 'vitest';
import { isCloseColumnName, isDoneColumnName } from './column-role';

describe('column roles', () => {
  it.each([
    ['Done', true, false],
    ['Close', false, true],
    ['Todo', false, false],
    ['done', false, false],
    ['CLOSE', false, false],
    [' Done', false, false],
    ['', false, false],
  ])('%j', (name, done, close) => {
    expect(isDoneColumnName(name)).toBe(done);
    expect(isCloseColumnName(name)).toBe(close);
  });
});
