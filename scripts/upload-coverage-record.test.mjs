import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, symlinkSync, realpathSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { describe, it } from 'node:test';
import { pathToFileURL } from 'node:url';

describe('upload-coverage-record', () => {
  it('allows import when a path component is not a directory', () => {
    const ran = spawnSync(process.execPath, [
      '--input-type=module', '-e', "import './scripts/upload-coverage-record.mjs'", 'scripts/upload-coverage-record.mjs/child',
    ], { encoding: 'utf8' });
    assert.deepEqual([ran.status, ran.stdout, ran.stderr], [0, '', '']);
  });

  it('fails to import when argv[1] cannot be resolved for another reason', () => {
    const loop = join(mkdtempSync(join(tmpdir(), 'cov-loop-')), 'loop');
    symlinkSync(loop, loop);
    for (const [entry, code] of [['x'.repeat(300), 'ENAMETOOLONG'], [loop, 'ELOOP']]) {
      const ran = spawnSync(process.execPath, [
        '--input-type=module', '-e', "import './scripts/upload-coverage-record.mjs'", entry,
      ], { encoding: 'utf8' });
      assert.equal(ran.status, 1);
      assert.match(ran.stderr, new RegExp(code));
    }
  });

  it('does nothing when imported', () => {
    // In a child process: without the guard, main() would exit the test process.
    const importer = join(mkdtempSync(join(tmpdir(), 'cov-import-')), 'importer.mjs');
    const url = pathToFileURL(realpathSync('scripts/upload-coverage-record.mjs')).href;
    writeFileSync(importer, `await import(${JSON.stringify(url)});\n`);
    const ran = spawnSync(process.execPath, [importer], { encoding: 'utf8' });
    assert.deepEqual([ran.status, ran.stdout, ran.stderr], [0, '', '']);
  });

  it('can be imported when argv[1] is not a file', () => {
    const url = pathToFileURL(realpathSync('scripts/upload-coverage-record.mjs')).href;
    const code = `await import(${JSON.stringify(url)});`;
    const ran = spawnSync(process.execPath, ['--input-type=module', '-e', code, 'missing-entry.mjs'], {
      encoding: 'utf8',
    });
    assert.deepEqual([ran.status, ran.stdout, ran.stderr], [0, '', '']);
  });

  it('runs when started by its path or through a symlink', () => {
    const script = realpathSync('scripts/upload-coverage-record.mjs');
    const link = join(mkdtempSync(join(tmpdir(), 'cov-link-')), 'link.mjs');
    symlinkSync(script, link);
    for (const path of [script, link]) {
      const ran = spawnSync(process.execPath, [path, '--help'], { encoding: 'utf8' });
      assert.equal(ran.status, 0);
      assert.match(ran.stdout, /--from-go-cover/);
    }
  });
});
