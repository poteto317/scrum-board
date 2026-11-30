#!/usr/bin/env node
/**
 * Node 26 exposes experimental global localStorage that is undefined unless
 * --localstorage-file is set. That breaks Angular/Vitest (removeItem, etc.).
 * Set NODE_OPTIONS so Vitest worker processes inherit the flag too.
 */
import { spawnSync } from 'node:child_process';
import { mkdirSync, unlinkSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { resolveLocalstorageNodeOptions } from './run-ng-test-node-options.mjs';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const storePath = join(root, '.angular', `vitest-localstorage-${process.pid}.json`);

const { nodeOptions, needsStoreFile } = resolveLocalstorageNodeOptions(
  process.env.NODE_OPTIONS,
  storePath,
);
if (needsStoreFile) {
  mkdirSync(dirname(storePath), { recursive: true });
}

const ngJs = join(root, 'node_modules', '@angular', 'cli', 'bin', 'ng.js');
let result;
try {
  result = spawnSync(process.execPath, [ngJs, 'test', ...process.argv.slice(2)], {
    cwd: root,
    stdio: 'inherit',
    env: { ...process.env, NODE_OPTIONS: nodeOptions },
  });
} finally {
  if (needsStoreFile) {
    try {
      unlinkSync(storePath);
    } catch {
      /* ENOENT or in-use — ignore */
    }
  }
}

if (result.error) {
  console.error(result.error);
  process.exit(1);
}
if (result.signal) {
  process.kill(process.pid, result.signal);
  process.exit(1);
}
process.exit(result.status ?? 1);
