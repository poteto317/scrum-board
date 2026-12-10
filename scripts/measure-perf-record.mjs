#!/usr/bin/env node
/**
 * Login and time GET requests; write a perf-records POST body JSON.
 *
 * Usage:
 *   node scripts/measure-perf-record.mjs --out record.json --project-id 1
 *
 * Env: SCRUM_BOARD_BASE_URL, SCRUM_BOARD_LOGIN_NAME, SCRUM_BOARD_LOGIN_PASSWORD,
 * PERF_PROJECT_ID or COVERAGE_PROJECT_ID, optional Basic auth.
 */
import { writeFileSync } from 'node:fs';
import { performance } from 'node:perf_hooks';
import { parseArgs } from 'node:util';
import { pathToFileURL } from 'node:url';
import {
  assertSafeBasicTransport,
  basicHeader,
  loginSession,
} from './scrum-board-upload-auth.mjs';

const DEFAULT_TRIES = 5;

function printHelp() {
  console.log(`Measure endpoints and write a perf-records JSON body.

Required:
  --out <path.json>
  --project-id <id>   (or PERF_PROJECT_ID / COVERAGE_PROJECT_ID)
  --base-url / login credentials (env ok)

Optional:
  --paths <csv>       default: /api/board/meta,/api/board?projectId={id}
  --tries <n>         default 5
  --label / --source / --note
`);
}

function die(msg, code = 1) {
  console.error(msg);
  process.exit(code);
}

/** Integer median of numbers (sorted copy). Empty → 0. */
export function medianInt(values) {
  if (!values.length) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  if (sorted.length % 2 === 1) return Math.round(sorted[mid]);
  return Math.round((sorted[mid - 1] + sorted[mid]) / 2);
}

export function defaultMeasurePaths(projectId) {
  return [`/api/board/meta`, `/api/board?projectId=${encodeURIComponent(projectId)}`];
}

export function buildPerfRecordBody({ label, source, note, samples }) {
  return {
    label,
    source,
    note,
    samples: samples.map((s) => ({
      path: s.path,
      method: s.method || 'GET',
      medianMs: s.medianMs,
    })),
  };
}

export function utcDateLabel(d = new Date()) {
  const y = d.getUTCFullYear();
  const m = String(d.getUTCMonth() + 1).padStart(2, '0');
  const day = String(d.getUTCDate()).padStart(2, '0');
  return `ci weekly perf ${y}-${m}-${day}`;
}

export function parsePathsCsv(csv) {
  return String(csv || '')
    .split(',')
    .map((p) => p.trim())
    .filter(Boolean);
}

export function joinBasePath(baseUrl, path) {
  const base = baseUrl.replace(/\/$/, '');
  const p = path.startsWith('/') ? path : `/${path}`;
  return `${base}${p}`;
}

async function timeGet(url, headers) {
  const t0 = performance.now();
  const res = await fetch(url, { method: 'GET', headers, redirect: 'manual' });
  if (!res.ok && res.status !== 304) {
    await res.arrayBuffer().catch(() => {});
    throw new Error(`GET ${url} → ${res.status}`);
  }
  // Include body drain in the timed window (full fetch, not TTFB-only).
  await res.arrayBuffer().catch(() => {});
  return performance.now() - t0;
}

async function measurePath(baseUrl, path, headers, tries) {
  const url = joinBasePath(baseUrl, path);
  const times = [];
  for (let i = 0; i < tries; i++) {
    times.push(await timeGet(url, headers));
  }
  return { path, method: 'GET', medianMs: medianInt(times) };
}

async function main() {
  const { values } = parseArgs({
    options: {
      help: { type: 'boolean', short: 'h', default: false },
      out: { type: 'string' },
      'base-url': { type: 'string' },
      'project-id': { type: 'string' },
      'login-name': { type: 'string' },
      password: { type: 'string' },
      'login-password': { type: 'string' },
      'basic-user': { type: 'string' },
      'basic-password': { type: 'string' },
      paths: { type: 'string' },
      tries: { type: 'string' },
      label: { type: 'string' },
      source: { type: 'string' },
      note: { type: 'string' },
    },
    allowPositionals: false,
  });
  if (values.help) {
    printHelp();
    return;
  }
  const baseUrl = (values['base-url'] || process.env.SCRUM_BOARD_BASE_URL || '').replace(/\/$/, '');
  const projectId =
    values['project-id'] || process.env.PERF_PROJECT_ID || process.env.COVERAGE_PROJECT_ID || '';
  const out = values.out || '';
  const loginName = values['login-name'] || process.env.SCRUM_BOARD_LOGIN_NAME || '';
  const password =
    values['login-password'] || values.password || process.env.SCRUM_BOARD_LOGIN_PASSWORD || '';
  const basicUser = values['basic-user'] || process.env.SCRUM_BOARD_AUTH_USER || '';
  const basicPass = values['basic-password'] || process.env.SCRUM_BOARD_AUTH_PASSWORD || '';
  const tries = Math.max(1, Number.parseInt(values.tries || String(DEFAULT_TRIES), 10) || DEFAULT_TRIES);
  if (!baseUrl) die('missing --base-url / SCRUM_BOARD_BASE_URL');
  if (!projectId) die('missing --project-id / PERF_PROJECT_ID / COVERAGE_PROJECT_ID');
  if (!out) die('missing --out');
  if (!loginName || !password) die('missing login credentials');
  if ((basicUser && !basicPass) || (!basicUser && basicPass)) {
    die('basic user/password must both be set or both omitted');
  }
  assertSafeBasicTransport(baseUrl, Boolean(basicUser), die);

  const headers = { 'Content-Type': 'application/json', Accept: 'application/json' };
  if (basicUser) headers.Authorization = basicHeader(basicUser, basicPass);
  const sessionCookie = await loginSession({
    baseUrl,
    loginName,
    password,
    headers,
    die,
  });
  headers.Cookie = sessionCookie;

  const paths = values.paths ? parsePathsCsv(values.paths) : defaultMeasurePaths(projectId);
  if (!paths.length) die('no paths to measure');

  const samples = [];
  for (const path of paths) {
    samples.push(await measurePath(baseUrl, path, headers, tries));
  }

  const body = buildPerfRecordBody({
    label: values.label || utcDateLabel(),
    source: values.source || 'github-actions',
    note:
      values.note ||
      `workflow ${process.env.GITHUB_WORKFLOW || 'local'} run ${process.env.GITHUB_RUN_ID || '0'}`,
    samples,
  });
  const raw = `${JSON.stringify(body, null, 2)}\n`;
  writeFileSync(out, raw);
  process.stdout.write(raw);
}

const isMain =
  process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;
if (isMain) {
  main().catch((err) => die(err instanceof Error ? err.message : String(err)));
}
