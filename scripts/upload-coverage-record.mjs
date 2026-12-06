#!/usr/bin/env node
/**
 * Login to scrum-board and POST a coverage record.
 *
 * Usage:
 *   node scripts/upload-coverage-record.mjs --percent 88.5 --branch main --project-id 1
 *   node scripts/upload-coverage-record.mjs --from-go-cover backend/coverage.out --branch main
 *
 * Env defaults: SCRUM_BOARD_BASE_URL, SCRUM_BOARD_LOGIN_NAME, SCRUM_BOARD_LOGIN_PASSWORD,
 * COVERAGE_PROJECT_ID, optional SCRUM_BOARD_AUTH_USER / SCRUM_BOARD_AUTH_PASSWORD (gateway Basic).
 */
import { spawnSync } from 'node:child_process';
import { parseArgs } from 'node:util';
import { parseGoCoverTotal } from './parse-go-cover-total.mjs';
import { parseGoCoverBreakdown } from './parse-go-cover-packages.mjs';
import { breakdownReport } from './coverage-breakdown-report.mjs';

const SESSION_COOKIE = 'sb_session';

function printHelp() {
  console.log(`Upload a coverage record to scrum-board.

Required:
  --branch <name>
  --project-id <id>          (or COVERAGE_PROJECT_ID)
  --percent <0-100>          or --from-go-cover <profile>
  --login-name / --login-password|--password  (or SCRUM_BOARD_LOGIN_NAME / SCRUM_BOARD_LOGIN_PASSWORD)
  --base-url                 (or SCRUM_BOARD_BASE_URL)

Optional:
  --commit <sha>  --note <text>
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
      'base-url': { type: 'string' },
      'project-id': { type: 'string' },
      percent: { type: 'string' },
      'from-go-cover': { type: 'string' },
      branch: { type: 'string' },
      commit: { type: 'string' },
      note: { type: 'string' },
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

function runGoCoverFunc(profile) {
  const ran = spawnSync('go', ['tool', 'cover', `-func=${profile}`], {
    encoding: 'utf8',
  });
  if (ran.error) die(`go tool cover failed: ${ran.error.message}`);
  if (ran.status !== 0) {
    die(`go tool cover exited ${ran.status}: ${ran.stderr || ran.stdout}`);
  }
  return ran.stdout;
}

function resolvePercentAndPackages(values) {
  if (values.percent != null && values['from-go-cover']) {
    die('use only one of --percent or --from-go-cover');
  }
  if (values.percent != null) {
    const percent = Number(values.percent);
    if (!Number.isFinite(percent) || percent < 0 || percent > 100) {
      die(`invalid --percent: ${values.percent}`);
    }
    return { percent: Math.round(percent * 10) / 10, packages: [], excluded: 0, truncated: 0 };
  }
  const profile = values['from-go-cover'];
  if (!profile) die('need --percent or --from-go-cover');
  const stdout = runGoCoverFunc(profile);
  return {
    percent: parseGoCoverTotal(stdout),
    ...parseGoCoverBreakdown(stdout),
  };
}

function assertSafeBasicTransport(baseUrl, hasBasic) {
  if (!hasBasic) return;
  let u;
  try {
    u = new URL(baseUrl);
  } catch {
    die(`invalid --base-url: ${baseUrl}`);
  }
  const host = u.hostname;
  const loopback = host === 'localhost' || host === '127.0.0.1' || host === '::1';
  if (u.protocol === 'https:') return;
  if (u.protocol === 'http:' && loopback) return;
  die('SCRUM_BOARD_AUTH_* / --basic-* require https or loopback http base URL');
}

function basicHeader(user, pass) {
  return 'Basic ' + Buffer.from(`${user}:${pass}`, 'utf8').toString('base64');
}

function cookieHeaderFromResponse(res) {
  const list =
    typeof res.headers.getSetCookie === 'function'
      ? res.headers.getSetCookie()
      : [];
  for (const raw of list) {
    const first = String(raw).split(';')[0];
    const eq = first.indexOf('=');
    if (eq <= 0) continue;
    const name = first.slice(0, eq).trim();
    if (name === SESSION_COOKIE) return first.trim();
  }
  // Legacy single-header fallback (may join multiple cookies with comma — prefer getSetCookie).
  const legacy = res.headers.get('set-cookie');
  if (!legacy) return '';
  const parts = String(legacy).split(/,(?=\s*[^;=]+=[^;]*)/);
  for (const raw of parts) {
    const first = raw.split(';')[0].trim();
    if (first.startsWith(SESSION_COOKIE + '=')) return first;
  }
  return '';
}

async function main() {
  const values = parseCli();
  if (values.help) {
    printHelp();
    return;
  }
  const baseUrl = (values['base-url'] || process.env.SCRUM_BOARD_BASE_URL || '').replace(/\/$/, '');
  const projectId = values['project-id'] || process.env.COVERAGE_PROJECT_ID || '';
  const branch = values.branch || '';
  const loginName = values['login-name'] || process.env.SCRUM_BOARD_LOGIN_NAME || '';
  const password =
    values['login-password'] || values.password || process.env.SCRUM_BOARD_LOGIN_PASSWORD || '';
  const basicUser = values['basic-user'] || process.env.SCRUM_BOARD_AUTH_USER || '';
  const basicPass = values['basic-password'] || process.env.SCRUM_BOARD_AUTH_PASSWORD || '';
  const hasBasic = Boolean(basicUser && basicPass);
  if (!baseUrl) die('missing --base-url / SCRUM_BOARD_BASE_URL');
  if (!projectId) die('missing --project-id / COVERAGE_PROJECT_ID');
  if (!branch) die('missing --branch');
  if (!loginName || !password) die('missing login credentials');
  if ((basicUser && !basicPass) || (!basicUser && basicPass)) {
    die('basic auth needs both user and password');
  }
  assertSafeBasicTransport(baseUrl, hasBasic);

  const breakdown = resolvePercentAndPackages(values);
  const { percent, packages } = breakdown;
  const report = breakdownReport(breakdown);
  for (const warning of report.warnings) console.error(warning);
  const headers = { 'Content-Type': 'application/json', Accept: 'application/json' };
  if (hasBasic) headers.Authorization = basicHeader(basicUser, basicPass);

  const loginRes = await fetch(`${baseUrl}/api/auth/login`, {
    method: 'POST',
    headers,
    body: JSON.stringify({ loginName, password }),
    redirect: 'manual',
  });
  if (!loginRes.ok) {
    die(`login failed: ${loginRes.status} ${await loginRes.text()}`);
  }
  const sessionCookie = cookieHeaderFromResponse(loginRes);
  if (!sessionCookie) die('login ok but sb_session cookie missing');

  const body = {
    percent,
    branch,
    commitSha: values.commit || undefined,
    note: values.note || undefined,
    packages: packages.length ? packages : undefined,
  };
  const postHeaders = { ...headers, Cookie: sessionCookie };
  const postRes = await fetch(`${baseUrl}/api/coverage-records?projectId=${encodeURIComponent(projectId)}`, {
    method: 'POST',
    headers: postHeaders,
    body: JSON.stringify(body),
  });
  if (!postRes.ok) {
    die(`create coverage failed: ${postRes.status} ${await postRes.text()}`);
  }
  const created = await postRes.json();
  console.log(
    JSON.stringify({
      ok: true,
      id: created.id,
      percent: created.percent,
      branch: created.branch,
      ...report.fields,
    }),
  );
}

main().catch((err) => die(err?.stack || String(err)));
