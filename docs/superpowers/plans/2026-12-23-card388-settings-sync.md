# ヘッダーメニューと一覧の絞り込みの設定の同期処理を共通にする Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `header-menu-session.ts` と `list-filter-session.ts` の読み込みと保存の処理を `WorkspaceSettingSync` にまとめる（振る舞いは変えない）。

**Architecture:** 先に、設計書の「変えないこと」を今のコードで通るテストで固定する。そのあと、ヘッダーメニュー、一覧の絞り込みの順に 1 つずつ置き換える。同じ変異を置き換えの前後の写しに当て、狙ったテストが落ちることを確かめる。

**Tech Stack:** Angular 22、RxJS、Vitest。依存の追加とダウンロードはしない。

設計書: `docs/superpowers/specs/2026-12-23-card388-settings-sync-design.md`（差の扱い・触らない場所はこちらが正）。

## Global Constraints

- 2 つのセッションの公開している名前と型、`providedIn: 'root'`、失敗の文言は変えない。
- `header-menu-session.spec.ts`・`list-filter-session.spec.ts` を含め、今あるスペックは変えない。
- 分岐・比較・呼び出し・判定の順は変えない（例外は設計書の「変わること」だけ）。`errorMessage(error) || saveFailure` の形は変えない。
- 道具と出力は `C=/private/tmp/claude-501/s/584194714422/scratchpad/c388` に置き、リポジトリに入れない。
- コマンドはリポジトリのルートから始める。1 つのコードの塊を 1 回の呼び出しで実行する（`cd` を次の呼び出しに持ち越さない）。出力先は実行の前に消し、成否は終了コードと件数で見る。テストと変異は同時に複数走らせない。
- コミット・push・stash はしない。`git checkout` でファイルを戻さない。
- Task 1〜4 がそれぞれ 1 つのコミットの単位。
- コードは、各 Task の diff を `git apply` で当てる（diff はこの文書から取り出す）。
- 型の検査の TS6133 は元からある（app 7 件、spec 15 件）。このため `tsc` は終了コード 2 になるので、件数と他のエラーが 0 件であることで判定する。使われていない引数がなくなるので、件数は Task 2 と 3 で 1 件ずつ減る。
- ビルドの CSS の予算の警告（board.css、item-detail.css）は元からある。
- 気をつける知見: L-040、L-296、L-309、L-311、L-1332、L-1849、L-7600、L-7767。

このプランの diff・テストの件数・tree の値・変異の結果は、HEAD（`00546977`）の写しで実行して確かめた（変更前は 197 ファイル / 2659 件、Task 1 以降は 198 ファイル / 2749 件）。HEAD が変わっていたら、件数と tree の値は合わない。

## 共通の手順

各 Task の Step で使う。`<n>` は Task の番号。

**適用**（diff を取り出して当てる）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c388; mkdir -p $C; N=<n>; rm -f $C/task$N.patch
python3 -I - docs/superpowers/plans/2026-12-23-card388-settings-sync.md task$N > $C/task$N.patch <<'PY'
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
PY
git apply --check $C/task$N.patch && git apply $C/task$N.patch; echo apply=$?
```

期待: `apply=0`。失敗したら何も適用されていない。原因（先の Task の抜け、プランの行末の空白が消えた、など）を直してから、もう一度実行する。

**検証**（全件のテスト、ビルド、型の検査）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c388; N=<n>; L=$C/verify-task$N; rm -rf $C/dist; rm -f $L-test.log $L-build.log $L-tsc-app.log $L-tsc-spec.log
(
cd frontend
npm test -- --watch=false > $L-test.log 2>&1; echo test=$?
npm run build -- --output-path $C/dist > $L-build.log 2>&1; echo build=$?
for p in app spec; do
  npx tsc --noEmit --noUnusedLocals -p tsconfig.$p.json > $L-tsc-$p.log 2>&1
  echo $p TS6133=$(grep -c TS6133 $L-tsc-$p.log) other=$(grep 'error TS' $L-tsc-$p.log | grep -vc TS6133)
done
)
sed 's/\x1b\[[0-9;]*m//g' $L-test.log | grep -E "Test Files|^ +Tests "
```

期待: `test=0`、`build=0`、`other=0`。件数は次の表。

| Task | Test Files / Tests | app の TS6133 | spec の TS6133 |
| --- | --- | --- | --- |
| 1 | 198 / 2749 | 7 | 15 |
| 2 | 198 / 2749 | 6 | 14 |
| 3 | 198 / 2749 | 5 | 13 |
| 4 | 198 / 2749 | 5 | 13 |

**保存**（その Task の差分と tree を別の索引で残す）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c388; N=<n>; rm -f $C/idx $C/task$N.tree $C/task$N.diff
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src README.md \
  && GIT_INDEX_FILE=$C/idx git write-tree > $C/task$N.tree \
  && { if [ $N = 1 ]; then P=$(git rev-parse 'HEAD^{tree}'); else P=$(cat $C/task$((N-1)).tree); fi; git diff $P $(cat $C/task$N.tree) > $C/task$N.diff && git diff --check $P $(cat $C/task$N.tree); }
echo save=$?; cat $C/task$N.tree
```

期待: `save=0` と、各 Task に書いた tree の値。

**戻りの確認**（tree を作り直して比べる。変異のあとに使う）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c388; N=<n>; rm -f $C/idx
GIT_INDEX_FILE=$C/idx git read-tree HEAD && GIT_INDEX_FILE=$C/idx git add -A frontend/src README.md \
  && test "$(GIT_INDEX_FILE=$C/idx git write-tree)" = "$(cat $C/task$N.tree)"; echo same=$?
```

期待: `same=0`。

## 変異の道具

`python3 -I $C/mutate.py <before|after> <写し> [名前...]`（`$C` に作成済み）。写しのソースを 1 つずつ壊し、`workspace-setting-sync.spec.ts` と 2 つのセッションのスペック（計 117 件）を走らせて、元に戻す。写しは `$C` の下に限り、リポジトリのファイルには触れない。

- 走らせる前に、すべての変異が名指ししたファイルにちょうど 1 回当たり、中身が変わることを確かめる。当たらなければ、何も走らせずに終了コード 1。
- 結果は Vitest の JSON の報告で読む。「検出」と数えるのは、117 件が実行され、下の表の「落ちるテスト」がすべて失敗し、時間切れでないとき。起動の失敗、ビルドのエラー、報告がない、件数が違う、時間切れは検出と数えない。
- 両セッションのテストを狙う変異は、`before` では `header-menu-session.ts` と `list-filter-session.ts` の両方に同時に当て、`after` では主に `workspace-setting-sync.ts` に 1 回当てる。どちらも両セッションの describe が落ちることを見る。
- 期待どおりでない変異があれば、名前を並べて終了コード 1。失敗したテストの一覧と出力は `$C/mutate-<before|after>-<名前>.log` に残る。

写しの作り方と実行（`<side>` と `<n>` は、before なら 1、after なら 3）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c388; side=<side>; N=<n>; rm -rf $C/mut-$side $C/mutidx; find $C -maxdepth 1 -name "mutate-$side*.log" -delete
GIT_INDEX_FILE=$C/mutidx git read-tree $(cat $C/task$N.tree) && GIT_INDEX_FILE=$C/mutidx git checkout-index -a --prefix=$C/mut-$side/ \
  && ln -s "$PWD/frontend/node_modules" $C/mut-$side/frontend/node_modules; echo copy=$?
python3 -I $C/mutate.py $side $C/mut-$side > $C/mutate-$side.log 2>&1; echo mutate=$?
grep -E "ran=|mutations|unexpected|matched" $C/mutate-$side.log
```

期待: `copy=0`、`mutate=0`、`unexpected: []`、`mutations:` は before が 48、after が 55。数分かかるので、バックグラウンドで実行する。写しの node_modules は絶対パスのリンクなので、リポジトリが動いたら写しを作り直す。

`$C` の道具が消えていた場合は、下の表のとおりに作り直す。番号は設計書の「変えないこと」で、テスト名の先頭と同じ。

| 番号 | 変異（名前: 壊し方） | 落ちるテスト |
| --- | --- | --- |
| 1 | `load-keeps-put`: `load` の保存の世代を進める行を消す。`force-keeps-put`: force のときは保存の世代を進めない | 1 / 1・4 の実行中の `retryLoad` |
| 2 | `load-clears-saveError`: `load` の開始で `saveError` を消す | 2 |
| 3 | `load-drops-timer`: `load` の開始で常にタイマーを取り消す | 3 |
| 4 | `force-keeps-queued` / `force-keeps-timer`: force の片付けの 1 行を消す | 4 の失敗する `retryLoad` / 4・10 の読み込み済みと 10 の dirty |
| 4 | `put-send-drops-queued`: PUT を送る時点で保存待ちの印を下ろす | 1・4 の実行中の `retryLoad` |
| 5・6 | `get-next-any-age` / `get-error-any-age`: GET の世代の確認を消す。`edit-keeps-get`: 編集で読み込みの世代を進めない | 5 と 6 の success / failure。6 |
| 7・8 | `next-drops-draft`: 手元を残す行を消す。`confirmed-takes-server`: 確定済みを残す行を消す | 7 / 8 |
| 9 | `load-keeps-saveError` / `load-keeps-loadError`: 成功で文言を消さない | 9 |
| 10 | `dirty-not-counted` / `start-queued-not-counted` / `start-timer-not-counted` / `response-queued-not-counted`: 予約の条件を 1 つ外す | 10 の 4 つ（開始時の印は 4・10 の読み込み前） |
| 11・12 | `get-error-clears-value`: GET の失敗で `saveError` も書く。`put-before-hydrate`: 読み込み前の return を無効にする | 11 の `loadError` だけ / 12 |
| 11 | `get-error-drops-queued`: GET の失敗で印を下ろす。`load-drops-queued`: force でない `load` の開始で印を下ろす。`get-error-resets-confirmed`: GET の失敗で確定済みを空にする | 11 の保存待ち（前の 2 つ）/ 11 の確定済み |
| 13〜16 | `no-debounce-restart`、`edit-keeps-put`、`put-same-age`、`payload-not-copied` | 13 / 14 / 15 / 16 |
| 17〜19 | `put-success-not-confirmed`、`put-success-keeps-error`、`put-success-keeps-queued`、`put-error-keeps-queued`、`put-error-drops-timer`、`error-message-fallback`、`timer-not-emptied` | 17 / 18 / 19 / 20 の該当するもの |
| 20 | `queued-after-put`: 購読の後で保存待ちを立て直す。`error-cleared-after-get`: 購読の後で `loadError` を消す | 20 |
| 21 | `destroy-keeps-timer` / `destroy-keeps-put` / `destroy-keeps-get` | 21 |
| 13 | `edit-not-counted-setQuery` / `-toggleStatus` / `-toggleLabel` / `-clear` / `-setHidden`: その操作の「編集と数える」呼び出しを消す | 13 の同じ操作（`setHidden` は隠す・表示するの両方） |
| 23 | `unknown-id-edits`: 未知の id でも編集と数える | 23 |
| 24 | `prune-drops-save` / `prune-drops-load`: 除去で世代を進める | 24 の PUT / GET |
| 配線（after だけ） | `wire-keys-without-itemDetail`、`wire-get-without-strip`、`wire-failures-swapped`、`wire-rewrite-keeps-confirmed`、`wire-rewrite-keeps-value`、`wire-force-dropped`、`wire-value-not-shared` | 8 の itemDetail、`does not resurrect ...`、2 と 11 の `loadError` だけ、24 の PUT、`toggles labelIds ...`、4 の失敗する `retryLoad`、26 |
| 観測できない | `equivalent-timer-emptied-after-return`: `timer = undefined` を読み込み前の return の後ろへ移す | 落ちないこと |

9 の「応答を書き換えても値が変わらない」は、`fromResponse` の複製と `clone(incoming)` の二重で守られているので、片方を壊す変異は作らない。

---

### Task 1: 変更前の振る舞いをテストで固定する

**Files:**
- Create: `frontend/src/app/workspace-setting-sync.spec.ts`

**Interfaces:**
- Consumes: `HeaderMenuSession` と `ListFilterSession` の公開している操作と、`Api` の `headerMenu`・`putHeaderMenu`・`listFilter`・`putListFilter`。
- Produces: 90 件のテスト。テスト名の先頭の数字は、設計書の「変えないこと」の番号。

- [ ] **Step 1: 変更前であることを確かめる。**

```bash
git diff --quiet HEAD -- frontend README.md && test -z "$(git status --porcelain -- frontend README.md)"; echo clean=$?
```

期待: `clean=0`。

- [ ] **Step 2: 共通の手順の「適用」を `N=1` で実行する。** スペックを足すだけなので、今のコードのままで通る。

<!-- patch:task1 -->
```diff
diff --git a/frontend/src/app/workspace-setting-sync.spec.ts b/frontend/src/app/workspace-setting-sync.spec.ts
new file mode 100644
index 00000000..ed715c11
--- /dev/null
+++ b/frontend/src/app/workspace-setting-sync.spec.ts
@@ -0,0 +1,674 @@
+import { TestBed } from '@angular/core/testing';
+import { Observable, of, Subject, throwError } from 'rxjs';
+import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
+import { Api } from './api';
+import { HeaderMenuItemId, PageKind, WorkspaceHeaderMenu } from './header-menu';
+import { HEADER_MENU_LOAD_FAILURE, HeaderMenuSession } from './header-menu-session';
+import { ListFilter, ListFilterView, WorkspaceListFilters } from './list-filter';
+import { LIST_FILTER_LOAD_FAILURE, ListFilterSession } from './list-filter-session';
+
+/**
+ * #388: the loading and saving that the header menu and the list filter share, fixed through the
+ * public operations of both sessions. The number at the start of a name is the item of the design's
+ * "変えないこと".
+ */
+const GENERIC = '通信に失敗しました。接続を確認して再試行してください。';
+// Valid header menu ids, used as search words too so that both sessions run the same tests.
+const A = 'open_projects';
+const B = 'open_trash';
+const C = 'open_users';
+const D = 'open_weekly_report';
+
+type Mark = typeof A | typeof B | typeof C | typeof D;
+type Part = 'board' | 'backlog';
+type Draft = WorkspaceHeaderMenu | WorkspaceListFilters;
+
+/** One session, seen the same way whatever its value looks like. */
+type Screen = {
+  load: () => void;
+  retryLoad: () => void;
+  loadError: () => string;
+  saveError: () => string;
+  draft: () => Draft;
+  setDraft: (draft: Draft) => void;
+  read: (part: Part) => string;
+  edit: (part: Part, mark: Mark) => void;
+  undo: (part: Part, mark: Mark) => void;
+};
+
+type Case = {
+  name: string;
+  loadFailure: string;
+  make: () => Screen;
+  response: (board?: Mark | '', backlog?: Mark | '') => Draft;
+  /** Changes an array inside a response that was already delivered. */
+  mutate: (response: Draft) => void;
+};
+
+// One Subject for each request, so that a test can answer them in any order.
+let gets: Subject<unknown>[];
+let puts: { body: Draft; res: Subject<unknown> }[];
+let getSource: () => Observable<unknown>;
+let putSource: (body: Draft) => Observable<unknown>;
+
+function setUp() {
+  gets = [];
+  puts = [];
+  getSource = () => {
+    const res = new Subject<unknown>();
+    gets.push(res);
+    return res;
+  };
+  putSource = (body) => {
+    const res = new Subject<unknown>();
+    puts.push({ body, res });
+    return res;
+  };
+  const get = () => getSource();
+  const put = (body: Draft) => putSource(body);
+  vi.useFakeTimers();
+  TestBed.configureTestingModule({
+    providers: [
+      {
+        provide: Api,
+        useValue: { headerMenu: get, putHeaderMenu: put, listFilter: get, putListFilter: put },
+      },
+    ],
+  });
+}
+
+function tearDown() {
+  TestBed.resetTestingModule();
+  vi.useRealTimers();
+}
+
+const wait = (ms = 300) => vi.advanceTimersByTimeAsync(ms);
+
+function succeed(res: Subject<unknown>, value: unknown) {
+  res.next(value);
+  res.complete();
+}
+
+/** Fails a request, with the server's message when one is given. */
+function fail(res: Subject<unknown>, message?: string) {
+  res.error(message ? { error: { message } } : {});
+}
+
+function menu(board: Mark | '' = '', backlog: Mark | '' = ''): WorkspaceHeaderMenu {
+  const page = (mark: Mark | '') => ({ hiddenIds: mark ? [mark] : [] });
+  return { board: page(board), backlog: page(backlog), itemDetail: page('') };
+}
+
+function filters(board: Mark | '' = '', backlog: Mark | '' = ''): WorkspaceListFilters {
+  const view = (query: string) => ({ query, statusIds: [], labelIds: [] });
+  return { board: view(board), backlog: view(backlog) };
+}
+
+const headerCase: Case = {
+  name: 'HeaderMenuSession',
+  loadFailure: HEADER_MENU_LOAD_FAILURE,
+  make() {
+    const session = TestBed.inject(HeaderMenuSession);
+    const setHidden = (part: PageKind, id: HeaderMenuItemId, hidden: boolean) =>
+      session.setHidden(part, id, hidden);
+    return {
+      load: () => session.load(),
+      retryLoad: () => session.retryLoad(),
+      loadError: () => session.loadError(),
+      saveError: () => session.saveError(),
+      draft: () => session.prefs(),
+      setDraft: (draft) => session.prefs.set(draft as WorkspaceHeaderMenu),
+      read: (part) => session.pagePrefs(part).hiddenIds.join(','),
+      edit: (part, mark) => setHidden(part, mark, true),
+      undo: (part, mark) => setHidden(part, mark, false),
+    };
+  },
+  response: menu,
+  mutate: (response) => (response as WorkspaceHeaderMenu).board.hiddenIds.push(D),
+};
+
+const listCase: Case = {
+  name: 'ListFilterSession',
+  loadFailure: LIST_FILTER_LOAD_FAILURE,
+  make() {
+    const session = TestBed.inject(ListFilterSession);
+    const setQuery = (view: ListFilterView, query: string) => session.setQuery(view, query);
+    return {
+      load: () => session.load(),
+      retryLoad: () => session.retryLoad(),
+      loadError: () => session.loadError(),
+      saveError: () => session.saveError(),
+      draft: () => session.filters(),
+      setDraft: (draft) => session.filters.set(draft as WorkspaceListFilters),
+      read: (part) => session.filter(part).query,
+      edit: (part, mark) => setQuery(part, mark),
+      undo: (part) => setQuery(part, ''),
+    };
+  },
+  response: filters,
+  mutate: (response) => (response as WorkspaceListFilters).board.statusIds.push(9),
+};
+
+/** The mark a PUT body holds for one part. */
+function sent(body: Draft, part: Part): string {
+  const value = body[part];
+  return 'query' in value ? value.query : value.hiddenIds.join(',');
+}
+
+describe.each([headerCase, listCase])('workspace setting sync: $name', (c) => {
+  let s: Screen;
+
+  beforeEach(() => {
+    setUp();
+    s = c.make();
+  });
+  afterEach(tearDown);
+
+  function hydrate(board: Mark | '' = '', backlog: Mark | '' = '') {
+    s.load();
+    succeed(gets[gets.length - 1], c.response(board, backlog));
+  }
+
+  /** Leaves a save queued while the value is back to what it was. */
+  function editAndUndo() {
+    s.edit('board', A);
+    s.undo('board', A);
+  }
+
+  it.each(['success', 'failure'])('1: load invalidates an in-flight PUT (%s)', async (how) => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    s.load();
+    const draft = s.draft();
+    if (how === 'success') succeed(puts[0].res, c.response(B));
+    else fail(puts[0].res, 'x');
+    expect(s.draft()).toBe(draft);
+    expect(s.saveError()).toBe('');
+  });
+
+  it('1/4: retryLoad during an in-flight PUT invalidates it and saves again', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    s.retryLoad();
+    const draft = s.draft();
+    succeed(puts[0].res, c.response(C));
+    expect(s.draft()).toBe(draft);
+    succeed(gets[1], c.response(B));
+    await wait();
+    expect(puts.length).toBe(2);
+  });
+
+  it('2: starting a load changes neither the value nor the messages', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    fail(puts[0].res, 'save');
+    s.load();
+    fail(gets[1]);
+    const draft = s.draft();
+    s.load();
+    expect(s.draft()).toBe(draft);
+    expect(s.saveError()).toBe('save');
+    expect(s.loadError()).toBe(c.loadFailure);
+  });
+
+  it('3: a non-forced load keeps the pending timer and still accepts the GET', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait(100);
+    s.load();
+    await wait(200);
+    expect(puts.length).toBe(1);
+    succeed(gets[1], c.response('', C));
+    expect(s.read('board')).toBe(A);
+    expect(s.read('backlog')).toBe(C);
+  });
+
+  it.each(['loaded', 'not loaded'])(
+    '4/10: retryLoad with a queued save PUTs the server value after the response (%s)',
+    async (state) => {
+      if (state === 'loaded') hydrate();
+      s.edit('board', A);
+      if (state === 'not loaded') await wait();
+      s.retryLoad();
+      await wait();
+      expect(puts.length).toBe(0);
+      succeed(gets[gets.length - 1], c.response(B));
+      expect(s.read('board')).toBe(B);
+      await wait(299);
+      expect(puts.length).toBe(0);
+      await wait(1);
+      expect(puts.length).toBe(1);
+      expect(sent(puts[0].body, 'board')).toBe(B);
+    },
+  );
+
+  it('4: a failed retryLoad drops the queued mark', async () => {
+    editAndUndo();
+    await wait();
+    s.retryLoad();
+    fail(gets[0]);
+    s.load();
+    succeed(gets[1], c.response(B));
+    await wait();
+    expect(puts.length).toBe(0);
+  });
+
+  it.each(['success', 'failure'])('5: an older GET is ignored (%s)', (how) => {
+    s.load();
+    s.load();
+    succeed(gets[1], c.response(B));
+    if (how === 'success') succeed(gets[0], c.response(C));
+    else fail(gets[0]);
+    expect(s.read('board')).toBe(B);
+    expect(s.loadError()).toBe('');
+  });
+
+  it.each(['success', 'failure'])('6: an edit after hydration drops the GET (%s)', (how) => {
+    hydrate();
+    s.load();
+    s.edit('board', A);
+    if (how === 'success') succeed(gets[1], c.response('', C));
+    else fail(gets[1]);
+    expect(s.read('backlog')).toBe('');
+    expect(s.loadError()).toBe('');
+  });
+
+  it('7: an edit before hydration keeps the GET', () => {
+    s.load();
+    s.edit('board', A);
+    succeed(gets[0], c.response('', C));
+    expect(s.read('board')).toBe(A);
+    expect(s.read('backlog')).toBe(C);
+  });
+
+  it('8: a dirty part keeps its confirmed value', async () => {
+    hydrate(B);
+    s.edit('board', A);
+    s.load();
+    succeed(gets[1], c.response(C, D));
+    await wait();
+    fail(puts[puts.length - 1].res, 'x');
+    expect(s.read('board')).toBe(B);
+    expect(s.read('backlog')).toBe(D);
+  });
+
+  it('9: a successful GET clears the messages and copies the response', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    fail(puts[0].res, 'save');
+    s.load();
+    fail(gets[1]);
+    s.load();
+    const response = c.response(B);
+    succeed(gets[2], response);
+    expect(s.saveError()).toBe('');
+    expect(s.loadError()).toBe('');
+    const before = JSON.stringify(s.draft());
+    c.mutate(response);
+    expect(JSON.stringify(s.draft())).toBe(before);
+  });
+
+  // 10: each reason to PUT after a GET, alone. The mark that is queued when the load starts is the
+  // "not loaded" case of 4/10 above.
+  it('10: a dirty part alone PUTs', async () => {
+    hydrate();
+    s.edit('board', A);
+    s.retryLoad();
+    fail(gets[1]);
+    await wait();
+    expect(puts.length).toBe(0);
+    s.load();
+    succeed(gets[2], c.response('', C));
+    await wait();
+    expect(puts.length).toBe(1);
+    expect(sent(puts[0].body, 'board')).toBe(A);
+  });
+
+  it('10: a mark queued while loading alone PUTs', async () => {
+    s.load();
+    editAndUndo();
+    await wait();
+    succeed(gets[0], c.response(B));
+    await wait();
+    expect(puts.length).toBe(1);
+    expect(sent(puts[0].body, 'board')).toBe(B);
+  });
+
+  it('10: a timer pending when the load starts alone PUTs', async () => {
+    hydrate();
+    s.edit('board', A);
+    s.load();
+    await wait(); // PUT 1
+    succeed(gets[1], c.response()); // dirty, so a timer is set
+    succeed(puts[0].res, c.response(A)); // clears the queued mark, not the timer
+    s.load();
+    await wait(); // PUT 2
+    succeed(puts[1].res, c.response(A));
+    succeed(gets[2], c.response(A));
+    await wait();
+    expect(puts.length).toBe(3);
+  });
+
+  it('11: a failed GET only sets loadError', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    fail(puts[0].res, 'save');
+    const draft = s.draft();
+    s.load();
+    fail(gets[1]);
+    expect(s.draft()).toBe(draft);
+    expect(s.saveError()).toBe('save');
+    expect(s.loadError()).toBe(c.loadFailure);
+    await wait();
+    expect(puts.length).toBe(1);
+  });
+
+  it('11: a failed load keeps the queued mark', async () => {
+    editAndUndo();
+    await wait();
+    s.load();
+    fail(gets[0]);
+    s.load();
+    succeed(gets[1], c.response(B));
+    await wait();
+    expect(puts.length).toBe(1);
+  });
+
+  it('11: a failed GET keeps the confirmed value', async () => {
+    hydrate(B);
+    s.load();
+    fail(gets[1]);
+    s.edit('board', A);
+    await wait();
+    fail(puts[0].res, 'x');
+    expect(s.read('board')).toBe(B);
+  });
+
+  it('12: a save queued before hydration is sent after the next load', async () => {
+    s.edit('board', A);
+    await wait();
+    expect(puts.length).toBe(0);
+    hydrate();
+    await wait();
+    expect(puts.length).toBe(1);
+    expect(sent(puts[0].body, 'board')).toBe(A);
+  });
+
+  it('13: the debounce restarts on every edit', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait(200);
+    s.edit('backlog', B);
+    await wait(299);
+    expect(puts.length).toBe(0);
+    await wait(1);
+    expect(puts.length).toBe(1);
+  });
+
+  it.each(['success', 'failure'])('14: an edit invalidates the in-flight PUT (%s)', async (how) => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    s.edit('backlog', C);
+    const draft = s.draft();
+    if (how === 'success') succeed(puts[0].res, c.response(B));
+    else fail(puts[0].res, 'x');
+    expect(s.draft()).toBe(draft);
+    expect(s.saveError()).toBe('');
+  });
+
+  it('15: a newer PUT invalidates the older one without an edit between', async () => {
+    hydrate();
+    s.edit('board', A);
+    s.load();
+    await wait();
+    succeed(gets[1], c.response());
+    await wait();
+    expect(puts.length).toBe(2);
+    const draft = s.draft();
+    succeed(puts[0].res, c.response(B));
+    expect(s.draft()).toBe(draft);
+  });
+
+  it('16: the PUT body is a copy of the value', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    expect(puts[0].body).toEqual(s.draft());
+    expect(puts[0].body).not.toBe(s.draft());
+    expect(puts[0].body.board).not.toBe(s.draft().board);
+  });
+
+  it('17/19: a successful PUT confirms the response and clears the queue', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    succeed(puts[0].res, c.response(B));
+    expect(s.read('board')).toBe(B);
+    s.load();
+    succeed(gets[1], c.response(B));
+    await wait();
+    expect(puts.length).toBe(1);
+    s.edit('board', C);
+    await wait();
+    fail(puts[1].res, 'x');
+    expect(s.read('board')).toBe(B);
+  });
+
+  it('17: a successful PUT clears saveError', async () => {
+    hydrate();
+    s.edit('board', A);
+    await wait();
+    fail(puts[0].res, 'x');
+    s.edit('board', B);
+    await wait();
+    succeed(puts[1].res, c.response(B));
+    expect(s.saveError()).toBe('');
+  });
+
+  it.each([
+    ['server', 'server'],
+    [undefined, GENERIC],
+  ])('18: a failed PUT reverts and shows a message (%s)', async (message, shown) => {
+    hydrate(B);
+    s.edit('board', A);
+    await wait();
+    fail(puts[0].res, message);
+    expect(s.read('board')).toBe(B);
+    expect(s.saveError()).toBe(shown);
+    s.load();
+    succeed(gets[1], c.response(B));
+    await wait();
+    expect(puts.length).toBe(1);
+  });
+
+  it('18: a failed PUT leaves a pending timer', async () => {
+    hydrate(B);
+    s.edit('board', A);
+    s.load();
+    await wait(); // PUT 1
+    succeed(gets[1], c.response(B)); // dirty, so a timer is set
+    fail(puts[0].res, 'x');
+    expect(s.read('board')).toBe(B);
+    await wait();
+    expect(puts.length).toBe(2);
+    expect(sent(puts[1].body, 'board')).toBe(B);
+  });
+
+  it.each(['success', 'failure'])('20: a synchronous GET (%s)', async (how) => {
+    getSource = () => (how === 'success' ? of(c.response(B)) : throwError(() => ({})));
+    s.load();
+    expect(s.read('board')).toBe(how === 'success' ? B : '');
+    expect(s.loadError()).toBe(how === 'success' ? '' : c.loadFailure);
+    await wait();
+    expect(puts.length).toBe(0);
+  });
+
+  it.each(['success', 'failure'])('20: a synchronous PUT (%s)', async (how) => {
+    hydrate();
+    let count = 0;
+    putSource = () => {
+      count++;
+      return how === 'success' ? of(c.response(B)) : throwError(() => ({}));
+    };
+    s.edit('board', A);
+    await wait();
+    expect(s.read('board')).toBe(how === 'success' ? B : '');
+    expect(s.saveError()).toBe(how === 'success' ? '' : GENERIC);
+    s.load();
+    succeed(gets[1], c.response(how === 'success' ? B : ''));
+    await wait();
+    expect(count).toBe(1);
+  });
+
+  it('21: destroy cancels the pending timer', async () => {
+    hydrate();
+    s.edit('board', A);
+    TestBed.resetTestingModule();
+    await wait();
+    expect(puts.length).toBe(0);
+  });
+
+  it.each(['success', 'failure'])(
+    '21: destroy ignores in-flight requests without unsubscribing (%s)',
+    async (how) => {
+      hydrate();
+      s.edit('board', A);
+      s.load(); // keeps the timer; the PUT it sends stays valid while this GET is pending
+      await wait();
+      const draft = s.draft();
+      TestBed.resetTestingModule();
+      expect(gets[1].observed).toBe(true);
+      expect(puts[0].res.observed).toBe(true);
+      if (how === 'success') {
+        succeed(gets[1], c.response(C, C));
+        succeed(puts[0].res, c.response(D));
+      } else {
+        fail(gets[1]);
+        fail(puts[0].res, 'x');
+      }
+      expect(s.draft()).toBe(draft);
+      expect(s.loadError()).toBe('');
+      expect(s.saveError()).toBe('');
+    },
+  );
+
+  it('26: an outside set of the value signal is what gets saved', async () => {
+    hydrate();
+    s.setDraft(c.response('', D));
+    s.edit('board', A);
+    await wait();
+    expect(sent(puts[0].body, 'backlog')).toBe(D);
+  });
+});
+
+describe('workspace setting sync: header menu only', () => {
+  beforeEach(setUp);
+  afterEach(tearDown);
+
+  it('8: itemDetail is kept and reverts to its old confirmed value', async () => {
+    const session = TestBed.inject(HeaderMenuSession);
+    const response = (...hiddenIds: string[]) => ({ ...menu(), itemDetail: { hiddenIds } });
+    session.load();
+    succeed(gets[0], response('item_favorite'));
+    session.setHidden('itemDetail', 'item_history', true);
+    session.load();
+    succeed(gets[1], response('item_solution'));
+    expect(session.pagePrefs('itemDetail').hiddenIds).toEqual(['item_favorite', 'item_history']);
+    await wait();
+    fail(puts[0].res);
+    expect(session.pagePrefs('itemDetail').hiddenIds).toEqual(['item_favorite']);
+  });
+
+  it.each<[string, HeaderMenuItemId[], boolean, HeaderMenuItemId[]]>([
+    ['hiding', [], true, ['open_trash']],
+    ['showing', ['open_trash'], false, []],
+  ])('13: %s an item saves the value', async (_name, before, hidden, after) => {
+    const session = TestBed.inject(HeaderMenuSession);
+    session.load();
+    succeed(gets[0], { ...menu(), board: { hiddenIds: before } });
+    session.setHidden('board', 'open_trash', hidden);
+    await wait();
+    expect(puts.length).toBe(1);
+    expect((puts[0].body as WorkspaceHeaderMenu).board.hiddenIds).toEqual(after);
+  });
+
+  it('23: an unknown id does nothing', async () => {
+    const session = TestBed.inject(HeaderMenuSession);
+    session.load();
+    succeed(gets[0], menu());
+    session.load();
+    const draft = session.prefs();
+    session.setHidden('board', 'unknown' as HeaderMenuItemId, true);
+    expect(session.prefs()).toBe(draft);
+    succeed(gets[1], menu(B));
+    expect(session.pagePrefs('board').hiddenIds).toEqual([B]);
+    await wait();
+    expect(puts.length).toBe(0);
+  });
+});
+
+describe('workspace setting sync: list filter only', () => {
+  beforeEach(setUp);
+  afterEach(tearDown);
+
+  const labelled = (query: string): WorkspaceListFilters => ({
+    board: { query, statusIds: [], labelIds: [5, 7] },
+    backlog: { query: '', statusIds: [], labelIds: [5] },
+  });
+
+  it.each<[string, (session: ListFilterSession) => void, ListFilter]>([
+    [
+      'setQuery',
+      (session) => session.setQuery('board', 'b'),
+      { query: 'b', statusIds: [1], labelIds: [3] },
+    ],
+    [
+      'toggleStatus',
+      (session) => session.toggleStatus('board', 2),
+      { query: 'a', statusIds: [1, 2], labelIds: [3] },
+    ],
+    [
+      'toggleLabel',
+      (session) => session.toggleLabel('board', 4),
+      { query: 'a', statusIds: [1], labelIds: [3, 4] },
+    ],
+    ['clear', (session) => session.clear('board'), { query: '', statusIds: [], labelIds: [] }],
+  ])('13: %s saves the value', async (_name, operate, after) => {
+    const session = TestBed.inject(ListFilterSession);
+    session.load();
+    succeed(gets[0], { ...filters(), board: { query: 'a', statusIds: [1], labelIds: [3] } });
+    operate(session);
+    await wait();
+    expect(puts.length).toBe(1);
+    expect((puts[0].body as WorkspaceListFilters).board).toEqual(after);
+  });
+
+  it('24: pruning does not invalidate an in-flight PUT', async () => {
+    const session = TestBed.inject(ListFilterSession);
+    session.load();
+    succeed(gets[0], labelled(''));
+    session.setQuery('board', 'a');
+    await wait();
+    session.pruneDeletedLabel(5);
+    fail(puts[0].res, 'x');
+    expect(session.saveError()).toBe('x');
+    expect(session.filter('board')).toEqual({ query: '', statusIds: [], labelIds: [7] });
+    expect(session.filter('backlog').labelIds).toEqual([]);
+  });
+
+  it('24: pruning does not invalidate an in-flight GET', () => {
+    const session = TestBed.inject(ListFilterSession);
+    session.load();
+    succeed(gets[0], labelled(''));
+    session.load();
+    session.pruneDeletedLabel(5);
+    succeed(gets[1], labelled('new'));
+    expect(session.filter('board')).toEqual({ query: 'new', statusIds: [], labelIds: [7] });
+  });
+});
```

- [ ] **Step 3: 「検証」を `N=1` で実行する。** 期待は表の Task 1 の行。
- [ ] **Step 4: 整形を確かめる。**

```bash
(cd frontend && npx --no-install prettier --check src/app/workspace-setting-sync.spec.ts); echo prettier=$?
```

期待: `prettier=0`。

- [ ] **Step 5: 「保存」を `N=1` で実行する。** tree は `c7b0175fc291f6bb366a640532159d9b40914333`。
- [ ] **Step 6: 「変異の道具」の写しの作り方と実行を `side=before`、`N=1` で実行する。** 期待は `mutations: 48`、`unexpected: []`。
- [ ] **Step 7: 「戻りの確認」を `N=1` で実行する。**

### Task 2: WorkspaceSettingSync を作り、ヘッダーメニューを置き換える

**Files:**
- Create: `frontend/src/app/workspace-setting-sync.ts`
- Modify: `frontend/src/app/header-menu-session.ts`

**Interfaces:**
- Consumes: `DestroyRef`、`errorMessage`、`header-menu.ts` の `emptyWorkspaceHeaderMenu`・`cloneWorkspaceHeaderMenu`・`cloneHeaderMenuPagePrefs`・`pagePrefsEqual`。
- Produces: `WorkspaceSettingSync<K, P, T, R>`。公開するのは `value`・`loadError`・`saveError`・`load(options?)`・`edited()`・`rewrite(change)`。`WorkspaceSettingSyncDeps<K, P, T, R>`。

- [ ] **Step 1: 「適用」を `N=2` で実行する。**

<!-- patch:task2 -->
```diff
diff --git a/frontend/src/app/header-menu-session.ts b/frontend/src/app/header-menu-session.ts
index bfaa8062..a23aef97 100644
--- a/frontend/src/app/header-menu-session.ts
+++ b/frontend/src/app/header-menu-session.ts
@@ -1,8 +1,8 @@
-import { DestroyRef, Injectable, inject, signal } from '@angular/core';
+import { DestroyRef, Injectable, inject } from '@angular/core';
 import { Api } from './api';
-import { errorMessage } from './api-error';
 import {
   HeaderMenuItemId,
+  HeaderMenuPagePrefs,
   PageKind,
   WorkspaceHeaderMenu,
   cloneHeaderMenuPagePrefs,
@@ -11,83 +11,43 @@ import {
   isCatalogItemId,
   pagePrefsEqual,
 } from './header-menu';
+import { WorkspaceSettingSync } from './workspace-setting-sync';
 
 export const HEADER_MENU_LOAD_FAILURE = 'メニュー設定を読み込めませんでした。再試行してください。';
 export const HEADER_MENU_SAVE_FAILURE = 'メニュー設定の保存に失敗しました。';
 
-const SAVE_DEBOUNCE_MS = 300;
-
 @Injectable({ providedIn: 'root' })
 export class HeaderMenuSession {
   private readonly api = inject(Api);
   private readonly destroyRef = inject(DestroyRef);
-  readonly prefs = signal<WorkspaceHeaderMenu>(emptyWorkspaceHeaderMenu());
-  readonly loadError = signal('');
-  readonly saveError = signal('');
-  private confirmed: WorkspaceHeaderMenu = emptyWorkspaceHeaderMenu();
-  private loadGeneration = 0;
-  private saveGeneration = 0;
-  private timer?: ReturnType<typeof setTimeout>;
-  private saveInFlight = false;
-  private saveQueued = false;
-  private hydrated = false;
-
-  constructor() {
-    this.destroyRef.onDestroy(() => {
-      this.clearTimer();
-      this.saveGeneration++;
-      this.loadGeneration++;
-      this.saveInFlight = false;
-    });
-  }
+  private readonly sync = new WorkspaceSettingSync<
+    PageKind,
+    HeaderMenuPagePrefs,
+    WorkspaceHeaderMenu,
+    WorkspaceHeaderMenu
+  >({
+    destroyRef: this.destroyRef,
+    keys: ['board', 'backlog', 'itemDetail'],
+    empty: emptyWorkspaceHeaderMenu,
+    clone: cloneWorkspaceHeaderMenu,
+    clonePart: cloneHeaderMenuPagePrefs,
+    partsEqual: pagePrefsEqual,
+    fromResponse: cloneWorkspaceHeaderMenu,
+    get: () => this.api.headerMenu(),
+    put: (body) => this.api.putHeaderMenu(body),
+    loadFailure: HEADER_MENU_LOAD_FAILURE,
+    saveFailure: HEADER_MENU_SAVE_FAILURE,
+  });
+  readonly prefs = this.sync.value;
+  readonly loadError = this.sync.loadError;
+  readonly saveError = this.sync.saveError;
 
   pagePrefs(pageKind: PageKind) {
     return this.prefs()[pageKind];
   }
 
   load(options?: { force?: boolean }) {
-    const force = options?.force === true;
-    const hadQueuedSave = this.saveQueued || this.timer !== undefined;
-    this.saveGeneration++;
-    this.saveInFlight = false;
-    if (force) {
-      this.clearTimer();
-      this.saveQueued = false;
-    }
-    const generation = ++this.loadGeneration;
-    this.api.headerMenu().subscribe({
-      next: (res) => {
-        if (generation !== this.loadGeneration) return;
-        const incoming = cloneWorkspaceHeaderMenu(res);
-        const boardDirty = !force && this.isDirty('board');
-        const backlogDirty = !force && this.isDirty('backlog');
-        const itemDirty = !force && this.isDirty('itemDetail');
-        const next = cloneWorkspaceHeaderMenu(incoming);
-        if (boardDirty) next.board = cloneHeaderMenuPagePrefs(this.prefs().board);
-        if (backlogDirty) next.backlog = cloneHeaderMenuPagePrefs(this.prefs().backlog);
-        if (itemDirty) next.itemDetail = cloneHeaderMenuPagePrefs(this.prefs().itemDetail);
-        this.confirmed = {
-          board: boardDirty ? cloneHeaderMenuPagePrefs(this.confirmed.board) : cloneHeaderMenuPagePrefs(incoming.board),
-          backlog: backlogDirty
-            ? cloneHeaderMenuPagePrefs(this.confirmed.backlog)
-            : cloneHeaderMenuPagePrefs(incoming.backlog),
-          itemDetail: itemDirty
-            ? cloneHeaderMenuPagePrefs(this.confirmed.itemDetail)
-            : cloneHeaderMenuPagePrefs(incoming.itemDetail),
-        };
-        this.prefs.set(next);
-        this.hydrated = true;
-        this.loadError.set('');
-        this.saveError.set('');
-        if (boardDirty || backlogDirty || itemDirty || hadQueuedSave || this.saveQueued) {
-          this.scheduleSave();
-        }
-      },
-      error: () => {
-        if (generation !== this.loadGeneration) return;
-        this.loadError.set(HEADER_MENU_LOAD_FAILURE);
-      },
-    });
+    this.sync.load(options);
   }
 
   retryLoad() {
@@ -107,62 +67,6 @@ export class HeaderMenuSession {
       }
       return { ...p, [pageKind]: { hiddenIds } };
     });
-    this.afterLocalEdit(pageKind);
-  }
-
-  private afterLocalEdit(_pageKind: PageKind) {
-    if (this.hydrated) {
-      this.bumpLoadGeneration();
-    }
-    this.scheduleSave();
-  }
-
-  private isDirty(pageKind: PageKind): boolean {
-    return !pagePrefsEqual(this.prefs()[pageKind], this.confirmed[pageKind]);
-  }
-
-  private bumpLoadGeneration() {
-    this.loadGeneration++;
-    this.saveGeneration++;
-    this.saveInFlight = false;
-  }
-
-  private scheduleSave() {
-    this.clearTimer();
-    this.saveQueued = true;
-    this.timer = setTimeout(() => this.flushSave(), SAVE_DEBOUNCE_MS);
-  }
-
-  private flushSave() {
-    this.timer = undefined;
-    if (!this.hydrated) return;
-    const generation = ++this.saveGeneration;
-    this.saveInFlight = true;
-    const payload = cloneWorkspaceHeaderMenu(this.prefs());
-    this.api.putHeaderMenu(payload).subscribe({
-      next: (res) => {
-        if (generation !== this.saveGeneration) return;
-        this.saveInFlight = false;
-        this.saveQueued = false;
-        const next = cloneWorkspaceHeaderMenu(res);
-        this.confirmed = next;
-        this.prefs.set(cloneWorkspaceHeaderMenu(next));
-        this.saveError.set('');
-      },
-      error: (error: unknown) => {
-        if (generation !== this.saveGeneration) return;
-        this.saveInFlight = false;
-        this.saveQueued = false;
-        this.prefs.set(cloneWorkspaceHeaderMenu(this.confirmed));
-        this.saveError.set(errorMessage(error) || HEADER_MENU_SAVE_FAILURE);
-      },
-    });
-  }
-
-  private clearTimer() {
-    if (this.timer !== undefined) {
-      clearTimeout(this.timer);
-      this.timer = undefined;
-    }
+    this.sync.edited();
   }
-}
\ No newline at end of file
+}
diff --git a/frontend/src/app/workspace-setting-sync.ts b/frontend/src/app/workspace-setting-sync.ts
new file mode 100644
index 00000000..0689a660
--- /dev/null
+++ b/frontend/src/app/workspace-setting-sync.ts
@@ -0,0 +1,150 @@
+import { DestroyRef, signal, WritableSignal } from '@angular/core';
+import { Observable } from 'rxjs';
+import { errorMessage } from './api-error';
+
+const SAVE_DEBOUNCE_MS = 300;
+
+export type WorkspaceSettingSyncDeps<K extends string, P, T extends Record<K, P>, R> = {
+  destroyRef: DestroyRef;
+  /** The parts that keep a local edit of their own across a load. */
+  keys: readonly K[];
+  empty: () => T;
+  clone: (value: T) => T;
+  clonePart: (part: P) => P;
+  partsEqual: (a: P, b: P) => boolean;
+  /** Turns a GET or PUT response into the copy held here. */
+  fromResponse: (res: R) => T;
+  get: () => Observable<R>;
+  put: (body: T) => Observable<R>;
+  loadFailure: string;
+  saveFailure: string;
+};
+
+/**
+ * What the header menu and the list filter share: loading a workspace setting, keeping the parts
+ * edited here, and saving the whole value a short time after the last edit.
+ */
+export class WorkspaceSettingSync<K extends string, P, T extends Record<K, P>, R> {
+  readonly value: WritableSignal<T>;
+  readonly loadError: WritableSignal<string>;
+  readonly saveError: WritableSignal<string>;
+  private confirmed: T;
+  private loadGeneration = 0;
+  private saveGeneration = 0;
+  private timer?: ReturnType<typeof setTimeout>;
+  /** True when a debounced whole-workspace PUT should run. */
+  private saveQueued = false;
+  /** True after at least one successful GET so PUT never ships empty sibling parts. */
+  private hydrated = false;
+
+  constructor(private readonly deps: WorkspaceSettingSyncDeps<K, P, T, R>) {
+    this.value = signal(deps.empty());
+    this.loadError = signal('');
+    this.saveError = signal('');
+    this.confirmed = deps.empty();
+    deps.destroyRef.onDestroy(() => {
+      this.clearTimer();
+      this.saveGeneration++;
+      this.loadGeneration++;
+    });
+  }
+
+  load(options?: { force?: boolean }) {
+    const force = options?.force === true;
+    const hadQueuedSave = this.saveQueued || this.timer !== undefined;
+    // Invalidate in-flight PUT so a stale whole-workspace body cannot overwrite a fresher GET.
+    this.saveGeneration++;
+    if (force) {
+      this.clearTimer();
+      this.saveQueued = false;
+    }
+    const generation = ++this.loadGeneration;
+    this.deps.get().subscribe({
+      next: (res) => {
+        if (generation !== this.loadGeneration) return;
+        const { keys, clone, clonePart, fromResponse } = this.deps;
+        const incoming = fromResponse(res);
+        const dirtyKeys = keys.filter((key) => !force && this.isDirty(key));
+        const next = clone(incoming);
+        const confirmed = clone(incoming);
+        for (const key of dirtyKeys) {
+          (next as Record<K, P>)[key] = clonePart(this.value()[key]);
+          (confirmed as Record<K, P>)[key] = clonePart(this.confirmed[key]);
+        }
+        this.confirmed = confirmed;
+        this.value.set(next);
+        this.hydrated = true;
+        this.loadError.set('');
+        this.saveError.set('');
+        if (dirtyKeys.length > 0 || hadQueuedSave || this.saveQueued) {
+          this.scheduleSave();
+        }
+      },
+      error: () => {
+        if (generation !== this.loadGeneration) return;
+        this.loadError.set(this.deps.loadFailure);
+      },
+    });
+  }
+
+  /** Call after changing `value`. */
+  edited() {
+    if (this.hydrated) {
+      this.bumpLoadGeneration();
+    }
+    this.scheduleSave();
+  }
+
+  /** Applies one change to both the confirmed value and `value`; it does not count as an edit. */
+  rewrite(change: (value: T) => T) {
+    this.confirmed = change(this.confirmed);
+    this.value.update(change);
+  }
+
+  private isDirty(key: K): boolean {
+    return !this.deps.partsEqual(this.value()[key], this.confirmed[key]);
+  }
+
+  private bumpLoadGeneration() {
+    this.loadGeneration++;
+    this.saveGeneration++;
+  }
+
+  private scheduleSave() {
+    this.clearTimer();
+    this.saveQueued = true;
+    this.timer = setTimeout(() => this.flushSave(), SAVE_DEBOUNCE_MS);
+  }
+
+  private flushSave() {
+    this.timer = undefined;
+    // Wait for the first GET so the other parts are not PUT as empty defaults.
+    if (!this.hydrated) return;
+    const generation = ++this.saveGeneration;
+    const { clone, fromResponse, put } = this.deps;
+    const payload = clone(this.value());
+    put(payload).subscribe({
+      next: (res) => {
+        if (generation !== this.saveGeneration) return;
+        this.saveQueued = false;
+        const next = fromResponse(res);
+        this.confirmed = next;
+        this.value.set(clone(next));
+        this.saveError.set('');
+      },
+      error: (error: unknown) => {
+        if (generation !== this.saveGeneration) return;
+        this.saveQueued = false;
+        this.value.set(clone(this.confirmed));
+        this.saveError.set(errorMessage(error) || this.deps.saveFailure);
+      },
+    });
+  }
+
+  private clearTimer() {
+    if (this.timer !== undefined) {
+      clearTimeout(this.timer);
+      this.timer = undefined;
+    }
+  }
+}
```

- [ ] **Step 2: 「検証」を `N=2` で実行する。** 期待は表の Task 2 の行。`rewrite` はこの時点では使う側がない（Task 3 で使う）。
- [ ] **Step 3: 新しいファイルの整形を確かめる。**

```bash
(cd frontend && npx --no-install prettier --check src/app/workspace-setting-sync.ts src/app/header-menu-session.ts); echo prettier=$?
```

期待: `prettier=0`。

- [ ] **Step 4: 「保存」を `N=2` で実行する。** tree は `63af5807536833b94e04d970e30e6513567ac15c`。

### Task 3: 一覧の絞り込みを置き換える

**Files:**
- Modify: `frontend/src/app/list-filter-session.ts`

**Interfaces:**
- Consumes: Task 2 の `WorkspaceSettingSync`。
- Produces: なし（`ListFilterSession` の公開している名前は変わらない）。

- [ ] **Step 1: 「適用」を `N=3` で実行する。**

<!-- patch:task3 -->
```diff
diff --git a/frontend/src/app/list-filter-session.ts b/frontend/src/app/list-filter-session.ts
index ede98baf..d8bbf67a 100644
--- a/frontend/src/app/list-filter-session.ts
+++ b/frontend/src/app/list-filter-session.ts
@@ -1,96 +1,58 @@
-import { DestroyRef, Injectable, inject, signal } from '@angular/core';
+import { DestroyRef, Injectable, inject } from '@angular/core';
 import { Api } from './api';
-import { errorMessage } from './api-error';
 import {
   ListFilter,
   ListFilterView,
   WorkspaceListFilters,
+  WorkspaceListFiltersInput,
   cloneListFilter,
   cloneWorkspaceListFilters,
   emptyListFilter,
   emptyWorkspaceListFilters,
   listFiltersEqual,
 } from './list-filter';
+import { WorkspaceSettingSync } from './workspace-setting-sync';
 
 export const LIST_FILTER_LOAD_FAILURE = 'フィルタ設定を読み込めませんでした。再試行してください。';
 export const LIST_FILTER_SAVE_FAILURE = 'フィルタ設定の保存に失敗しました。';
 export const LIST_FILTER_QUERY_MAX = 200;
 
-const SAVE_DEBOUNCE_MS = 300;
-
 @Injectable({ providedIn: 'root' })
 export class ListFilterSession {
   private readonly api = inject(Api);
   private readonly destroyRef = inject(DestroyRef);
+  private readonly sync = new WorkspaceSettingSync<
+    ListFilterView,
+    ListFilter,
+    WorkspaceListFilters,
+    WorkspaceListFiltersInput
+  >({
+    destroyRef: this.destroyRef,
+    keys: ['board', 'backlog'],
+    empty: emptyWorkspaceListFilters,
+    clone: cloneWorkspaceListFilters,
+    clonePart: cloneListFilter,
+    partsEqual: listFiltersEqual,
+    fromResponse: (res) => this.stripDeletedLabels(cloneWorkspaceListFilters(res)),
+    get: () => this.api.listFilter(),
+    put: (body) => this.api.putListFilter(body),
+    loadFailure: LIST_FILTER_LOAD_FAILURE,
+    saveFailure: LIST_FILTER_SAVE_FAILURE,
+  });
   /** Draft used for UI and client-side matching (both views). */
-  readonly filters = signal<WorkspaceListFilters>(emptyWorkspaceListFilters());
-  readonly loadError = signal('');
-  readonly saveError = signal('');
-  private confirmed: WorkspaceListFilters = emptyWorkspaceListFilters();
-  private loadGeneration = 0;
-  private saveGeneration = 0;
-  private timer?: ReturnType<typeof setTimeout>;
-  private saveInFlight = false;
-  /** True when a debounced whole-workspace PUT should run (both views). */
-  private saveQueued = false;
-  /** True after at least one successful GET so PUT never ships empty sibling views. */
-  private hydrated = false;
+  readonly filters = this.sync.value;
+  readonly loadError = this.sync.loadError;
+  readonly saveError = this.sync.saveError;
 
   /** Deleted label ids observed in this session so in-flight GET/PUT never resurrects them. */
   private readonly deletedLabelIds = new Set<number>();
 
-  constructor() {
-    this.destroyRef.onDestroy(() => {
-      this.clearTimer();
-      this.saveGeneration++;
-      this.loadGeneration++;
-      this.saveInFlight = false;
-    });
-  }
-
   filter(view: ListFilterView): ListFilter {
     return this.filters()[view];
   }
 
   load(options?: { force?: boolean }) {
-    const force = options?.force === true;
-    const hadQueuedSave = this.saveQueued || this.timer !== undefined;
-    // Invalidate in-flight PUT so a stale whole-workspace body cannot overwrite a fresher GET.
-    this.saveGeneration++;
-    this.saveInFlight = false;
-    if (force) {
-      this.clearTimer();
-      this.saveQueued = false;
-    }
-    const generation = ++this.loadGeneration;
-    this.api.listFilter().subscribe({
-      next: (res) => {
-        if (generation !== this.loadGeneration) return;
-        const incoming = this.stripDeletedLabels(cloneWorkspaceListFilters(res));
-        const boardDirty = !force && this.isDirty('board');
-        const backlogDirty = !force && this.isDirty('backlog');
-        const next = cloneWorkspaceListFilters(incoming);
-        if (boardDirty) next.board = cloneListFilter(this.filters().board);
-        if (backlogDirty) next.backlog = cloneListFilter(this.filters().backlog);
-        this.confirmed = {
-          board: boardDirty ? cloneListFilter(this.confirmed.board) : cloneListFilter(incoming.board),
-          backlog: backlogDirty
-            ? cloneListFilter(this.confirmed.backlog)
-            : cloneListFilter(incoming.backlog),
-        };
-        this.filters.set(next);
-        this.hydrated = true;
-        this.loadError.set('');
-        this.saveError.set('');
-        if (boardDirty || backlogDirty || hadQueuedSave || this.saveQueued) {
-          this.scheduleSave();
-        }
-      },
-      error: () => {
-        if (generation !== this.loadGeneration) return;
-        this.loadError.set(LIST_FILTER_LOAD_FAILURE);
-      },
-    });
+    this.sync.load(options);
   }
 
   retryLoad() {
@@ -103,7 +65,7 @@ export class ListFilterSession {
       ...f,
       [view]: { ...f[view], query: clipped },
     }));
-    this.afterLocalEdit(view);
+    this.sync.edited();
   }
 
   toggleStatus(view: ListFilterView, columnId: number) {
@@ -118,7 +80,7 @@ export class ListFilterSession {
         },
       };
     });
-    this.afterLocalEdit(view);
+    this.sync.edited();
   }
 
   toggleLabel(view: ListFilterView, labelId: number) {
@@ -133,7 +95,7 @@ export class ListFilterSession {
         },
       };
     });
-    this.afterLocalEdit(view);
+    this.sync.edited();
   }
 
   /** Remove deleted label from both draft and confirmed filters without marking dirty. */
@@ -143,11 +105,7 @@ export class ListFilterSession {
       ...f,
       labelIds: f.labelIds.filter((id) => id !== labelId),
     });
-    this.confirmed = {
-      board: strip(this.confirmed.board),
-      backlog: strip(this.confirmed.backlog),
-    };
-    this.filters.update((cur) => ({
+    this.sync.rewrite((cur) => ({
       board: strip(cur.board),
       backlog: strip(cur.backlog),
     }));
@@ -170,65 +128,6 @@ export class ListFilterSession {
       ...f,
       [view]: emptyListFilter(),
     }));
-    this.afterLocalEdit(view);
-  }
-
-  private afterLocalEdit(_view: ListFilterView) {
-    if (this.hydrated) {
-      this.bumpLoadGeneration();
-    }
-    this.scheduleSave();
-  }
-
-  private isDirty(view: ListFilterView): boolean {
-    return !listFiltersEqual(this.filters()[view], this.confirmed[view]);
-  }
-
-  private bumpLoadGeneration() {
-    this.loadGeneration++;
-    this.saveGeneration++;
-    this.saveInFlight = false;
-  }
-
-  private scheduleSave() {
-    this.clearTimer();
-    this.saveQueued = true;
-    this.timer = setTimeout(() => this.flushSave(), SAVE_DEBOUNCE_MS);
-  }
-
-  private flushSave() {
-    this.timer = undefined;
-    if (!this.hydrated) {
-      // Wait for first GET so the other view is not PUT as empty defaults.
-      return;
-    }
-    const generation = ++this.saveGeneration;
-    this.saveInFlight = true;
-    const payload = cloneWorkspaceListFilters(this.filters());
-    this.api.putListFilter(payload).subscribe({
-      next: (res) => {
-        if (generation !== this.saveGeneration) return;
-        this.saveInFlight = false;
-        this.saveQueued = false;
-        const next = this.stripDeletedLabels(cloneWorkspaceListFilters(res));
-        this.confirmed = next;
-        this.filters.set(cloneWorkspaceListFilters(next));
-        this.saveError.set('');
-      },
-      error: (error: unknown) => {
-        if (generation !== this.saveGeneration) return;
-        this.saveInFlight = false;
-        this.saveQueued = false;
-        this.filters.set(cloneWorkspaceListFilters(this.confirmed));
-        this.saveError.set(errorMessage(error) || LIST_FILTER_SAVE_FAILURE);
-      },
-    });
-  }
-
-  private clearTimer() {
-    if (this.timer !== undefined) {
-      clearTimeout(this.timer);
-      this.timer = undefined;
-    }
+    this.sync.edited();
   }
 }
```

- [ ] **Step 2: 「検証」を `N=3` で実行する。** 期待は表の Task 3 の行。
- [ ] **Step 3: 「保存」を `N=3` で実行する。** tree は `ff9e21cbadca902316b048867e36b8fc4ffc3a1f`。`list-filter-session.ts` の `toggleStatus` の長い行は元からあり、整形し直さない。
- [ ] **Step 4: 「変異の道具」の写しの作り方と実行を `side=after`、`N=3` で実行する。** 期待は `mutations: 55`、`unexpected: []`。
- [ ] **Step 5: 「戻りの確認」を `N=3` で実行する。**

### Task 4: README と全体の確認

**Files:**
- Modify: `README.md`

- [ ] **Step 1: 「適用」を `N=4` で実行する。**

<!-- patch:task4 -->
```diff
diff --git a/README.md b/README.md
index ecc96a0c..95bdfd28 100644
--- a/README.md
+++ b/README.md
@@ -146,6 +146,7 @@ frontend/src/app/
   add-item-draft.ts    ボード・バックログのアイテム追加の状態と作成の処理
   project-record-list.ts  カバレッジ・性能の記録の一覧の読み込み・読み直し・削除
   record-chart.ts      カバレッジ・性能の記録の推移グラフの座標
+  workspace-setting-sync.ts  ヘッダーメニューと一覧の絞り込みの設定の読み込みと保存
   column-drag.directive.ts  列の並べ替え操作
   command-menu*.ts     ボード・バックログのコマンドメニューと、3画面で使うメニューの一覧
   item-copy-actions.ts ボード・バックログのリンクのコピーとコマンドメニューの生成
```

- [ ] **Step 2: 「検証」を `N=4` で実行する。** 期待は表の Task 4 の行。
- [ ] **Step 3: 「保存」を `N=4` で実行する。** tree は `343807faee5174dee599f7c84075835d84befc6f`。
- [ ] **Step 4: 全体の差分を確かめる。**

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c388
git diff --stat 'HEAD^{tree}' $(cat $C/task4.tree); git diff --check 'HEAD^{tree}' $(cat $C/task4.tree); echo check=$?
git diff --quiet HEAD -- frontend/src/app/auth-session.ts frontend/src/app/header-menu-session.spec.ts frontend/src/app/list-filter-session.spec.ts; echo untouched=$?
grep -rn "saveInFlight" frontend/src/app; echo grep=$?
members() { git show "${1}:frontend/src/app/${2}" | grep -E '^  (readonly )?[A-Za-z_]+( =|\()' | sed -E 's/^  (readonly )?([A-Za-z_]+).*/\2/' | grep -vx constructor; }
for f in header-menu-session.ts list-filter-session.ts; do
  before=$(members HEAD $f); after=$(members $(cat $C/task4.tree) $f)
  test -n "$before" && test "$before" = "$after"; echo members=$? $f $(echo "$after" | wc -l)
done
```

期待: 変わるのは 5 ファイル（`README.md`、`header-menu-session.ts`、`list-filter-session.ts`、`workspace-setting-sync.ts`、`workspace-setting-sync.spec.ts`）、`check=0`、`untouched=0`、`grep=1`（残っていない）。`members=0` が 2 行で、公開のメンバーの数は `header-menu-session.ts` が 7、`list-filter-session.ts` が 11（片付けの公開メソッドが増えていない。設計書の 22）。違うと `members=1` になる。
