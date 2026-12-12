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
import { realpathSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { parseGoCoverTotal } from './parse-go-cover-total.mjs';
import { parseGoCoverBreakdown } from './parse-go-cover-packages.mjs';
import { breakdownReport } from './coverage-breakdown-report.mjs';
import { assertSafeBasicTransport } from './scrum-board-upload-auth.mjs';
import { die, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';

const OWN_OPTIONS = {
  percent: { type: 'string' },
  'from-go-cover': { type: 'string' },
  branch: { type: 'string' },
  commit: { type: 'string' },
  note: { type: 'string' },
};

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

async function main() {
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

// Importing must not upload. realpath: import.meta.url has symlinks resolved but argv[1] does not,
// and a mismatch would exit 0 without uploading.
function isDirectRun(entry) {
  if (!entry) return false;
  try {
    return import.meta.url === pathToFileURL(realpathSync(entry)).href;
  } catch (error) {
    // With node -e the first argument can be arbitrary data instead of a script path.
    if (error.code === 'ENOENT' || error.code === 'ENOTDIR') return false;
    throw error;
  }
}

if (isDirectRun(process.argv[1])) {
  main().catch((err) => die(err?.stack || String(err)));
}
