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
import { pathToFileURL } from 'node:url';
import { assertSafeBasicTransport } from './scrum-board-upload-auth.mjs';
import { die, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';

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
  const values = parseUploadCli({ file: { type: 'string' } });
  if (values.help) {
    printHelp();
    return;
  }
  const config = resolveLoginConfig(values, {
    projectIdEnv: ['PERF_PROJECT_ID', 'COVERAGE_PROJECT_ID'],
    required: 'file',
    die,
  });
  let body;
  try {
    body = loadPerfBody(values.file);
  } catch (err) {
    die(`invalid --file: ${err.message || err}`);
  }

  assertSafeBasicTransport(config.baseUrl, Boolean(config.basicUser), die);
  const headers = await openSession(config, die);
  const created = await postRecord({
    url: buildPerfPostUrl(config.baseUrl, config.projectId),
    headers,
    body,
    failure: 'create perf record failed',
    die,
  });
  console.log(JSON.stringify({ ok: true, id: created.id, label: created.label }));
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((err) => die(err?.stack || String(err)));
}
