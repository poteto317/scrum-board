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
import { pathToFileURL } from 'node:url';
import { assertSafeBasicTransport } from './scrum-board-upload-auth.mjs';
import { die, openSession, parseUploadCli, resolveLoginConfig } from './scrum-board-upload-cli.mjs';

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
  const values = parseUploadCli({
    out: { type: 'string' },
    paths: { type: 'string' },
    tries: { type: 'string' },
    label: { type: 'string' },
    source: { type: 'string' },
    note: { type: 'string' },
  });
  if (values.help) {
    printHelp();
    return;
  }
  const config = resolveLoginConfig(values, {
    projectIdEnv: ['PERF_PROJECT_ID', 'COVERAGE_PROJECT_ID'],
    required: 'out',
    basicPairMessage: 'basic user/password must both be set or both omitted',
    die,
  });
  const { baseUrl, projectId } = config;
  const out = values.out;
  const tries = Math.max(1, Number.parseInt(values.tries || String(DEFAULT_TRIES), 10) || DEFAULT_TRIES);
  assertSafeBasicTransport(baseUrl, Boolean(config.basicUser), die);
  const headers = await openSession(config, die);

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
