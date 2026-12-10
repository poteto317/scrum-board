import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import {
  buildPerfRecordBody,
  defaultMeasurePaths,
  joinBasePath,
  medianInt,
  parsePathsCsv,
  utcDateLabel,
} from './measure-perf-record.mjs';

describe('measure-perf-record', () => {
  it('--help exits 0 without secrets', () => {
    const ran = spawnSync(process.execPath, ['scripts/measure-perf-record.mjs', '--help'], {
      encoding: 'utf8',
    });
    assert.equal(ran.status, 0);
    assert.match(ran.stdout, /Measure endpoints/);
  });

  it('medianInt rounds the middle', () => {
    assert.equal(medianInt([10]), 10);
    assert.equal(medianInt([1, 100, 2]), 2);
    assert.equal(medianInt([1, 2, 3, 4]), 3);
  });

  it('default paths include board meta and board list', () => {
    assert.deepEqual(defaultMeasurePaths('1'), [
      '/api/board/meta',
      '/api/board?projectId=1',
    ]);
  });

  it('buildPerfRecordBody shapes samples', () => {
    const body = buildPerfRecordBody({
      label: 'ci weekly perf 2026-12-10',
      source: 'github-actions',
      note: 'workflow x run 1',
      samples: [{ path: '/api/board/meta', medianMs: 12 }],
    });
    assert.equal(body.samples[0].method, 'GET');
    assert.equal(body.samples[0].medianMs, 12);
    assert.equal(body.source, 'github-actions');
  });

  it('utcDateLabel uses UTC calendar date', () => {
    assert.equal(utcDateLabel(new Date('2026-12-10T23:30:00Z')), 'ci weekly perf 2026-12-10');
  });

  it('parsePathsCsv trims and drops empties', () => {
    assert.deepEqual(parsePathsCsv(' /a , ,/b '), ['/a', '/b']);
    assert.deepEqual(parsePathsCsv(''), []);
  });

  it('joinBasePath normalizes slashes', () => {
    assert.equal(joinBasePath('https://ex.test/', '/api/x'), 'https://ex.test/api/x');
    assert.equal(joinBasePath('https://ex.test', 'api/x'), 'https://ex.test/api/x');
  });
});
