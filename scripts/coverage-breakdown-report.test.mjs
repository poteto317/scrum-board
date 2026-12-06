import assert from 'node:assert/strict';
import { test } from 'node:test';
import { breakdownReport } from './coverage-breakdown-report.mjs';

test('breakdownReport warns only for partial breakdowns', () => {
  const clean = breakdownReport({ packages: [{}, {}], excluded: 0, truncated: 0 });
  assert.deepEqual(clean, {
    fields: { packagesSent: 2, packagesExcluded: 0, packagesTruncated: 0 },
    warnings: [],
  });
  const partial = breakdownReport({ packages: [{}], excluded: 3, truncated: 4 });
  assert.deepEqual(partial.fields, { packagesSent: 1, packagesExcluded: 3, packagesTruncated: 4 });
  assert.equal(partial.warnings.length, 2);
});
