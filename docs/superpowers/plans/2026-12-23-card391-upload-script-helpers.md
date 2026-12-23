# 送信スクリプトの直接実行の判定と割合の確認の共通化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `isDirectRun` と、割合の確認と丸めをそれぞれ 1 か所にまとめ、perf の 2 スクリプトもシンボリックリンク経由の起動で送るようにする。

**Architecture:** `isDirectRun(moduleUrl)` は `scripts/scrum-board-upload-cli.mjs` に、`isPercent` / `roundPercent` は新しい `scripts/coverage-percent.mjs` に置く。範囲外のときの動きは呼び出し側に残す。

**Tech Stack:** Node.js v24.15.0、`node:test`(追加の依存なし)。

設計書: `docs/superpowers/specs/2026-12-23-card391-upload-script-helpers-design.md`

## Global Constraints

- 引数、環境変数、出力、終了コード、エラー文言、丸めの式、`main().catch` の中身は変えない。変わるのは設計書の「変わること」だけ。
- `.github/workflows/` は変更しない。
- テストは必ず `env -i PATH="$PATH" HOME="$HOME"` を付けて走らせる。呼び出し元の `SCRUM_BOARD_*` を子プロセスに渡さないため(判定を壊すと import だけで送信が始まる)。送信先は 127.0.0.1 の偽のサーバーだけにする。
- コマンドはリポジトリのルートで実行する。最初に次を設定する。
- 気をつける知見: L-296、L-236、L-7600、L-309。

```sh
PLAN=docs/superpowers/plans/2026-12-23-card391-upload-script-helpers.md
C=/private/tmp/claude-501/s/584194714422/scratchpad/c391
```

`scripts` の tree の値は次のコマンドで求める(リポジトリの index は変えない)。開始時点(`0a22fadb`)は `86eaa7963c909bad36d0ef5c0d60e702bc44717f` で、テストは 60 件成功。

```sh
(export GIT_INDEX_FILE="$(mktemp -u)"; git read-tree HEAD && git add -A scripts && git write-tree --prefix=scripts/; rm -f "$GIT_INDEX_FILE")
```

---

### Task 1: 置き換える前のコードで通るテストを足す

**Files:**
- Modify: `scripts/parse-go-cover-total.test.mjs`、`scripts/parse-go-cover-packages.test.mjs`、`scripts/upload-coverage-record.test.mjs`、`scripts/upload-scripts-wiring.test.mjs`

**Interfaces:** テストだけ。wiring テストに、ログインの回数を数える `logins` を足す(`requests` はログインを含まないため)。

- [ ] **Step 1: diff を当てる。**

```sh
awk '/^<!-- patch:task1 -->$/{f=1;next} f&&/^```diff$/{g=1;next} g&&/^```$/{exit} g' "$PLAN" > "$C/task1.diff"
git apply "$C/task1.diff"
```

- [ ] **Step 2: テストを走らせる。** 期待は `tests 67 / pass 67 / fail 0`。

```sh
env -i PATH="$PATH" HOME="$HOME" node --test scripts/*.test.mjs 2>&1 | grep -E '^ℹ (tests|pass|fail) |✖'
```

- [ ] **Step 3: tree を確かめる。** 期待は `9d77793a3940dac693c486c455481d2d262de3d4`。

コミットメッセージ:

```
test(scripts): 割合の確認と丸め、直接実行の判定の今の振る舞いを固定する

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>
```

<!-- patch:task1 -->
```diff
diff --git a/scripts/parse-go-cover-packages.test.mjs b/scripts/parse-go-cover-packages.test.mjs
index b90c42fa..6a2b8f11 100644
--- a/scripts/parse-go-cover-packages.test.mjs
+++ b/scripts/parse-go-cover-packages.test.mjs
@@ -63,3 +63,13 @@ test('breakdown excludes names longer than 200 characters', () => {
     { name: 'ok/a.go', percent: 20, kind: 'file' },
   ]);
 });
+
+test('breakdown skips out of range lines and rounds the average to one decimal place', () => {
+  const got = parseGoCoverBreakdown(
+    'a/x.go:1:\tF\t100.0%\na/x.go:2:\tG\t100.0%\na/x.go:3:\tH\t50.0%\na/y.go:1:\tI\t100.1%\n',
+  );
+  assert.deepEqual(got.packages, [
+    { name: 'a', percent: 83.3, kind: 'directory' },
+    { name: 'a/x.go', percent: 83.3, kind: 'file' },
+  ]);
+});
diff --git a/scripts/parse-go-cover-total.test.mjs b/scripts/parse-go-cover-total.test.mjs
index 67c2b5dc..8b5c120e 100644
--- a/scripts/parse-go-cover-total.test.mjs
+++ b/scripts/parse-go-cover-total.test.mjs
@@ -17,3 +17,7 @@ test('rejects missing total', () => {
 test('rejects out of range', () => {
   assert.throws(() => parseGoCoverTotal('total: (statements) 100.1%'), /invalid total percent/);
 });
+
+test('rounds the total to one decimal place', () => {
+  assert.equal(parseGoCoverTotal('total: (statements) 72.46%'), 72.5);
+});
diff --git a/scripts/upload-coverage-record.test.mjs b/scripts/upload-coverage-record.test.mjs
index f52dc3c8..0c360533 100644
--- a/scripts/upload-coverage-record.test.mjs
+++ b/scripts/upload-coverage-record.test.mjs
@@ -14,6 +14,18 @@ describe('upload-coverage-record', () => {
     assert.deepEqual([ran.status, ran.stdout, ran.stderr], [0, '', '']);
   });
 
+  it('fails to import when argv[1] cannot be resolved for another reason', () => {
+    const loop = join(mkdtempSync(join(tmpdir(), 'cov-loop-')), 'loop');
+    symlinkSync(loop, loop);
+    for (const [entry, code] of [['x'.repeat(300), 'ENAMETOOLONG'], [loop, 'ELOOP']]) {
+      const ran = spawnSync(process.execPath, [
+        '--input-type=module', '-e', "import './scripts/upload-coverage-record.mjs'", entry,
+      ], { encoding: 'utf8' });
+      assert.equal(ran.status, 1);
+      assert.match(ran.stderr, new RegExp(code));
+    }
+  });
+
   it('does nothing when imported', () => {
     // In a child process: without the guard, main() would exit the test process.
     const importer = join(mkdtempSync(join(tmpdir(), 'cov-import-')), 'importer.mjs');
diff --git a/scripts/upload-scripts-wiring.test.mjs b/scripts/upload-scripts-wiring.test.mjs
index 38b9c2c3..9e6226fc 100644
--- a/scripts/upload-scripts-wiring.test.mjs
+++ b/scripts/upload-scripts-wiring.test.mjs
@@ -11,6 +11,7 @@ import { after, before, describe, it } from 'node:test';
 let server;
 let baseUrl;
 let requests = [];
+let logins = 0;
 let postStatus = 200;
 const dir = mkdtempSync(join(tmpdir(), 'upload-wiring-'));
 
@@ -20,6 +21,7 @@ before(async () => {
     req.on('data', (chunk) => (body += chunk));
     req.on('end', () => {
       if (req.url === '/api/auth/login') {
+        logins += 1;
         return res.writeHead(200, { 'Set-Cookie': 'sb_session=s; Path=/' }).end('{}');
       }
       requests.push([req.method, req.url, req.headers.cookie, body]);
@@ -36,6 +38,7 @@ after(() => server.close());
 /** Runs a script with only the given environment, so the caller's variables do not leak in. */
 async function run(script, args, env = {}) {
   requests = [];
+  logins = 0;
   const child = spawn(process.execPath, [`scripts/${script}.mjs`, ...args], {
     env: {
       SCRUM_BOARD_BASE_URL: baseUrl,
@@ -90,6 +93,27 @@ describe('upload scripts', () => {
   });
 });
 
+describe('upload-coverage-record --percent', () => {
+  it('sends the percent rounded to one decimal place', async () => {
+    postStatus = 200;
+    const args = ['--branch', 'main', '--percent', '88.46'];
+    assert.deepEqual(await run('upload-coverage-record', args, projects), { code: 0, stderr: '' });
+    assert.equal(JSON.parse(requests[0][3]).percent, 88.5);
+  });
+
+  for (const value of ['100.1', '-0.1', 'abc']) {
+    it(`refuses ${value} before logging in`, async () => {
+      // With "=" so that parseArgs does not read a leading "-" as another option.
+      const args = ['--branch', 'main', `--percent=${value}`];
+      assert.deepEqual(await run('upload-coverage-record', args, projects), {
+        code: 1,
+        stderr: `invalid --percent: ${value}`,
+      });
+      assert.deepEqual([logins, requests], [0, []]);
+    });
+  }
+});
+
 describe('every script', () => {
   const scripts = [
     ['upload-perf-record', ['--file', perfFile]],
```

---

### Task 2: 判定と割合の処理をまとめる(振る舞いは変えない)

**Files:**
- Create: `scripts/coverage-percent.mjs`、`scripts/coverage-percent.test.mjs`
- Modify: `scripts/scrum-board-upload-cli.mjs`、`scripts/upload-coverage-record.mjs`、`scripts/upload-code-lines-record.mjs`、`scripts/parse-go-cover-total.mjs`、`scripts/parse-go-cover-packages.mjs`

**Interfaces:**
- Produces: `isDirectRun(moduleUrl: string): boolean`、`isPercent(value): boolean`、`roundPercent(value: number): number`。

- [ ] **Step 1: diff を当てる。**

```sh
awk '/^<!-- patch:task2 -->$/{f=1;next} f&&/^```diff$/{g=1;next} g&&/^```$/{exit} g' "$PLAN" > "$C/task2.diff"
git apply "$C/task2.diff"
```

- [ ] **Step 2: テストを走らせる。** 期待は `tests 69 / pass 69 / fail 0`。

```sh
env -i PATH="$PATH" HOME="$HOME" node --test scripts/*.test.mjs 2>&1 | grep -E '^ℹ (tests|pass|fail) |✖'
```

- [ ] **Step 3: tree を確かめる。** 期待は `2539b83c8d3d678fa4d398ff9d419633f22a8010`。

コミットメッセージ:

```
refactor(scripts): 直接実行の判定と割合の確認と丸めを共通化する

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>
```

<!-- patch:task2 -->
```diff
diff --git a/scripts/coverage-percent.mjs b/scripts/coverage-percent.mjs
new file mode 100644
index 00000000..113985a9
--- /dev/null
+++ b/scripts/coverage-percent.mjs
@@ -0,0 +1,9 @@
+/** Range check and rounding of coverage percents. What to do with a bad value is up to the caller. */
+export function isPercent(value) {
+  return Number.isFinite(value) && value >= 0 && value <= 100;
+}
+
+/** Rounds to one decimal place. */
+export function roundPercent(value) {
+  return Math.round(value * 10) / 10;
+}
diff --git a/scripts/coverage-percent.test.mjs b/scripts/coverage-percent.test.mjs
new file mode 100644
index 00000000..e180a99a
--- /dev/null
+++ b/scripts/coverage-percent.test.mjs
@@ -0,0 +1,14 @@
+import assert from 'node:assert/strict';
+import { test } from 'node:test';
+import { isPercent, roundPercent } from './coverage-percent.mjs';
+
+test('isPercent accepts only finite numbers from 0 to 100', () => {
+  for (const value of [0, 100]) assert.equal(isPercent(value), true, `${value}`);
+  // '50' shows that a string is not converted.
+  for (const value of [-0.1, 100.1, NaN, Infinity, '50']) assert.equal(isPercent(value), false, `${value}`);
+});
+
+test('roundPercent rounds to the nearest tenth', () => {
+  assert.equal(roundPercent(72.46), 72.5);
+  assert.equal(roundPercent(72.44), 72.4);
+});
diff --git a/scripts/parse-go-cover-packages.mjs b/scripts/parse-go-cover-packages.mjs
index e4c25ad6..f94c4dde 100644
--- a/scripts/parse-go-cover-packages.mjs
+++ b/scripts/parse-go-cover-packages.mjs
@@ -6,6 +6,7 @@
  */
 
 import { MAX_BREAKDOWN_ENTRIES, MAX_NAME_RUNES } from './coverage-limits.mjs';
+import { isPercent, roundPercent } from './coverage-percent.mjs';
 
 function addSample(map, name, percent) {
   const cur = map.get(name) || { sum: 0, n: 0 };
@@ -18,7 +19,7 @@ function toSortedLines(map, kind) {
   return [...map.entries()]
     .map(([name, { sum, n }]) => ({
       name,
-      percent: Math.round((sum / n) * 10) / 10,
+      percent: roundPercent(sum / n),
       kind,
     }))
     .sort((a, b) => a.name.localeCompare(b.name));
@@ -41,7 +42,7 @@ export function parseGoCoverBreakdown(text, { maxEntries = MAX_BREAKDOWN_ENTRIES
     if (!m) continue;
     const filePath = m[1];
     const percent = Number(m[2]);
-    if (!Number.isFinite(percent) || percent < 0 || percent > 100) continue;
+    if (!isPercent(percent)) continue;
     const slash = Math.max(filePath.lastIndexOf('/'), filePath.lastIndexOf('\\'));
     const dir = slash >= 0 ? filePath.slice(0, slash) : filePath;
     if (dir && [...dir].length <= MAX_NAME_RUNES) addSample(dirs, dir, percent);
diff --git a/scripts/parse-go-cover-total.mjs b/scripts/parse-go-cover-total.mjs
index 10d532db..ccd16853 100644
--- a/scripts/parse-go-cover-total.mjs
+++ b/scripts/parse-go-cover-total.mjs
@@ -1,3 +1,5 @@
+import { isPercent, roundPercent } from './coverage-percent.mjs';
+
 /**
  * Parse `go tool cover -func` output for the total statement coverage percent.
  * Expects a line like: total: (statements) 45.2%
@@ -9,10 +11,10 @@ export function parseGoCoverTotal(text) {
     const m = /^total:\s*\(statements\)\s*([0-9]+(?:\.[0-9]+)?)%$/.exec(line);
     if (!m) continue;
     const percent = Number(m[1]);
-    if (!Number.isFinite(percent) || percent < 0 || percent > 100) {
+    if (!isPercent(percent)) {
       throw new Error(`invalid total percent in cover output: ${line}`);
     }
-    return Math.round(percent * 10) / 10;
+    return roundPercent(percent);
   }
   throw new Error('go cover total line not found (expected "total: (statements) XX.X%")');
 }
diff --git a/scripts/scrum-board-upload-cli.mjs b/scripts/scrum-board-upload-cli.mjs
index aa91cd72..590b4d67 100644
--- a/scripts/scrum-board-upload-cli.mjs
+++ b/scripts/scrum-board-upload-cli.mjs
@@ -1,7 +1,9 @@
 /**
- * Command line, environment defaults, login and POST shared by the upload scripts and
- * measure-perf-record.mjs. Does not log secrets.
+ * Direct-run check, command line, environment defaults, login and POST shared by the upload
+ * scripts and measure-perf-record.mjs. Does not log secrets.
  */
+import { realpathSync } from 'node:fs';
+import { pathToFileURL } from 'node:url';
 import { parseArgs } from 'node:util';
 import { loginSession } from './scrum-board-upload-auth.mjs';
 
@@ -10,6 +12,23 @@ export function die(msg, code = 1) {
   process.exit(code);
 }
 
+/**
+ * True when the module at moduleUrl (pass import.meta.url) is the script node was started with.
+ * Importing must not upload. realpath: import.meta.url has symlinks resolved but argv[1] does not,
+ * and a mismatch would exit 0 without uploading.
+ */
+export function isDirectRun(moduleUrl) {
+  const entry = process.argv[1];
+  if (!entry) return false;
+  try {
+    return moduleUrl === pathToFileURL(realpathSync(entry)).href;
+  } catch (error) {
+    // With node -e the first argument can be arbitrary data instead of a script path.
+    if (error.code === 'ENOENT' || error.code === 'ENOTDIR') return false;
+    throw error;
+  }
+}
+
 export function parseUploadCli(ownOptions, args) {
   const { values } = parseArgs({
     args,
diff --git a/scripts/upload-code-lines-record.mjs b/scripts/upload-code-lines-record.mjs
index 655500b7..6e355fd5 100644
--- a/scripts/upload-code-lines-record.mjs
+++ b/scripts/upload-code-lines-record.mjs
@@ -9,11 +9,9 @@
  * Env defaults: SCRUM_BOARD_BASE_URL, SCRUM_BOARD_LOGIN_NAME, SCRUM_BOARD_LOGIN_PASSWORD,
  * CODE_LINES_PROJECT_ID.
  */
-import { realpathSync } from 'node:fs';
-import { pathToFileURL } from 'node:url';
 import { countCodeLines, git } from './count-code-lines.mjs';
 import { assertSafeTransport } from './scrum-board-upload-auth.mjs';
-import { die, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
+import { die, isDirectRun, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
 
 const OWN_OPTIONS = {
   dir: { type: 'string' },
@@ -97,19 +95,6 @@ async function main() {
   );
 }
 
-// Importing must not upload. realpath: import.meta.url has symlinks resolved but argv[1] does not,
-// and a mismatch would exit 0 without uploading.
-function isDirectRun(entry) {
-  if (!entry) return false;
-  try {
-    return import.meta.url === pathToFileURL(realpathSync(entry)).href;
-  } catch (error) {
-    // With node -e the first argument can be arbitrary data instead of a script path.
-    if (error.code === 'ENOENT' || error.code === 'ENOTDIR') return false;
-    throw error;
-  }
-}
-
-if (isDirectRun(process.argv[1])) {
+if (isDirectRun(import.meta.url)) {
   main().catch((err) => die(err?.message || String(err)));
 }
diff --git a/scripts/upload-coverage-record.mjs b/scripts/upload-coverage-record.mjs
index 4d0c92d0..365a37e7 100644
--- a/scripts/upload-coverage-record.mjs
+++ b/scripts/upload-coverage-record.mjs
@@ -10,13 +10,12 @@
  * COVERAGE_PROJECT_ID.
  */
 import { spawnSync } from 'node:child_process';
-import { realpathSync } from 'node:fs';
-import { pathToFileURL } from 'node:url';
+import { isPercent, roundPercent } from './coverage-percent.mjs';
 import { parseGoCoverTotal } from './parse-go-cover-total.mjs';
 import { parseGoCoverBreakdown } from './parse-go-cover-packages.mjs';
 import { breakdownReport } from './coverage-breakdown-report.mjs';
 import { assertSafeTransport } from './scrum-board-upload-auth.mjs';
-import { die, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
+import { die, isDirectRun, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
 
 const OWN_OPTIONS = {
   percent: { type: 'string' },
@@ -58,10 +57,10 @@ function resolvePercentAndPackages(values) {
   }
   if (values.percent != null) {
     const percent = Number(values.percent);
-    if (!Number.isFinite(percent) || percent < 0 || percent > 100) {
+    if (!isPercent(percent)) {
       die(`invalid --percent: ${values.percent}`);
     }
-    return { percent: Math.round(percent * 10) / 10, packages: [], excluded: 0, truncated: 0 };
+    return { percent: roundPercent(percent), packages: [], excluded: 0, truncated: 0 };
   }
   const profile = values['from-go-cover'];
   if (!profile) die('need --percent or --from-go-cover');
@@ -114,19 +113,6 @@ async function main() {
   );
 }
 
-// Importing must not upload. realpath: import.meta.url has symlinks resolved but argv[1] does not,
-// and a mismatch would exit 0 without uploading.
-function isDirectRun(entry) {
-  if (!entry) return false;
-  try {
-    return import.meta.url === pathToFileURL(realpathSync(entry)).href;
-  } catch (error) {
-    // With node -e the first argument can be arbitrary data instead of a script path.
-    if (error.code === 'ENOENT' || error.code === 'ENOTDIR') return false;
-    throw error;
-  }
-}
-
-if (isDirectRun(process.argv[1])) {
+if (isDirectRun(import.meta.url)) {
   main().catch((err) => die(err?.stack || String(err)));
 }
```

---

### Task 3: perf の 2 スクリプトの判定を替える(振る舞いの変更)

**Files:**
- Modify: `scripts/upload-scripts-wiring.test.mjs`、`scripts/upload-perf-record.mjs`、`scripts/measure-perf-record.mjs`

**Interfaces:**
- Consumes: Task 2 の `isDirectRun`。

- [ ] **Step 1: テストだけを当てる。**

```sh
awk '/^<!-- patch:task3 -->$/{f=1;next} f&&/^```diff$/{g=1;next} g&&/^```$/{exit} g' "$PLAN" > "$C/task3.diff"
git apply --include=scripts/upload-scripts-wiring.test.mjs "$C/task3.diff"
```

- [ ] **Step 2: 失敗を確かめる。** 期待は `tests 73 / pass 70 / fail 3`。失敗するのは次の 3 件(`✖` の行には、まとめの `perf scripts` と再掲も出る)。
  - `upload-perf-record runs when started through a symlink`
  - `upload-perf-record does nothing when imported`
  - `measure-perf-record runs when started through a symlink`

```sh
env -i PATH="$PATH" HOME="$HOME" node --test scripts/*.test.mjs 2>&1 | grep -E '^ℹ (tests|pass|fail) |✖'
```

- [ ] **Step 3: 残り(2 スクリプト)を当てる。**

```sh
git apply --exclude=scripts/upload-scripts-wiring.test.mjs "$C/task3.diff"
```

- [ ] **Step 4: テストを走らせる。** 期待は `tests 73 / pass 73 / fail 0`。
- [ ] **Step 5: tree を確かめる。** 期待は `4c34fdf597662b1bd7d978e9365616c8ddf40cdb`。
- [ ] **Step 6: 空白と変更の範囲を確かめる。** どちらも出力が想定どおりであること(前者は空、後者は `scripts/` と `docs/` だけ)。

```sh
git diff --check 0a22fadb:scripts "$(export GIT_INDEX_FILE="$(mktemp -u)"; git read-tree HEAD && git add -A scripts && git write-tree --prefix=scripts/; rm -f "$GIT_INDEX_FILE")"
git status --short
```

コミットメッセージ:

```
fix(scripts): perf の 2 スクリプトをシンボリックリンク経由で起動しても送るようにする

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>
```

<!-- patch:task3 -->
```diff
diff --git a/scripts/measure-perf-record.mjs b/scripts/measure-perf-record.mjs
index 613f6546..8fd19455 100644
--- a/scripts/measure-perf-record.mjs
+++ b/scripts/measure-perf-record.mjs
@@ -10,9 +10,8 @@
  */
 import { writeFileSync } from 'node:fs';
 import { performance } from 'node:perf_hooks';
-import { pathToFileURL } from 'node:url';
 import { assertSafeTransport } from './scrum-board-upload-auth.mjs';
-import { die, openSession, parseUploadCli, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
+import { die, isDirectRun, openSession, parseUploadCli, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
 
 const DEFAULT_TRIES = 5;
 
@@ -143,8 +142,6 @@ async function main() {
   process.stdout.write(raw);
 }
 
-const isMain =
-  process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;
-if (isMain) {
+if (isDirectRun(import.meta.url)) {
   main().catch((err) => die(err instanceof Error ? err.message : String(err)));
 }
diff --git a/scripts/upload-perf-record.mjs b/scripts/upload-perf-record.mjs
index ce66a8ba..e0bec31c 100644
--- a/scripts/upload-perf-record.mjs
+++ b/scripts/upload-perf-record.mjs
@@ -9,9 +9,8 @@
  * PERF_PROJECT_ID or COVERAGE_PROJECT_ID.
  */
 import { readFileSync } from 'node:fs';
-import { pathToFileURL } from 'node:url';
 import { assertSafeTransport } from './scrum-board-upload-auth.mjs';
-import { die, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
+import { die, isDirectRun, openSession, parseUploadCli, postRecord, resolveLoginConfig } from './scrum-board-upload-cli.mjs';
 
 function printHelp() {
   console.log(`Upload a performance record to scrum-board.
@@ -76,6 +75,6 @@ async function main() {
   console.log(JSON.stringify({ ok: true, id: created.id, label: created.label }));
 }
 
-if (import.meta.url === pathToFileURL(process.argv[1]).href) {
+if (isDirectRun(import.meta.url)) {
   main().catch((err) => die(err?.stack || String(err)));
 }
diff --git a/scripts/upload-scripts-wiring.test.mjs b/scripts/upload-scripts-wiring.test.mjs
index 9e6226fc..e1d08518 100644
--- a/scripts/upload-scripts-wiring.test.mjs
+++ b/scripts/upload-scripts-wiring.test.mjs
@@ -1,10 +1,11 @@
 import assert from 'node:assert/strict';
 import { spawn } from 'node:child_process';
-import { mkdtempSync, writeFileSync } from 'node:fs';
+import { mkdtempSync, realpathSync, symlinkSync, writeFileSync } from 'node:fs';
 import { createServer } from 'node:http';
 import { tmpdir } from 'node:os';
 import { join } from 'node:path';
 import { after, before, describe, it } from 'node:test';
+import { pathToFileURL } from 'node:url';
 
 // The shared module's tests cannot catch a script passing it the wrong env order, flag or message,
 // so run each script against a fake board.
@@ -35,11 +36,11 @@ before(async () => {
 
 after(() => server.close());
 
-/** Runs a script with only the given environment, so the caller's variables do not leak in. */
-async function run(script, args, env = {}) {
+/** Runs node with only the given environment, so the caller's variables do not leak in. */
+async function runNode(nodeArgs, env = {}) {
   requests = [];
   logins = 0;
-  const child = spawn(process.execPath, [`scripts/${script}.mjs`, ...args], {
+  const child = spawn(process.execPath, nodeArgs, {
     env: {
       SCRUM_BOARD_BASE_URL: baseUrl,
       SCRUM_BOARD_LOGIN_NAME: 'u',
@@ -47,11 +48,17 @@ async function run(script, args, env = {}) {
       ...env,
     },
   });
+  let stdout = '';
   let stderr = '';
-  child.stdout.resume();
+  child.stdout.on('data', (chunk) => (stdout += chunk));
   child.stderr.on('data', (chunk) => (stderr += chunk));
   const code = await new Promise((resolve) => child.on('close', resolve));
-  return { code, stderr: stderr.trim() };
+  return { code, stdout, stderr: stderr.trim() };
+}
+
+async function run(script, args, env, entry = `scripts/${script}.mjs`) {
+  const { code, stderr } = await runNode([entry, ...args], env);
+  return { code, stderr };
 }
 
 const perfFile = join(dir, 'in.json');
@@ -114,6 +121,32 @@ describe('upload-coverage-record --percent', () => {
   }
 });
 
+describe('perf scripts', () => {
+  for (const [script, args, method] of [
+    ['upload-perf-record', ['--file', perfFile], 'POST'],
+    ['measure-perf-record', ['--out', join(dir, 'out.json'), '--tries', '1'], 'GET'],
+  ]) {
+    it(`${script} runs when started through a symlink`, async () => {
+      postStatus = 200;
+      const link = join(dir, `${script}-link.mjs`);
+      symlinkSync(realpathSync(`scripts/${script}.mjs`), link);
+      assert.deepEqual(await run(script, args, projects, link), { code: 0, stderr: '' });
+      assert.equal(requests[0]?.[0], method);
+    });
+
+    it(`${script} does nothing when imported`, async () => {
+      const url = pathToFileURL(realpathSync(`scripts/${script}.mjs`)).href;
+      const code = `await import(${JSON.stringify(url)});`;
+      assert.deepEqual(await runNode(['--input-type=module', '-e', code], projects), {
+        code: 0,
+        stdout: '',
+        stderr: '',
+      });
+      assert.deepEqual([logins, requests], [0, []]);
+    });
+  }
+});
+
 describe('every script', () => {
   const scripts = [
     ['upload-perf-record', ['--file', perfFile]],
```

---

## 変異の確認(写しで実施済み)

最終の形の写しで、書き換えた行を 1 つずつ壊して全件を走らせた(`$C/mutate.py`、結果は `$C/logs/mutation.log`)。壊していない対照は 73 件成功。45 件中 44 件を検出した。

| 対象 | 変異 | 件数 / 検出 |
| --- | --- | --- |
| 4 スクリプトの呼び出し行と import | `true`、`false`、引数なし、import の削除 | 16 / 16 |
| `isDirectRun` の中と cli の import | 引数の有無の確認、realpath、比較の反転、ENOENT、ENOTDIR、rethrow、import 2 行 | 8 / 7 |
| 割合の 3 か所の呼び出し | 確認を `true` / `false`、丸めなし、import の削除 | 12 / 12 |
| `coverage-percent.mjs` | 有限の確認、上下限の削除と境界、桁(100 倍、整数)、`floor`、`ceil` | 9 / 9 |

検出できない 1 件は `if (!entry) return false;` の削除。`argv[1]` が無いと `realpathSync(undefined)` は文字列 `undefined` のパスとして扱われ、ふつうは `ENOENT` で `false` になるので、テストでは差が出ない。ただし、現在のディレクトリに `undefined` という名前のリンクがあると結果が変わる(循環なら `ELOOP`、対象のスクリプトへのリンクなら import だけで実行される)。意味のある行なので残す。この状況を作るテストは、起きにくさに見合わないので足さない。
