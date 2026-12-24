import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtempSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { describe, it } from 'node:test';
import { pathToFileURL } from 'node:url';

const script = resolve('scripts/upload-code-lines-record.mjs');
const gitIn = (root, ...args) =>
  execFileSync('git', ['-C', root, '-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...args], {
    encoding: 'utf8',
  });

function repository() {
  const root = mkdtempSync(join(tmpdir(), 'code-lines-upload-'));
  gitIn(root, 'init', '-q', '-b', 'main');
  writeFileSync(join(root, 'a.ts'), 'one\ntwo\n');
  writeFileSync(join(root, 'a.spec.ts'), 'one\n');
  gitIn(root, 'add', '-A');
  gitIn(root, 'commit', '-q', '-m', 'init');
  return root;
}

// Asynchronous, so the fake server in this process can answer while the script runs.
async function run(args, env = {}, entry = script) {
  const child = spawn(process.execPath, [entry, ...args], { env: { PATH: process.env.PATH, ...env } });
  let stdout = '';
  let stderr = '';
  child.stdout.on('data', (chunk) => (stdout += chunk));
  child.stderr.on('data', (chunk) => (stderr += chunk));
  const [status] = await once(child, 'close');
  return { status, stdout, stderr };
}

const credentials = ['--login-name', 'u', '--password', 'p'];

describe('upload-code-lines-record', () => {
  it('prints the counts on --dry-run without any configuration', async () => {
    const ran = await run(['--dry-run', '--dir', repository()]);
    assert.equal(ran.status, 0, ran.stderr);
    assert.deepEqual(JSON.parse(ran.stdout), { ok: true, dryRun: true, productLines: 2, testLines: 1, files: 2 });
  });

  // Runs the upload against a fake server that answers the create with `status`.
  async function upload(args, status = 201, entry = script) {
    const requests = [];
    const server = createServer((req, res) => {
      let body = '';
      req.on('data', (chunk) => (body += chunk));
      req.on('end', () => {
        requests.push({ method: req.method, url: req.url, body });
        res.setHeader('Set-Cookie', 'sb_session=s; Path=/');
        res.writeHead(req.url === '/api/auth/login' ? 200 : status, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify({ id: 9, branch: 'main' }));
      });
    });
    server.listen(0, '127.0.0.1');
    await once(server, 'listening');
    try {
      const env = {
        SCRUM_BOARD_BASE_URL: `http://127.0.0.1:${server.address().port}`,
        CODE_LINES_PROJECT_ID: '7',
      };
      const ran = await run([...args, ...credentials], env, entry);
      return { ran, create: requests.at(-1) };
    } finally {
      server.close();
    }
  }

  it('uploads the counts with the branch and commit from git', async () => {
    const root = repository();
    const { ran, create } = await upload(['--dir', root]);
    assert.equal(ran.status, 0, ran.stderr);
    assert.equal(`${create.method} ${create.url}`, 'POST /api/code-line-records?projectId=7');
    assert.deepEqual(JSON.parse(create.body), {
      productLines: 2,
      testLines: 1,
      branch: 'main',
      commitSha: gitIn(root, 'rev-parse', 'HEAD').trim(),
    });
  });

  it('uses the given branch, commit and note, even with uncommitted changes', async () => {
    const root = repository();
    writeFileSync(join(root, 'a.ts'), 'changed\n');
    const link = join(mkdtempSync(join(tmpdir(), 'code-lines-link-')), 'link.mjs');
    symlinkSync(script, link);
    const args = ['--dir', root, '--branch', 'release', '--commit', 'abc', '--note', 'ci'];
    const { ran, create } = await upload(args, 201, link);
    assert.equal(ran.status, 0, ran.stderr);
    const { branch, commitSha, note } = JSON.parse(create.body);
    assert.deepEqual([branch, commitSha, note], ['release', 'abc', 'ci']);
  });

  it('fails when the server refuses the record', async () => {
    const { ran } = await upload(['--dir', repository()], 400);
    assert.equal(ran.status, 1);
    assert.match(ran.stderr, /create code line record failed: 400/);
  });

  it('does nothing when imported', () => {
    const code = `await import(${JSON.stringify(pathToFileURL(script).href)});`;
    const out = execFileSync(process.execPath, ['--input-type=module', '-e', code], { encoding: 'utf8' });
    assert.equal(out, '');
  });

  it('needs --branch on a detached HEAD', async () => {
    const root = repository();
    gitIn(root, 'checkout', '-q', '--detach');
    const ran = await run(['--dir', root]);
    assert.equal(ran.status, 1);
    assert.match(ran.stderr, /--branch/);
  });

  it('refuses to label uncommitted changes with HEAD', async () => {
    const root = repository();
    writeFileSync(join(root, 'a.ts'), 'changed\n');
    const ran = await run(['--dir', root, '--base-url', 'http://127.0.0.1:9', '--project-id', '1', ...credentials]);
    assert.equal(ran.status, 1);
    assert.match(ran.stderr, /uncommitted changes/);
  });

  it('refuses plain HTTP to another host', async () => {
    const ran = await run(['--dir', repository(), '--base-url', 'http://example.com', '--project-id', '1', ...credentials]);
    assert.equal(ran.status, 1);
    assert.match(ran.stderr, /https/i);
  });
});
