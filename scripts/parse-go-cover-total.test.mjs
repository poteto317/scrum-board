import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseGoCoverTotal } from './parse-go-cover-total.mjs';

test('parses total line', () => {
  const out = `
kanban/foo.go:10:\tFn\t80.0%
total:\t\t\t\t\t\t\t\t\t(statements)\t\t\t\t72.5%
`;
  assert.equal(parseGoCoverTotal(out), 72.5);
});

test('rejects missing total', () => {
  assert.throws(() => parseGoCoverTotal('no total here'), /total line not found/);
});

test('rejects out of range', () => {
  assert.throws(() => parseGoCoverTotal('total: (statements) 100.1%'), /invalid total percent/);
});
