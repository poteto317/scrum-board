import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { describe, it } from 'node:test';
import { buildPerfPostUrl, loadPerfBody, parsePerfBody } from './upload-perf-record.mjs';

describe('upload-perf-record', () => {
  it('--help exits 0 and mentions --file', () => {
    const ran = spawnSync(process.execPath, ['scripts/upload-perf-record.mjs', '--help'], {
      encoding: 'utf8',
    });
    assert.equal(ran.status, 0);
    assert.match(ran.stdout, /--file/);
    assert.doesNotMatch(ran.stdout, /SCRUM_BOARD_LOGIN_PASSWORD=/);
  });

  it('parsePerfBody accepts POST-shaped JSON without I/O', () => {
    const body = parsePerfBody(
      JSON.stringify({ label: 'x', samples: [{ path: '/api/board', medianMs: 1 }] }),
    );
    assert.equal(body.label, 'x');
    assert.equal(body.samples.length, 1);
  });

  it('parsePerfBody rejects non-object roots and missing fields', () => {
    assert.throws(() => parsePerfBody('[]'), /root must be an object/);
    assert.throws(() => parsePerfBody('{"label":1,"samples":[]}'), /label and samples/);
  });

  it('loadPerfBody reads file then parses', () => {
    const dir = mkdtempSync(join(tmpdir(), 'perf-upload-'));
    const file = join(dir, 'r.json');
    writeFileSync(
      file,
      JSON.stringify({ label: 'x', samples: [{ path: '/api/board', medianMs: 1 }] }),
    );
    const body = loadPerfBody(file);
    assert.equal(body.label, 'x');
    assert.equal(body.samples.length, 1);
  });

  it('buildPerfPostUrl encodes projectId', () => {
    assert.equal(
      buildPerfPostUrl('https://example.test/', '1'),
      'https://example.test/api/perf-records?projectId=1',
    );
  });
});
