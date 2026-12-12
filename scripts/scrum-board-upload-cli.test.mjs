import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, symlinkSync, realpathSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { describe, it } from 'node:test';
import { parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';

const die = (msg) => {
  throw new Error(msg);
};
const env = {
  SCRUM_BOARD_BASE_URL: 'https://env.test/',
  SCRUM_BOARD_LOGIN_NAME: 'e',
  SCRUM_BOARD_LOGIN_PASSWORD: 'ep',
  SCRUM_BOARD_AUTH_USER: 'au',
  SCRUM_BOARD_AUTH_PASSWORD: 'ap',
  PERF_PROJECT_ID: '2',
  COVERAGE_PROJECT_ID: '3',
};
const options = { env, projectIdEnv: ['PERF_PROJECT_ID', 'COVERAGE_PROJECT_ID'], required: 'file', die };
const resolve = (args, over = {}) =>
  resolveLoginConfig(parseUploadCli({ file: { type: 'string' } }, args), { ...options, ...over });

describe('resolveLoginConfig', () => {
  it('takes flags first, then the environment in the given order', () => {
    assert.deepEqual(resolve(['--file', 'f']), {
      baseUrl: 'https://env.test',
      projectId: '2',
      loginName: 'e',
      password: 'ep',
      basicUser: 'au',
      basicPass: 'ap',
    });
    const flags = resolve([
      '--file', 'f', '--base-url', 'https://flag.test', '--project-id', '9',
      '--login-name', 'u', '--password', 'p', '--login-password', 'lp',
    ]);
    assert.equal(flags.baseUrl, 'https://flag.test');
    assert.equal(flags.projectId, '9');
    assert.equal(flags.password, 'lp');
    assert.equal(resolve(['--file', 'f'], { projectIdEnv: ['COVERAGE_PROJECT_ID'] }).projectId, '3');
  });

  it('reports the first missing input in order', () => {
    const none = { env: {} };
    assert.throws(() => resolve([], none), /^Error: missing --base-url \/ SCRUM_BOARD_BASE_URL$/);
    assert.throws(
      () => resolve(['--base-url', 'https://x.test'], none),
      /^Error: missing --project-id \/ PERF_PROJECT_ID \/ COVERAGE_PROJECT_ID$/,
    );
    const two = ['--base-url', 'https://x.test', '--project-id', '1'];
    assert.throws(() => resolve(two, none), /^Error: missing --file$/);
    assert.throws(() => resolve([...two, '--file', 'f'], none), /^Error: missing login credentials$/);
    assert.throws(
      () => resolve(['--file', 'f', '--basic-user', 'a'], { env: { ...env, SCRUM_BOARD_AUTH_PASSWORD: '' }, basicPairMessage: 'pair' }),
      /^Error: pair$/,
    );
  });
});

describe('postRecord', () => {
  it('sends the body as JSON and dies with the status of a failure', async (t) => {
    const sent = [];
    t.mock.method(globalThis, 'fetch', async (url, init) => {
      sent.push([url, init]);
      return { ok: false, status: 500 };
    });
    await assert.rejects(
      postRecord({ url: 'u', headers: { a: '1' }, body: { x: 1 }, failure: 'create x failed', die }),
      /^Error: create x failed: 500$/,
    );
    assert.deepEqual(sent, [['u', { method: 'POST', headers: { a: '1' }, body: '{"x":1}' }]]);
  });
});

describe('upload-coverage-record', () => {
  it('does nothing when imported', () => {
    // In a child process: without the guard, main() would exit the test process.
    const importer = join(mkdtempSync(join(tmpdir(), 'cov-import-')), 'importer.mjs');
    const url = pathToFileURL(realpathSync('scripts/upload-coverage-record.mjs')).href;
    writeFileSync(importer, `await import(${JSON.stringify(url)});\n`);
    const ran = spawnSync(process.execPath, [importer], { encoding: 'utf8' });
    assert.deepEqual([ran.status, ran.stdout, ran.stderr], [0, '', '']);
  });

  it('runs when started by its path or through a symlink', () => {
    const script = realpathSync('scripts/upload-coverage-record.mjs');
    const link = join(mkdtempSync(join(tmpdir(), 'cov-link-')), 'link.mjs');
    symlinkSync(script, link);
    for (const path of [script, link]) {
      const ran = spawnSync(process.execPath, [path, '--help'], { encoding: 'utf8' });
      assert.equal(ran.status, 0);
      assert.match(ran.stdout, /--from-go-cover/);
    }
  });
});
