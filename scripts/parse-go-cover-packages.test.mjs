import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseGoCoverPackages } from './parse-go-cover-packages.mjs';

test('averages function percents by directory', () => {
  const text = `
github.com/x/a/file.go:1:\tF1\t100.0%
github.com/x/a/other.go:2:\tF2\t80.0%
github.com/x/b/c.go:3:\tF3\t50.0%
total:\t\t(statements)\t90.0%
`;
  const pkgs = parseGoCoverPackages(text);
  assert.deepEqual(pkgs, [
    { name: 'github.com/x/a', percent: 90 },
    { name: 'github.com/x/b', percent: 50 },
  ]);
});
