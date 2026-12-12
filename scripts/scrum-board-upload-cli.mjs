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

/**
 * Flags win over the environment. The script's own `required` flag is checked here because it must
 * be reported after the project id and before the credentials.
 */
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

/**
 * Logs in and returns the headers for the requests that follow. Callers must run
 * assertSafeBasicTransport first: it stays with them because its position decides which error each
 * script reports first.
 */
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
