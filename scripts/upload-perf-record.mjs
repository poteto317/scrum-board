#!/usr/bin/env node
/**
 * Login to scrum-board and POST a performance record from a JSON file.
 *
 * Usage:
 *   node scripts/upload-perf-record.mjs --file record.json --project-id 1
 *
 * Env: SCRUM_BOARD_BASE_URL, SCRUM_BOARD_LOGIN_NAME, SCRUM_BOARD_LOGIN_PASSWORD,
 * PERF_PROJECT_ID or COVERAGE_PROJECT_ID, optional SCRUM_BOARD_AUTH_USER / SCRUM_BOARD_AUTH_PASSWORD.
 */
import { readFileSync } from 'node:fs';
import { parseArgs } from 'node:util';
import { pathToFileURL } from 'node:url';
import {
  assertSafeBasicTransport,
  basicHeader,
  loginSession,
} from './scrum-board-upload-auth.mjs';

function printHelp() {
  console.log(`Upload a performance record to scrum-board.

Required:
  --file <path.json>         POST body ({ label, samples, note?, source? })
  --project-id <id>          (or PERF_PROJECT_ID / COVERAGE_PROJECT_ID)
  --login-name / --login-password|--password
  --base-url                 (or SCRUM_BOARD_BASE_URL)

Optional:
  --basic-user / --basic-password  (gateway Basic; https or loopback http only)
`);
}

function die(msg, code = 1) {
  console.error(msg);
  process.exit(code);
}

function parseCli() {
  const { values } = parseArgs({
    options: {
      help: { type: 'boolean', short: 'h', default: false },
      file: { type: 'string' },
      'base-url': { type: 'string' },
      'project-id': { type: 'string' },
      'login-name': { type: 'string' },
      password: { type: 'string' },
      'login-password': { type: 'string' },
      'basic-user': { type: 'string' },
      'basic-password': { type: 'string' },
    },
    allowPositionals: false,
  });
  return values;
}




/** Pure: parse and shape-check a perf upload JSON string (no filesystem I/O). */
export function parsePerfBody(raw) {
  const body = JSON.parse(raw);
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    throw new Error('JSON root must be an object');
  }
  if (typeof body.label !== 'string' || !Array.isArray(body.samples)) {
    throw new Error('JSON needs string label and samples array');
  }
  return body;
}

export function loadPerfBody(filePath) {
  return parsePerfBody(readFileSync(filePath, 'utf8'));
}

export function buildPerfPostUrl(baseUrl, projectId) {
  return `${baseUrl.replace(/\/$/, '')}/api/perf-records?projectId=${encodeURIComponent(projectId)}`;
}

async function main() {
  const values = parseCli();
  if (values.help) {
    printHelp();
    return;
  }
  const baseUrl = (values['base-url'] || process.env.SCRUM_BOARD_BASE_URL || '').replace(/\/$/, '');
  const projectId =
    values['project-id'] || process.env.PERF_PROJECT_ID || process.env.COVERAGE_PROJECT_ID || '';
  const file = values.file || '';
  const loginName = values['login-name'] || process.env.SCRUM_BOARD_LOGIN_NAME || '';
  const password =
    values['login-password'] || values.password || process.env.SCRUM_BOARD_LOGIN_PASSWORD || '';
  const basicUser = values['basic-user'] || process.env.SCRUM_BOARD_AUTH_USER || '';
  const basicPass = values['basic-password'] || process.env.SCRUM_BOARD_AUTH_PASSWORD || '';
  const hasBasic = Boolean(basicUser && basicPass);
  if (!baseUrl) die('missing --base-url / SCRUM_BOARD_BASE_URL');
  if (!projectId) die('missing --project-id / PERF_PROJECT_ID / COVERAGE_PROJECT_ID');
  if (!file) die('missing --file');
  if (!loginName || !password) die('missing login credentials');
  if ((basicUser && !basicPass) || (!basicUser && basicPass)) {
    die('basic auth needs both user and password');
  }
  let body;
  try {
    body = loadPerfBody(file);
  } catch (err) {
    die(`invalid --file: ${err.message || err}`);
  }

  assertSafeBasicTransport(baseUrl, hasBasic, die);
  const headers = { 'Content-Type': 'application/json', Accept: 'application/json' };
  if (hasBasic) headers.Authorization = basicHeader(basicUser, basicPass);

  const sessionCookie = await loginSession({ baseUrl, loginName, password, headers, die });

  const postRes = await fetch(buildPerfPostUrl(baseUrl, projectId), {
    method: 'POST',
    headers: { ...headers, Cookie: sessionCookie },
    body: JSON.stringify(body),
  });
  if (!postRes.ok) {
    die(`create perf record failed: ${postRes.status}`);
  }
  const created = await postRes.json();
  console.log(JSON.stringify({ ok: true, id: created.id, label: created.label }));
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((err) => die(err?.stack || String(err)));
}
