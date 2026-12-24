import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtempSync, realpathSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, describe, it } from 'node:test';
import { pathToFileURL } from 'node:url';

// The shared module's tests cannot catch a script passing it the wrong env order, flag or message,
// so run each script against a fake board.
let server;
let baseUrl;
let requests = [];
let logins = 0;
let postStatus = 200;
const dir = mkdtempSync(join(tmpdir(), 'upload-wiring-'));

before(async () => {
  server = createServer((req, res) => {
    let body = '';
    req.on('data', (chunk) => (body += chunk));
    req.on('end', () => {
      if (req.url === '/api/auth/login') {
        logins += 1;
        return res.writeHead(200, { 'Set-Cookie': 'sb_session=s; Path=/' }).end('{}');
      }
      requests.push([req.method, req.url, req.headers.cookie, body]);
      const status = req.method === 'POST' ? postStatus : 200;
      res.writeHead(status, { 'Content-Type': 'application/json' }).end('{"id":7,"percent":50,"branch":"main","label":"l"}');
    });
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  baseUrl = `http://127.0.0.1:${server.address().port}`;
});

after(() => server.close());

/** Runs node with only the given environment, so the caller's variables do not leak in. */
async function runNode(nodeArgs, env = {}) {
  requests = [];
  logins = 0;
  const child = spawn(process.execPath, nodeArgs, {
    env: {
      SCRUM_BOARD_BASE_URL: baseUrl,
      SCRUM_BOARD_LOGIN_NAME: 'u',
      SCRUM_BOARD_LOGIN_PASSWORD: 'p',
      ...env,
    },
  });
  let stdout = '';
  let stderr = '';
  child.stdout.on('data', (chunk) => (stdout += chunk));
  child.stderr.on('data', (chunk) => (stderr += chunk));
  const code = await new Promise((resolve) => child.on('close', resolve));
  return { code, stdout, stderr: stderr.trim() };
}

async function run(script, args, env, entry = `scripts/${script}.mjs`) {
  const { code, stderr } = await runNode([entry, ...args], env);
  return { code, stderr };
}

const perfFile = join(dir, 'in.json');
writeFileSync(perfFile, '{"label":"l","samples":[]}');
const projects = { PERF_PROJECT_ID: '2', COVERAGE_PROJECT_ID: '3' };

describe('upload scripts', () => {
  for (const [script, args, url, failure] of [
    ['upload-perf-record', ['--file', perfFile], '/api/perf-records?projectId=2', 'create perf record failed'],
    [
      'upload-coverage-record',
      ['--branch', 'main', '--percent', '50'],
      '/api/coverage-records?projectId=3',
      'create coverage failed',
    ],
  ]) {
    it(`${script} posts to its project with the session cookie`, async () => {
      postStatus = 200;
      assert.deepEqual(await run(script, args, projects), { code: 0, stderr: '' });
      assert.deepEqual(requests.map((r) => r.slice(0, 3)), [['POST', url, 'sb_session=s']]);
    });

    it(`${script} names its own failure`, async () => {
      postStatus = 500;
      assert.deepEqual(await run(script, args, projects), { code: 1, stderr: `${failure}: 500` });
    });
  }

  it('measure-perf-record prefers PERF_PROJECT_ID and ignores old gateway settings', async () => {
    const args = ['--out', join(dir, 'out.json'), '--tries', '1'];
    assert.deepEqual(await run('measure-perf-record', args, projects), { code: 0, stderr: '' });
    assert.ok(requests.length > 0);
    assert.ok(requests.every(([method, path, cookie]) => method === 'GET' && cookie === 'sb_session=s' && !path.includes('=3')));
    assert.ok(requests.some(([, path]) => path.includes('2')));
    assert.deepEqual(await run('measure-perf-record', args, { ...projects, SCRUM_BOARD_AUTH_USER: 'a' }), {
      code: 0,
      stderr: '',
    });
  });
});

describe('upload-coverage-record --percent', () => {
  it('sends the percent rounded to one decimal place', async () => {
    postStatus = 200;
    const args = ['--branch', 'main', '--percent', '88.46'];
    assert.deepEqual(await run('upload-coverage-record', args, projects), { code: 0, stderr: '' });
    assert.equal(JSON.parse(requests[0][3]).percent, 88.5);
  });

  for (const value of ['100.1', '-0.1', 'abc']) {
    it(`refuses ${value} before logging in`, async () => {
      // With "=" so that parseArgs does not read a leading "-" as another option.
      const args = ['--branch', 'main', `--percent=${value}`];
      assert.deepEqual(await run('upload-coverage-record', args, projects), {
        code: 1,
        stderr: `invalid --percent: ${value}`,
      });
      assert.deepEqual([logins, requests], [0, []]);
    });
  }
});

describe('perf scripts', () => {
  for (const [script, args, method] of [
    ['upload-perf-record', ['--file', perfFile], 'POST'],
    ['measure-perf-record', ['--out', join(dir, 'out.json'), '--tries', '1'], 'GET'],
  ]) {
    it(`${script} runs when started through a symlink`, async () => {
      postStatus = 200;
      const link = join(dir, `${script}-link.mjs`);
      symlinkSync(realpathSync(`scripts/${script}.mjs`), link);
      assert.deepEqual(await run(script, args, projects, link), { code: 0, stderr: '' });
      assert.equal(requests[0]?.[0], method);
    });

    it(`${script} does nothing when imported`, async () => {
      const url = pathToFileURL(realpathSync(`scripts/${script}.mjs`)).href;
      const code = `await import(${JSON.stringify(url)});`;
      assert.deepEqual(await runNode(['--input-type=module', '-e', code], projects), {
        code: 0,
        stdout: '',
        stderr: '',
      });
      assert.deepEqual([logins, requests], [0, []]);
    });
  }
});

describe('every script', () => {
  const scripts = [
    ['upload-perf-record', ['--file', perfFile]],
    ['upload-coverage-record', ['--branch', 'main', '--percent', '50']],
    ['measure-perf-record', ['--out', join(dir, 'out.json'), '--tries', '1']],
  ];

  for (const [script, args] of scripts) {
    it(`${script} refuses plain HTTP to another host before logging in`, async () => {
      const ran = await run(script, args, { ...projects, SCRUM_BOARD_BASE_URL: 'http://example.invalid' });
      assert.equal(ran.code, 1);
      assert.match(ran.stderr, /^base URL must be https or loopback http/);
    });
  }

  for (const [script, args] of scripts.filter(([name]) => name !== 'upload-coverage-record')) {
    it(`${script} falls back to COVERAGE_PROJECT_ID`, async () => {
      postStatus = 200;
      assert.deepEqual(await run(script, args, { COVERAGE_PROJECT_ID: '3' }), { code: 0, stderr: '' });
      assert.ok(requests.some(([, path]) => path.includes('3')));
    });
  }
});
