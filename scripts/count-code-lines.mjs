/**
 * Counts the product and test code lines of a git repository. Only tracked regular files are read,
 * and any failure throws: a count that silently misses files must never be recorded.
 */
import { spawnSync } from 'node:child_process';
import { lstatSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const CODE_EXTENSIONS = new Set(
  ('go ts tsx js jsx mjs cjs py rb java kt swift rs c h cc cpp hpp cs php sh sql html css scss vue '
    + 'svelte dart m mm scala').split(' '),
);
const EXCLUDED_DIRS = new Set(['node_modules', 'vendor', 'dist', 'build', '.angular']);
const EXCLUDED_NAMES = [/\.min\.(js|css)$/, /\.pb\.go$/, /\.generated\.[^.]+$/];
const TEST_DIRS = new Set(['test', 'tests', '__tests__', 'testdata', 'e2e', 'spec']);
const TEST_NAMES = [
  /_test\.[^.]+$/,
  /\.(test|spec)\.[^.]+$/,
  /^test_.*\.py$/,
  /Test\.(java|kt|swift)$/,
  /Tests\.(swift|cs)$/,
];

/** 'product', 'test', or null when the file is not counted. `path` is relative to the root. */
export function classifyPath(path) {
  const dirs = path.split('/');
  const name = dirs.pop();
  const extension = name.slice(name.lastIndexOf('.') + 1);
  if (!name.includes('.') || !CODE_EXTENSIONS.has(extension)) return null;
  if (dirs.some((dir) => EXCLUDED_DIRS.has(dir))) return null;
  if (EXCLUDED_NAMES.some((pattern) => pattern.test(name))) return null;
  // "Tests" also covers Xcode's "<App>Tests" and "<App>UITests".
  if (dirs.some((dir) => TEST_DIRS.has(dir) || dir.endsWith('Tests'))) return 'test';
  return TEST_NAMES.some((pattern) => pattern.test(name)) ? 'test' : 'product';
}

/** Lines that hold something other than whitespace. */
export function countLines(text) {
  return text.split('\n').filter((line) => /\S/.test(line)).length;
}

export function git(dir, args) {
  const ran = spawnSync('git', ['-C', dir, ...args], { encoding: 'utf8', maxBuffer: 256 * 1024 * 1024 });
  if (ran.error) throw new Error(`git ${args[0]} failed: ${ran.error.message}`);
  if (ran.status !== 0) throw new Error(`git ${args[0]} failed: ${ran.stderr.trim()}`);
  return ran.stdout;
}

/** The repository's tracked regular files (no symlinks, no submodules). */
function trackedFiles(root) {
  const files = new Set();
  for (const entry of git(root, ['ls-files', '-z', '-s']).split('\0')) {
    if (!entry) continue;
    const tab = entry.indexOf('\t');
    if (entry.startsWith('100')) files.add(entry.slice(tab + 1));
  }
  return files;
}

/** Counts the whole repository that contains `dir`, even when `dir` is a subdirectory of it. */
export function countCodeLines(dir) {
  const root = git(dir, ['rev-parse', '--show-toplevel']).replace(/\n$/, '');
  const totals = { product: 0, test: 0 };
  let files = 0;
  for (const path of trackedFiles(root)) {
    const kind = classifyPath(path);
    if (!kind) continue;
    const full = join(root, path);
    // A tracked file that was replaced by a link in the work tree must not be followed.
    if (!lstatSync(full).isFile()) continue;
    const content = readFileSync(full);
    if (content.includes(0)) continue;
    totals[kind] += countLines(content.toString('utf8'));
    files += 1;
  }
  if (files === 0) throw new Error(`no code files found in ${root}`);
  return { root, productLines: totals.product, testLines: totals.test, files };
}
