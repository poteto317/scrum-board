# カバレッジと性能の記録の画面の一覧処理とグラフの計算を共通にする Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `coverage.ts` と `perf.ts` の一覧の読み込み・読み直し・削除を `ProjectRecordList<T>` に、2 つのグラフの座標の計算を `buildRecordChart` にまとめる（振る舞いは変えない）。

**Architecture:** 先に、設計書の「変えないこと」18 項目を今のコードで通るテストで固定する。そのあと、グラフ、一覧の順に置き換える。同じ変異を置き換えの前後の写しに当て、足したテストが落ちることを確かめる。

**Tech Stack:** Angular 22、RxJS、Vitest。依存の追加とダウンロードはしない。

設計書: `docs/superpowers/specs/2026-12-23-card387-record-pages-design.md`（差の扱い・触らない場所はこちらが正）。

## Global Constraints

- テンプレート、CSS、画面の公開している名前、API の呼び方は変えない。見た目の比較はしない。
- `coverage.spec.ts`・`perf.spec.ts`・`coverage-chart.spec.ts`・`perf-chart.spec.ts` は変えない。
- 削除の購読に `takeUntilDestroyed` は付けない。分岐・比較・呼び出し・判定の順は変えない（例外は設計書の「変わること」3 だけ）。
- 道具と出力は `C=/private/tmp/claude-501/s/584194714422/scratchpad/c387` に置き、リポジトリに入れない。
- コマンドはリポジトリのルートから始める。1 つのコードの塊を 1 回の呼び出しで実行する（`cd` を次の呼び出しに持ち越さない）。出力先は実行の前に消し、成否は終了コードで見る。テストと変異は同時に複数走らせない。
- コミット・push・stash はしない。`git checkout` でファイルを戻さない。
- Task 1〜4 がそれぞれ 1 つのコミットの単位。
- コードは、各 Task の diff を `git apply` で当てる（diff はこの文書から取り出す）。
- 型の検査の TS6133（app 7 件、spec 15 件）は元からある。`tsc` はこのため終了コード 2 になるので、件数と他のエラーが 0 件であることで判定する。
- ビルドの CSS の予算の警告（board.css、item-detail.css）は元からある。
- 気をつける知見: L-040、L-236、L-296、L-309、L-1763、L-1849、L-7600、L-7767、L-7935。

このプランの diff・テストの件数・tree の値・変異の結果は、HEAD（`796c0d00`）の写しで実行して確かめた（変更前は 195 ファイル / 2573 件、Task 1 以降は 197 ファイル / 2659 件）。HEAD が変わっていたら、件数と tree の値は合わない。

## 共通の手順

各 Task の Step で使う。`<n>` は Task の番号。

**適用**（diff を取り出して当てる）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c387; mkdir -p $C; N=<n>; rm -f $C/task$N.patch
python3 -I - docs/superpowers/plans/2026-12-23-card387-record-pages.md task$N > $C/task$N.patch <<'PY'
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
PY
git apply --check $C/task$N.patch && git apply $C/task$N.patch; echo apply=$?
```

期待: `apply=0`。失敗したら何も適用されていない。原因（先の Task の抜け、プランの行末の空白が消えた、など）を直してから、もう一度実行する。

**検証**（全件のテスト、ビルド、型の検査）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c387; rm -rf $C/dist $C/test.log $C/build.log $C/tsc-app.log $C/tsc-spec.log
(
cd frontend
npm test -- --watch=false > $C/test.log 2>&1; echo test=$?
npm run build -- --output-path $C/dist > $C/build.log 2>&1; echo build=$?
npx tsc --noEmit --noUnusedLocals -p tsconfig.app.json > $C/tsc-app.log 2>&1
test "$(grep -c TS6133 $C/tsc-app.log)" = 7 && test "$(grep 'error TS' $C/tsc-app.log | grep -vc TS6133)" = 0; echo tsc-app=$?
npx tsc --noEmit --noUnusedLocals -p tsconfig.spec.json > $C/tsc-spec.log 2>&1
test "$(grep -c TS6133 $C/tsc-spec.log)" = 15 && test "$(grep 'error TS' $C/tsc-spec.log | grep -vc TS6133)" = 0; echo tsc-spec=$?
)
sed 's/\x1b\[[0-9;]*m//g' $C/test.log | grep -E "Test Files|^ +Tests "
```

期待: `test=0`、`build=0`、`tsc-app=0`、`tsc-spec=0`。件数は各 Task に書いた値。

**保存**（その Task の差分と tree を別の索引で残す）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c387; N=<n>; rm -f $C/idx $C/task$N.tree $C/task$N.diff
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src README.md \
  && GIT_INDEX_FILE=$C/idx git write-tree > $C/task$N.tree \
  && { if [ $N = 1 ]; then P=$(git rev-parse 'HEAD^{tree}'); else P=$(cat $C/task$((N-1)).tree); fi; git diff $P $(cat $C/task$N.tree) > $C/task$N.diff; }
echo save=$?; cat $C/task$N.tree
```

期待: `save=0` と、各 Task に書いた tree の値。

**戻りの確認**（tree を作り直して比べる。変異のあとに使う）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c387; N=<n>; rm -f $C/idx
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src README.md \
  && test "$(GIT_INDEX_FILE=$C/idx git write-tree)" = "$(cat $C/task$N.tree)"; echo same=$?
```

期待: `same=0`。

## 変異の道具

`$C/mutate.py <before|after> <写し> [名前...]`（`$C` に作成済み）。写しのソースを 1 つずつ壊し、`record-list-screens.spec.ts` か `record-chart.spec.ts` だけを走らせて、元に戻す。リポジトリのファイルには触れない。

- 走らせる前に、すべての変異が狙いのメソッドの中の決まった数の箇所に当たり、中身が変わることを確かめる。当たらなければ、何も走らせずに終了コード 1。
- 「落ちた」と数えるのは、テストの失敗があり、ビルドのエラーが無く、下の表の「落ちる側」の describe がすべて失敗の一覧にあるとき。失敗の一覧は全件出し、出力は `$C/mutate-<before|after>-<名前>.log` に残る。
- 期待どおりでない変異があれば、名前を並べて終了コード 1。
- `before` の一覧の変異は `coverage.ts` と `perf.ts` の両方に同時に当て、両画面の describe が落ちることを見る。`after` は `project-record-list.ts` に 1 回当てる。

写しの作り方（`<side>` と `<n>` は、before なら 1、after なら 3）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c387; side=<side>; N=<n>; rm -rf $C/mut-$side $C/mutidx $C/mutate-$side.log
GIT_INDEX_FILE=$C/mutidx git read-tree $(cat $C/task$N.tree) && GIT_INDEX_FILE=$C/mutidx git checkout-index -a --prefix=$C/mut-$side/ \
  && ln -s "$PWD/frontend/node_modules" $C/mut-$side/frontend/node_modules; echo copy=$?
python3 -I $C/mutate.py $side $C/mut-$side > $C/mutate-$side.log 2>&1; echo mutate=$?
grep -E "当た|期待どおり" $C/mutate-$side.log
```

期待: `copy=0`、`mutate=0`、`期待どおりでない: []`。数分かかるので、バックグラウンドで実行する。

`$C` の道具が消えていた場合は、下の表のとおりに作り直す。

| 項目 | 変異（名前: 壊し方） | 落ちる側 |
| --- | --- | --- |
| 1 | L1a `loading.set(true)` を消す / L1b・L1c `error`・`actionError` を消す行を消す / L1d `busyId.set(null)` を足す / L1e 削除の世代を進める | 両画面 |
| 2 | L2a `items.set([])` を消す / L2b `loading.set(false)` を消す / L2c `endSwitch()` を足す | 両画面 |
| 3 | L3a・L3b `endSwitch()` の前に `loading` を下ろす / L3c・L3d `endSwitch()` を消す / L3e `error.set` を消す / L3f 失敗の `items.set([])` を消す / L3g `finalize` の中身を消す / L3h 成功の `items.set` を消す | 両画面 |
| 4 | L4a・L4b `next`・`error` の世代の確認を消す / L4c `finalize` の世代の確認を消す | 両画面 |
| 5 | L5a 前の読み直しの中断を消す / L5b `load` の購読も中断できるようにする | 両画面 |
| 6 | L6a 削除の世代 / L6b `busyId` / L6c `actionLocked` / L6d `loading` / L6e `error` / L6f `actionError` の行を消す / L6g 一覧を空にする行を足す | 両画面 |
| 7 | L7a `items.set([])` / L7b `loading.set(false)` / L7c `endSwitch()` を消す | 両画面 |
| 8 | L8a・L8b `loading` を下ろす行と `endSwitch()` を入れ替える / L8c〜L8g `items`・`error`・`endSwitch()` の行を消す / L8h 完了で `loading` を下ろす | 両画面 |
| 9 | L9a・L9b 読み直しの世代の確認を消す | 両画面 |
| 10 | L10a `pageBusy` のガード / L10b 未選択のガード / L10c `pageBusy` の切り替え中 / L10d `pageBusy` の `busyId` を消す | 両画面 |
| 11 | L11a `busyId.set` / L11b `actionError` / L11c 行を除く行 / L11d `busyId` を消す行 / L11e ロックを解く行を消す / L11f 後始末の前に `busyId` を消す / H11（after だけ）後始末を行を除く前に移す | 両画面（L11f は内訳と性能の行、H11 は性能の行） |
| 12 | L12a 文言を出す行を消す / L12b 失敗でも行を除く | 両画面 |
| 13 | L13a・L13b 削除の世代の確認を消す / L13c `finalize` の確認を常に通す（L6a もこの項目に当たる） | 両画面 |
| 14 | L14a 読み直しの中断 / L14b・L14c 世代を進める行を消す / L14d 通知の登録を破棄に結ばない / L14e 削除の購読も中断できるようにする | 両画面 |
| 15 | L15 通知の登録を消す | 両画面 |
| 16 | H16a・H16b 開始の片付けを渡さない / H16c・H16d 内訳の選び直しを `endSwitch()` の前にする / H16e〜H16g 選び直しを消す / H16h 破棄の中断を消す / H16i・H16j（after だけ）クラスの呼び出しを消す | 内訳 |
| 17 | H17a〜H17c `load` でも片付ける（after は H17a の 1 つ） / H17d〜H17f 読み直しの片付けを消す / H17g〜H17i 削除の後始末の条件と行を消す / H17j 破棄の中断を消す | 性能の行 |
| 1・5・6・16・17（開始時） | P-* 開始時の片付けを未選択の分岐の後ろへ移す。`load` の `error`・`actionError`、読み直しの中断・`error`・`actionError`・`busyId`・削除の世代（両画面）。before は P-load-breakdown・P-reload-breakdown（内訳）と P-reload-expanded・P-reload-selected・P-reload-samples（性能の行）、after は P-load-hook（内訳）と P-reload-hook（内訳と性能の行） | 左の括弧のとおり |
| 18 | （C1〜C9 は、before では `-coverage` と `-perf` の 2 つずつ）C1 並びの向き / C2 同じ日時の順 / C3 解釈できない日時を末尾にする・C3b 既定値の 0 を外す / C4 1 件の位置 / C5 空の扱い / C6 入力を直接並べ替える / C7 `polyline` / C8・C9 余白 / C10 丸めを外す / C11・C14 最新の選び方 / C12 全部 0 / C13 最大値の出し方 | グラフ |
| 観測できない | X1 `actionLocked` のガードを消す / X2 破棄の `actionLocked = false` を消す | 落ちないこと |

---

### Task 1: 変更前の振る舞いをテストで固定する

**Files:**
- Create: `frontend/src/app/record-list-screens.spec.ts`
- Create: `frontend/src/app/record-chart.spec.ts`

**Interfaces:**
- Consumes: 今の `CoveragePage`・`PerfPage` の公開している名前、`buildCoverageChartModel`、`buildPerfChartModel`。
- Produces: 86 件のテスト（一覧 81、グラフ 5）。テスト名の先頭の数字は、設計書の「変えないこと」の番号。

- [ ] **Step 1: 変更前であることを確かめる。**

```bash
git diff --quiet HEAD -- frontend README.md && test -z "$(git status --porcelain -- frontend README.md)"; echo clean=$?
```

期待: `clean=0`。

- [ ] **Step 2: 共通の手順の「適用」を `N=1` で実行する。** スペックを足すだけなので、今のコードのままで通る。

<!-- patch:task1 -->
```diff
diff --git a/frontend/src/app/record-chart.spec.ts b/frontend/src/app/record-chart.spec.ts
new file mode 100644
index 0000000..34a1e2f
--- /dev/null
+++ b/frontend/src/app/record-chart.spec.ts
@@ -0,0 +1,91 @@
+import { describe, expect, it } from 'vitest';
+import { CoverageRecord, PerfRecord } from './api';
+import { buildCoverageChartModel } from './coverage-chart';
+import { buildPerfChartModel } from './perf-chart';
+
+/** #387: the geometry of both trend charts, fixed by value before they share one function. */
+const base = { projectId: 1, createdByUserId: 1, createdByName: 'u' };
+
+function coverage(id: number, percent: number, createdAt: string): CoverageRecord {
+  return {
+    ...base,
+    id,
+    percent,
+    createdAt,
+    branch: 'main',
+    commitSha: '',
+    note: '',
+    packages: [],
+    packageCount: 0,
+  };
+}
+
+function perf(id: number, medianMs: number, createdAt: string): PerfRecord {
+  return {
+    ...base,
+    id,
+    createdAt,
+    label: `run-${id}`,
+    note: null,
+    source: null,
+    samples: [{ path: '/api/board', medianMs }],
+    sampleCount: 1,
+    medianMsAvg: medianMs,
+  };
+}
+
+// Newest first, two records at the same time, and one time that cannot be parsed (counts as 0).
+const day = '2026-01-02T00:00:00Z';
+
+describe('record charts (#387)', () => {
+  it('18: coverage points, order, clamping and label', () => {
+    const records = [coverage(3, 120, day), coverage(2, 50, day), coverage(1, -5, 'unknown')];
+    expect(buildCoverageChartModel(records)).toEqual({
+      width: 640,
+      height: 160,
+      points: [
+        { id: 1, percent: -5, x: 12, y: 148 },
+        { id: 2, percent: 50, x: 320, y: 80 },
+        { id: 3, percent: 120, x: 628, y: 12 },
+      ],
+      polyline: '12,148 320,80 628,12',
+      ariaLabel: 'カバレッジ推移、3件、最新 100%',
+    });
+    expect(records.map((r) => r.id)).toEqual([3, 2, 1]);
+  });
+
+  it('18: perf points, order, scale by the largest value and label', () => {
+    const records = [perf(3, 50, day), perf(2, 200, day), perf(1, 100, 'unknown')];
+    expect(buildPerfChartModel(records)).toEqual({
+      width: 640,
+      height: 160,
+      points: [
+        { id: 1, medianMsAvg: 100, x: 12, y: 80 },
+        { id: 2, medianMsAvg: 200, x: 320, y: 12 },
+        { id: 3, medianMsAvg: 50, x: 628, y: 114 },
+      ],
+      polyline: '12,80 320,12 628,114',
+      ariaLabel: '計測推移、3件、最新平均 50 ms',
+    });
+    expect(records.map((r) => r.id)).toEqual([3, 2, 1]);
+  });
+
+  it('18: all zero stays on the baseline', () => {
+    const model = buildPerfChartModel([perf(1, 0, day), perf(2, 0, day)]);
+    expect(model?.points.map((p) => p.y)).toEqual([148, 148]);
+  });
+
+  it('18: one record is centred', () => {
+    expect(buildCoverageChartModel([coverage(1, 50, day)])?.points).toEqual([
+      { id: 1, percent: 50, x: 320, y: 80 },
+    ]);
+    expect(buildPerfChartModel([perf(1, 100, day)])?.points).toEqual([
+      { id: 1, medianMsAvg: 100, x: 320, y: 12 },
+    ]);
+  });
+
+  it('18: no record gives no chart', () => {
+    expect(buildCoverageChartModel([])).toBeNull();
+    expect(buildPerfChartModel([])).toBeNull();
+  });
+});
diff --git a/frontend/src/app/record-list-screens.spec.ts b/frontend/src/app/record-list-screens.spec.ts
new file mode 100644
index 0000000..04b27a8
--- /dev/null
+++ b/frontend/src/app/record-list-screens.spec.ts
@@ -0,0 +1,607 @@
+import { Type } from '@angular/core';
+import { TestBed } from '@angular/core/testing';
+import { provideRouter } from '@angular/router';
+import { Subject } from 'rxjs';
+import { afterEach, describe, expect, it, vi } from 'vitest';
+import { Api, CoverageRecord, PerfRecord } from './api';
+import { errorMessage } from './api-error';
+import { CoveragePage } from './coverage';
+import { PerfPage } from './perf';
+import { ProjectSession } from './project-session';
+
+/**
+ * #387: the list, the project-switch reload and the delete of the two record screens, fixed before
+ * they share one implementation. The numbers are those of the design's 「変えないこと」.
+ * Every request gets its own Subject, so an old response can be sent after a newer one (L-1849).
+ */
+type Row = { id: number };
+type Page = CoveragePage | PerfPage;
+type ListResponse = { items: Row[] };
+
+const base = {
+  projectId: 1,
+  createdByUserId: 1,
+  createdByName: 'admin',
+  createdAt: '2026-12-01T09:00:00.000Z',
+};
+
+/** `packageCount` above 0 makes the screen fetch the breakdown. */
+function coverageRow(id: number, packageCount = 0): CoverageRecord {
+  return {
+    ...base,
+    id,
+    percent: 80,
+    branch: 'main',
+    commitSha: '',
+    note: '',
+    packages: [],
+    packageCount,
+  };
+}
+
+/** `samples: []` with a count above 0 makes the screen fetch the samples. */
+function perfRow(id: number, sampleCount = 0): PerfRecord {
+  return {
+    ...base,
+    id,
+    label: `run-${id}`,
+    note: null,
+    source: null,
+    samples: [],
+    sampleCount,
+    medianMsAvg: 100,
+  };
+}
+
+const screens = [
+  {
+    name: 'Coverage',
+    component: CoveragePage as Type<Page>,
+    listName: 'listCoverageRecords',
+    deleteName: 'deleteCoverageRecord',
+    detailName: 'getCoverageRecord',
+    row: (id: number): Row => coverageRow(id),
+  },
+  {
+    name: 'Perf',
+    component: PerfPage as Type<Page>,
+    listName: 'listPerfRecords',
+    deleteName: 'deletePerfRecord',
+    detailName: 'getPerfRecord',
+    row: (id: number): Row => perfRow(id),
+  },
+];
+
+type Screen = (typeof screens)[number];
+
+function mount(screen: Screen) {
+  const lists: Subject<ListResponse>[] = [];
+  const deletes: Subject<void>[] = [];
+  const details: Subject<unknown>[] = [];
+  const next = <T>(into: Subject<T>[]) => {
+    const request = new Subject<T>();
+    into.push(request);
+    return request;
+  };
+  const list = vi.fn((_projectId: number) => next(lists));
+  const remove = vi.fn((_id: number, _projectId: number) => next(deletes));
+  const detail = vi.fn((_id: number, _projectId: number) => next(details));
+  TestBed.configureTestingModule({
+    imports: [screen.component],
+    providers: [
+      provideRouter([]),
+      {
+        provide: Api,
+        useValue: {
+          [screen.listName]: list,
+          [screen.deleteName]: remove,
+          [screen.detailName]: detail,
+        },
+      },
+    ],
+  });
+  const f = TestBed.createComponent(screen.component);
+  const session = TestBed.inject(ProjectSession);
+  session.activeId.set(1);
+  session.bootstrapped.set(true);
+  f.detectChanges();
+  return { f, c: f.componentInstance, session, list, remove, detail, lists, deletes, details };
+}
+
+/** An HttpClient response: one value, then completion. */
+function respond<T>(request: Subject<T>, value: T) {
+  request.next(value);
+  request.complete();
+}
+
+const items = (c: Page) => c.items() as Row[];
+const ids = (c: Page) => items(c).map((r) => r.id);
+/** `remove` takes the screen's own record type; only the id is read. */
+const removeRow = (c: Page, row: Row) => (c.remove as (r: Row) => void).call(c, row);
+const failure = () => new Error('boom');
+
+describe.each(screens)('$name record list (#387)', (screen) => {
+  const rows = (...rowIds: number[]) => ({ items: rowIds.map(screen.row) });
+
+  /** The screen with its first list answered. */
+  function ready(...rowIds: number[]) {
+    const m = mount(screen);
+    respond(m.lists[0], rows(...rowIds));
+    return m;
+  }
+
+  /** Records `loading()` at each `endSwitch()`. */
+  function watchEndSwitch({ c, session }: ReturnType<typeof mount>) {
+    const loadingAtEnd: boolean[] = [];
+    vi.spyOn(session, 'endSwitch').mockImplementation(() => {
+      loadingAtEnd.push(c.loading());
+      session.switching.set(false);
+    });
+    return loadingAtEnd;
+  }
+
+  afterEach(() => {
+    TestBed.resetTestingModule();
+    vi.restoreAllMocks();
+  });
+
+  it('1: load raises loading and clears both messages', () => {
+    const { c } = ready(1);
+    c.error.set('old error');
+    c.actionError.set('old action error');
+    c.load();
+    expect(c.loading()).toBe(true);
+    expect(c.error()).toBe('');
+    expect(c.actionError()).toBe('');
+  });
+
+  it('1: a delete in flight still applies after load', () => {
+    const { c, lists, deletes } = ready(1, 2);
+    removeRow(c, screen.row(1));
+    c.load();
+    expect(c.busyId()).toBe(1);
+    respond(lists[1], rows(1, 2));
+    respond(deletes[0], undefined);
+    expect(ids(c)).toEqual([2]);
+    expect(c.busyId()).toBeNull();
+  });
+
+  it('2: load without a project starts clean, empties the list and leaves the switch open', () => {
+    const { c, session, list } = ready(1);
+    c.error.set('old error');
+    c.actionError.set('old action error');
+    session.switching.set(true);
+    session.activeId.set(null);
+    c.load();
+    expect(list).toHaveBeenCalledTimes(1);
+    expect(c.error()).toBe('');
+    expect(c.actionError()).toBe('');
+    expect(ids(c)).toEqual([]);
+    expect(c.loading()).toBe(false);
+    expect(session.switching()).toBe(true);
+  });
+
+  it('3: load ends the switch before it lowers loading', () => {
+    const m = ready(1);
+    const loadingAtEnd = watchEndSwitch(m);
+    m.c.load();
+    respond(m.lists[1], rows(9));
+    expect(loadingAtEnd).toEqual([true]);
+    expect(ids(m.c)).toEqual([9]);
+    expect(m.c.loading()).toBe(false);
+  });
+
+  it('3: a failed load empties the list and ends the switch while still loading', () => {
+    const m = ready(1);
+    const loadingAtEnd = watchEndSwitch(m);
+    m.c.load();
+    m.lists[1].error(failure());
+    expect(loadingAtEnd).toEqual([true]);
+    expect(ids(m.c)).toEqual([]);
+    expect(m.c.error()).toBe(errorMessage(failure()));
+    expect(m.c.loading()).toBe(false);
+  });
+
+  it('3: a load that completes without a value lowers loading', () => {
+    const { c, lists } = ready(1);
+    c.load();
+    lists[1].complete();
+    expect(c.loading()).toBe(false);
+  });
+
+  it.each([
+    ['success', (request: Subject<ListResponse>) => respond(request, rows(9))],
+    ['failure', (request: Subject<ListResponse>) => request.error(failure())],
+  ])('4: the %s of a superseded load changes nothing', (_name, answer) => {
+    const { c, session, lists } = ready(1);
+    c.load();
+    session.switching.set(true);
+    c.reloadForProjectSwitch();
+    answer(lists[1]);
+    expect(ids(c)).toEqual([1]);
+    expect(c.error()).toBe('');
+    expect(c.loading()).toBe(true);
+    expect(session.switching()).toBe(true);
+  });
+
+  it('5: a reload cancels the previous reload but not a load', () => {
+    const { c, lists } = ready(1);
+    c.load();
+    c.reloadForProjectSwitch();
+    expect(lists[1].observed).toBe(true);
+    c.reloadForProjectSwitch();
+    expect(lists[2].observed).toBe(false);
+    expect(lists[3].observed).toBe(true);
+  });
+
+  it('6: a reload resets messages and the delete, and keeps the rows', () => {
+    const { c, lists, remove } = ready(1, 2);
+    removeRow(c, screen.row(1));
+    c.error.set('old error');
+    c.actionError.set('old action error');
+    c.reloadForProjectSwitch();
+    expect(c.error()).toBe('');
+    expect(c.actionError()).toBe('');
+    expect(c.busyId()).toBeNull();
+    expect(c.loading()).toBe(true);
+    expect(ids(c)).toEqual([1, 2]);
+    respond(lists[1], rows(3));
+    removeRow(c, screen.row(3));
+    expect(remove).toHaveBeenLastCalledWith(3, 1);
+  });
+
+  it('7: a reload without a project starts clean, empties the list and ends the switch', () => {
+    const { c, session, list, lists, deletes } = ready(1);
+    c.reloadForProjectSwitch();
+    removeRow(c, screen.row(1));
+    c.error.set('old error');
+    c.actionError.set('old action error');
+    session.switching.set(true);
+    session.activeId.set(null);
+    c.reloadForProjectSwitch();
+    expect(list).toHaveBeenCalledTimes(2);
+    expect(lists[1].observed).toBe(false);
+    expect(c.error()).toBe('');
+    expect(c.actionError()).toBe('');
+    expect(c.busyId()).toBeNull();
+    expect(ids(c)).toEqual([]);
+    expect(c.loading()).toBe(false);
+    expect(session.switching()).toBe(false);
+    deletes[0].error(failure());
+    expect(c.actionError()).toBe('');
+  });
+
+  it('8: a reload lowers loading before it ends the switch', () => {
+    const m = ready(1);
+    const loadingAtEnd = watchEndSwitch(m);
+    m.c.reloadForProjectSwitch();
+    respond(m.lists[1], rows(9));
+    expect(loadingAtEnd).toEqual([false]);
+    expect(ids(m.c)).toEqual([9]);
+    expect(m.c.loading()).toBe(false);
+  });
+
+  it('8: a failed reload empties the list and ends the switch after loading', () => {
+    const m = ready(1);
+    const loadingAtEnd = watchEndSwitch(m);
+    m.c.reloadForProjectSwitch();
+    m.lists[1].error(failure());
+    expect(loadingAtEnd).toEqual([false]);
+    expect(ids(m.c)).toEqual([]);
+    expect(m.c.error()).toBe(errorMessage(failure()));
+    expect(m.c.loading()).toBe(false);
+  });
+
+  it('8: a reload that completes without a value stays loading', () => {
+    const { c, lists } = ready(1);
+    c.reloadForProjectSwitch();
+    lists[1].complete();
+    expect(c.loading()).toBe(true);
+  });
+
+  it.each([
+    ['success', (request: Subject<ListResponse>) => respond(request, rows(9))],
+    ['failure', (request: Subject<ListResponse>) => request.error(failure())],
+  ])('9: the %s of a reload superseded by load changes nothing', (_name, answer) => {
+    const { c, session, lists } = ready(1);
+    session.switching.set(true);
+    c.reloadForProjectSwitch();
+    c.load();
+    answer(lists[1]);
+    expect(ids(c)).toEqual([1]);
+    expect(c.error()).toBe('');
+    expect(c.loading()).toBe(true);
+    expect(session.switching()).toBe(true);
+  });
+
+  it('10: does not delete while another row is busy', () => {
+    const { c, remove } = ready(1);
+    c.busyId.set(99);
+    removeRow(c, screen.row(1));
+    expect(remove).not.toHaveBeenCalled();
+    expect(c.busyId()).toBe(99);
+  });
+
+  it('10: does not delete during a project switch', () => {
+    const { c, session, remove } = ready(1);
+    session.switching.set(true);
+    removeRow(c, screen.row(1));
+    expect(remove).not.toHaveBeenCalled();
+    expect(c.busyId()).toBeNull();
+  });
+
+  it('10: does not delete without a project', () => {
+    const { c, session, remove } = ready(1);
+    session.activeId.set(null);
+    removeRow(c, screen.row(1));
+    expect(remove).not.toHaveBeenCalled();
+    expect(c.busyId()).toBeNull();
+  });
+
+  it('11: marks the row busy, then drops it and accepts the next delete', () => {
+    const { c, remove, deletes } = ready(1, 2);
+    c.actionError.set('old action error');
+    removeRow(c, screen.row(1));
+    expect(c.busyId()).toBe(1);
+    expect(c.actionError()).toBe('');
+    respond(deletes[0], undefined);
+    expect(ids(c)).toEqual([2]);
+    expect(c.busyId()).toBeNull();
+    removeRow(c, screen.row(2));
+    expect(remove).toHaveBeenLastCalledWith(2, 1);
+  });
+
+  it('12: a failed delete keeps the rows, says why and accepts the next delete', () => {
+    const { c, remove, deletes } = ready(1, 2);
+    removeRow(c, screen.row(1));
+    deletes[0].error(failure());
+    expect(ids(c)).toEqual([1, 2]);
+    expect(c.actionError()).toBe(errorMessage(failure()));
+    expect(c.busyId()).toBeNull();
+    removeRow(c, screen.row(1));
+    expect(remove).toHaveBeenCalledTimes(2);
+  });
+
+  const deleteAnswers: [string, (request: Subject<void>) => void][] = [
+    ['success', (request) => respond(request, undefined)],
+    ['failure', (request) => request.error(failure())],
+  ];
+
+  it.each(deleteAnswers)(
+    '13: the %s of a delete from before the switch changes nothing',
+    (_name, answer) => {
+      const { c, lists, deletes } = ready(1, 2);
+      removeRow(c, screen.row(1));
+      c.reloadForProjectSwitch();
+      respond(lists[1], rows(1, 2));
+      answer(deletes[0]);
+      expect(ids(c)).toEqual([1, 2]);
+      expect(c.actionError()).toBe('');
+    },
+  );
+
+  it.each(deleteAnswers)('13: that %s leaves a newer delete busy', (_name, answer) => {
+    const { c, lists, deletes } = ready(1, 2);
+    removeRow(c, screen.row(1));
+    c.reloadForProjectSwitch();
+    respond(lists[1], rows(1, 2));
+    removeRow(c, screen.row(2));
+    answer(deletes[0]);
+    expect(ids(c)).toEqual([1, 2]);
+    expect(c.actionError()).toBe('');
+    expect(c.busyId()).toBe(2);
+  });
+
+  it('14: destroy cancels a reload', () => {
+    const { f, c, lists } = ready(1);
+    c.reloadForProjectSwitch();
+    f.destroy();
+    expect(lists[1].observed).toBe(false);
+  });
+
+  it.each([
+    ['success', (request: Subject<ListResponse>) => respond(request, rows(9))],
+    ['failure', (request: Subject<ListResponse>) => request.error(failure())],
+  ])('14: the %s of a load after destroy changes nothing', (_name, answer) => {
+    const { f, c, session, lists } = ready(1);
+    c.load();
+    session.switching.set(true);
+    f.destroy();
+    expect(lists[1].observed).toBe(true);
+    answer(lists[1]);
+    expect(ids(c)).toEqual([1]);
+    expect(c.error()).toBe('');
+    expect(c.loading()).toBe(true);
+    expect(session.switching()).toBe(true);
+  });
+
+  it.each(deleteAnswers)(
+    '14: the %s of a delete after destroy changes nothing',
+    (_name, answer) => {
+      const { f, c, deletes } = ready(1);
+      removeRow(c, screen.row(1));
+      f.destroy();
+      expect(deletes[0].observed).toBe(true);
+      answer(deletes[0]);
+      expect(ids(c)).toEqual([1]);
+      expect(c.actionError()).toBe('');
+      expect(c.busyId()).toBe(1);
+    },
+  );
+
+  it('14: ignores project switches after destroy', () => {
+    const { f, session, list } = ready(1);
+    f.destroy();
+    session.viewFromDeepLink(2);
+    expect(list).toHaveBeenCalledTimes(1);
+  });
+
+  it('15: reloads when the project session announces a switch', () => {
+    const { c, session, list, lists } = ready(1);
+    session.viewFromDeepLink(2);
+    expect(list).toHaveBeenLastCalledWith(2);
+    expect(session.switching()).toBe(true);
+    respond(lists[1], rows(9));
+    expect(ids(c)).toEqual([9]);
+    expect(session.switching()).toBe(false);
+  });
+});
+
+const starts: [string, (c: Page) => void][] = [
+  ['load', (c) => c.load()],
+  ['reload', (c) => c.reloadForProjectSwitch()],
+];
+
+/** What a load or a reload drops as it starts, it drops with or without a project. */
+const projects: [string, number | null][] = [
+  ['with a project', 1],
+  ['without a project', null],
+];
+const startsByProject = projects.flatMap(([where, projectId]) =>
+  starts.map(([name, start]) => [`${name} ${where}`, projectId, start] as const),
+);
+
+describe('Coverage breakdown around the record list (#387)', () => {
+  /** Two records with a breakdown; the first one's fetch is left pending. */
+  function ready() {
+    const m = mount(screens[0]);
+    respond(m.lists[0], { items: [coverageRow(1, 1), coverageRow(2, 1)] });
+    return { ...m, c: m.c as CoveragePage };
+  }
+
+  afterEach(() => {
+    TestBed.resetTestingModule();
+    vi.restoreAllMocks();
+  });
+
+  it.each(startsByProject)(
+    '16: %s cancels the breakdown fetch as it starts',
+    (_name, id, start) => {
+      const { c, session, details } = ready();
+      expect(c.breakdownLoading()).toBe(true);
+      session.activeId.set(id);
+      start(c);
+      expect(details[0].observed).toBe(false);
+      expect(c.breakdownLoading()).toBe(false);
+    },
+  );
+
+  it.each(starts)('16: %s picks the breakdown after it ends the switch', (_name, start) => {
+    const { c, session, detail, lists } = ready();
+    const end = vi.spyOn(session, 'endSwitch');
+    detail.mockClear();
+    start(c);
+    respond(lists[1], { items: [coverageRow(3, 1)] });
+    expect(detail).toHaveBeenCalledWith(3, 1);
+    expect(end.mock.invocationCallOrder[0]).toBeLessThan(detail.mock.invocationCallOrder[0]);
+  });
+
+  it('16: destroy cancels the breakdown fetch', () => {
+    const { f, details } = ready();
+    f.destroy();
+    expect(details[0].observed).toBe(false);
+  });
+
+  it('11: picks the next breakdown after the row is gone and while it is still busy', () => {
+    const { c, detail, deletes } = ready();
+    const busyAtPick: (number | null)[] = [];
+    detail.mockImplementation(() => {
+      busyAtPick.push(c.busyId());
+      return new Subject<unknown>();
+    });
+    c.remove(coverageRow(1, 1));
+    respond(deletes[0], undefined);
+    expect(detail).toHaveBeenLastCalledWith(2, 1);
+    expect(busyAtPick).toEqual([1]);
+  });
+});
+
+describe('Perf rows around the record list (#387)', () => {
+  /** Row 1 expanded and row 2 selected, both waiting for their samples. */
+  function ready() {
+    const m = mount(screens[1]);
+    respond(m.lists[0], { items: [perfRow(1, 1), perfRow(2, 1)] });
+    const c = m.c as PerfPage;
+    c.toggleExpand(1);
+    c.toggleSelect(2);
+    return { ...m, c };
+  }
+
+  afterEach(() => {
+    TestBed.resetTestingModule();
+    vi.restoreAllMocks();
+  });
+
+  it.each(projects)('17: load %s keeps the expanded row and the samples', (_name, id) => {
+    const { c, session, details } = ready();
+    session.activeId.set(id);
+    c.load();
+    expect(c.expandedId()).toBe(1);
+    expect(c.selectedIds()).toEqual([2]);
+    expect(c.samplesLoadingIds()).toEqual([1, 2]);
+    expect(details.map((d) => d.observed)).toEqual([true, true]);
+  });
+
+  it.each(projects)('17: a reload %s drops all three', (_name, id) => {
+    const { c, session, details } = ready();
+    session.activeId.set(id);
+    c.reloadForProjectSwitch();
+    expect(c.expandedId()).toBeNull();
+    expect(c.selectedIds()).toEqual([]);
+    expect(c.samplesLoadingIds()).toEqual([]);
+    expect(details.map((d) => d.observed)).toEqual([false, false]);
+  });
+
+  it('17: destroy cancels the sample fetches', () => {
+    const { f, details } = ready();
+    f.destroy();
+    expect(details.map((d) => d.observed)).toEqual([false, false]);
+  });
+
+  it('17: a delete closes and unselects only the deleted row', () => {
+    const { c, deletes } = ready();
+    c.toggleSelect(1);
+    c.remove(perfRow(2));
+    respond(deletes[0], undefined);
+    expect(c.expandedId()).toBe(1);
+    expect(c.selectedIds()).toEqual([1]);
+    c.remove(perfRow(1));
+    respond(deletes[1], undefined);
+    expect(c.expandedId()).toBeNull();
+    expect(c.selectedIds()).toEqual([]);
+  });
+
+  it('11: closes the deleted row after it is gone and while it is still busy', () => {
+    const { c, deletes } = ready();
+    const seen: unknown[] = [];
+    const set = c.expandedId.set.bind(c.expandedId);
+    vi.spyOn(c.expandedId, 'set').mockImplementation((value) => {
+      seen.push([c.busyId(), c.items().map((r) => r.id)]);
+      set(value);
+    });
+    c.remove(perfRow(1));
+    respond(deletes[0], undefined);
+    expect(seen).toEqual([[1, [2]]]);
+  });
+
+  it('12: a failed delete keeps the expanded row and the selection', () => {
+    const { c, deletes } = ready();
+    c.toggleSelect(1);
+    c.remove(perfRow(1));
+    deletes[0].error(failure());
+    expect(c.expandedId()).toBe(1);
+    expect(c.selectedIds()).toEqual([2, 1]);
+  });
+
+  it('13: a delete from before the switch keeps the new expanded row and selection', () => {
+    const { c, lists, deletes } = ready();
+    c.remove(perfRow(1));
+    c.reloadForProjectSwitch();
+    respond(lists[1], { items: [perfRow(1, 1), perfRow(2, 1)] });
+    c.toggleExpand(1);
+    c.toggleSelect(1);
+    respond(deletes[0], undefined);
+    expect(c.expandedId()).toBe(1);
+    expect(c.selectedIds()).toEqual([1]);
+  });
+});
```

- [ ] **Step 3: 共通の手順の「検証」を実行する。** 期待: 197 ファイル / 2659 件がすべて通る。
- [ ] **Step 4: 共通の手順の「保存」を `N=1` で実行する。** 期待: tree は `20a471bc2fab259d43c1cc35278b5d652194fe00`。
- [ ] **Step 5: 変更前のコードに変異を当てる。** 「変異の道具」の手順を `side=before`、`N=1` で実行する。期待: `期待どおりでない: []`。落ちない変異があれば、テストを直してから Step 3 からやり直し、下の tree の値は新しい値に読み替える。
- [ ] **Step 6: 共通の手順の「戻りの確認」を `N=1` で実行する。**

---

### Task 2: グラフの座標を `buildRecordChart` にまとめる

**Files:**
- Create: `frontend/src/app/record-chart.ts`
- Modify: `frontend/src/app/coverage-chart.ts`、`frontend/src/app/perf-chart.ts`

**Interfaces:**
- Consumes: Task 1 の `record-chart.spec.ts`。
- Produces: `buildRecordChart<T extends RecordChartRow>(records: readonly T[], heightRatio: (record: T) => number): RecordChartGeometry<T> | null`。`buildCoverageChartModel`・`buildPerfChartModel` と型は今のまま。

- [ ] **Step 1: 共通の手順の「適用」を `N=2` で実行する。**

<!-- patch:task2 -->
```diff
diff --git a/frontend/src/app/coverage-chart.ts b/frontend/src/app/coverage-chart.ts
index 2ae0bd7..708b083 100644
--- a/frontend/src/app/coverage-chart.ts
+++ b/frontend/src/app/coverage-chart.ts
@@ -1,4 +1,5 @@
 import { CoverageRecord } from './api';
+import { buildRecordChart } from './record-chart';
 
 export type CoverageChartPoint = {
   id: number;
@@ -15,33 +16,20 @@ export type CoverageChartModel = {
   ariaLabel: string;
 };
 
-const WIDTH = 640;
-const HEIGHT = 160;
-const PAD_X = 12;
-const PAD_Y = 12;
-
-/** Pure chart geometry from coverage records (API order may be newest-first). */
+/** Coverage chart: the Y axis is fixed to 0-100. */
 export function buildCoverageChartModel(records: CoverageRecord[]): CoverageChartModel | null {
-  if (!records.length) return null;
-  const asc = [...records].sort((a, b) => {
-    const ta = Date.parse(a.createdAt) || 0;
-    const tb = Date.parse(b.createdAt) || 0;
-    if (ta !== tb) return ta - tb;
-    return a.id - b.id;
-  });
-  const n = asc.length;
-  const innerW = WIDTH - PAD_X * 2;
-  const innerH = HEIGHT - PAD_Y * 2;
-  const points: CoverageChartPoint[] = asc.map((row, i) => {
-    const x = n === 1 ? WIDTH / 2 : PAD_X + (innerW * i) / (n - 1);
-    const clamped = Math.min(100, Math.max(0, row.percent));
-    const y = PAD_Y + innerH * (1 - clamped / 100);
-    return { id: row.id, percent: row.percent, x, y };
-  });
-  const polyline = points.map((p) => `${p.x},${p.y}`).join(' ');
-  const latest = asc[asc.length - 1];
-  const ariaLabel = `カバレッジ推移、${n}件、最新 ${formatPercent(latest.percent)}%`;
-  return { width: WIDTH, height: HEIGHT, points, polyline, ariaLabel };
+  const chart = buildRecordChart(records, (row) => Math.min(100, Math.max(0, row.percent)) / 100);
+  if (!chart) return null;
+  const points: CoverageChartPoint[] = chart.rows.map(({ record, x, y }) => ({
+    id: record.id,
+    percent: record.percent,
+    x,
+    y,
+  }));
+  const latest = chart.rows[chart.rows.length - 1].record;
+  const ariaLabel = `カバレッジ推移、${records.length}件、最新 ${formatPercent(latest.percent)}%`;
+  const { width, height, polyline } = chart;
+  return { width, height, points, polyline, ariaLabel };
 }
 
 function formatPercent(p: number): string {
diff --git a/frontend/src/app/perf-chart.ts b/frontend/src/app/perf-chart.ts
index 9df8e42..cbcf50b 100644
--- a/frontend/src/app/perf-chart.ts
+++ b/frontend/src/app/perf-chart.ts
@@ -1,4 +1,5 @@
 import { PerfRecord } from './api';
+import { buildRecordChart } from './record-chart';
 
 export type PerfChartPoint = {
   id: number;
@@ -15,11 +16,6 @@ export type PerfChartModel = {
   ariaLabel: string;
 };
 
-const WIDTH = 640;
-const HEIGHT = 160;
-const PAD_X = 12;
-const PAD_Y = 12;
-
 /** Average of sample medianMs for one run, rounded to integer ms. Prefers list summary when samples empty. */
 export function averageMedianMs(record: PerfRecord): number {
   const samples = record.samples ?? [];
@@ -34,29 +30,20 @@ export function averageMedianMs(record: PerfRecord): number {
   return Math.round(sum / samples.length);
 }
 
-/** Pure chart geometry from perf records (API order may be newest-first). */
+/** Perf chart: the Y axis goes up to the largest average. */
 export function buildPerfChartModel(records: PerfRecord[]): PerfChartModel | null {
-  if (!records.length) return null;
-  const asc = [...records].sort((a, b) => {
-    const ta = Date.parse(a.createdAt) || 0;
-    const tb = Date.parse(b.createdAt) || 0;
-    if (ta !== tb) return ta - tb;
-    return a.id - b.id;
-  });
-  const values = asc.map(averageMedianMs);
-  const maxY = Math.max(0, ...values);
+  const maxY = Math.max(0, ...records.map(averageMedianMs));
   const scaleMax = maxY === 0 ? 1 : maxY;
-  const n = asc.length;
-  const innerW = WIDTH - PAD_X * 2;
-  const innerH = HEIGHT - PAD_Y * 2;
-  const points: PerfChartPoint[] = asc.map((row, i) => {
-    const x = n === 1 ? WIDTH / 2 : PAD_X + (innerW * i) / (n - 1);
-    const v = values[i];
-    const y = PAD_Y + innerH * (1 - v / scaleMax);
-    return { id: row.id, medianMsAvg: v, x, y };
-  });
-  const polyline = points.map((p) => `${p.x},${p.y}`).join(' ');
+  const chart = buildRecordChart(records, (row) => averageMedianMs(row) / scaleMax);
+  if (!chart) return null;
+  const points: PerfChartPoint[] = chart.rows.map(({ record, x, y }) => ({
+    id: record.id,
+    medianMsAvg: averageMedianMs(record),
+    x,
+    y,
+  }));
   const latest = points[points.length - 1];
-  const ariaLabel = `計測推移、${n}件、最新平均 ${latest.medianMsAvg} ms`;
-  return { width: WIDTH, height: HEIGHT, points, polyline, ariaLabel };
+  const ariaLabel = `計測推移、${records.length}件、最新平均 ${latest.medianMsAvg} ms`;
+  const { width, height, polyline } = chart;
+  return { width, height, points, polyline, ariaLabel };
 }
diff --git a/frontend/src/app/record-chart.ts b/frontend/src/app/record-chart.ts
new file mode 100644
index 0000000..26c73c5
--- /dev/null
+++ b/frontend/src/app/record-chart.ts
@@ -0,0 +1,41 @@
+export type RecordChartRow = { id: number; createdAt: string };
+
+export type RecordChartGeometry<T> = {
+  width: number;
+  height: number;
+  /** Ascending by creation time, then id. */
+  rows: { record: T; x: number; y: number }[];
+  polyline: string;
+};
+
+const WIDTH = 640;
+const HEIGHT = 160;
+const PAD_X = 12;
+const PAD_Y = 12;
+
+/**
+ * Pure geometry of a trend chart over records (API order may be newest-first).
+ * `heightRatio` gives one record's height from 0 to 1. Null when there is no record.
+ */
+export function buildRecordChart<T extends RecordChartRow>(
+  records: readonly T[],
+  heightRatio: (record: T) => number,
+): RecordChartGeometry<T> | null {
+  if (!records.length) return null;
+  const asc = [...records].sort((a, b) => {
+    const ta = Date.parse(a.createdAt) || 0;
+    const tb = Date.parse(b.createdAt) || 0;
+    if (ta !== tb) return ta - tb;
+    return a.id - b.id;
+  });
+  const n = asc.length;
+  const innerW = WIDTH - PAD_X * 2;
+  const innerH = HEIGHT - PAD_Y * 2;
+  const rows = asc.map((record, i) => {
+    const x = n === 1 ? WIDTH / 2 : PAD_X + (innerW * i) / (n - 1);
+    const y = PAD_Y + innerH * (1 - heightRatio(record));
+    return { record, x, y };
+  });
+  const polyline = rows.map((p) => `${p.x},${p.y}`).join(' ');
+  return { width: WIDTH, height: HEIGHT, rows, polyline };
+}
```

- [ ] **Step 2: 共通の手順の「検証」を実行する。** 期待: 197 ファイル / 2659 件。
- [ ] **Step 3: 共通の手順の「保存」を `N=2` で実行する。** 期待: tree は `56d301ce0734b8f4f4d72ab8b94ea068313977e0`。

---

### Task 3: 一覧の状態と処理を `ProjectRecordList` に移す

**Files:**
- Create: `frontend/src/app/project-record-list.ts`
- Modify: `frontend/src/app/coverage.ts`、`frontend/src/app/perf.ts`

**Interfaces:**
- Consumes: `bindProjectSwitchReload`、`ProjectSession`、`errorMessage`、Task 1 の `record-list-screens.spec.ts`。
- Produces: `ProjectRecordList<T>`（`projectSwitching`、`items`、`loading`、`error`、`actionError`、`busyId`、`pageBusy`、`start()`、`load()`、`reloadForProjectSwitch()`、`remove(record)`）。画面は同じ名前の別名と委譲を持つ。

- [ ] **Step 1: 共通の手順の「適用」を `N=3` で実行する。**

<!-- patch:task3 -->
```diff
diff --git a/frontend/src/app/coverage.ts b/frontend/src/app/coverage.ts
index 502c762..3364035 100644
--- a/frontend/src/app/coverage.ts
+++ b/frontend/src/app/coverage.ts
@@ -10,11 +10,11 @@ import {
   ChangeDetectionStrategy,
 } from '@angular/core';
 import { RouterLink } from '@angular/router';
-import { Subscription, finalize } from 'rxjs';
+import { Subscription } from 'rxjs';
 import { Api, CoverageRecord } from './api';
 import { errorMessage } from './api-error';
+import { ProjectRecordList } from './project-record-list';
 import { ProjectSession } from './project-session';
-import { bindProjectSwitchReload } from './project-switch-reload';
 import { buildCoverageChartModel } from './coverage-chart';
 import {
   hasBreakdown,
@@ -37,14 +37,25 @@ export class CoveragePage implements OnInit {
   private readonly projectSession = inject(ProjectSession);
   private readonly destroyRef = inject(DestroyRef);
 
-  readonly projectSwitching = computed(() => this.projectSession.switching());
-  readonly items = signal<CoverageRecord[]>([]);
-  readonly loading = signal(true);
-  readonly error = signal('');
-  readonly actionError = signal('');
-  readonly busyId = signal<number | null>(null);
+  private readonly list = new ProjectRecordList<CoverageRecord>({
+    projectSession: this.projectSession,
+    destroyRef: this.destroyRef,
+    list: (projectId) => this.api.listCoverageRecords(projectId),
+    remove: (id, projectId) => this.api.deleteCoverageRecord(id, projectId),
+    onLoadStart: () => this.cancelBreakdownFetch(),
+    onSwitchReloadStart: () => this.cancelBreakdownFetch(),
+    onLoaded: () => this.ensureBreakdownForCurrent(),
+    onRemoved: () => this.ensureBreakdownForCurrent(),
+  });
+
+  readonly projectSwitching = this.list.projectSwitching;
+  readonly items = this.list.items;
+  readonly loading = this.list.loading;
+  readonly error = this.list.error;
+  readonly actionError = this.list.actionError;
+  readonly busyId = this.list.busyId;
   readonly breakdownLoading = signal(false);
-  readonly pageBusy = computed(() => this.busyId() !== null || this.projectSwitching());
+  readonly pageBusy = this.list.pageBusy;
   readonly chart = computed(() => {
     if (this.loading() || this.error() || this.projectSession.activeId() == null) return null;
     return buildCoverageChartModel(this.items());
@@ -65,25 +76,14 @@ export class CoveragePage implements OnInit {
     return picked;
   });
 
-  private loadGeneration = 0;
   private breakdownGeneration = 0;
-  private actionGeneration = 0;
-  private projectSwitchSub?: Subscription;
   private breakdownSub?: Subscription;
-  private actionLocked = false;
 
   ngOnInit() {
-    this.load();
-    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
-      this.reloadForProjectSwitch(),
-    );
+    this.list.start();
     this.destroyRef.onDestroy(() => {
-      this.projectSwitchSub?.unsubscribe();
       this.breakdownSub?.unsubscribe();
-      this.loadGeneration++;
       this.breakdownGeneration++;
-      this.actionGeneration++;
-      this.actionLocked = false;
     });
   }
 
@@ -94,74 +94,12 @@ export class CoveragePage implements OnInit {
   }
 
   load() {
-    this.cancelBreakdownFetch();
-    const generation = ++this.loadGeneration;
-    this.loading.set(true);
-    this.error.set('');
-    this.actionError.set('');
-    const projectId = this.projectSession.activeId();
-    if (projectId == null) {
-      this.items.set([]);
-      this.loading.set(false);
-      return;
-    }
-    this.api
-      .listCoverageRecords(projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.loadGeneration) this.loading.set(false);
-        }),
-      )
-      .subscribe({
-        next: (res) => {
-          if (generation !== this.loadGeneration) return;
-          this.items.set(res.items ?? []);
-          this.projectSession.endSwitch();
-          this.ensureBreakdownForCurrent();
-        },
-        error: (err) => {
-          if (generation !== this.loadGeneration) return;
-          this.items.set([]);
-          this.error.set(errorMessage(err));
-          this.projectSession.endSwitch();
-        },
-      });
+    this.list.load();
   }
 
   /** @internal project-switch reload with stale-response protection. */
   reloadForProjectSwitch() {
-    this.projectSwitchSub?.unsubscribe();
-    this.cancelBreakdownFetch();
-    const generation = ++this.loadGeneration;
-    ++this.actionGeneration;
-    this.busyId.set(null);
-    this.actionLocked = false;
-    this.loading.set(true);
-    this.error.set('');
-    this.actionError.set('');
-    const projectId = this.projectSession.activeId();
-    if (projectId == null) {
-      this.items.set([]);
-      this.loading.set(false);
-      this.projectSession.endSwitch();
-      return;
-    }
-    this.projectSwitchSub = this.api.listCoverageRecords(projectId).subscribe({
-      next: (res) => {
-        if (generation !== this.loadGeneration) return;
-        this.items.set(res.items ?? []);
-        this.loading.set(false);
-        this.projectSession.endSwitch();
-        this.ensureBreakdownForCurrent();
-      },
-      error: (err) => {
-        if (generation !== this.loadGeneration) return;
-        this.items.set([]);
-        this.error.set(errorMessage(err));
-        this.loading.set(false);
-        this.projectSession.endSwitch();
-      },
-    });
+    this.list.reloadForProjectSwitch();
   }
 
   selectRecord(id: number) {
@@ -230,33 +168,6 @@ export class CoveragePage implements OnInit {
   }
 
   remove(record: CoverageRecord) {
-    if (this.actionLocked || this.pageBusy()) return;
-    const projectId = this.projectSession.activeId();
-    if (projectId == null) return;
-    const generation = ++this.actionGeneration;
-    this.actionLocked = true;
-    this.busyId.set(record.id);
-    this.actionError.set('');
-    this.api
-      .deleteCoverageRecord(record.id, projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.actionGeneration) {
-            this.actionLocked = false;
-            this.busyId.set(null);
-          }
-        }),
-      )
-      .subscribe({
-        next: () => {
-          if (generation !== this.actionGeneration) return;
-          this.items.update((rows) => rows.filter((row) => row.id !== record.id));
-          this.ensureBreakdownForCurrent();
-        },
-        error: (err) => {
-          if (generation !== this.actionGeneration) return;
-          this.actionError.set(errorMessage(err));
-        },
-      });
+    this.list.remove(record);
   }
 }
diff --git a/frontend/src/app/perf.ts b/frontend/src/app/perf.ts
index 40d038e..8c414cf 100644
--- a/frontend/src/app/perf.ts
+++ b/frontend/src/app/perf.ts
@@ -10,13 +10,13 @@ import {
   ChangeDetectionStrategy,
 } from '@angular/core';
 import { RouterLink } from '@angular/router';
-import { Subscription, finalize } from 'rxjs';
+import { Subscription } from 'rxjs';
 import { Api, PerfRecord } from './api';
 import { errorMessage } from './api-error';
 import { buildPerfChartModel } from './perf-chart';
 import { buildPerfCompare, orderPerfComparePair } from './perf-compare';
+import { ProjectRecordList } from './project-record-list';
 import { ProjectSession } from './project-session';
-import { bindProjectSwitchReload } from './project-switch-reload';
 
 const PERF_TIME_FORMAT = 'yyyy/MM/dd HH:mm';
 
@@ -32,13 +32,29 @@ export class PerfPage implements OnInit {
   private readonly projectSession = inject(ProjectSession);
   private readonly destroyRef = inject(DestroyRef);
 
-  readonly projectSwitching = computed(() => this.projectSession.switching());
-  readonly items = signal<PerfRecord[]>([]);
-  readonly loading = signal(true);
-  readonly error = signal('');
-  readonly actionError = signal('');
-  readonly busyId = signal<number | null>(null);
-  readonly pageBusy = computed(() => this.busyId() !== null || this.projectSwitching());
+  private readonly list = new ProjectRecordList<PerfRecord>({
+    projectSession: this.projectSession,
+    destroyRef: this.destroyRef,
+    list: (projectId) => this.api.listPerfRecords(projectId),
+    remove: (id, projectId) => this.api.deletePerfRecord(id, projectId),
+    onSwitchReloadStart: () => {
+      this.expandedId.set(null);
+      this.selectedIds.set([]);
+      this.cancelAllSamplesFetches();
+    },
+    onRemoved: (record) => {
+      if (this.expandedId() === record.id) this.expandedId.set(null);
+      this.selectedIds.update((ids) => ids.filter((x) => x !== record.id));
+    },
+  });
+
+  readonly projectSwitching = this.list.projectSwitching;
+  readonly items = this.list.items;
+  readonly loading = this.list.loading;
+  readonly error = this.list.error;
+  readonly actionError = this.list.actionError;
+  readonly busyId = this.list.busyId;
+  readonly pageBusy = this.list.pageBusy;
   readonly expandedId = signal<number | null>(null);
   readonly selectedIds = signal<number[]>([]);
   readonly samplesLoadingIds = signal<number[]>([]);
@@ -73,94 +89,20 @@ export class PerfPage implements OnInit {
     return row;
   });
 
-  private loadGeneration = 0;
-  private actionGeneration = 0;
   private samplesGenById = new Map<number, number>();
   private samplesSubs = new Map<number, Subscription>();
-  private projectSwitchSub?: Subscription;
-  private actionLocked = false;
 
   ngOnInit() {
-    this.load();
-    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
-      this.reloadForProjectSwitch(),
-    );
-    this.destroyRef.onDestroy(() => {
-      this.projectSwitchSub?.unsubscribe();
-      this.cancelAllSamplesFetches();
-      this.loadGeneration++;
-      this.actionGeneration++;
-      this.actionLocked = false;
-    });
+    this.list.start();
+    this.destroyRef.onDestroy(() => this.cancelAllSamplesFetches());
   }
 
   load() {
-    const generation = ++this.loadGeneration;
-    this.loading.set(true);
-    this.error.set('');
-    this.actionError.set('');
-    const projectId = this.projectSession.activeId();
-    if (projectId == null) {
-      this.items.set([]);
-      this.loading.set(false);
-      return;
-    }
-    this.api
-      .listPerfRecords(projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.loadGeneration) this.loading.set(false);
-        }),
-      )
-      .subscribe({
-        next: (res) => {
-          if (generation !== this.loadGeneration) return;
-          this.items.set(res.items ?? []);
-          this.projectSession.endSwitch();
-        },
-        error: (err) => {
-          if (generation !== this.loadGeneration) return;
-          this.items.set([]);
-          this.error.set(errorMessage(err));
-          this.projectSession.endSwitch();
-        },
-      });
+    this.list.load();
   }
 
   reloadForProjectSwitch() {
-    this.projectSwitchSub?.unsubscribe();
-    const generation = ++this.loadGeneration;
-    ++this.actionGeneration;
-    this.busyId.set(null);
-    this.actionLocked = false;
-    this.expandedId.set(null);
-    this.selectedIds.set([]);
-    this.cancelAllSamplesFetches();
-    this.loading.set(true);
-    this.error.set('');
-    this.actionError.set('');
-    const projectId = this.projectSession.activeId();
-    if (projectId == null) {
-      this.items.set([]);
-      this.loading.set(false);
-      this.projectSession.endSwitch();
-      return;
-    }
-    this.projectSwitchSub = this.api.listPerfRecords(projectId).subscribe({
-      next: (res) => {
-        if (generation !== this.loadGeneration) return;
-        this.items.set(res.items ?? []);
-        this.loading.set(false);
-        this.projectSession.endSwitch();
-      },
-      error: (err) => {
-        if (generation !== this.loadGeneration) return;
-        this.items.set([]);
-        this.error.set(errorMessage(err));
-        this.loading.set(false);
-        this.projectSession.endSwitch();
-      },
-    });
+    this.list.reloadForProjectSwitch();
   }
 
   toggleExpand(id: number) {
@@ -243,35 +185,7 @@ export class PerfPage implements OnInit {
   }
 
   remove(record: PerfRecord) {
-    if (this.actionLocked || this.pageBusy()) return;
-    const projectId = this.projectSession.activeId();
-    if (projectId == null) return;
-    const generation = ++this.actionGeneration;
-    this.actionLocked = true;
-    this.busyId.set(record.id);
-    this.actionError.set('');
-    this.api
-      .deletePerfRecord(record.id, projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.actionGeneration) {
-            this.actionLocked = false;
-            this.busyId.set(null);
-          }
-        }),
-      )
-      .subscribe({
-        next: () => {
-          if (generation !== this.actionGeneration) return;
-          this.items.update((rows) => rows.filter((row) => row.id !== record.id));
-          if (this.expandedId() === record.id) this.expandedId.set(null);
-          this.selectedIds.update((ids) => ids.filter((x) => x !== record.id));
-        },
-        error: (err) => {
-          if (generation !== this.actionGeneration) return;
-          this.actionError.set(errorMessage(err));
-        },
-      });
+    this.list.remove(record);
   }
 }
 
diff --git a/frontend/src/app/project-record-list.ts b/frontend/src/app/project-record-list.ts
new file mode 100644
index 0000000..1b5b9d5
--- /dev/null
+++ b/frontend/src/app/project-record-list.ts
@@ -0,0 +1,157 @@
+import { computed, DestroyRef, signal } from '@angular/core';
+import { finalize, Observable, Subscription } from 'rxjs';
+import { errorMessage } from './api-error';
+import { ProjectSession } from './project-session';
+import { bindProjectSwitchReload } from './project-switch-reload';
+
+export type ProjectRecordListDeps<T extends { id: number }> = {
+  projectSession: ProjectSession;
+  destroyRef: DestroyRef;
+  list: (projectId: number) => Observable<{ items: T[] }>;
+  remove: (id: number, projectId: number) => Observable<unknown>;
+  /** Runs first in `load`. */
+  onLoadStart?: () => void;
+  /** Runs first in the project-switch reload. */
+  onSwitchReloadStart?: () => void;
+  /** Runs when a list arrives, after `endSwitch()`. */
+  onLoaded?: () => void;
+  /** Runs after a deleted row has left the list, while it is still busy. */
+  onRemoved?: (record: T) => void;
+};
+
+/**
+ * What the coverage and perf screens share: the active project's records, loading them again on a
+ * project switch, and deleting one.
+ */
+export class ProjectRecordList<T extends { id: number }> {
+  readonly projectSwitching = computed(() => this.deps.projectSession.switching());
+  readonly items = signal<T[]>([]);
+  readonly loading = signal(true);
+  readonly error = signal('');
+  readonly actionError = signal('');
+  readonly busyId = signal<number | null>(null);
+  readonly pageBusy = computed(() => this.busyId() !== null || this.projectSwitching());
+
+  private loadGeneration = 0;
+  private actionGeneration = 0;
+  private projectSwitchSub?: Subscription;
+  private actionLocked = false;
+
+  constructor(private readonly deps: ProjectRecordListDeps<T>) {}
+
+  /** Loads the list and follows project switches until the screen is destroyed. */
+  start() {
+    const { projectSession, destroyRef } = this.deps;
+    this.load();
+    bindProjectSwitchReload(projectSession, destroyRef, () => this.reloadForProjectSwitch());
+    destroyRef.onDestroy(() => {
+      this.projectSwitchSub?.unsubscribe();
+      this.loadGeneration++;
+      this.actionGeneration++;
+      this.actionLocked = false;
+    });
+  }
+
+  load() {
+    const { projectSession, list, onLoadStart, onLoaded } = this.deps;
+    onLoadStart?.();
+    const generation = ++this.loadGeneration;
+    this.loading.set(true);
+    this.error.set('');
+    this.actionError.set('');
+    const projectId = projectSession.activeId();
+    if (projectId == null) {
+      this.items.set([]);
+      this.loading.set(false);
+      return;
+    }
+    list(projectId)
+      .pipe(
+        finalize(() => {
+          if (generation === this.loadGeneration) this.loading.set(false);
+        }),
+      )
+      .subscribe({
+        next: (res) => {
+          if (generation !== this.loadGeneration) return;
+          this.items.set(res.items ?? []);
+          projectSession.endSwitch();
+          onLoaded?.();
+        },
+        error: (err) => {
+          if (generation !== this.loadGeneration) return;
+          this.items.set([]);
+          this.error.set(errorMessage(err));
+          projectSession.endSwitch();
+        },
+      });
+  }
+
+  /** Project-switch reload with stale-response protection. */
+  reloadForProjectSwitch() {
+    const { projectSession, list, onSwitchReloadStart, onLoaded } = this.deps;
+    this.projectSwitchSub?.unsubscribe();
+    onSwitchReloadStart?.();
+    const generation = ++this.loadGeneration;
+    ++this.actionGeneration;
+    this.busyId.set(null);
+    this.actionLocked = false;
+    this.loading.set(true);
+    this.error.set('');
+    this.actionError.set('');
+    const projectId = projectSession.activeId();
+    if (projectId == null) {
+      this.items.set([]);
+      this.loading.set(false);
+      projectSession.endSwitch();
+      return;
+    }
+    this.projectSwitchSub = list(projectId).subscribe({
+      next: (res) => {
+        if (generation !== this.loadGeneration) return;
+        this.items.set(res.items ?? []);
+        this.loading.set(false);
+        projectSession.endSwitch();
+        onLoaded?.();
+      },
+      error: (err) => {
+        if (generation !== this.loadGeneration) return;
+        this.items.set([]);
+        this.error.set(errorMessage(err));
+        this.loading.set(false);
+        projectSession.endSwitch();
+      },
+    });
+  }
+
+  remove(record: T) {
+    if (this.actionLocked || this.pageBusy()) return;
+    const { projectSession, remove, onRemoved } = this.deps;
+    const projectId = projectSession.activeId();
+    if (projectId == null) return;
+    const generation = ++this.actionGeneration;
+    this.actionLocked = true;
+    this.busyId.set(record.id);
+    this.actionError.set('');
+    remove(record.id, projectId)
+      .pipe(
+        finalize(() => {
+          if (generation === this.actionGeneration) {
+            this.actionLocked = false;
+            this.busyId.set(null);
+          }
+        }),
+      )
+      .subscribe({
+        next: () => {
+          if (generation !== this.actionGeneration) return;
+          this.items.update((rows) => rows.filter((row) => row.id !== record.id));
+          onRemoved?.(record);
+        },
+        error: (err) => {
+          if (generation !== this.actionGeneration) return;
+          this.actionError.set(errorMessage(err));
+        },
+      });
+  }
+}
```

- [ ] **Step 2: 共通の手順の「検証」を実行する。** 期待: 197 ファイル / 2659 件。
- [ ] **Step 3: 共通の手順の「保存」を `N=3` で実行する。** 期待: tree は `daa779dd85675528f070f6d56050bc142f5d273a`。
- [ ] **Step 4: 変更後のコードに変異を当てる。** 「変異の道具」の手順を `side=after`、`N=3` で実行する。期待: `期待どおりでない: []`。
- [ ] **Step 5: 共通の手順の「戻りの確認」を `N=3` で実行する。**

---

### Task 4: README と全体の確認

**Files:**
- Modify: `README.md`（構成の説明に 2 行）

- [ ] **Step 1: 共通の手順の「適用」を `N=4` で実行する。**

<!-- patch:task4 -->
```diff
diff --git a/README.md b/README.md
index af65b10..ecc96a0 100644
--- a/README.md
+++ b/README.md
@@ -144,6 +144,8 @@ frontend/src/app/
   board.ts/html/css     ボードの表示と操作（列追加の処理など）
   add-*-panel.ts/html  追加フォームの表示（列はボード、アイテムはボードとバックログ）
   add-item-draft.ts    ボード・バックログのアイテム追加の状態と作成の処理
+  project-record-list.ts  カバレッジ・性能の記録の一覧の読み込み・読み直し・削除
+  record-chart.ts      カバレッジ・性能の記録の推移グラフの座標
   column-drag.directive.ts  列の並べ替え操作
   command-menu*.ts     ボード・バックログのコマンドメニューと、3画面で使うメニューの一覧
   item-copy-actions.ts ボード・バックログのリンクのコピーとコマンドメニューの生成
```

- [ ] **Step 2: 共通の手順の「検証」を実行する。** 期待: 197 ファイル / 2659 件。
- [ ] **Step 3: 共通の手順の「保存」を `N=4` で実行する。** 期待: tree は `a9e9b3a26984a87670d0ea276e1a022ec36ab849`。
- [ ] **Step 4: 4 つの差分を順に当てると最後の tree になること、既存のスペックを変えていないことを確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c387; rm -f $C/idx2
GIT_INDEX_FILE=$C/idx2 git read-tree HEAD
for n in 1 2 3 4; do GIT_INDEX_FILE=$C/idx2 git apply --cached $C/task$n.diff || echo NG task$n; done
test "$(GIT_INDEX_FILE=$C/idx2 git write-tree)" = "$(cat $C/task4.tree)"; echo same=$?
git diff --quiet HEAD -- frontend/src/app/{coverage,perf,coverage-chart,perf-chart}.spec.ts 'frontend/src/app/*.html' 'frontend/src/app/*.css'; echo untouched=$?
git diff --check 'HEAD^{tree}' "$(cat $C/task4.tree)"; echo check=$?
git status --short
```

期待: `same=0`、`untouched=0`、`check=0`。`git status --short` は、変更が `README.md`・`coverage.ts`・`perf.ts`・`coverage-chart.ts`・`perf-chart.ts`、未追跡が `project-record-list.ts`・`record-chart.ts`・2 つのスペックと、この設計書・プランだけ。
