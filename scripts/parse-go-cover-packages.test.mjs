import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseGoCoverBreakdown } from './parse-go-cover-packages.mjs';

test('averages function percents by directory', () => {
  const text = `
github.com/x/a/file.go:1:\tF1\t100.0%
github.com/x/a/other.go:2:\tF2\t80.0%
github.com/x/b/c.go:3:\tF3\t50.0%
total:\t\t(statements)\t90.0%
`;
  const dirs = parseGoCoverBreakdown(text).packages.filter((p) => p.kind === 'directory');
  assert.deepEqual(dirs, [
    { name: 'github.com/x/a', percent: 90, kind: 'directory' },
    { name: 'github.com/x/b', percent: 50, kind: 'directory' },
  ]);
});

test('breakdown keeps everything when exactly at maxEntries', () => {
  const got = parseGoCoverBreakdown('a/x.go:1:\tF\t10.0%\n', { maxEntries: 2 });
  assert.equal(got.truncated, 0);
  assert.equal(got.packages.length, 2);
});

const SAMPLE = `
github.com/x/b/c.go:3:\tF3\t50.0%
github.com/x/a/other.go:2:\tF2\t80.0%
github.com/x/a/file.go:1:\tF1\t100.0%
github.com/x/a/file.go:9:\tF4\t60.0%
total:\t\t(statements)\t70.0%
`;

test('breakdown lists directories then files with kinds', () => {
  const got = parseGoCoverBreakdown(SAMPLE);
  assert.deepEqual(got, {
    packages: [
      { name: 'github.com/x/a', percent: 80, kind: 'directory' },
      { name: 'github.com/x/b', percent: 50, kind: 'directory' },
      { name: 'github.com/x/a/file.go', percent: 80, kind: 'file' },
      { name: 'github.com/x/a/other.go', percent: 80, kind: 'file' },
      { name: 'github.com/x/b/c.go', percent: 50, kind: 'file' },
    ],
    excluded: 0,
    truncated: 0,
  });
});

test('breakdown truncates files first beyond maxEntries', () => {
  const got = parseGoCoverBreakdown(SAMPLE, { maxEntries: 3 });
  assert.equal(got.truncated, 2);
  assert.deepEqual(
    got.packages.map((p) => p.kind),
    ['directory', 'directory', 'file'],
  );
});

test('breakdown excludes names longer than 200 characters', () => {
  const longDir = 'd/' + 'x'.repeat(200);
  const got = parseGoCoverBreakdown(`${longDir}/f.go:1:\tF\t10.0%\nok/a.go:1:\tG\t20.0%\n`);
  assert.equal(got.excluded, 2);
  assert.deepEqual(got.packages, [
    { name: 'ok', percent: 20, kind: 'directory' },
    { name: 'ok/a.go', percent: 20, kind: 'file' },
  ]);
});

test('breakdown skips out of range lines and rounds the average to one decimal place', () => {
  const got = parseGoCoverBreakdown(
    'a/x.go:1:\tF\t100.0%\na/x.go:2:\tG\t100.0%\na/x.go:3:\tH\t50.0%\na/y.go:1:\tI\t100.1%\n',
  );
  assert.deepEqual(got.packages, [
    { name: 'a', percent: 83.3, kind: 'directory' },
    { name: 'a/x.go', percent: 83.3, kind: 'file' },
  ]);
});
