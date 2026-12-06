import assert from 'node:assert/strict';
import { test } from 'node:test';
import { MAX_BREAKDOWN_ENTRIES, MAX_NAME_RUNES } from './coverage-limits.mjs';

// Pin against the backend limits; update both sides together.
test('limits match the backend', () => {
  assert.equal(MAX_NAME_RUNES, 200);
  assert.equal(MAX_BREAKDOWN_ENTRIES, 500);
});
