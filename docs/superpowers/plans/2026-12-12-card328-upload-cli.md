# アップロード系スクリプトの共有モジュール 実装プラン（カード #328）

**目的:** 3 本のスクリプトの CLI・環境変数・ログインを 1 か所にする。出力と終了コードは変えない。

**設計:** `docs/superpowers/specs/2026-12-12-card328-upload-cli-design.md`

テストはリポジトリのルートで `node --test scripts/*.test.mjs`。

## タスク 1: 分割前の出力を記録する

- [ ] 一時スクリプト（コミットしない）で、設計書の「テスト」の引数の組を実行し、標準出力・標準エラー（`at …` の行を除く）・終了コード・偽サーバーが受けた要求（メソッド、パスとクエリ、`Authorization`・`Cookie`・`Content-Type`・`Accept`、本文）をファイルに保存する。`medianMs` は固定の値に置き換え、measure は `--label` を固定して `--out` のファイルも残す。子プロセスは非同期の `spawn` で起動し、親の `SCRUM_BOARD_*`・`*_PROJECT_ID` を引き継がない。

## タスク 2: 共有モジュールとテスト

- [ ] `scripts/scrum-board-upload-cli.test.mjs` を先に書き、失敗することを確かめる。

```js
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
```

- [ ] `scripts/scrum-board-upload-cli.mjs` を作る。

```js
/**
 * Command line, environment defaults, login and POST shared by the upload scripts and
 * measure-perf-record.mjs. Does not log secrets.
 */
import { parseArgs } from 'node:util';
import { basicHeader, loginSession } from './scrum-board-upload-auth.mjs';

export function die(msg, code = 1) {
  console.error(msg);
  process.exit(code);
}

export function parseUploadCli(ownOptions, args) {
  const { values } = parseArgs({
    args,
    options: {
      help: { type: 'boolean', short: 'h', default: false },
      'base-url': { type: 'string' },
      'project-id': { type: 'string' },
      'login-name': { type: 'string' },
      password: { type: 'string' },
      'login-password': { type: 'string' },
      'basic-user': { type: 'string' },
      'basic-password': { type: 'string' },
      ...ownOptions,
    },
    allowPositionals: false,
  });
  return values;
}

/** Flags win over the environment. Dies on the first missing input, `required` being the script's own flag. */
export function resolveLoginConfig(
  values,
  { env = process.env, projectIdEnv, required, basicPairMessage = 'basic auth needs both user and password', die },
) {
  const baseUrl = (values['base-url'] || env.SCRUM_BOARD_BASE_URL || '').replace(/\/$/, '');
  const projectId = values['project-id'] || projectIdEnv.map((name) => env[name]).find(Boolean) || '';
  const loginName = values['login-name'] || env.SCRUM_BOARD_LOGIN_NAME || '';
  const password = values['login-password'] || values.password || env.SCRUM_BOARD_LOGIN_PASSWORD || '';
  const basicUser = values['basic-user'] || env.SCRUM_BOARD_AUTH_USER || '';
  const basicPass = values['basic-password'] || env.SCRUM_BOARD_AUTH_PASSWORD || '';
  if (!baseUrl) die('missing --base-url / SCRUM_BOARD_BASE_URL');
  if (!projectId) die(`missing --project-id / ${projectIdEnv.join(' / ')}`);
  if (!values[required]) die(`missing --${required}`);
  if (!loginName || !password) die('missing login credentials');
  if (Boolean(basicUser) !== Boolean(basicPass)) die(basicPairMessage);
  return { baseUrl, projectId, loginName, password, basicUser, basicPass };
}

/** Logs in and returns the headers, with the session cookie, for the requests that follow. */
export async function openSession({ baseUrl, loginName, password, basicUser, basicPass }, die) {
  const headers = { 'Content-Type': 'application/json', Accept: 'application/json' };
  if (basicUser) headers.Authorization = basicHeader(basicUser, basicPass);
  const cookie = await loginSession({ baseUrl, loginName, password, headers, die });
  return { ...headers, Cookie: cookie };
}

export async function postRecord({ url, headers, body, failure, die }) {
  const res = await fetch(url, { method: 'POST', headers, body: JSON.stringify(body) });
  if (!res.ok) die(`${failure}: ${res.status}`);
  return res.json();
}
```

- [ ] 3 本とも共有モジュールから import し、`parseArgs`・`basicHeader`・`loginSession`・ローカルの `die` を消す（`assertSafeBasicTransport` の import は残す）。coverage には `realpathSync`（`node:fs`）と `pathToFileURL`（`node:url`）を足す。
- [ ] `upload-coverage-record.mjs`: `parseCli` と `die` を消し、`main` の冒頭を次にする。末尾は保護つきにする。

```js
  const values = parseUploadCli(OWN_OPTIONS);
  if (values.help) {
    printHelp();
    return;
  }
  const config = resolveLoginConfig(values, {
    projectIdEnv: ['COVERAGE_PROJECT_ID'],
    required: 'branch',
    die,
  });
  assertSafeBasicTransport(config.baseUrl, Boolean(config.basicUser), die);

  const breakdown = resolvePercentAndPackages(values);
  const { percent, packages } = breakdown;
  const report = breakdownReport(breakdown);
  for (const warning of report.warnings) console.error(warning);
  const headers = await openSession(config, die);
  const created = await postRecord({
    url: `${config.baseUrl}/api/coverage-records?projectId=${encodeURIComponent(config.projectId)}`,
    headers,
    body: {
      percent,
      branch: values.branch,
      commitSha: values.commit || undefined,
      note: values.note || undefined,
      packages: packages.length ? packages : undefined,
    },
    failure: 'create coverage failed',
    die,
  });
```

```js
// Run only when started as a script (also through a symlink), not when imported.
if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) {
  main().catch((err) => die(err?.stack || String(err)));
}
```

`OWN_OPTIONS` は `percent`・`from-go-cover`・`branch`・`commit`・`note`（すべて `{ type: 'string' }`）。

- [ ] `upload-perf-record.mjs`: 同じ形にする。固有のオプションは `file`、`projectIdEnv` は `['PERF_PROJECT_ID', 'COVERAGE_PROJECT_ID']`、`required: 'file'`。順序は、設定の解決 → `loadPerfBody`（失敗は `invalid --file: …`）→ `assertSafeBasicTransport` → `openSession` → `postRecord`（`url: buildPerfPostUrl(...)`、`failure: 'create perf record failed'`）。
- [ ] `measure-perf-record.mjs`: 固有のオプションは `out`・`paths`・`tries`・`label`・`source`・`note`、`required: 'out'`、`basicPairMessage: 'basic user/password must both be set or both omitted'`。順序は、設定の解決 → `assertSafeBasicTransport` → `openSession` → 計測。`const { baseUrl, projectId } = config;` とし、`values.out` と `tries` の解析は残し、`headers` は `openSession` の戻り値にする。末尾の保護と `catch` は変えない。
- [ ] `scrum-board-upload-auth.mjs` の冒頭コメントを「`scrum-board-upload-cli.mjs` と、アップロード・計測の各スクリプトが使う認証の部品」という内容に直す。
- [ ] タスク 1 の一時スクリプトをもう一度実行し、前後のファイルが一致することを確かめる。
- [ ] `node --test scripts/*.test.mjs`。コミット: `refactor(scripts): アップロード系スクリプトの CLI・環境変数・ログインを共有モジュールに移す`
