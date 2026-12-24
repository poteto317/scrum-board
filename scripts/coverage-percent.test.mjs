import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isPercent, roundPercent } from './coverage-percent.mjs';

test('isPercent accepts only finite numbers from 0 to 100', () => {
  for (const value of [0, 100]) assert.equal(isPercent(value), true, `${value}`);
  // '50' shows that a string is not converted.
  for (const value of [-0.1, 100.1, NaN, Infinity, '50']) assert.equal(isPercent(value), false, `${value}`);
});

test('roundPercent rounds to the nearest tenth', () => {
  assert.equal(roundPercent(72.46), 72.5);
  assert.equal(roundPercent(72.44), 72.4);
});
