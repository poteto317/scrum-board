import assert from 'node:assert/strict';
import { test } from 'node:test';
import { resolveLocalstorageNodeOptions } from './run-ng-test-node-options.mjs';

test('adds --localstorage-file when NODE_OPTIONS empty', () => {
  const r = resolveLocalstorageNodeOptions('', '/tmp/store.json');
  assert.equal(r.needsStoreFile, true);
  assert.equal(r.nodeOptions, '--localstorage-file=/tmp/store.json');
});

test('preserves prior flags and appends file form', () => {
  const r = resolveLocalstorageNodeOptions('--max-old-space-size=4096', '/tmp/s.json');
  assert.equal(r.needsStoreFile, true);
  assert.equal(r.nodeOptions, '--max-old-space-size=4096 --localstorage-file=/tmp/s.json');
});

test('skips when --localstorage-file= already set', () => {
  const r = resolveLocalstorageNodeOptions('--localstorage-file=/x.json', '/tmp/other.json');
  assert.equal(r.needsStoreFile, false);
  assert.equal(r.nodeOptions, '--localstorage-file=/x.json');
});

test('skips when space-separated --localstorage-file present', () => {
  const r = resolveLocalstorageNodeOptions('--localstorage-file /x.json', '/tmp/other.json');
  assert.equal(r.needsStoreFile, false);
  assert.equal(r.nodeOptions, '--localstorage-file /x.json');
});
