#!/usr/bin/env node
/**
 * Count a repository's product and test code lines and POST them to scrum-board.
 *
 * Usage:
 *   node scripts/upload-code-lines-record.mjs --dry-run [--dir <repository>]
 *   node scripts/upload-code-lines-record.mjs --project-id 1 [--dir <repository>]
 *
 * Env defaults: SCRUM_BOARD_BASE_URL, SCRUM_BOARD_LOGIN_NAME, SCRUM_BOARD_LOGIN_PASSWORD,
 * CODE_LINES_PROJECT_ID.
 */
import { realpathSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { countCodeLines, git } from './count-code-lines.mjs';
import { assertSafeTransport } from './scrum-board-upload-auth.mjs';
import { die, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';

const OWN_OPTIONS = {
  dir: { type: 'string' },
  branch: { type: 'string' },
  commit: { type: 'string' },
  note: { type: 'string' },
  'dry-run': { type: 'boolean', default: false },
};

function printHelp() {
  console.log(`Count product and test code lines and upload them to scrum-board.

Required (not with --dry-run):
  --project-id <id>          (or CODE_LINES_PROJECT_ID)
  --login-name / --login-password|--password  (or SCRUM_BOARD_LOGIN_NAME / SCRUM_BOARD_LOGIN_PASSWORD)
  --base-url                 (or SCRUM_BOARD_BASE_URL)

Optional:
  --dir <path>      repository to count (default: current directory)
  --branch <name>   (default: the checked out branch)
  --commit <sha>    (default: HEAD; required when tracked files are modified)
  --note <text>
  --dry-run         print the counts without logging in or uploading
`);
}

function currentBranch(dir) {
  try {
    return git(dir, ['symbolic-ref', '--short', 'HEAD']).trim();
  } catch {
    return die('cannot tell the branch (detached HEAD?): pass --branch');
  }
}

// The counts come from the work tree, so HEAD describes them only when nothing tracked is modified.
function headCommit(dir) {
  if (git(dir, ['status', '--porcelain', '--untracked-files=no']).trim()) {
    die('the work tree has uncommitted changes: commit them or pass --commit');
  }
  return git(dir, ['rev-parse', 'HEAD']).trim();
}

async function main() {
  const values = parseUploadCli(OWN_OPTIONS);
  if (values.help) {
    printHelp();
    return;
  }
  const dir = values.dir || process.cwd();
  const { productLines, testLines, files } = countCodeLines(dir);
  if (values['dry-run']) {
    console.log(JSON.stringify({ ok: true, dryRun: true, productLines, testLines, files }));
    return;
  }

  values.branch ||= currentBranch(dir);
  const config = resolveLoginConfig(values, {
    projectIdEnv: ['CODE_LINES_PROJECT_ID'],
    required: 'branch',
    die,
  });
  assertSafeTransport(config.baseUrl, die);
  const commitSha = values.commit || headCommit(dir);

  const headers = await openSession(config, die);
  const created = await postRecord({
    url: `${config.baseUrl}/api/code-line-records?projectId=${encodeURIComponent(config.projectId)}`,
    headers,
    body: {
      productLines,
      testLines,
      branch: values.branch,
      commitSha,
      note: values.note || undefined,
    },
    failure: 'create code line record failed',
    die,
  });
  console.log(
    JSON.stringify({ ok: true, id: created.id, productLines, testLines, files, branch: created.branch }),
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
  main().catch((err) => die(err?.message || String(err)));
}
