# スペックの dialog の差し替えと Item のテストデータを共通にする Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** スペックの dialog の差し替えと `Item` のテストデータを `frontend/src/app/test/` の補助にまとめる（本番のコードと既存のテストの結果は変えない）。

**Architecture:** 先に補助とそのスペックを足し、変更前のコピーでテストの一覧と変異の結果を控える。戻し忘れの修正、dialog の置き換え、Item の置き換えを別々の Task にし、戻し忘れは一時の検査、Item は前後の値の比較で確かめる。

**Tech Stack:** Angular 22、Vitest 5、jsdom 31。依存の追加とダウンロードはしない。

設計書: `docs/superpowers/specs/2026-12-23-card389-spec-helpers-design.md`（置き換える場所・触らない場所はこちらが正）。

## Global Constraints

- 本番のコードは変えない。変えるのは `*.spec.ts`、`src/app/test/`、`tsconfig.app.json`・`tsconfig.spec.json`、README の 1 行だけ。
- 期待値（`expect`）は書き換えない。
- 道具と出力は `/private/tmp/claude-501/s/584194714422/scratchpad/c389` に置き、リポジトリに入れない。
- コマンドはリポジトリのルートから実行する。
- 全件テストを走らせるコマンドは、同時に 2 つ以上実行しない（負荷で 5000 ms の時間切れになる）。下の道具は中で 1 つずつ走らせる。2 分を超える Step はバックグラウンドで実行し、終わるのを待つ。
- コミット・push・stash はしない。`git checkout` でファイルを戻さない。
- コードは、各 Task の diff を道具の `apply.sh` で当てる。手で書き写さない。
- prettier は、変更前から通っていないファイルには掛けない（`pretty.sh` が、通っていたファイルだけを確かめる）。
- Task 1〜5 がそれぞれ 1 つのコミットの単位。
- 型の検査の TS6133 は元からある（app 5 件、spec 13 件）。`tsc` は終了コード 2 になるので、件数と他のエラーが 0 件であることで判定する。呼ばれていない関数を消す Task 3 で、spec は 11 件になる。
- ビルドの CSS の予算の警告（board.css、item-detail.css）は元からある。
- 気をつける知見: L-175、L-296、L-309、L-616、L-8016。

このプランの diff と道具は、基準のコミット `59a193ad` の写し（`git clone`）で当てて実行した。基準は 198 ファイル / 2749 件。道具は基準のコミットを名指しするので、各 Task をコミットした後でも同じ結果になる。`frontend` が `59a193ad` から変わっていたら、件数と tree の値は合わない。

## 道具

最初の Step で、下のファイルをこの文書から `$C` に書き出す。

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389; mkdir -p $C
python3 -I - docs/superpowers/plans/2026-12-23-card389-spec-helpers.md $C <<'PY'
import os, re, sys
text, out = open(sys.argv[1]).read(), sys.argv[2]
found = re.findall(r'<!-- file:(\S+) -->\n```\w+\n(.*?)^```$', text, re.S | re.M)
for name, body in found:
    path = os.path.join(out, name)
    open(path, 'w').write(body)
    if name.endswith('.sh'):
        os.chmod(path, 0o755)
print('tools=%d' % len(found))
PY
```

期待: `tools=15`。

| 道具 | 役割 |
| --- | --- |
| `apply.sh <名前>` | この文書の diff を当てる。失敗したら何も適用されない |
| `verify.sh <n>` | 全件テスト、ビルド、型の検査 |
| `save.sh <n>` | 別の索引で tree を作り、差分を `task<n>.diff` に残して `git diff --check` する |
| `pretty.sh` | 変更前に prettier を通っていた `.ts` が、今も通るか |
| `base.sh` | 基準の写しを作り、テストの一覧と M1・M2 の結果を控える |
| `final.sh` | テストの一覧と M1・M2 の結果を基準と比べる |
| `leak.sh <ルート> <名札>` | 写しに一時の検査を入れて全件を走らせ、差し替えが残るテストを失敗にする |
| `leak-lines.py <ルート>` | 写しで戻しの呼び出しを 1 行ずつ消し、検査が落ちることを確かめる |
| `helper-mutants.sh <ルート>` | 写しで補助の中を 1 か所ずつ壊す |
| `compare.cjs <ルート>` | 基準と置き換え後の `Item` を `util.isDeepStrictEqual` で比べる |
| `compare-negative.sh` | 比較の道具が違いを見つけることを確かめる |

`apply.sh`

<!-- file:apply.sh -->
```sh
#!/bin/sh
# usage: apply.sh <patch name>, run from the repository root. Takes the diff out of the plan and applies it.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389
rm -f $C/$1.patch
python3 -I - docs/superpowers/plans/2026-12-23-card389-spec-helpers.md $1 > $C/$1.patch <<'PY' || exit 1
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
PY
git apply --check $C/$1.patch && git apply $C/$1.patch; echo apply=$?
```

`verify.sh`

<!-- file:verify.sh -->
```sh
#!/bin/sh
# usage: verify.sh <task number>, run from the repository root. Full tests, build, type check.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389; N=$1; L=$C/verify-task$N
mkdir -p $C; rm -rf $C/dist; rm -f $L-test.log $L-build.log $L-tsc-app.log $L-tsc-spec.log $L.json $L.names
(
cd frontend || exit 1
npm test -- --watch=false > $L-test.log 2>&1; echo test=$?
npm run build -- --output-path $C/dist > $L-build.log 2>&1; echo build=$?
for p in app spec; do
  npx tsc --noEmit --noUnusedLocals -p tsconfig.$p.json > $L-tsc-$p.log 2>&1
  echo $p TS6133=$(grep -c TS6133 $L-tsc-$p.log) other=$(grep 'error TS' $L-tsc-$p.log | grep -vc TS6133)
done
)
sed 's/\x1b\[[0-9;]*m//g' $L-test.log | grep -E "Test Files|^ +Tests "
echo cleanup=$(grep -cE 'Error during cleanup|is not a function' $L-test.log)
```

`save.sh`

<!-- file:save.sh -->
```sh
#!/bin/sh
# usage: save.sh <task number>, run from the repository root. Records the tree with a separate index.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389; N=$1; rm -f $C/idx $C/task$N.tree $C/task$N.diff
GIT_INDEX_FILE=$C/idx git read-tree HEAD \
  && GIT_INDEX_FILE=$C/idx git add -A frontend/src frontend/tsconfig.app.json frontend/tsconfig.spec.json README.md \
  && GIT_INDEX_FILE=$C/idx git write-tree > $C/task$N.tree \
  && { if [ $N = 1 ]; then P=59a193ad; else P=$(cat $C/task$((N-1)).tree); fi
       git diff $P $(cat $C/task$N.tree) -- frontend README.md > $C/task$N.diff && git diff --check $P $(cat $C/task$N.tree) -- frontend README.md; }
echo save=$?
echo frontend=$(git rev-parse $(cat $C/task$N.tree):frontend) readme=$(git rev-parse $(cat $C/task$N.tree):README.md)
```

`pretty.sh`

<!-- file:pretty.sh -->
```sh
#!/bin/sh
# usage: pretty.sh, run from the repository root. A changed .ts file that passed prettier before must still pass.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389; bad=0; kept=0
for f in $( { git diff --name-only 59a193ad -- frontend; git ls-files --others --exclude-standard frontend/src; } | grep '\.ts$' ); do
  p=${f#frontend/}
  if git cat-file -e 59a193ad:$f 2>/dev/null; then
    git show 59a193ad:$f > $C/pretty.in
    (cd frontend && node_modules/.bin/prettier --stdin-filepath $p < $C/pretty.in > $C/pretty.out 2>&1)
    cmp -s $C/pretty.in $C/pretty.out || continue
  fi
  kept=$((kept+1))
  (cd frontend && node_modules/.bin/prettier --check $p > /dev/null 2>&1) || { bad=$((bad+1)); echo "not formatted: $f"; }
done
echo checked=$kept bad=$bad
```

`names.py`

<!-- file:names.py -->
```python
# usage: names.py report.json -> one line per test: file | full name | status
import json, sys
r = json.load(open(sys.argv[1]))
out = []
for f in r['testResults']:
    name = f['name'][f['name'].index('src/app/'):] if 'src/app/' in f['name'] else f['name']
    for a in f['assertionResults']:
        out.append(f"{name} | {a['fullName']} | {a['status']}")
    if f['status'] != 'passed' and not f['assertionResults']:
        out.append(f"{name} | (file) | {f['status']}")
print('\n'.join(sorted(out)))
```

`base.sh`

<!-- file:base.sh -->
```sh
#!/bin/sh
# usage: base.sh, run from the repository root. A copy of the code before the change, its test list, M1 and M2.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389; rm -rf $C/base; mkdir -p $C/base
git archive 59a193ad | tar -x -C $C/base && ln -s /Users/mash/Desktop/scrum-board/frontend/node_modules $C/base/frontend/node_modules; echo copy=$?
rm -f $C/base.json
(cd $C/base/frontend && node scripts/run-ng-test.mjs --watch=false --reporters=json --output-file=$C/base.json > $C/base.log 2>&1; echo test=$?)
python3 -I $C/names.py $C/base.json > $C/base.names
echo total=$(wc -l < $C/base.names) notpassed=$(grep -vc '| passed$' $C/base.names)
$C/mutants.sh $C/base before
```

`mutants.sh`

<!-- file:mutants.sh -->
```sh
#!/bin/sh
# usage: mutants.sh <repo root> <label>. Puts M1 and M2 into a copy, one at a time, and lists the failing tests.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389
SRC=$1; L=$2
for m in M1 M2; do
  D=$C/mut-$L-$m; rm -rf $D; mkdir -p $D
  (cd $SRC/frontend && rsync -a --exclude node_modules --exclude .angular --exclude dist ./ $D/)
  ln -s /Users/mash/Desktop/scrum-board/frontend/node_modules $D/node_modules
  python3 -I - $D/src/app/modal.ts $m <<'PY' || exit 1
import sys
p, m = sys.argv[1:]
a, b = {'M1': ('afterNextRender(() => this.dialog.showModal());', 'afterNextRender(() => {});'),
        'M2': ('    this.dialog.close();\n', '')}[m]
s = open(p).read()
assert s.count(a) == 1
open(p, 'w').write(s.replace(a, b))
PY
  diff $SRC/frontend/src/app/modal.ts $D/src/app/modal.ts
  rm -f $C/$L-$m.json
  (cd $D && node scripts/run-ng-test.mjs --watch=false --isolate --reporters=json --output-file=$C/$L-$m.json > $C/$L-$m.log 2>&1; echo "exit $?" >> $C/$L-$m.log)
  python3 -I $C/names.py $C/$L-$m.json > $C/$L-$m.names
  grep -v '| passed$' $C/$L-$m.names > $C/$L-$m.failed
  echo "$L $m total=$(wc -l < $C/$L-$m.names) failed=$(wc -l < $C/$L-$m.failed) timeouts=$(grep -c 'Test timed out' $C/$L-$m.json)"
  rm -rf $D
done
```

`final.sh`

<!-- file:final.sh -->
```sh
#!/bin/sh
# usage: final.sh, run from the repository root. Compares the test list and M1/M2 with the base copy.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389; R=$PWD
rm -f $C/after.json $C/after-iso.json
(cd frontend && node scripts/run-ng-test.mjs --watch=false --reporters=json --output-file=$C/after.json > $C/after.log 2>&1; echo test=$?)
(cd frontend && node scripts/run-ng-test.mjs --watch=false --isolate --reporters=json --output-file=$C/after-iso.json > $C/after-iso.log 2>&1; echo isolate=$?)
python3 -I $C/names.py $C/after.json > $C/after.names
python3 -I $C/names.py $C/after-iso.json | cmp - $C/after.names; echo iso-same=$?
echo total=$(wc -l < $C/after.names) removed=$(diff $C/base.names $C/after.names | grep -c '^<') added=$(diff $C/base.names $C/after.names | grep -c '^>')
diff $C/base.names $C/after.names
$C/mutants.sh $R after
for m in M1 M2; do cmp $C/before-$m.failed $C/after-$m.failed; echo $m same=$?; done
```

`leak-check.setup.ts`

<!-- file:leak-check.setup.ts -->
```ts
// Temporary check, only for a copy: after every teardown of a test, no dialog stub may be left.
import { beforeEach } from 'vitest';

beforeEach((context) => {
  // onTestFinished runs after all afterEach hooks, including the TestBed cleanup.
  context.onTestFinished(() => {
    const proto = HTMLDialogElement.prototype as { showModal?: unknown; close?: unknown };
    const left = (['showModal', 'close'] as const).filter((key) => typeof proto[key] === 'function');
    delete proto.showModal;
    delete proto.close;
    if (left.length > 0) throw new Error(`dialog stub left behind: ${left.join(', ')}`);
  });
});
```

`leak.sh`

<!-- file:leak.sh -->
```sh
#!/bin/sh
# usage: leak.sh <repo root> <label> [extra ng test args]. Runs the tests of a copy with the leak check.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389
SRC=$1; L=$2; shift 2
D=$C/leak-$L; rm -rf $D; mkdir -p $D
(cd $SRC/frontend && rsync -a --exclude node_modules --exclude .angular --exclude dist ./ $D/)
ln -s /Users/mash/Desktop/scrum-board/frontend/node_modules $D/node_modules
cp $C/leak-check.setup.ts $D/src/
(cd $D && node scripts/run-ng-test.mjs --watch=false --setup-files src/leak-check.setup.ts "$@" > $C/leak-$L.log 2>&1; echo "exit $?" >> $C/leak-$L.log)
sed 's/\x1b\[[0-9;]*m//g' $C/leak-$L.log | grep -E "^ +Tests |^exit "
echo left=$(sed 's/\x1b\[[0-9;]*m//g' $C/leak-$L.log | grep -c 'dialog stub left behind')
rm -rf $D
```

`leak-lines.py`

<!-- file:leak-lines.py -->
```python
# usage: leak-lines.py <repo root>. Removes each line that calls a restore function, one at a time,
# in a copy, runs that spec with the leak check and expects a failure that names the leftover.
import os, re, subprocess, shutil, sys, glob
C = '/private/tmp/claude-501/s/584194714422/scratchpad/c389'
src, d = sys.argv[1] + '/frontend', C + '/leak-lines'
shutil.rmtree(d, ignore_errors=True)
subprocess.run(['rsync', '-a', '--exclude', 'node_modules', '--exclude', '.angular', '--exclude', 'dist', src + '/', d + '/'], check=True)
os.symlink('/Users/mash/Desktop/scrum-board/frontend/node_modules', d + '/node_modules')
shutil.copy(C + '/leak-check.setup.ts', d + '/src/')
call = re.compile(r'^\s*(restoreDialog(\?\.)?|restore)\(\);\s*$')
total = missed = 0
for path in sorted(glob.glob(d + '/src/app/*.spec.ts')):
    text = open(path).read()
    if "from './test/dialog-stub'" not in text:
        continue
    lines = text.splitlines(True)
    name = os.path.relpath(path, d)
    for i, line in enumerate(lines):
        if not call.match(line):
            continue
        open(path, 'w').write(''.join(lines[:i] + lines[i + 1:]))
        r = subprocess.run(['node', 'scripts/run-ng-test.mjs', '--watch=false', '--include=' + name,
                            '--setup-files', 'src/leak-check.setup.ts'], cwd=d, capture_output=True, text=True)
        open(path, 'w').write(text)
        out = re.sub(r'\x1b\[[0-9;]*m', '', r.stdout + r.stderr)
        found = r.returncode != 0 and 'dialog stub left behind' in out
        tests = re.search(r'^ +Tests .*$', out, re.M)
        total += 1
        missed += not found
        print(f"{'detected' if found else 'MISSED'} {name}:{i + 1} {tests.group(0).strip() if tests else '(no summary)'}", flush=True)
print(f'removed={total} missed={missed}')
shutil.rmtree(d)
```

`helper-mutants.sh`

<!-- file:helper-mutants.sh -->
```sh
#!/bin/sh
# usage: helper-mutants.sh <repo root>. Breaks the helpers themselves (not the callers), one at a time.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389
SRC=$1
for m in helper-title helper-columnId helper-showModal helper-restore; do
  D=$C/$m; rm -rf $D; mkdir -p $D
  (cd $SRC/frontend && rsync -a --exclude node_modules --exclude .angular --exclude dist ./ $D/)
  ln -s /Users/mash/Desktop/scrum-board/frontend/node_modules $D/node_modules
  python3 -I - $D/src/app/test $m <<'PY' || exit 1
import sys
d, m = sys.argv[1:]
f, a, b = {
    'helper-title': ('item-fixture.ts', '    ...fields,\n', "    ...fields,\n    title: 'fixed',\n"),
    'helper-columnId': ('item-fixture.ts', '    ...fields,\n', '    ...fields,\n    columnId: 1,\n'),
    'helper-showModal': ('dialog-stub.ts', '    this.open = true;\n', ''),
    'helper-restore': ('dialog-stub.ts', '    proto.showModal = showModal;\n    proto.close = close;\n', ''),
}[m]
p = d + '/' + f
s = open(p).read()
assert s.count(a) == 1
open(p, 'w').write(s.replace(a, b))
PY
  (cd $D && node scripts/run-ng-test.mjs --watch=false > $C/$m.log 2>&1; echo "exit $?" >> $C/$m.log)
  echo "$m $(sed 's/\x1b\[[0-9;]*m//g' $C/$m.log | grep -E '^ +Tests ' | tr -s ' ') $(tail -1 $C/$m.log)"
  rm -rf $D
done
```

`units.json`

<!-- file:units.json -->
```json
{
 "functions": {"board-free-layout":"card","board-layout-measure":"card","board-layout-switch":"card","board-layout-y":"card","item-order":"card","board-cdk-wiring":"card","board-column-role":"card","board-card-structure":"card","board-card-drag-live-refresh":"card","board-card-reorder-state":"card","backlog-cached-return":"card","board-cached-return":"card","backlog-project-switch":"card","board-project-switch":"card","drag-change-detection":"card","auth-session":"item","project-items":"stub","project-board-cache":"item","project-switcher":"cacheItem","archive":"archivedItem","sprint-detail":"item","sprint-detail-helpers":"item","item-detail-project":"card","labels-session":"itemWithLabels"},
 "constants": {"close-reason":"base","item-acl":"base","item-autosave":"initial","item-solution":"card","item-detail":"card"},
 "data": {"backlog":["makeCards"],"backlog-order":["items"],"board":["singleCardBoard","sampleBoard","twoCardBoard","crossed"],"board-height-measure":["mount"],"board-mobile-column":["sample"],"board-touch-drag":["renderCard"]}
}
```

`compare.cjs`

<!-- file:compare.cjs -->
```js
// usage: node compare.cjs <root of the changed repo>. Evaluates every Item unit before (git HEAD of the
// real repository) and after, and compares the values with util.isDeepStrictEqual.
const root = '/Users/mash/Desktop/scrum-board/frontend';
const ts = require(root + '/node_modules/typescript');
const esbuild = require(root + '/node_modules/esbuild');
const { execFileSync } = require('child_process');
const fs = require('fs');
const path = require('path');
const { isDeepStrictEqual, inspect } = require('util');
const units = require('./units.json');
const after = path.resolve(process.argv[2], 'frontend');

function load(entry) {
  const out = esbuild.buildSync({ entryPoints: [entry], bundle: true, format: 'cjs', write: false, platform: 'node' });
  const module = { exports: {} };
  new Function('module', 'exports', 'require', out.outputFiles[0].text)(module, module.exports, require);
  return module.exports;
}
const { normalizeItem } = load(after + '/src/app/board-data.ts');
const { itemFixture } = load(after + '/src/app/test/item-fixture.ts');
const js = (code) => ts.transpileModule(code, { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText;
const evaluate = (expr, env) => new Function(...Object.keys(env), js(`const __v = (${expr});`) + 'return __v;')(...Object.values(env));

const read = {
  before: (f) => execFileSync('git', ['-C', '/Users/mash/Desktop/scrum-board', 'show', `59a193ad:frontend/src/app/${f}.spec.ts`], { encoding: 'utf8' }),
  after: (f) => fs.readFileSync(`${after}/src/app/${f}.spec.ts`, 'utf8'),
};
function declarations(side, file, names) {
  const sf = ts.createSourceFile(file + '.ts', read[side](file), ts.ScriptTarget.Latest, true);
  const found = {};
  (function walk(n) {
    if ((ts.isFunctionDeclaration(n) || ts.isVariableDeclaration(n)) && n.name && names.includes(n.name.getText())) found[n.name.getText()] = n;
    else ts.forEachChild(n, walk);
  })(sf);
  return names.map((name) => { if (!found[name]) throw new Error(`${side} ${file}: ${name} not found`); return found[name]; });
}
// Item literals (before) or itemFixture calls (after) written inside a data builder, in source order.
function items(side, decl) {
  const out = [];
  (function walk(n) {
    if (side === 'before' && ts.isObjectLiteralExpression(n)) {
      const keys = n.properties.map((p) => p.name?.getText());
      const spreads = n.properties.filter(ts.isSpreadAssignment).map((p) => p.expression.getText());
      if ((keys.includes('backlogPosition') && keys.includes('id')) || spreads.includes('base')) return void out.push(n.getText());
    }
    if (side === 'after' && ts.isCallExpression(n) && n.expression.getText() === 'itemFixture') return void out.push(n.getText());
    ts.forEachChild(n, walk);
  })(decl);
  return out;
}

let compared = 0;
const failures = [];
const counts = { functions: 0, constants: 0, literals: 0 };
function same(label, a, b) {
  compared++;
  if (!isDeepStrictEqual(a, b)) failures.push(`${label}\n  before ${inspect(a, { breakLength: Infinity })}\n  after  ${inspect(b, { breakLength: Infinity })}`);
}

// Argument sets. The numbers of one set are all different, so that a swapped parameter shows.
const labels = [{ id: 31, name: 'Bug', color: '#ef4444' }];
const first = { id: 9, columnId: 2, position: 5, offsetY: 40, projectId: 4, title: 'T', labels };
const second = { id: 11, columnId: 3, position: 7, projectId: 6, title: 'U', labels: [] };
const partials = [
  { id: 9, title: 'T', number: 12 },
  { id: 9, title: 'T', number: 12, archivedAt: null, doneAt: null },
  { id: 9, title: 'T', number: 12, projectId: 4, columnId: 2, position: 5, backlogPosition: 6, offsetY: 40, canEdit: false, labels },
];
const archiveOnly = [{ id: 9, title: 'T' }]; // number defaults to id
for (const [file, name] of Object.entries(units.functions)) {
  const [a] = declarations('before', file, [name]);
  const [b] = declarations('after', file, [name]);
  const params = a.parameters.map((p) => p.name.getText());
  const sets = params[0] === 'partial'
    ? [...partials, ...(file === 'archive' ? archiveOnly : [])].map((p) => [p])
    : [first, second].map((values, i) => params.filter((p, j) => !(i === 1 && (a.parameters[j].initializer))).map((p) => {
        if (!(p in values)) throw new Error(`${file}: no value for parameter ${p}`);
        return values[p];
      }));
  const make = (decl, args) => evaluate(`(${decl.getText()})`, { normalizeItem, itemFixture })(...structuredClone(args));
  for (const args of sets) {
    same(`${file} ${name}(${JSON.stringify(args)})`, make(a, args), make(b, args));
    const x = make(b, args), y = make(b, args);
    for (const key of ['prUrls', 'relatedItems'])
      if (!(typeof args[0] === "object" && key in args[0]) && x[key] === y[key]) failures.push(`${file} ${name}: ${key} is shared between calls`);
  }
  counts.functions++;
}
for (const [file, name] of Object.entries(units.constants)) {
  const value = (side) => evaluate(declarations(side, file, [name])[0].initializer.getText(), { itemFixture });
  same(`${file} ${name}`, value('before'), value('after'));
  counts.constants++;
}
for (const [file, names] of Object.entries(units.data)) {
  const olds = declarations('before', file, names), news = declarations('after', file, names);
  names.forEach((name, i) => {
    const a = items('before', olds[i]), b = items('after', news[i]);
    if (!a.length || a.length !== b.length) throw new Error(`${file} ${name}: ${a.length} literals before, ${b.length} calls after`);
    const env = { assignee: 'Ann', columns: [{ id: 8 }], itemFixture };
    if (name === 'crossed') {
      // The shared defaults live in a `const base` statement before the change
      let text;
      (function walk(n) { if (ts.isVariableDeclaration(n) && n.name.getText() === 'base') text = n.initializer.getText(); ts.forEachChild(n, walk); })(olds[i]);
      env.base = evaluate(text, {});
    }
    a.forEach((expr, k) => same(`${file} ${name}[${k}]`, evaluate(expr, env), evaluate(b[k], env)));
    counts.literals += a.length;
  });
}
console.log(`units: functions=${counts.functions} constants=${counts.constants} literals=${counts.literals} compared=${compared} different=${failures.length}`);
for (const f of failures) console.log(f);
process.exit(failures.length || counts.functions !== 24 || counts.constants !== 5 || counts.literals !== 19 ? 1 : 0);
```

`compare-negative.sh`

<!-- file:compare-negative.sh -->
```sh
#!/bin/sh
# usage: compare-negative.sh, run from the repository root. compare.cjs must see each of these changes.
C=/private/tmp/claude-501/s/584194714422/scratchpad/c389
for m in projectId swapped wrapper; do
  rm -rf $C/cmp; mkdir -p $C/cmp/frontend; rsync -a frontend/src $C/cmp/frontend/
  python3 -I - $C/cmp/frontend/src/app $m <<'PY' || exit 1
import re, sys
d, m = sys.argv[1:]
f, a, b = {
    'projectId': ('item-order.spec.ts', r'\n    projectId: 0,', ''),
    'swapped': ('board-free-layout.spec.ts', r'backlogPosition: position', 'backlogPosition: columnId'),
    'wrapper': ('board-card-reorder-state.spec.ts', r'normalizeItem\((itemFixture\(\{[^}]*\}\))\)', r'\1'),
}[m]
p = d + '/' + f
s, n = re.subn(a, b, open(p).read())
assert n == 1
open(p, 'w').write(s)
PY
  node $C/compare.cjs $C/cmp > $C/compare-$m.log 2>&1; echo $m exit=$? $(head -1 $C/compare-$m.log)
done
rm -rf $C/cmp
```

---

### Task 1: 補助とそのスペックを足す

**Files:**
- Create: `frontend/src/app/test/dialog-stub.ts`、`frontend/src/app/test/item-fixture.ts`、`frontend/src/app/test/dialog-stub.spec.ts`、`frontend/src/app/test/item-fixture.spec.ts`
- Modify: `frontend/tsconfig.app.json`、`frontend/tsconfig.spec.json`

**Interfaces:**
- Produces: `stubDialog(): () => void`、`itemFixture(fields: Partial<Item> & Pick<Item, 'id' | 'title' | 'columnId' | 'position'>): Item`

- [ ] **Step 1: 道具を書き出す**

「道具」の節のコマンドを実行する。期待: `tools=15`。

- [ ] **Step 2: 基準を控える**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/base.sh
```

期待: `copy=0`、`test=0`、`total=2749 notpassed=0`、`before M1 total= 2749 failed= 9 timeouts=0`、`before M2 total= 2749 failed= 0 timeouts=0`（空白の数は問わない）。

- [ ] **Step 3: 補助のスペックを先に足し、失敗することを確かめる**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/apply.sh task1-spec
```

期待: `apply=0`。
<!-- patch:task1-spec -->
```diff
diff --git a/frontend/src/app/test/dialog-stub.spec.ts b/frontend/src/app/test/dialog-stub.spec.ts
new file mode 100644
index 00000000..8cbfd256
--- /dev/null
+++ b/frontend/src/app/test/dialog-stub.spec.ts
@@ -0,0 +1,41 @@
+import { describe, expect, it, vi } from 'vitest';
+import { stubDialog } from './dialog-stub';
+
+describe('stubDialog', () => {
+  const proto = HTMLDialogElement.prototype as { showModal?: () => void; close?: () => void };
+
+  it('opens and closes a dialog without firing the close event', () => {
+    const restore = stubDialog();
+    try {
+      const dialog = document.createElement('dialog');
+      const closed = vi.fn();
+      dialog.addEventListener('close', closed);
+      dialog.showModal();
+      expect(dialog.open).toBe(true);
+      expect(dialog.hasAttribute('open')).toBe(true);
+      dialog.close();
+      expect(dialog.open).toBe(false);
+      expect(dialog.hasAttribute('open')).toBe(false);
+      expect(closed).not.toHaveBeenCalled();
+    } finally {
+      restore();
+    }
+  });
+
+  it('puts the previous functions back', () => {
+    const { showModal, close } = proto;
+    const before = { showModal: () => {}, close: () => {} };
+    Object.assign(proto, before);
+    try {
+      const restore = stubDialog();
+      expect(proto.showModal).not.toBe(before.showModal);
+      expect(proto.close).not.toBe(before.close);
+      restore();
+      expect(proto.showModal).toBe(before.showModal);
+      expect(proto.close).toBe(before.close);
+    } finally {
+      proto.showModal = showModal;
+      proto.close = close;
+    }
+  });
+});
diff --git a/frontend/src/app/test/item-fixture.spec.ts b/frontend/src/app/test/item-fixture.spec.ts
new file mode 100644
index 00000000..0ceae513
--- /dev/null
+++ b/frontend/src/app/test/item-fixture.spec.ts
@@ -0,0 +1,44 @@
+import { describe, expect, it } from 'vitest';
+import { itemFixture } from './item-fixture';
+
+const required = { id: 7, title: 'T', columnId: 2, position: 5 };
+
+describe('itemFixture', () => {
+  it('fills the other required fields of Item', () => {
+    expect(itemFixture(required)).toStrictEqual({
+      id: 7,
+      number: 7,
+      projectId: 1,
+      columnId: 2,
+      title: 'T',
+      description: '',
+      solution: '',
+      position: 5,
+      backlogPosition: 0,
+      offsetY: 0,
+      prUrls: [],
+      relatedItems: [],
+      assignee: '',
+      closeReason: '',
+      favorite: false,
+      dueAt: null,
+      createdAt: '',
+      updatedAt: '',
+    });
+  });
+
+  it('lets the given fields win and keeps the optional ones', () => {
+    const item = itemFixture({ ...required, number: 9, projectId: 4, canEdit: false, labels: [] });
+    expect(item.number).toBe(9);
+    expect(item.projectId).toBe(4);
+    expect(item.canEdit).toBe(false);
+    expect(item.labels).toEqual([]);
+  });
+
+  it('makes new arrays on every call', () => {
+    const first = itemFixture(required);
+    const second = itemFixture(required);
+    expect(first.prUrls).not.toBe(second.prUrls);
+    expect(first.relatedItems).not.toBe(second.relatedItems);
+  });
+});
```

```bash
(cd frontend && npm test -- --watch=false > /private/tmp/claude-501/s/584194714422/scratchpad/c389/red.log 2>&1; echo test=$?); grep -oE 'Could not resolve "\./(dialog-stub|item-fixture)"' /private/tmp/claude-501/s/584194714422/scratchpad/c389/red.log | sort -u
```

期待: `test=1` と、`Could not resolve "./dialog-stub"`・`Could not resolve "./item-fixture"` の 2 行。

- [ ] **Step 4: 補助と tsconfig を足す**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/apply.sh task1
```

期待: `apply=0`。
<!-- patch:task1 -->
```diff
diff --git a/frontend/src/app/test/dialog-stub.ts b/frontend/src/app/test/dialog-stub.ts
new file mode 100644
index 00000000..8f2b626b
--- /dev/null
+++ b/frontend/src/app/test/dialog-stub.ts
@@ -0,0 +1,15 @@
+/** jsdom has no showModal/close. Returns the function that puts the previous ones back. */
+export function stubDialog(): () => void {
+  const proto = HTMLDialogElement.prototype as { showModal?: () => void; close?: () => void };
+  const { showModal, close } = proto;
+  proto.showModal = function (this: HTMLDialogElement) {
+    this.open = true;
+  };
+  proto.close = function (this: HTMLDialogElement) {
+    this.open = false;
+  };
+  return () => {
+    proto.showModal = showModal;
+    proto.close = close;
+  };
+}
diff --git a/frontend/src/app/test/item-fixture.ts b/frontend/src/app/test/item-fixture.ts
new file mode 100644
index 00000000..27c00e3f
--- /dev/null
+++ b/frontend/src/app/test/item-fixture.ts
@@ -0,0 +1,24 @@
+import { Item } from '../models';
+
+/** A complete Item: number defaults to id, projectId to 1, the rest to empty values. Pass what the test checks. */
+export function itemFixture(
+  fields: Partial<Item> & Pick<Item, 'id' | 'title' | 'columnId' | 'position'>,
+): Item {
+  return {
+    number: fields.id,
+    projectId: 1,
+    description: '',
+    solution: '',
+    backlogPosition: 0,
+    offsetY: 0,
+    prUrls: [],
+    relatedItems: [],
+    assignee: '',
+    closeReason: '',
+    favorite: false,
+    dueAt: null,
+    createdAt: '',
+    updatedAt: '',
+    ...fields,
+  };
+}
diff --git a/frontend/tsconfig.app.json b/frontend/tsconfig.app.json
index 8356da16..ded7d2b3 100644
--- a/frontend/tsconfig.app.json
+++ b/frontend/tsconfig.app.json
@@ -7,7 +7,7 @@
     "types": []
   },
   "include": ["src/**/*.ts"],
-  "exclude": ["src/**/*.spec.ts"],
+  "exclude": ["src/**/*.spec.ts", "src/app/test/**/*.ts"],
   "angularCompilerOptions": {
     "extendedDiagnostics": {
       "checks": {
diff --git a/frontend/tsconfig.spec.json b/frontend/tsconfig.spec.json
index d3837063..3620d5e8 100644
--- a/frontend/tsconfig.spec.json
+++ b/frontend/tsconfig.spec.json
@@ -10,6 +10,7 @@
   },
   "include": [
     "src/**/*.d.ts",
-    "src/**/*.spec.ts"
+    "src/**/*.spec.ts",
+    "src/app/test/**/*.ts"
   ]
 }
```

- [ ] **Step 5: 検証する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/verify.sh 1
```

期待: `test=0`、`build=0`、`app TS6133=5 other=0`、`spec TS6133=13 other=0`、`Test Files  200 passed (200)`、`Tests  2754 passed (2754)`、`cleanup=0`。

- [ ] **Step 6: 型の検査の対象を確かめる**

```bash
(cd frontend && for p in app spec; do echo $p=$(npx tsc -p tsconfig.$p.json --listFilesOnly | grep -c src/app/test/); done)
```

期待: `app=0`、`spec=4`。

- [ ] **Step 7: 補助のスペックが落ちることを確かめる**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/helper-mutants.sh "$PWD"
```

期待: 4 行とも `Tests 1 failed | 2753 passed (2754) exit 1`。

- [ ] **Step 8: 保存する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/save.sh 1
```

期待: `save=0`、`frontend=19478d7b507df0e4c72246f2096ae85129839f70 readme=95bdfd28b7e513f724e1635bb8d2dbfdbf311612`。

---

### Task 2: 差し替えの戻し忘れを直す

**Files:**
- Modify: `frontend/src/app/backlog.spec.ts`（`wires the template select on the create dialog` と、`Backlog create-item pending attachments (#251)` の `mount`）

補助は使わない（置き換えは Task 3）。2 か所は必ず一緒に変える（設計書の前提 4〜6）。

- [ ] **Step 1: 直す前に、検査が戻し忘れを見つけることを確かめる**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/leak.sh "$PWD" before-fix
sed $'s/\x1b\\[[0-9;]*m//g' /private/tmp/claude-501/s/584194714422/scratchpad/c389/leak-before-fix.log | grep ' FAIL '
```

期待: `Tests  2 failed | 2752 passed (2754)`、`exit 1`、`left=2`。失敗は `wires the template select on the create dialog` と `paste/select/remove/open-clear and uploads after create`。

- [ ] **Step 2: 直す**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/apply.sh task2
```

期待: `apply=0`。
<!-- patch:task2 -->
```diff
diff --git a/frontend/src/app/backlog.spec.ts b/frontend/src/app/backlog.spec.ts
index 86df3c32..ade77a0a 100644
--- a/frontend/src/app/backlog.spec.ts
+++ b/frontend/src/app/backlog.spec.ts
@@ -1585,31 +1585,39 @@ describe('Backlog item templates', () => {
       showModal?: () => void;
       close?: () => void;
     };
+    const origShow = proto.showModal;
+    const origClose = proto.close;
     proto.showModal = function () {
       this.open = true;
     };
     proto.close = function () {
       this.open = false;
     };
-    f.componentInstance.openItem();
-    f.detectChanges();
-    await f.whenStable();
-    f.detectChanges();
-    expect(f.nativeElement.querySelector('#backlog-item-template')).toBeTruthy();
-    expect(f.nativeElement.textContent).not.toContain('テンプレート管理');
-    f.componentInstance.itemTemplates.onSelect('5');
-    const applied = f.componentInstance.itemTemplates.appliedFields();
-    expect(applied.title).not.toContain('{{url}}');
-    expect(applied.description).not.toContain('{{url}}');
-    f.componentInstance.onItemTemplateApplied(applied);
-    expect(f.componentInstance.itemForm.getRawValue()).toEqual({
-      title: '[調査] ',
-      description: '## 目的\n',
-    });
-    expect(f.componentInstance.itemTemplates.templates()[0]?.titleTemplate).toContain('{{url}}');
-    const before = f.componentInstance.itemTemplates.list().slice();
-    f.componentInstance.itemTemplates.reorder(1, before.slice().reverse(), f.componentInstance.saving);
-    expect(f.componentInstance.itemTemplates.list()[0]?.id).toBe(6);
+    try {
+      f.componentInstance.openItem();
+      f.detectChanges();
+      await f.whenStable();
+      f.detectChanges();
+      expect(f.nativeElement.querySelector('#backlog-item-template')).toBeTruthy();
+      expect(f.nativeElement.textContent).not.toContain('テンプレート管理');
+      f.componentInstance.itemTemplates.onSelect('5');
+      const applied = f.componentInstance.itemTemplates.appliedFields();
+      expect(applied.title).not.toContain('{{url}}');
+      expect(applied.description).not.toContain('{{url}}');
+      f.componentInstance.onItemTemplateApplied(applied);
+      expect(f.componentInstance.itemForm.getRawValue()).toEqual({
+        title: '[調査] ',
+        description: '## 目的\n',
+      });
+      expect(f.componentInstance.itemTemplates.templates()[0]?.titleTemplate).toContain('{{url}}');
+      const before = f.componentInstance.itemTemplates.list().slice();
+      f.componentInstance.itemTemplates.reorder(1, before.slice().reverse(), f.componentInstance.saving);
+      expect(f.componentInstance.itemTemplates.list()[0]?.id).toBe(6);
+    } finally {
+      f.destroy();
+      proto.showModal = origShow;
+      proto.close = origClose;
+    }
   });
 });
 
@@ -1836,9 +1844,9 @@ describe('Backlog create-item pending attachments (#251)', () => {
       this.open = false;
     };
     return { f, createItem, uploadAttachment, restore: () => {
+      f.destroy();
       proto.showModal = origShow;
       proto.close = origClose;
-      f.destroy();
     } };
   }
 
```

- [ ] **Step 3: 残らないことを確かめる**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/leak.sh "$PWD" task2
```

期待: `Tests  2754 passed (2754)`、`exit 0`、`left=0`。

- [ ] **Step 4: 検証する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/verify.sh 2
```

期待: `test=0`、`build=0`、`app TS6133=5 other=0`、`spec TS6133=13 other=0`、`Test Files  200 passed (200)`、`Tests  2754 passed (2754)`、`cleanup=0`。

- [ ] **Step 5: 保存する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/save.sh 2
```

期待: `save=0`、`frontend=a1050778dda06062412ddbfab06c5d0344549566 readme=95bdfd28b7e513f724e1635bb8d2dbfdbf311612`。

---

### Task 3: dialog の差し替えを `stubDialog` にする

**Files:**
- Modify: 設計書の「dialog の差し替え」の表の 14 ファイル（`description-rich-text.spec.ts` と `item-search.spec.ts` は変えない）

**Interfaces:**
- Consumes: `stubDialog(): () => void`

- [ ] **Step 1: 置き換える**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/apply.sh task3
```

期待: `apply=0`。
<!-- patch:task3 -->
```diff
diff --git a/frontend/src/app/add-item-screens.spec.ts b/frontend/src/app/add-item-screens.spec.ts
index 31c63feb..37a48c09 100644
--- a/frontend/src/app/add-item-screens.spec.ts
+++ b/frontend/src/app/add-item-screens.spec.ts
@@ -8,6 +8,7 @@ import { Backlog } from './backlog';
 import { Board } from './board';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { stubDialog } from './test/dialog-stub';
 
 /** #386: what both add-item dialogs do, fixed before the two screens share one implementation. */
 const columns = [{ id: 1, name: 'Todo', position: 0 }];
@@ -74,21 +75,7 @@ describe.each(screens)(
     let restoreDialog: () => void;
 
     beforeEach(() => {
-      const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-        showModal?: () => void;
-        close?: () => void;
-      };
-      const { showModal, close } = proto;
-      proto.showModal = function () {
-        this.open = true;
-      };
-      proto.close = function () {
-        this.open = false;
-      };
-      restoreDialog = () => {
-        proto.showModal = showModal;
-        proto.close = close;
-      };
+      restoreDialog = stubDialog();
       api = makeApi();
     });
 
diff --git a/frontend/src/app/add-item-validation-timing.spec.ts b/frontend/src/app/add-item-validation-timing.spec.ts
index 40c9459f..7ff7426e 100644
--- a/frontend/src/app/add-item-validation-timing.spec.ts
+++ b/frontend/src/app/add-item-validation-timing.spec.ts
@@ -6,6 +6,7 @@ import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { Backlog } from './backlog';
 import { Board } from './board';
+import { stubDialog } from './test/dialog-stub';
 
 /** #255: the add-item title error appears only after the submit button is pressed, never on blur. */
 const TITLE_ERROR = 'タイトルを1〜200文字で入力してください。';
@@ -38,21 +39,7 @@ describe.each(screens)('$name add-item validation timing (#255)', ({ component,
   let restoreDialog: () => void;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const { showModal, close } = proto;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = showModal;
-      proto.close = close;
-    };
+    restoreDialog = stubDialog();
   });
 
   afterEach(() => {
diff --git a/frontend/src/app/backlog.spec.ts b/frontend/src/app/backlog.spec.ts
index ade77a0a..36532504 100644
--- a/frontend/src/app/backlog.spec.ts
+++ b/frontend/src/app/backlog.spec.ts
@@ -23,6 +23,7 @@ import {
 import { COPY_LINK_SUCCESS } from './copy-link-feedback';
 import { itemDetailUrl } from './item-link';
 import { ProjectSession } from './project-session';
+import { stubDialog } from './test/dialog-stub';
 
 function makeCards(): Item[] {
   return [
@@ -457,18 +458,7 @@ describe('Backlog reordering', () => {
     const f = TestBed.createComponent(Backlog);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem();
       f.detectChanges();
@@ -483,8 +473,7 @@ describe('Backlog reordering', () => {
       expect(f.componentInstance.items().at(-1)?.id).toBe(10);
       expect(f.componentInstance.modal()).toBeNull();
     } finally {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 
@@ -976,18 +965,7 @@ describe('Backlog add dialog accidental close', () => {
     const f = TestBed.createComponent(Backlog);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem();
       f.detectChanges();
@@ -1015,8 +993,7 @@ describe('Backlog add dialog accidental close', () => {
       f.detectChanges();
       expect(f.componentInstance.modal()).toBeNull();
     } finally {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 });
@@ -1581,18 +1558,7 @@ describe('Backlog item templates', () => {
     const f = TestBed.createComponent(Backlog);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem();
       f.detectChanges();
@@ -1615,8 +1581,7 @@ describe('Backlog item templates', () => {
       expect(f.componentInstance.itemTemplates.list()[0]?.id).toBe(6);
     } finally {
       f.destroy();
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 });
@@ -1727,11 +1692,7 @@ describe('Backlog labels integration', () => {
     expect(filterSession.filter('backlog').labelIds).toEqual([20]);
 
     // Open modal sends labelIds & resets selection cleanly.
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & { showModal?: () => void; close?: () => void };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () { this.open = true; };
-    proto.close = function () { this.open = false; };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem();
       f.componentInstance.newItemLabelIds.set([20]);
@@ -1746,8 +1707,7 @@ describe('Backlog labels integration', () => {
       f.componentInstance.openItem();
       expect(f.componentInstance.newItemLabelIds()).toEqual([]);
     } finally {
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
       f.destroy();
     }
   });
@@ -1831,22 +1791,10 @@ describe('Backlog create-item pending attachments (#251)', () => {
     const f = TestBed.createComponent(Backlog);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     return { f, createItem, uploadAttachment, restore: () => {
       f.destroy();
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
     } };
   }
 
diff --git a/frontend/src/app/board-split-wiring.spec.ts b/frontend/src/app/board-split-wiring.spec.ts
index 848e98f6..d23f22d3 100644
--- a/frontend/src/app/board-split-wiring.spec.ts
+++ b/frontend/src/app/board-split-wiring.spec.ts
@@ -8,6 +8,7 @@ import { Backlog } from './backlog';
 import { Board } from './board';
 import { COPY_COMMAND_SUCCESS } from './command-template';
 import { ProjectSession } from './project-session';
+import { stubDialog } from './test/dialog-stub';
 
 /** #326: the DOM wiring of the board's add forms and command menu; #386: the add-item form on the backlog too. */
 const columns = [{ id: 1, name: 'Todo', position: 0 }];
@@ -48,21 +49,7 @@ function setUpScreen() {
   let restoreDialog: () => void;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const { showModal, close } = proto;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = showModal;
-      proto.close = close;
-    };
+    restoreDialog = stubDialog();
     api = makeApi();
   });
 
diff --git a/frontend/src/app/board.spec.ts b/frontend/src/app/board.spec.ts
index 3b527151..ef5c188d 100644
--- a/frontend/src/app/board.spec.ts
+++ b/frontend/src/app/board.spec.ts
@@ -26,6 +26,7 @@ import { BoardData, Column } from './models';
 import { pageScrollElement } from './page-scroll';
 import { TODO_COLUMN_MISSING } from './todo-column';
 import { ITEM_TEMPLATE_LIST_LOAD_FAILURE } from './item-template';
+import { stubDialog } from './test/dialog-stub';
 
 describe('Board create requests', () => {
   it('freezes card inputs while creating and retains them on failure', () => {
@@ -222,18 +223,7 @@ describe('Board create requests', () => {
     const f = TestBed.createComponent(Board);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem(2);
       f.detectChanges();
@@ -241,8 +231,7 @@ describe('Board create requests', () => {
       f.componentInstance.close();
       f.detectChanges();
     } finally {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
   it('freezes column input while creating and restores it after failure', () => {
@@ -1307,18 +1296,7 @@ describe('Board column reordering', () => {
 
     // A column save is in flight when a modal appears -> settling must not steal focus from the modal.
     // (The add-card button is disabled while saving, so the modal state is set directly to build this case.)
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       const handles = f.nativeElement.querySelectorAll(
         '.column-drag-handle',
@@ -1342,8 +1320,7 @@ describe('Board column reordering', () => {
     } finally {
       f.componentInstance.close();
       f.detectChanges();
-      proto.showModal = origShowModal;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 });
@@ -2413,27 +2390,6 @@ describe('Board live refresh', () => {
 describe('Board add dialog accidental close', () => {
   afterEach(() => TestBed.resetTestingModule());
 
-  function stubDialog() {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-      this.setAttribute('open', '');
-    };
-    proto.close = function () {
-      this.open = false;
-      this.removeAttribute('open');
-    };
-    return () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
-  }
-
   async function mountBoard() {
     TestBed.configureTestingModule({
       imports: [Board],
@@ -2466,18 +2422,7 @@ describe('Board add dialog accidental close', () => {
   }
 
   it('keeps the card add dialog open on backdrop click, omits cancel, and closes via ×', async () => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       const f = await mountBoard();
       f.componentInstance.openItem(1);
@@ -2506,24 +2451,12 @@ describe('Board add dialog accidental close', () => {
       f.detectChanges();
       expect(f.componentInstance.modal()).toBeNull();
     } finally {
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 
   it('keeps the column add dialog open on backdrop click and omits cancel', async () => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       const f = await mountBoard();
       f.componentInstance.openColumn();
@@ -2541,8 +2474,7 @@ describe('Board add dialog accidental close', () => {
       f.detectChanges();
       f.destroy();
     } finally {
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 });
@@ -2658,27 +2590,6 @@ describe('Board layout styles', () => {
     vi.restoreAllMocks();
   });
 
-  function stubDialog() {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-      this.setAttribute('open', '');
-    };
-    proto.close = function () {
-      this.open = false;
-      this.removeAttribute('open');
-    };
-    return () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
-  }
-
   it('keeps copy-card-link static inside card-quick-actions (board.css contract)', async () => {
     TestBed.configureTestingModule({
       imports: [Board],
@@ -2906,25 +2817,6 @@ describe('Board AI chat context', () => {
 });
 
 describe('Board item templates', () => {
-  function stubDialog() {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    return () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
-  }
-
   it('wires the template select and applies a chosen template', async () => {
     const { AuthSession } = await import('./auth-session');
     const { ProjectSession } = await import('./project-session');
@@ -2989,18 +2881,7 @@ describe('Board item templates', () => {
     const f = TestBed.createComponent(Board);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem(1);
       f.detectChanges();
@@ -3028,8 +2909,7 @@ describe('Board item templates', () => {
       f.detectChanges();
     } finally {
       f.destroy();
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 
@@ -3063,18 +2943,7 @@ describe('Board item templates', () => {
     const f = TestBed.createComponent(Board);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem(1);
       f.detectChanges();
@@ -3086,8 +2955,7 @@ describe('Board item templates', () => {
       f.detectChanges();
     } finally {
       f.destroy();
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 
@@ -3266,18 +3134,7 @@ describe('Board labels integration', () => {
     const f = TestBed.createComponent(Board);
     f.detectChanges();
     await f.whenStable();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShow = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       f.componentInstance.openItem(1);
       f.componentInstance.newItemLabelIds.set([10, 20]);
@@ -3329,8 +3186,7 @@ describe('Board labels integration', () => {
       expect(f.componentInstance.data().items).toHaveLength(1);
     } finally {
       f.destroy();
-      proto.showModal = origShow;
-      proto.close = origClose;
+      restoreDialog();
     }
   });
 });
diff --git a/frontend/src/app/item-detail.spec.ts b/frontend/src/app/item-detail.spec.ts
index 2d93fb8d..9e647eda 100644
--- a/frontend/src/app/item-detail.spec.ts
+++ b/frontend/src/app/item-detail.spec.ts
@@ -25,6 +25,7 @@ import {
   saveBoardScroll,
   saveReturnTo,
 } from './list-scroll-session';
+import { stubDialog } from './test/dialog-stub';
 
 const testUser = {
   id: 1,
@@ -91,22 +92,7 @@ describe('ItemDetail autosave', () => {
   beforeEach(() => {
     vi.useFakeTimers();
     sessionStorage.clear();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
     params = new BehaviorSubject(new Map([['number', '3']]));
     router = {
       navigate: vi.fn(),
@@ -1204,22 +1190,7 @@ describe('ItemDetail copy command menu and management', () => {
 
   beforeEach(() => {
     vi.useRealTimers();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
   });
 
   afterEach(() => {
@@ -2037,22 +2008,7 @@ describe('ItemDetail Close reason', () => {
   beforeEach(() => {
     vi.useFakeTimers();
     sessionStorage.clear();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
     params = new BehaviorSubject(new Map([['number', '3']]));
     api = {
       listUsers: vi.fn(() => of([])),
@@ -2249,22 +2205,7 @@ describe('ItemDetail description text links', () => {
   beforeEach(() => {
     vi.useFakeTimers();
     sessionStorage.clear();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
     params = new BehaviorSubject(new Map([['number', '3']]));
     api = {
       listUsers: vi.fn(() => of([])),
diff --git a/frontend/src/app/item-solution.spec.ts b/frontend/src/app/item-solution.spec.ts
index a3942b5c..57c29930 100644
--- a/frontend/src/app/item-solution.spec.ts
+++ b/frontend/src/app/item-solution.spec.ts
@@ -7,6 +7,7 @@ import { DESCRIPTION_MAX_LEN } from './description-blocks';
 import { ItemSolution } from './item-solution';
 import type { Item } from './models';
 import { ProjectSession } from './project-session';
+import { stubDialog } from './test/dialog-stub';
 
 const card: Item = {
   id: 18,
@@ -46,22 +47,7 @@ describe('ItemSolution', () => {
 
   beforeEach(async () => {
     vi.useFakeTimers();
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
     params = new BehaviorSubject(convertToParamMap({ number: '3' }));
     query = new BehaviorSubject(convertToParamMap({ project: '1' }));
     api = {
diff --git a/frontend/src/app/label-manager-dialog.spec.ts b/frontend/src/app/label-manager-dialog.spec.ts
index df1c241d..1840bb5a 100644
--- a/frontend/src/app/label-manager-dialog.spec.ts
+++ b/frontend/src/app/label-manager-dialog.spec.ts
@@ -4,6 +4,7 @@ import { HttpTestingController, provideHttpClientTesting } from '@angular/common
 import { afterEach, beforeEach, describe, expect, it } from 'vitest';
 import { LabelManagerDialog } from './label-manager-dialog';
 import { LabelsSession } from './labels-session';
+import { stubDialog } from './test/dialog-stub';
 
 describe('LabelManagerDialog', () => {
   let http: HttpTestingController;
@@ -11,22 +12,7 @@ describe('LabelManagerDialog', () => {
   let restoreDialog: () => void;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
     TestBed.configureTestingModule({
       providers: [provideHttpClient(), provideHttpClientTesting()],
     });
diff --git a/frontend/src/app/list-filter-bar.spec.ts b/frontend/src/app/list-filter-bar.spec.ts
index d77b9422..6c96fd29 100644
--- a/frontend/src/app/list-filter-bar.spec.ts
+++ b/frontend/src/app/list-filter-bar.spec.ts
@@ -5,6 +5,7 @@ import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
 import { LabelsSession } from './labels-session';
 import { ListFilterBar } from './list-filter-bar';
 import { ListFilterSession } from './list-filter-session';
+import { stubDialog } from './test/dialog-stub';
 
 describe('ListFilterBar', () => {
   let http: HttpTestingController;
@@ -13,22 +14,7 @@ describe('ListFilterBar', () => {
   let restoreDialog: () => void;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
     vi.useFakeTimers();
     TestBed.configureTestingModule({
       providers: [provideHttpClient(), provideHttpClientTesting()],
diff --git a/frontend/src/app/projects.spec.ts b/frontend/src/app/projects.spec.ts
index 74140266..cdbb8ae1 100644
--- a/frontend/src/app/projects.spec.ts
+++ b/frontend/src/app/projects.spec.ts
@@ -5,6 +5,7 @@ import { afterEach, describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { ProjectSession } from './project-session';
 import { ProjectsPage } from './projects';
+import { stubDialog } from './test/dialog-stub';
 
 const projects = [
   { id: 1, name: 'メイン', position: 0, repositoryUrl: null as string | null },
@@ -57,26 +58,14 @@ describe('ProjectsPage', () => {
   }
 
   function withDialogPolyfill(f: ReturnType<typeof setup>['f'], run: () => void) {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
+    const restoreDialog = stubDialog();
     try {
       run();
     } finally {
       f.componentInstance.saving.set(false);
       f.componentInstance.modalOpen.set(false);
       f.detectChanges();
-      proto.showModal = origShowModal;
-      proto.close = origClose;
+      restoreDialog();
     }
   }
 
diff --git a/frontend/src/app/recurring.spec.ts b/frontend/src/app/recurring.spec.ts
index 39e2f540..de1f14a9 100644
--- a/frontend/src/app/recurring.spec.ts
+++ b/frontend/src/app/recurring.spec.ts
@@ -7,6 +7,7 @@ import { resolvePageKind } from './header-menu';
 import { ProjectSession } from './project-session';
 import { RecurringPage } from './recurring';
 import { RecurringSession } from './recurring-session';
+import { stubDialog } from './test/dialog-stub';
 
 function rule(partial: Partial<RecurringRule> & Pick<RecurringRule, 'id' | 'name'>): RecurringRule {
   return {
@@ -83,22 +84,7 @@ describe('Recurring page', () => {
   let restoreDialog: () => void;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
   });
 
   afterEach(() => {
diff --git a/frontend/src/app/sprint-detail.spec.ts b/frontend/src/app/sprint-detail.spec.ts
index abc14339..387bc919 100644
--- a/frontend/src/app/sprint-detail.spec.ts
+++ b/frontend/src/app/sprint-detail.spec.ts
@@ -7,6 +7,7 @@ import { AuthSession } from './auth-session';
 import { ProjectSession } from './project-session';
 import { Item, Sprint, SPRINT_GOAL_MAX_SCALARS } from './models';
 import { SprintDetail } from './sprint-detail';
+import { stubDialog } from './test/dialog-stub';
 
 function sprint(partial: Partial<Sprint> & Pick<Sprint, 'id' | 'name' | 'status'>): Sprint {
   return {
@@ -52,22 +53,7 @@ describe('SprintDetail page', () => {
   let params: BehaviorSubject<Map<string, string>>;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
     confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true);
     params = new BehaviorSubject(new Map([['id', '8']]));
   });
diff --git a/frontend/src/app/sprints.spec.ts b/frontend/src/app/sprints.spec.ts
index 3290341f..ea591c8b 100644
--- a/frontend/src/app/sprints.spec.ts
+++ b/frontend/src/app/sprints.spec.ts
@@ -6,6 +6,7 @@ import { Api } from './api';
 import { ProjectSession } from './project-session';
 import { Sprint, SprintSummary } from './models';
 import { Sprints, sortSprintSummaries } from './sprints';
+import { stubDialog } from './test/dialog-stub';
 
 function summary(partial: Partial<SprintSummary> & Pick<SprintSummary, 'id' | 'name'>): SprintSummary {
   return {
@@ -46,22 +47,7 @@ describe('Sprints page', () => {
   let restoreDialog: () => void;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
   });
 
   afterEach(() => {
diff --git a/frontend/src/app/trash.spec.ts b/frontend/src/app/trash.spec.ts
index fce78924..2010ced4 100644
--- a/frontend/src/app/trash.spec.ts
+++ b/frontend/src/app/trash.spec.ts
@@ -5,6 +5,7 @@ import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
 import { Api, TrashItem } from './api';
 import { ProjectSession } from './project-session';
 import { Trash, trashRemainingDays } from './trash';
+import { stubDialog } from './test/dialog-stub';
 
 function trashItem(partial: Partial<TrashItem> & Pick<TrashItem, 'id' | 'title'>): TrashItem {
   return {
@@ -28,22 +29,7 @@ describe('Trash page', () => {
   let restoreDialog: () => void;
 
   beforeEach(() => {
-    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
-      showModal?: () => void;
-      close?: () => void;
-    };
-    const origShowModal = proto.showModal;
-    const origClose = proto.close;
-    proto.showModal = function () {
-      this.open = true;
-    };
-    proto.close = function () {
-      this.open = false;
-    };
-    restoreDialog = () => {
-      proto.showModal = origShowModal;
-      proto.close = origClose;
-    };
+    restoreDialog = stubDialog();
   });
 
   afterEach(() => {
```

- [ ] **Step 2: 検証する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/verify.sh 3
```

期待: `test=0`、`build=0`、`app TS6133=5 other=0`、`spec TS6133=11 other=0`、`Test Files  200 passed (200)`、`Tests  2754 passed (2754)`、`cleanup=0`。

- [ ] **Step 3: 差し替えが残らないこと、残りの場所を確かめる**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/leak.sh "$PWD" task3
grep -c 'HTMLDialogElement.prototype' frontend/src/app/*.spec.ts frontend/src/app/test/* | grep -v ':0$'
/private/tmp/claude-501/s/584194714422/scratchpad/c389/pretty.sh
```

期待: `Tests  2754 passed (2754)`、`exit 0`、`left=0`。grep は `description-rich-text.spec.ts:2`、`test/dialog-stub.spec.ts:1`、`test/dialog-stub.ts:1` の 3 行。`bad=0`。

- [ ] **Step 4: 戻しの呼び出しを 1 行ずつ消して、検査が落ちることを確かめる**

数分かかるので、バックグラウンドで実行する。

```bash
python3 -I /private/tmp/claude-501/s/584194714422/scratchpad/c389/leak-lines.py "$PWD" > /private/tmp/claude-501/s/584194714422/scratchpad/c389/leak-lines.log 2>&1; echo exit=$?; tail -1 /private/tmp/claude-501/s/584194714422/scratchpad/c389/leak-lines.log
```

期待: `exit=0`、`removed=30 missed=0`。

- [ ] **Step 5: 保存する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/save.sh 3
```

期待: `save=0`、`frontend=ee7177accd866660144afa5d8c4c5ec6a0321caa readme=95bdfd28b7e513f724e1635bb8d2dbfdbf311612`。

---

### Task 4: `Item` のリテラルを `itemFixture` にする

**Files:**
- Modify: 設計書の「Item を返す関数」「定数」「一覧のデータを組み立てる場所」の 35 ファイル

**Interfaces:**
- Consumes: `itemFixture(...)`

- [ ] **Step 1: 置き換える**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/apply.sh task4
```

期待: `apply=0`。
<!-- patch:task4 -->
```diff
diff --git a/frontend/src/app/archive.spec.ts b/frontend/src/app/archive.spec.ts
index 259719b3..6c0e0f85 100644
--- a/frontend/src/app/archive.spec.ts
+++ b/frontend/src/app/archive.spec.ts
@@ -6,30 +6,17 @@ import { Api } from './api';
 import { ProjectSession } from './project-session';
 import { Archive } from './archive';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function archivedItem(partial: Partial<Item> & Pick<Item, 'id' | 'title'>): Item {
-  return {
+  return itemFixture({
+    columnId: 3,
+    position: 0,
+    doneAt: '2026-11-01T00:00:00.000Z',
+    archivedAt: '2026-11-12T12:00:00.000Z',
+    canEdit: true,
     ...partial,
-    number: partial.number ?? partial.id,
-    projectId: partial.projectId ?? 1,
-    columnId: partial.columnId ?? 3,
-    description: partial.description ?? '',
-    solution: partial.solution ?? '',
-    position: partial.position ?? 0,
-    backlogPosition: partial.backlogPosition ?? 0,
-    offsetY: partial.offsetY ?? 0,
-    prUrls: partial.prUrls ?? [],
-    relatedItems: partial.relatedItems ?? [],
-    assignee: partial.assignee ?? '',
-    closeReason: partial.closeReason ?? '',
-    favorite: partial.favorite ?? false,
-    dueAt: partial.dueAt ?? null,
-    doneAt: partial.doneAt === undefined ? '2026-11-01T00:00:00.000Z' : partial.doneAt,
-    archivedAt: partial.archivedAt === undefined ? '2026-11-12T12:00:00.000Z' : partial.archivedAt,
-    canEdit: partial.canEdit ?? true,
-    createdAt: partial.createdAt ?? '',
-    updatedAt: partial.updatedAt ?? '',
-  };
+  });
 }
 
 describe('Archive page', () => {
diff --git a/frontend/src/app/auth-session.spec.ts b/frontend/src/app/auth-session.spec.ts
index 49068aa7..ed53aa7b 100644
--- a/frontend/src/app/auth-session.spec.ts
+++ b/frontend/src/app/auth-session.spec.ts
@@ -9,30 +9,12 @@ import { BoardConditionalFetcher } from './board-conditional-fetcher';
 import { LabelsSession } from './labels-session';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { itemFixture } from './test/item-fixture';
 
 const cols: Column[] = [{ id: 1, name: 'Todo', position: 0 }];
 
 function item(id: number): Item {
-  return {
-    id,
-    number: id,
-    projectId: 1,
-    columnId: 1,
-    title: `t${id}`,
-    description: '',
-    position: 0,
-    backlogPosition: 0,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, columnId: 1, title: `t${id}`, position: 0 });
 }
 
 describe('AuthSession', () => {
diff --git a/frontend/src/app/backlog-cached-return.spec.ts b/frontend/src/app/backlog-cached-return.spec.ts
index e4db154c..8aeb2e2e 100644
--- a/frontend/src/app/backlog-cached-return.spec.ts
+++ b/frontend/src/app/backlog-cached-return.spec.ts
@@ -7,30 +7,12 @@ import { Backlog } from './backlog';
 import { Column, Item } from './models';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { itemFixture } from './test/item-fixture';
 
 const SPINNER = '読み込み中…';
 
 function card(id: number, title: string): Item {
-  return {
-    id,
-    number: id,
-    projectId: 1,
-    columnId: 1,
-    title,
-    description: '',
-    position: id - 1,
-    backlogPosition: id - 1,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, columnId: 1, title, position: id - 1, backlogPosition: id - 1 });
 }
 
 const columns: Column[] = [
diff --git a/frontend/src/app/backlog-order.spec.ts b/frontend/src/app/backlog-order.spec.ts
index 3f17bc1c..8423cb15 100644
--- a/frontend/src/app/backlog-order.spec.ts
+++ b/frontend/src/app/backlog-order.spec.ts
@@ -1,88 +1,13 @@
 import { describe, it, expect } from 'vitest';
 import { computeAutoScrollDelta, computeDropSlot, moveItem, targetIndex } from './backlog-order';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 const items: Item[] = [
-  {
-    id: 1,
-    projectId: 1,
-    number: 1,
-    columnId: 1,
-    title: 'A',
-    description: '',
-    prUrls: [],
-    relatedItems: [],
-        position: 0,
-assignee: '',
-closeReason: '',
-solution: '',
-favorite: false,
-dueAt: null,
-    backlogPosition: 0,
-    offsetY: 0,
-    createdAt: '',
-    updatedAt: '',
-  },
-  {
-    id: 2,
-    projectId: 1,
-    number: 2,
-    columnId: 1,
-    title: 'B',
-    description: '',
-    prUrls: [],
-    relatedItems: [],
-        position: 1,
-assignee: '',
-closeReason: '',
-solution: '',
-favorite: false,
-dueAt: null,
-    backlogPosition: 1,
-    offsetY: 0,
-    createdAt: '',
-    updatedAt: '',
-  },
-  {
-    id: 3,
-    projectId: 1,
-    number: 3,
-    columnId: 2,
-    title: 'C',
-    description: '',
-    prUrls: [],
-    relatedItems: [],
-        position: 2,
-assignee: '',
-closeReason: '',
-solution: '',
-favorite: false,
-dueAt: null,
-    backlogPosition: 2,
-    offsetY: 0,
-    createdAt: '',
-    updatedAt: '',
-  },
-  {
-    id: 9,
-    projectId: 1,
-    number: 9,
-    columnId: 3,
-    title: 'D',
-    description: '',
-    prUrls: [],
-    relatedItems: [],
-        position: 3,
-assignee: '',
-closeReason: '',
-solution: '',
-favorite: false,
-dueAt: null,
-    backlogPosition: 3,
-    offsetY: 0,
-    createdAt: '',
-    updatedAt: '',
-  },
+  itemFixture({ id: 1, columnId: 1, title: 'A', position: 0 }),
+  itemFixture({ id: 2, columnId: 1, title: 'B', position: 1, backlogPosition: 1 }),
+  itemFixture({ id: 3, columnId: 2, title: 'C', position: 2, backlogPosition: 2 }),
+  itemFixture({ id: 9, columnId: 3, title: 'D', position: 3, backlogPosition: 3 }),
 ];
 
 describe('backlog-order helpers', () => {
diff --git a/frontend/src/app/backlog-project-switch.spec.ts b/frontend/src/app/backlog-project-switch.spec.ts
index bcb0eabd..ed9c9bcc 100644
--- a/frontend/src/app/backlog-project-switch.spec.ts
+++ b/frontend/src/app/backlog-project-switch.spec.ts
@@ -7,30 +7,19 @@ import { Backlog } from './backlog';
 import { Item } from './models';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { itemFixture } from './test/item-fixture';
 
 const POLL_MS = 5000;
 
 function card(id: number, title: string, projectId: number): Item {
-  return {
+  return itemFixture({
     id,
-    number: id,
     projectId,
     columnId: 1,
     title,
-    description: '',
     position: id - 1,
     backlogPosition: id - 1,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  });
 }
 
 const columns = [
diff --git a/frontend/src/app/backlog.spec.ts b/frontend/src/app/backlog.spec.ts
index 36532504..5bd9476e 100644
--- a/frontend/src/app/backlog.spec.ts
+++ b/frontend/src/app/backlog.spec.ts
@@ -24,89 +24,14 @@ import { COPY_LINK_SUCCESS } from './copy-link-feedback';
 import { itemDetailUrl } from './item-link';
 import { ProjectSession } from './project-session';
 import { stubDialog } from './test/dialog-stub';
+import { itemFixture } from './test/item-fixture';
 
 function makeCards(): Item[] {
   return [
-    {
-      id: 1,
-      projectId: 1,
-      number: 1,
-      columnId: 1,
-      title: 'A',
-      description: '',
-      position: 0,
-      backlogPosition: 0,
-    offsetY: 0,
-      prUrls: [],
-      relatedItems: [],
-      assignee: '',
-      closeReason: '',
-      solution: '',
-      favorite: false,
-      dueAt: null,
-      createdAt: '',
-      updatedAt: '',
-    },
-    {
-      id: 2,
-      projectId: 1,
-      number: 2,
-      columnId: 2,
-      title: 'B',
-      description: '',
-      position: 1,
-      backlogPosition: 1,
-    offsetY: 0,
-      prUrls: [],
-      relatedItems: [],
-      assignee: '',
-      closeReason: '',
-      solution: '',
-      favorite: false,
-      dueAt: null,
-      createdAt: '',
-      updatedAt: '',
-    },
-    {
-      id: 3,
-      projectId: 1,
-      number: 3,
-      columnId: 3,
-      title: 'C',
-      description: '',
-      position: 2,
-      backlogPosition: 2,
-    offsetY: 0,
-      prUrls: [],
-      relatedItems: [],
-      assignee: '',
-      closeReason: '',
-      solution: '',
-      favorite: false,
-      dueAt: null,
-      createdAt: '',
-      updatedAt: '',
-    },
-    {
-      id: 9,
-      projectId: 1,
-      number: 9,
-      columnId: 1,
-      title: 'D',
-      description: '',
-      position: 3,
-      backlogPosition: 3,
-    offsetY: 0,
-      prUrls: [],
-      relatedItems: [],
-      assignee: '',
-      closeReason: '',
-      solution: '',
-      favorite: false,
-      dueAt: null,
-      createdAt: '',
-      updatedAt: '',
-    },
+    itemFixture({ id: 1, columnId: 1, title: 'A', position: 0 }),
+    itemFixture({ id: 2, columnId: 2, title: 'B', position: 1, backlogPosition: 1 }),
+    itemFixture({ id: 3, columnId: 3, title: 'C', position: 2, backlogPosition: 2 }),
+    itemFixture({ id: 9, columnId: 1, title: 'D', position: 3, backlogPosition: 3 }),
   ];
 }
 
diff --git a/frontend/src/app/board-cached-return.spec.ts b/frontend/src/app/board-cached-return.spec.ts
index 86eeac76..169152be 100644
--- a/frontend/src/app/board-cached-return.spec.ts
+++ b/frontend/src/app/board-cached-return.spec.ts
@@ -7,30 +7,12 @@ import { Board } from './board';
 import { BoardData, Item } from './models';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { itemFixture } from './test/item-fixture';
 
 const SPINNER = 'ボードを読み込んでいます';
 
 function card(id: number, title: string): Item {
-  return {
-    id,
-    number: id,
-    projectId: 1,
-    columnId: 1,
-    title,
-    description: '',
-    position: id - 1,
-    backlogPosition: id - 1,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, columnId: 1, title, position: id - 1, backlogPosition: id - 1 });
 }
 
 function boardData(titles: string[]): BoardData {
diff --git a/frontend/src/app/board-card-drag-live-refresh.spec.ts b/frontend/src/app/board-card-drag-live-refresh.spec.ts
index b53c2a81..994e16f5 100644
--- a/frontend/src/app/board-card-drag-live-refresh.spec.ts
+++ b/frontend/src/app/board-card-drag-live-refresh.spec.ts
@@ -6,32 +6,14 @@ import { Api } from './api';
 import { Board } from './board';
 import { normalizeBoardData, NormalizedBoardData } from './board-data';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 // The board polls every 5 seconds (live-refresh.ts). CDK reports previousIndex / currentIndex against the list
 // as it was when the drag began, so a poll that swaps the board's data mid-drag makes onItemDrop move the wrong card.
 const POLL_MS = 5000;
 
 function card(id: number, position: number, title: string): Item {
-  return {
-    id,
-    projectId: 1,
-    number: id,
-    columnId: 1,
-    title,
-    description: '',
-    position,
-    backlogPosition: position,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, columnId: 1, title, position, backlogPosition: position });
 }
 
 const A = card(1, 0, 'A');
diff --git a/frontend/src/app/board-card-reorder-state.spec.ts b/frontend/src/app/board-card-reorder-state.spec.ts
index 0acb614e..2c91afea 100644
--- a/frontend/src/app/board-card-reorder-state.spec.ts
+++ b/frontend/src/app/board-card-reorder-state.spec.ts
@@ -7,6 +7,7 @@ import { Board } from './board';
 import { ITEM_AUTO_SCROLL_INTERVAL_MS } from './item-order';
 import { normalizeBoardData, normalizeItem, NormalizedBoardData } from './board-data';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function mockPageScroller() {
   const page = { scrollTop: 0, scrollHeight: 5000 };
@@ -21,26 +22,7 @@ function mockPageScroller() {
 }
 
 function card(id: number, columnId: number, position: number, title: string): Item {
-  return normalizeItem({
-    id,
-    projectId: 1,
-    number: id,
-    columnId,
-    title,
-    description: '',
-    position,
-    backlogPosition: position,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  });
+  return normalizeItem(itemFixture({ id, columnId, title, position, backlogPosition: position }));
 }
 
 function initialBoard(): NormalizedBoardData {
diff --git a/frontend/src/app/board-card-structure.spec.ts b/frontend/src/app/board-card-structure.spec.ts
index c69be19a..f7529b58 100644
--- a/frontend/src/app/board-card-structure.spec.ts
+++ b/frontend/src/app/board-card-structure.spec.ts
@@ -7,29 +7,11 @@ import { afterEach, describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { Board } from './board';
 import { BoardData, Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 // The card is `<article cdkDrag>` holding the drag handle, `.card-quick-actions` (command + copy), and the body link as siblings.
 function card(id: number, position: number): Item {
-  return {
-    id,
-    projectId: 1,
-    number: id,
-    columnId: 1,
-    title: `card ${id}`,
-    description: '',
-    position,
-    backlogPosition: position,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, columnId: 1, title: `card ${id}`, position, backlogPosition: position });
 }
 
 const board = (): BoardData => ({
diff --git a/frontend/src/app/board-cdk-wiring.spec.ts b/frontend/src/app/board-cdk-wiring.spec.ts
index 07bc994d..6f6255d5 100644
--- a/frontend/src/app/board-cdk-wiring.spec.ts
+++ b/frontend/src/app/board-cdk-wiring.spec.ts
@@ -7,30 +7,12 @@ import { describe, expect, it, onTestFinished, vi } from 'vitest';
 import { Api } from './api';
 import { Board } from './board';
 import { BoardData, Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 // board.spec.ts feeds onItemDrop hand-made events; this drives the real CdkDropList / CdkDrag instances the
 // template creates, so a broken binding (ids, connections, disabled state, output wiring) is caught too.
 function card(id: number, columnId: number, position: number): Item {
-  return {
-    id,
-    projectId: 1,
-    number: id,
-    columnId,
-    title: `card ${id}`,
-    description: '',
-    position,
-    backlogPosition: position,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, columnId, title: `card ${id}`, position, backlogPosition: position });
 }
 
 describe('Board template CDK wiring', () => {
diff --git a/frontend/src/app/board-column-role.spec.ts b/frontend/src/app/board-column-role.spec.ts
index ce867456..19f0762d 100644
--- a/frontend/src/app/board-column-role.spec.ts
+++ b/frontend/src/app/board-column-role.spec.ts
@@ -5,6 +5,7 @@ import { afterEach, describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { Board } from './board';
 import { BoardData, Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 // The board treats only `Done` as done: the summary count, the column style and the empty-column text.
 // `Close` sits before `Done` so that counting the first matching column would pick the wrong one.
@@ -14,26 +15,7 @@ const columns = [
 ];
 
 function card(id: number, columnId: number, position: number): Item {
-  return {
-    id,
-    projectId: 1,
-    number: id,
-    columnId,
-    title: `card ${id}`,
-    description: '',
-    position,
-    backlogPosition: position,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, columnId, title: `card ${id}`, position, backlogPosition: position });
 }
 
 async function setup(items: Item[]) {
diff --git a/frontend/src/app/board-free-layout.spec.ts b/frontend/src/app/board-free-layout.spec.ts
index 083c833f..b5cb930c 100644
--- a/frontend/src/app/board-free-layout.spec.ts
+++ b/frontend/src/app/board-free-layout.spec.ts
@@ -7,28 +7,17 @@ import { describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { Board } from './board';
 import { BoardData, Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function card(id: number, columnId: number, position: number, offsetY = 0): Item {
-  return {
+  return itemFixture({
     id,
-    projectId: 1,
-    number: id,
     columnId,
     title: `c${id}`,
-    description: '',
     position,
     backlogPosition: position,
     offsetY,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  });
 }
 
 function board(layout: 'pack' | 'free', items: Item[]): BoardData {
diff --git a/frontend/src/app/board-height-measure.spec.ts b/frontend/src/app/board-height-measure.spec.ts
index b90dcb83..cdbfef98 100644
--- a/frontend/src/app/board-height-measure.spec.ts
+++ b/frontend/src/app/board-height-measure.spec.ts
@@ -5,7 +5,7 @@ import { afterEach, describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { Board } from './board';
 import { normalizeBoardData } from './board-data';
-import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 // Real Board wiring: removing the layout guard or signal equality breaks these tests.
 describe('Board card height measurement', () => {
@@ -20,10 +20,7 @@ describe('Board card height measurement', () => {
     vi.stubGlobal('matchMedia', vi.fn(() => media));
     const data = normalizeBoardData({
       columns: [{ id: 1, name: 'Todo', position: 0 }],
-      items: [{ id: 1, projectId: 1, number: 1, columnId: 1, title: 'A', description: '',
-        position: 0, backlogPosition: 0, offsetY: 40, prUrls: [], relatedItems: [],
-        assignee: '', closeReason: '', solution: '', favorite: false, dueAt: null,
-        createdAt: '', updatedAt: '' } satisfies Item],
+      items: [itemFixture({ id: 1, columnId: 1, title: 'A', position: 0, offsetY: 40 })],
       settings: { cardLayout: layout, activeProjectId: 1 },
     });
     TestBed.configureTestingModule({ imports: [Board], providers: [provideRouter([]), {
diff --git a/frontend/src/app/board-layout-measure.spec.ts b/frontend/src/app/board-layout-measure.spec.ts
index a79d7218..8d71d90d 100644
--- a/frontend/src/app/board-layout-measure.spec.ts
+++ b/frontend/src/app/board-layout-measure.spec.ts
@@ -2,28 +2,17 @@ import { describe, expect, it } from 'vitest';
 import { applyMeasuredOffsets, measurePackOffsets, measurePackOffsetsAsItems, sameCardHeights } from './board-layout-measure';
 import { dropListIdForColumn } from './item-order';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function card(id: number, columnId: number, position: number, offsetY = 0): Item {
-  return {
+  return itemFixture({
     id,
-    projectId: 1,
-    number: id,
     columnId,
     title: `c${id}`,
-    description: '',
     position,
     backlogPosition: position,
     offsetY,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  });
 }
 
 describe('applyMeasuredOffsets', () => {
diff --git a/frontend/src/app/board-layout-switch.spec.ts b/frontend/src/app/board-layout-switch.spec.ts
index f53e77f0..cb82a758 100644
--- a/frontend/src/app/board-layout-switch.spec.ts
+++ b/frontend/src/app/board-layout-switch.spec.ts
@@ -3,28 +3,19 @@ import { describe, expect, it, vi } from 'vitest';
 import { normalizeBoardData, normalizeItem } from './board-data';
 import { LayoutSwitchDeps, switchFreeToPack, switchPackToFree } from './board-layout-switch';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function card(id: number, columnId: number, position: number, offsetY = 0): Item {
-  return normalizeItem({
-    id,
-    projectId: 1,
-    number: id,
-    columnId,
-    title: `c${id}`,
-    description: '',
-    position,
-    backlogPosition: position,
-    offsetY,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  });
+  return normalizeItem(
+    itemFixture({
+      id,
+      columnId,
+      title: `c${id}`,
+      position,
+      backlogPosition: position,
+      offsetY,
+    }),
+  );
 }
 
 function board(layout: 'pack' | 'free', items: Item[]) {
diff --git a/frontend/src/app/board-layout-y.spec.ts b/frontend/src/app/board-layout-y.spec.ts
index 9240bdc4..05c64182 100644
--- a/frontend/src/app/board-layout-y.spec.ts
+++ b/frontend/src/app/board-layout-y.spec.ts
@@ -6,28 +6,17 @@ import {
   measureCardOffsetY,
 } from './board-layout-y';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function card(id: number, columnId: number, position: number, offsetY = 0): Item {
-  return {
+  return itemFixture({
     id,
-    projectId: 1,
-    number: id,
     columnId,
     title: `c${id}`,
-    description: '',
     position,
     backlogPosition: position,
     offsetY,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  });
 }
 
 describe('computeFreeOffsetY', () => {
diff --git a/frontend/src/app/board-mobile-column.spec.ts b/frontend/src/app/board-mobile-column.spec.ts
index 17424448..c5659d1f 100644
--- a/frontend/src/app/board-mobile-column.spec.ts
+++ b/frontend/src/app/board-mobile-column.spec.ts
@@ -6,6 +6,7 @@ import { Api } from './api';
 import { Board } from './board';
 import { normalizeBoardData } from './board-data';
 import { Column } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function columns(): Column[] {
   return [
@@ -19,26 +20,7 @@ function sample(settings: { cardLayout: 'pack' | 'free'; mobileBoardColumnId?: n
   return normalizeBoardData({
     columns: columns(),
     items: [
-      {
-        id: 1,
-        projectId: 1,
-        number: 1,
-        columnId: 1,
-        title: 'A',
-        description: '',
-        position: 0,
-        backlogPosition: 0,
-        offsetY: 40,
-        prUrls: [],
-        relatedItems: [],
-        assignee: '',
-        closeReason: '',
-        solution: '',
-        favorite: false,
-        dueAt: null,
-        createdAt: '',
-        updatedAt: '',
-      },
+      itemFixture({ id: 1, columnId: 1, title: 'A', position: 0, offsetY: 40 }),
     ],
     settings,
   });
diff --git a/frontend/src/app/board-project-switch.spec.ts b/frontend/src/app/board-project-switch.spec.ts
index 58b1dd67..852c6021 100644
--- a/frontend/src/app/board-project-switch.spec.ts
+++ b/frontend/src/app/board-project-switch.spec.ts
@@ -8,30 +8,19 @@ import { normalizeBoardData } from './board-data';
 import { BoardData, Item } from './models';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
+import { itemFixture } from './test/item-fixture';
 
 const POLL_MS = 5000;
 
 function card(id: number, title: string, projectId: number): Item {
-  return {
+  return itemFixture({
     id,
-    number: id,
     projectId,
     columnId: 1,
     title,
-    description: '',
     position: id - 1,
     backlogPosition: id - 1,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  });
 }
 
 function boardFor(projectId: number, title: string): BoardData {
diff --git a/frontend/src/app/board-touch-drag.spec.ts b/frontend/src/app/board-touch-drag.spec.ts
index 3b58877d..58431fe6 100644
--- a/frontend/src/app/board-touch-drag.spec.ts
+++ b/frontend/src/app/board-touch-drag.spec.ts
@@ -7,6 +7,7 @@ import { describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { Board } from './board';
 import { ITEM_TOUCH_DRAG_DELAY_MS } from './item-order';
+import { itemFixture } from './test/item-fixture';
 
 // Dragging is restricted to the left-center handle (.card-drag-handle) so clicking or selecting the card body
 // never starts an accidental drag, while swiping quickly on the handle still lets the page/list scroll.
@@ -26,26 +27,7 @@ describe('Board card drag start', () => {
     const board = {
       columns: [{ id: 1, name: 'Todo', position: 0 }],
       items: [
-        {
-          id: 1,
-          projectId: 1,
-          number: 1,
-          columnId: 1,
-          title: 'A',
-          description: '',
-          position: 0,
-          backlogPosition: 0,
-          offsetY: 0,
-          prUrls: [],
-          relatedItems: [],
-          assignee: '',
-          closeReason: '',
-          solution: '',
-          favorite: false,
-          dueAt: null,
-          createdAt: '',
-          updatedAt: '',
-        },
+        itemFixture({ id: 1, columnId: 1, title: 'A', position: 0 }),
       ],
       settings: { cardLayout: 'pack' as const, activeProjectId: 1 },
     };
diff --git a/frontend/src/app/board.spec.ts b/frontend/src/app/board.spec.ts
index ef5c188d..49af9840 100644
--- a/frontend/src/app/board.spec.ts
+++ b/frontend/src/app/board.spec.ts
@@ -27,6 +27,7 @@ import { pageScrollElement } from './page-scroll';
 import { TODO_COLUMN_MISSING } from './todo-column';
 import { ITEM_TEMPLATE_LIST_LOAD_FAILURE } from './item-template';
 import { stubDialog } from './test/dialog-stub';
+import { itemFixture } from './test/item-fixture';
 
 describe('Board create requests', () => {
   it('freezes card inputs while creating and retains them on failure', () => {
@@ -258,26 +259,7 @@ const singleCardBoard = (assignee = '') =>
     columns: [{ id: 1, name: 'Todo', position: 0 }],
     settings: { cardLayout: 'pack' as const, activeProjectId: 1 },
     items: [
-      {
-        id: 17,
-        projectId: 1,
-        number: 2,
-        columnId: 1,
-        title: 'Task',
-        description: '',
-        position: 0,
-        backlogPosition: 0,
-        offsetY: 0,
-        prUrls: [],
-        relatedItems: [],
-        assignee,
-        closeReason: '',
-        solution: '',
-        favorite: false,
-        dueAt: null,
-        createdAt: '',
-        updatedAt: '',
-      },
+      itemFixture({ id: 17, number: 2, columnId: 1, title: 'Task', position: 0, assignee }),
     ],
   });
 
@@ -820,26 +802,7 @@ function sampleBoard(columns: Column[]) {
   return normalizeBoardData({
     columns: columns.map((c) => ({ ...c })),
     items: [
-      {
-        id: 1,
-        projectId: 1,
-        number: 1,
-        columnId: columns[0].id,
-        title: 'Card 1',
-        description: '',
-        position: 0,
-        backlogPosition: 0,
-        offsetY: 0,
-        prUrls: [],
-        relatedItems: [],
-        assignee: '',
-        closeReason: '',
-        solution: '',
-        favorite: false,
-        dueAt: null,
-        createdAt: '',
-        updatedAt: '',
-      },
+      itemFixture({ id: 1, columnId: columns[0].id, title: 'Card 1', position: 0 }),
     ],
     settings: { cardLayout: 'pack', activeProjectId: 1 },
   });
@@ -1331,66 +1294,9 @@ describe('Board card reordering', () => {
       columns: makeColumns().slice(0, 2),
       settings: { cardLayout: 'pack', activeProjectId: 1 },
       items: [
-        {
-          id: 1,
-          projectId: 1,
-          number: 1,
-          columnId: 1,
-          title: 'A',
-          description: '',
-          position: 0,
-          backlogPosition: 0,
-    offsetY: 0,
-          prUrls: [],
-          relatedItems: [],
-          assignee: '',
-          closeReason: '',
-          solution: '',
-          favorite: false,
-          dueAt: null,
-          createdAt: '',
-          updatedAt: '',
-        },
-        {
-          id: 2,
-          projectId: 1,
-          number: 2,
-          columnId: 1,
-          title: 'B',
-          description: '',
-          position: 1,
-          backlogPosition: 1,
-    offsetY: 0,
-          prUrls: [],
-          relatedItems: [],
-          assignee: '',
-          closeReason: '',
-          solution: '',
-          favorite: false,
-          dueAt: null,
-          createdAt: '',
-          updatedAt: '',
-        },
-        {
-          id: 3,
-          projectId: 1,
-          number: 3,
-          columnId: 2,
-          title: 'C',
-          description: '',
-          position: 0,
-          backlogPosition: 0,
-    offsetY: 0,
-          prUrls: [],
-          relatedItems: [],
-          assignee: '',
-          closeReason: '',
-          solution: '',
-          favorite: false,
-          dueAt: null,
-          createdAt: '',
-          updatedAt: '',
-        },
+        itemFixture({ id: 1, columnId: 1, title: 'A', position: 0 }),
+        itemFixture({ id: 2, columnId: 1, title: 'B', position: 1, backlogPosition: 1 }),
+        itemFixture({ id: 3, columnId: 2, title: 'C', position: 0 }),
       ],
     };
   }
@@ -2116,28 +2022,13 @@ describe('Board card reordering', () => {
 // even cross over: card 1 is ITEM-002, card 2 is ITEM-003 and card 3 is ITEM-001.
 describe('Board card identity', () => {
   const crossed = (): BoardData => {
-    const base = {
-      description: '',
-      projectId: 1,
-      backlogPosition: 0,
-    offsetY: 0,
-      prUrls: [] as string[],
-      relatedItems: [],
-      assignee: '',
-      closeReason: '',
-      solution: '',
-      favorite: false,
-      dueAt: null,
-      createdAt: '',
-      updatedAt: '',
-    };
     return {
       columns: makeColumns().slice(0, 2),
       settings: { cardLayout: 'pack', activeProjectId: 1 },
       items: [
-        { ...base, id: 1, number: 2, columnId: 1, title: 'A', position: 0 },
-        { ...base, id: 2, number: 3, columnId: 1, title: 'B', position: 1 },
-        { ...base, id: 3, number: 1, columnId: 2, title: 'C', position: 0 },
+        itemFixture({ id: 1, number: 2, columnId: 1, title: 'A', position: 0 }),
+        itemFixture({ id: 2, number: 3, columnId: 1, title: 'B', position: 1 }),
+        itemFixture({ id: 3, number: 1, columnId: 2, title: 'C', position: 0 }),
       ],
     };
   };
diff --git a/frontend/src/app/close-reason.spec.ts b/frontend/src/app/close-reason.spec.ts
index 8f7b27a5..6184c1e9 100644
--- a/frontend/src/app/close-reason.spec.ts
+++ b/frontend/src/app/close-reason.spec.ts
@@ -1,27 +1,17 @@
 import { describe, expect, it } from 'vitest';
 import { MAX_CLOSE_REASON_LEN, mergeCloseTransitionItem, normalizeCloseReason } from './close-reason';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
-const base: Item = {
+const base: Item = itemFixture({
   id: 1,
   projectId: 0,
-  number: 1,
   columnId: 1,
   title: 't',
-  description: '',
   position: 0,
-  backlogPosition: 0,
-  offsetY: 0,
   prUrls: ['https://github.com/a/b/pull/1'],
-  relatedItems: [],
   assignee: 'Cursor',
-  closeReason: '',
-  solution: '',
-  favorite: false,
-  dueAt: null,
-  createdAt: '',
-  updatedAt: '',
-};
+});
 
 describe('normalizeCloseReason', () => {
   it('trims and allows empty', () => {
diff --git a/frontend/src/app/drag-change-detection.spec.ts b/frontend/src/app/drag-change-detection.spec.ts
index fd6f26ae..b3bd86da 100644
--- a/frontend/src/app/drag-change-detection.spec.ts
+++ b/frontend/src/app/drag-change-detection.spec.ts
@@ -6,6 +6,7 @@ import { Api } from './api';
 import { Backlog } from './backlog';
 import { Board } from './board';
 import { BoardData, Column, Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 // Dragging must not re-evaluate the bindings of every card on each pointer move (#127). A template
 // output such as (cdkDragMoved) or (dragover) marks the view dirty on every event, so the whole
@@ -13,26 +14,13 @@ import { BoardData, Column, Item } from './models';
 // templates call (formatItemNumber): it must not be called while the pointer only moves.
 
 function card(id: number): Item {
-  return {
+  return itemFixture({
     id,
-    projectId: 1,
-    number: id,
     columnId: 1,
     title: `card ${id}`,
-    description: '',
     position: id - 1,
     backlogPosition: id - 1,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  });
 }
 
 const columns: Column[] = [
diff --git a/frontend/src/app/item-acl.spec.ts b/frontend/src/app/item-acl.spec.ts
index 320c5c46..31fb78d6 100644
--- a/frontend/src/app/item-acl.spec.ts
+++ b/frontend/src/app/item-acl.spec.ts
@@ -2,30 +2,17 @@ import { describe, expect, it } from 'vitest';
 import { UserPublic } from './auth';
 import { canEditItem, canManageItem, canViewItem } from './item-acl';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
-const base = {
-  number: 1,
+const base = itemFixture({
   id: 1,
-  projectId: 1,
   columnId: 1,
   title: 't',
-  description: '',
-  solution: '',
   position: 0,
-  backlogPosition: 0,
-  offsetY: 0,
-  prUrls: [],
-  relatedItems: [],
-  assignee: '',
-  closeReason: '',
-  favorite: false,
-  dueAt: null,
-  createdAt: '',
-  updatedAt: '',
-  viewAccess: 'open' as const,
-  editAccess: 'open' as const,
+  viewAccess: 'open',
+  editAccess: 'open',
   createdByUserId: 10,
-};
+});
 
 const admin: UserPublic = {
   id: 1,
diff --git a/frontend/src/app/item-autosave.spec.ts b/frontend/src/app/item-autosave.spec.ts
index 292d497b..8d1904a7 100644
--- a/frontend/src/app/item-autosave.spec.ts
+++ b/frontend/src/app/item-autosave.spec.ts
@@ -4,7 +4,8 @@ import { beforeEach, afterEach, describe, it, expect, vi } from 'vitest';
 import { ItemAutosave } from './item-autosave';
 import { Api } from './api';
 import { Item, ItemInput } from './models';
-const initial: Item = {
+import { itemFixture } from './test/item-fixture';
+const initial: Item = itemFixture({
   id: 27,
   projectId: 0,
   number: 12,
@@ -12,18 +13,7 @@ const initial: Item = {
   title: '元のタイトル',
   description: '本文',
   position: 0,
-  backlogPosition: 0,
-    offsetY: 0,
-  prUrls: [],
-  relatedItems: [],
-  assignee: '',
-  closeReason: '',
-  solution: '',
-  favorite: false,
-  dueAt: null,
-  createdAt: '',
-  updatedAt: '',
-};
+});
 describe('ItemAutosave', () => {
   let edit: ItemAutosave;
   let requests: { patch: Partial<ItemInput>; response: Subject<Item> }[];
diff --git a/frontend/src/app/item-detail-project.spec.ts b/frontend/src/app/item-detail-project.spec.ts
index b1f8f200..47dad76d 100644
--- a/frontend/src/app/item-detail-project.spec.ts
+++ b/frontend/src/app/item-detail-project.spec.ts
@@ -8,9 +8,10 @@ import { AuthSession } from './auth-session';
 import { ItemDetail } from './item-detail';
 import { Item } from './models';
 import { ProjectSession } from './project-session';
+import { itemFixture } from './test/item-fixture';
 
 function card(projectId: number): Item {
-  return {
+  return itemFixture({
     id: 18,
     number: 3,
     projectId,
@@ -18,22 +19,11 @@ function card(projectId: number): Item {
     title: '学習',
     description: '元の説明',
     position: 0,
-    backlogPosition: 0,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
     canEdit: true,
     canManage: true,
     viewAccess: 'open',
     editAccess: 'open',
-  };
+  });
 }
 
 
diff --git a/frontend/src/app/item-detail.spec.ts b/frontend/src/app/item-detail.spec.ts
index 9e647eda..feaa5f8c 100644
--- a/frontend/src/app/item-detail.spec.ts
+++ b/frontend/src/app/item-detail.spec.ts
@@ -26,6 +26,7 @@ import {
   saveReturnTo,
 } from './list-scroll-session';
 import { stubDialog } from './test/dialog-stub';
+import { itemFixture } from './test/item-fixture';
 
 const testUser = {
   id: 1,
@@ -46,7 +47,7 @@ const authStub = {
   logout: () => of(undefined),
 };
 
-const card: Item = {
+const card: Item = itemFixture({
   id: 18,
   projectId: 0,
   number: 3,
@@ -54,20 +55,9 @@ const card: Item = {
   title: '学習',
   description: '元の説明',
   position: 0,
-  backlogPosition: 0,
-  offsetY: 0,
-  prUrls: [],
-  relatedItems: [],
-  assignee: '',
-  closeReason: '',
-  solution: '',
-  favorite: false,
-  dueAt: null,
-  createdAt: '',
-  updatedAt: '',
   canEdit: true,
   canManage: true,
-};
+});
 describe('ItemDetail autosave', () => {
   let params: BehaviorSubject<Map<string, string>>;
   let api: {
diff --git a/frontend/src/app/item-order.spec.ts b/frontend/src/app/item-order.spec.ts
index ced725c8..f6a1e901 100644
--- a/frontend/src/app/item-order.spec.ts
+++ b/frontend/src/app/item-order.spec.ts
@@ -9,28 +9,18 @@ import {
   dropListIdForColumn,
 } from './item-order';
 import { Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 function card(id: number, columnId: number, position: number, offsetY = 0): Item {
-  return {
+  return itemFixture({
     id,
     projectId: 0,
-    number: id,
     columnId,
     title: `c${id}`,
-    description: '',
     position,
     backlogPosition: position,
     offsetY,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  });
 }
 
 describe('card-order helpers', () => {
diff --git a/frontend/src/app/item-solution.spec.ts b/frontend/src/app/item-solution.spec.ts
index 57c29930..528ac718 100644
--- a/frontend/src/app/item-solution.spec.ts
+++ b/frontend/src/app/item-solution.spec.ts
@@ -8,27 +8,16 @@ import { ItemSolution } from './item-solution';
 import type { Item } from './models';
 import { ProjectSession } from './project-session';
 import { stubDialog } from './test/dialog-stub';
+import { itemFixture } from './test/item-fixture';
 
-const card: Item = {
+const card: Item = itemFixture({
   id: 18,
-  projectId: 1,
   number: 3,
   columnId: 1,
   title: '学習',
   description: '元の説明',
-  solution: '',
   position: 0,
-  backlogPosition: 0,
-  offsetY: 0,
-  prUrls: [],
-  relatedItems: [],
-  assignee: '',
-  closeReason: '',
-  favorite: false,
-  dueAt: null,
-  createdAt: '',
-  updatedAt: '',
-};
+});
 
 describe('ItemSolution', () => {
   let params: BehaviorSubject<ReturnType<typeof convertToParamMap>>;
diff --git a/frontend/src/app/labels-session.spec.ts b/frontend/src/app/labels-session.spec.ts
index 4715f575..f62aa4c9 100644
--- a/frontend/src/app/labels-session.spec.ts
+++ b/frontend/src/app/labels-session.spec.ts
@@ -6,31 +6,12 @@ import { LabelsSession } from './labels-session';
 import { ListFilterSession } from './list-filter-session';
 import { ProjectBoardCache } from './project-board-cache';
 import { Column, Item } from './models';
+import { itemFixture } from './test/item-fixture';
 
 const cols: Column[] = [{ id: 1, name: 'Todo', position: 0 }];
 
 function itemWithLabels(labels: { id: number; name: string; color: string }[]): Item {
-  return {
-    id: 1,
-    number: 1,
-    projectId: 1,
-    columnId: 1,
-    title: 'A',
-    description: '',
-    solution: '',
-    position: 0,
-    backlogPosition: 0,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    labels,
-    assignee: '',
-    closeReason: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id: 1, columnId: 1, title: 'A', position: 0, labels });
 }
 
 describe('LabelsSession', () => {
diff --git a/frontend/src/app/project-board-cache.spec.ts b/frontend/src/app/project-board-cache.spec.ts
index 6969897c..4373bca7 100644
--- a/frontend/src/app/project-board-cache.spec.ts
+++ b/frontend/src/app/project-board-cache.spec.ts
@@ -5,28 +5,10 @@ import { BoardConditionalFetcher } from './board-conditional-fetcher';
 import { ConditionalGetResult } from './conditional-get';
 import { BoardData, Column, Item } from './models';
 import { ProjectBoardCache } from './project-board-cache';
+import { itemFixture } from './test/item-fixture';
 
 function item(id: number, projectId: number, columnId = 1): Item {
-  return {
-    id,
-    number: id,
-    projectId,
-    columnId,
-    title: `t${id}`,
-    description: '',
-    position: 0,
-    backlogPosition: 0,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, projectId, columnId, title: `t${id}`, position: 0 });
 }
 
 const cols: Column[] = [
diff --git a/frontend/src/app/project-items.spec.ts b/frontend/src/app/project-items.spec.ts
index d3df6680..52e13294 100644
--- a/frontend/src/app/project-items.spec.ts
+++ b/frontend/src/app/project-items.spec.ts
@@ -1,28 +1,10 @@
 import { describe, expect, it } from 'vitest';
 import { Item } from './models';
 import { itemsForActiveProject } from './project-items';
+import { itemFixture } from './test/item-fixture';
 
 function stub(projectId: number, id: number): Item {
-  return {
-    id,
-    number: id,
-    projectId,
-    columnId: 1,
-    title: `t${id}`,
-    description: '',
-    position: 0,
-    backlogPosition: 0,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    solution: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-  };
+  return itemFixture({ id, projectId, columnId: 1, title: `t${id}`, position: 0 });
 }
 
 describe('itemsForActiveProject', () => {
diff --git a/frontend/src/app/project-switcher.spec.ts b/frontend/src/app/project-switcher.spec.ts
index 4ccd8ca9..3fbd46bc 100644
--- a/frontend/src/app/project-switcher.spec.ts
+++ b/frontend/src/app/project-switcher.spec.ts
@@ -8,6 +8,7 @@ import { Column, Item } from './models';
 import { ProjectBoardCache } from './project-board-cache';
 import { ProjectSession } from './project-session';
 import { ProjectSwitcher } from './project-switcher';
+import { itemFixture } from './test/item-fixture';
 
 @Component({ standalone: true, template: '' })
 class SpecStubPage {}
@@ -85,26 +86,7 @@ describe('ProjectSwitcher', () => {
   ];
 
   function cacheItem(id: number, projectId: number, columnId: number): Item {
-    return {
-      id,
-      number: id,
-      projectId,
-      columnId,
-      title: `t${id}`,
-      description: '',
-      position: 0,
-      backlogPosition: 0,
-      offsetY: 0,
-      prUrls: [],
-      relatedItems: [],
-      assignee: '',
-      closeReason: '',
-      solution: '',
-      favorite: false,
-      dueAt: null,
-      createdAt: '',
-      updatedAt: '',
-    };
+    return itemFixture({ id, projectId, columnId, title: `t${id}`, position: 0 });
   }
 
   function setup(extra: Record<string, unknown> = {}, routerRoutes: Routes = []) {
diff --git a/frontend/src/app/sprint-detail-helpers.spec.ts b/frontend/src/app/sprint-detail-helpers.spec.ts
index 7afe6f63..bd3d5e57 100644
--- a/frontend/src/app/sprint-detail-helpers.spec.ts
+++ b/frontend/src/app/sprint-detail-helpers.spec.ts
@@ -10,6 +10,7 @@ import {
   validateSprintGoalScalars,
   SPRINT_VELOCITY_INPUT_ERROR,
 } from './sprint-detail-helpers';
+import { itemFixture } from './test/item-fixture';
 
 const admin: UserPublic = {
   id: 1,
@@ -36,25 +37,7 @@ function sprint(partial: Partial<Sprint> & Pick<Sprint, 'id' | 'name' | 'status'
 }
 
 function item(partial: Partial<Item> & Pick<Item, 'id' | 'number' | 'title'>): Item {
-  return {
-    projectId: 1,
-    columnId: 1,
-    description: '',
-    solution: '',
-    position: 0,
-    backlogPosition: 0,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-    canEdit: true,
-    ...partial,
-  };
+  return itemFixture({ columnId: 1, position: 0, canEdit: true, ...partial });
 }
 
 describe('sprint-detail-helpers', () => {
diff --git a/frontend/src/app/sprint-detail.spec.ts b/frontend/src/app/sprint-detail.spec.ts
index 387bc919..7a8a4cfe 100644
--- a/frontend/src/app/sprint-detail.spec.ts
+++ b/frontend/src/app/sprint-detail.spec.ts
@@ -8,6 +8,7 @@ import { ProjectSession } from './project-session';
 import { Item, Sprint, SPRINT_GOAL_MAX_SCALARS } from './models';
 import { SprintDetail } from './sprint-detail';
 import { stubDialog } from './test/dialog-stub';
+import { itemFixture } from './test/item-fixture';
 
 function sprint(partial: Partial<Sprint> & Pick<Sprint, 'id' | 'name' | 'status'>): Sprint {
   return {
@@ -26,25 +27,7 @@ function sprint(partial: Partial<Sprint> & Pick<Sprint, 'id' | 'name' | 'status'
 }
 
 function item(partial: Partial<Item> & Pick<Item, 'id' | 'number' | 'title'>): Item {
-  return {
-    projectId: partial.projectId ?? 1,
-    columnId: partial.columnId ?? 1,
-    description: '',
-    solution: '',
-    position: 0,
-    backlogPosition: 0,
-    offsetY: 0,
-    prUrls: [],
-    relatedItems: [],
-    assignee: '',
-    closeReason: '',
-    favorite: false,
-    dueAt: null,
-    createdAt: '',
-    updatedAt: '',
-    canEdit: true,
-    ...partial,
-  };
+  return itemFixture({ columnId: 1, position: 0, canEdit: true, ...partial });
 }
 
 describe('SprintDetail page', () => {
```

- [ ] **Step 2: 検証する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/verify.sh 4
```

期待: `test=0`、`build=0`、`app TS6133=5 other=0`、`spec TS6133=11 other=0`、`Test Files  200 passed (200)`、`Tests  2754 passed (2754)`、`cleanup=0`。

- [ ] **Step 3: 出来上がる `Item` が同じことを確かめる**

```bash
node /private/tmp/claude-501/s/584194714422/scratchpad/c389/compare.cjs "$PWD"; echo exit=$?
/private/tmp/claude-501/s/584194714422/scratchpad/c389/compare-negative.sh
/private/tmp/claude-501/s/584194714422/scratchpad/c389/pretty.sh
```

期待: `units: functions=24 constants=5 literals=19 compared=76 different=0`、`exit=0`。壊した 3 つは `projectId exit=1`・`swapped exit=1`・`wrapper exit=1` で、どれも `different=2`。`bad=0`。

- [ ] **Step 4: 保存する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/save.sh 4
```

期待: `save=0`、`frontend=2994ef6c0344a76a09690ddf20641d049fdde802 readme=95bdfd28b7e513f724e1635bb8d2dbfdbf311612`。

---

### Task 5: README と全体の確認

**Files:**
- Modify: `README.md`

- [ ] **Step 1: README に 1 行足す**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/apply.sh task5
```

期待: `apply=0`。
<!-- patch:task5 -->
```diff
diff --git a/README.md b/README.md
index 95bdfd28..27023b5a 100644
--- a/README.md
+++ b/README.md
@@ -147,6 +147,7 @@ frontend/src/app/
   project-record-list.ts  カバレッジ・性能の記録の一覧の読み込み・読み直し・削除
   record-chart.ts      カバレッジ・性能の記録の推移グラフの座標
   workspace-setting-sync.ts  ヘッダーメニューと一覧の絞り込みの設定の読み込みと保存
+  test/                スペックで使う補助（dialog の差し替え、Item のテストデータ）
   column-drag.directive.ts  列の並べ替え操作
   command-menu*.ts     ボード・バックログのコマンドメニューと、3画面で使うメニューの一覧
   item-copy-actions.ts ボード・バックログのリンクのコピーとコマンドメニューの生成
```

- [ ] **Step 2: 検証する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/verify.sh 5
```

期待: `test=0`、`build=0`、`app TS6133=5 other=0`、`spec TS6133=11 other=0`、`Test Files  200 passed (200)`、`Tests  2754 passed (2754)`、`cleanup=0`。

- [ ] **Step 3: テストの一覧と M1・M2 の結果を基準と比べる**

全件を 4 回走らせるので、バックグラウンドで実行する。

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/final.sh
```

期待: `test=0`、`isolate=0`、`iso-same=0`、`total=2754 removed=0 added=5`（足した行は `src/app/test/` の 5 件だけ）、`after M1 total= 2754 failed= 9 timeouts=0`、`after M2 total= 2754 failed= 0 timeouts=0`、`M1 same=0`、`M2 same=0`。M2（閉じない）を落とすテストは、前後ともない。

- [ ] **Step 4: 差し替えの残りと、補助の中を壊す確認**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/leak.sh "$PWD" final
/private/tmp/claude-501/s/584194714422/scratchpad/c389/helper-mutants.sh "$PWD"
```

期待: `Tests  2754 passed (2754)`、`exit 0`、`left=0`。補助の中を壊すと、`helper-title` は 32 件、`helper-columnId` は 22 件、`helper-showModal` は 10 件、`helper-restore` は 1 件が失敗する（どれも `exit 1`）。

- [ ] **Step 5: 行数の集計と、変更の範囲を確かめる**

```bash
node --test scripts/count-code-lines.test.mjs 2>&1 | grep -E '^ℹ (pass|fail) '
node -e 'import("./scripts/count-code-lines.mjs").then(m=>["dialog-stub.ts","item-fixture.ts"].forEach(f=>console.log(f,m.classifyPath("frontend/src/app/test/"+f))))'
{ git diff --name-only 59a193ad -- frontend README.md; git ls-files --others --exclude-standard frontend/src; } | grep -vE '\.spec\.ts$|^frontend/src/app/test/'
```

期待: `ℹ pass 7`、`ℹ fail 0`。2 つの補助は `test`。最後のコマンドは `README.md`、`frontend/tsconfig.app.json`、`frontend/tsconfig.spec.json` の 3 行だけ。

- [ ] **Step 6: 保存する**

```bash
/private/tmp/claude-501/s/584194714422/scratchpad/c389/save.sh 5
```

期待: `save=0`、`frontend=2994ef6c0344a76a09690ddf20641d049fdde802 readme=27023b5a6214b93266786c4f71f3b42aecf63d83`。
