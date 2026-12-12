import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';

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
      '--basic-user', 'fu', '--basic-password', 'fp',
    ]);
    assert.deepEqual([flags.loginName, flags.basicUser, flags.basicPass], ['u', 'fu', 'fp']);
    assert.equal(resolve(['--file', 'f', '--password', 'p']).password, 'p');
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
    assert.throws(
      () => resolve(['--file', 'f', '--basic-password', 'b'], { env: { ...env, SCRUM_BOARD_AUTH_USER: '' } }),
      /^Error: basic auth needs both user and password$/,
    );
  });
});

describe('postRecord', () => {
  it('returns the JSON of a successful response', async (t) => {
    t.mock.method(globalThis, 'fetch', async () => ({ ok: true, json: async () => ({ id: 7 }) }));
    assert.deepEqual(await postRecord({ url: 'u', headers: {}, body: {}, failure: 'f', die }), { id: 7 });
  });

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

describe('openSession', () => {
  const config = { baseUrl: 'https://x.test', loginName: 'u', password: 'p', basicUser: '', basicPass: '' };
  const json = { 'Content-Type': 'application/json', Accept: 'application/json' };

  for (const [name, basic, authorization] of [
    ['without Basic', {}, {}],
    ['with Basic', { basicUser: 'a', basicPass: 'b' }, { Authorization: 'Basic YTpi' }],
  ]) {
    it(`logs in ${name} and adds the session cookie to the headers`, async (t) => {
      const sent = [];
      t.mock.method(globalThis, 'fetch', async (url, init) => {
        sent.push([url, init.headers, init.body]);
        return { ok: true, headers: new Headers({ 'set-cookie': 'sb_session=s; Path=/' }) };
      });
      const headers = await openSession({ ...config, ...basic }, die);
      assert.deepEqual(sent, [
        ['https://x.test/api/auth/login', { ...json, ...authorization }, '{"loginName":"u","password":"p"}'],
      ]);
      assert.deepEqual(headers, { ...json, ...authorization, Cookie: 'sb_session=s' });
    });
  }
});
