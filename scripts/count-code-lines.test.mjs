import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { describe, it } from 'node:test';
import { classifyPath, countCodeLines, countLines } from './count-code-lines.mjs';

function repository(files) {
  const root = mkdtempSync(join(tmpdir(), 'code-lines-'));
  execFileSync('git', ['-C', root, 'init', '-q']);
  for (const [path, content] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), content);
  }
  execFileSync('git', ['-C', root, 'add', '-A']);
  return root;
}

describe('classifyPath', () => {
  const cases = {
    product: ['src/a.ts', 'main.go', 'testing/a.go', 'src/contest.py', 'app/Latest.kt'],
    test: [
      'a_test.go', 'src/a.spec.ts', 'src/a.test.js', 'test/a.rb', 'tests/x.py', '__tests__/a.js',
      'testdata/x.go', 'e2e/a.ts', 'spec/a.rb', 'AppTests/Foo.swift', 'AppUITests/Foo.swift',
      'test_a.py', 'FooTest.java', 'FooTest.kt', 'FooTest.swift', 'FooTests.swift', 'FooTests.cs',
    ],
    null: [
      'README.md', 'package.json', 'Makefile', 'node_modules/x.js', 'vendor/a.go', 'dist/a.js',
      'build/a.js', '.angular/a.js', 'a.min.js', 'a.min.css', 'x.pb.go', 'x.generated.ts',
    ],
  };
  for (const [kind, paths] of Object.entries(cases)) {
    it(`${kind}`, () => {
      for (const path of paths) assert.equal(String(classifyPath(path)), kind, path);
    });
  }
});

describe('countLines', () => {
  it('counts lines that are not blank', () => {
    assert.equal(countLines(''), 0);
    assert.equal(countLines('a\n\n  \t\nb'), 2);
    assert.equal(countLines('a\r\n\r\n// c\r\n'), 2);
  });
});

describe('countCodeLines', () => {
  it('counts tracked regular text files of the whole repository', () => {
    const root = repository({
      'src/a.ts': 'one\ntwo\n',
      'src/a.spec.ts': 'one\n',
      'sub/b.go': 'one\n',
      'bin.c': 'a\0b\n',
      'README.md': 'x\n',
    });
    symlinkSync('src/a.ts', join(root, 'link.ts'));
    execFileSync('git', ['-C', root, 'add', 'link.ts']);
    writeFileSync(join(root, 'untracked.ts'), 'x\n');
    for (const dir of [root, join(root, 'sub')]) {
      const { productLines, testLines, files } = countCodeLines(dir);
      assert.deepEqual([productLines, testLines, files], [3, 1, 3]);
    }
  });

  it('does not follow a tracked file replaced by a link', () => {
    const root = repository({ 'a.ts': 'one\n', 'b.ts': 'one\n' });
    rmSync(join(root, 'b.ts'));
    symlinkSync('a.ts', join(root, 'b.ts'));
    assert.equal(countCodeLines(root).productLines, 1);
  });

  it('fails instead of recording a partial or empty count', () => {
    const missing = repository({ 'a.ts': 'one\n' });
    rmSync(join(missing, 'a.ts'));
    assert.throws(() => countCodeLines(missing), /ENOENT/);
    assert.throws(() => countCodeLines(repository({ 'README.md': 'x\n' })), /no code files/);
    assert.throws(() => countCodeLines(mkdtempSync(join(tmpdir(), 'no-git-'))), /git rev-parse failed/);
  });
});
