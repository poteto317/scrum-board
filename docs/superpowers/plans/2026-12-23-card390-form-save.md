# スプリント詳細とユーザー画面の更新処理を共通にする Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `sprint-detail.ts` の 5 つの操作と `users.ts` の 4 つの操作の共通の部分を、それぞれのファイルの private メソッドにまとめる（振る舞いは変えない）。

**Architecture:** 先に、今のコードで通るテストを足して振る舞いを固定し、そのあと 1 ファイルずつ置き換える。同じ変異を置き換えの前後の写しに当て、狙ったテストが落ちることを確かめる。

**Tech Stack:** Angular 22、RxJS、Vitest。依存の追加とダウンロードはしない。

設計書: `docs/superpowers/specs/2026-12-23-card390-form-save-design.md`（差の扱い・触らない場所はこちらが正）。

## Global Constraints

- 公開している名前（テンプレートとテストが使うメソッドと signal）、失敗の文言、`confirm`・`prompt` の文言は変えない。テンプレートは変えない。
- 今あるスペックは変えない。足す 2 つのスペックも、置き換え（Task 2・4）では変えない。
- 分岐・比較・呼び出し・判定の順は変えない。`users.ts` に `finalize` や世代を足さない。
- 操作が重なると先の印が残る今の不具合は直さない。
- 道具と出力は `C=/private/tmp/claude-501/s/584194714422/scratchpad/c390` に置き、リポジトリに入れない。
- コマンドはリポジトリのルートから始める。1 つのコードの塊を 1 回の呼び出しで実行する。出力先は実行の前に消し、成否は終了コードと件数で見る。全件のテストと変異は同時に走らせない。
- コミット・push・stash はしない。`git checkout` でファイルを戻さない。
- Task 1〜4 がそれぞれ 1 つのコミットの単位。
- コードは、各 Task の diff を `git apply` で当てる（diff はこの文書から取り出す）。
- 型の検査の TS6133 は元からある（app 5 件、spec 11 件）。このため `tsc` は終了コード 2 になるので、件数と他のエラーが 0 件であることで判定する。
- ビルドの CSS の予算の警告（board.css、item-detail.css）は元からある。
- README の「構成」は変えない（本番のファイルは増えず、スペックは 1 つずつ並べていない）。
- 気をつける知見: L-296、L-309、L-311、L-868、L-1849、L-7600、L-7767。

このプランの diff・テストの件数・`frontend/src` の tree の値・変異の結果は、HEAD（`9fa78ff2`、`HEAD:frontend/src` は `fa4700b7a6c4dbcbb591c137dc6689930df98e8f`）の写しで実行して確かめた（変更前は 200 ファイル / 2754 件）。`frontend/src` が変わっていたら、件数と tree の値は合わない。tree は `frontend/src` の部分だけを比べるので、文書のコミットでは変わらない。

## 共通の手順

各 Task の Step で使う。`<n>` は Task の番号。

**適用**（diff を取り出して当てる）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c390; mkdir -p $C; N=<n>; rm -f $C/apply$N.patch
python3 -I - docs/superpowers/plans/2026-12-23-card390-form-save.md task$N > $C/apply$N.patch <<'PY'
import re, sys
text = open(sys.argv[1]).read()
sys.stdout.write(re.search(r'<!-- patch:' + sys.argv[2] + r' -->\n```diff\n(.*?)^```$', text, re.S | re.M).group(1))
PY
git apply --check $C/apply$N.patch && git apply $C/apply$N.patch; echo apply=$?
```

期待: `apply=0`。失敗したら何も適用されていない。原因（先の Task の抜け、プランの行末の空白が消えた、など）を直してから、もう一度実行する。

**検証**（全件のテスト、ビルド、型の検査）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c390; N=<n>; L=$C/verify-task$N; rm -rf $C/dist; rm -f $L-test.log $L-build.log $L-tsc-app.log $L-tsc-spec.log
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

期待: `test=0`、`build=0`、`app TS6133=5 other=0`、`spec TS6133=11 other=0`。件数は次の表。

| Task | Test Files / Tests | 増える件数の内訳 |
| --- | --- | --- |
| 1 | 201 / 2859 | `sprint-detail-actions.spec.ts` の 105 件（5 操作 × 14 ＋ 重なり 7 組 × 2 ＋ 状態 5 ＋ 検査 9 ＋ 離脱 7） |
| 2 | 201 / 2859 | なし |
| 3 | 202 / 2907 | `users.spec.ts` の 48 件（4 操作 × 10 ＋ 入力 8） |
| 4 | 202 / 2907 | なし |

**保存**（`frontend/src` の tree を別の索引で作り、値を比べる。変異のあとの戻りの確認にも使う）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c390; rm -f $C/idx-check
GIT_INDEX_FILE=$C/idx-check git read-tree HEAD && GIT_INDEX_FILE=$C/idx-check git add -A frontend/src \
  && T=$(GIT_INDEX_FILE=$C/idx-check git write-tree) && git rev-parse "${T}:frontend/src" && git diff --check 9fa78ff2 $T -- frontend/src
echo save=$?
```

期待: 各 Task に書いた値と `save=0`。

**変異**（置き換えの前後の写し 3 つを作り、変異を 3 つに分けて同時に走らせる。`<side>` は `before` か `after`、`<label>` はログの名前、`<suite>` は `--suite S`（sprint-detail）か `--suite U`（users）。全件なら `<suite>` を消す）:

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c390; side=<side>; label=<label>
find $C -maxdepth 1 -name "mutate-$side-$label-*.log" -delete
pids=()
for k in 1 2 3; do
  M=$C/mut-$side-$k; rm -rf $M; mkdir -p $M/frontend \
    && cp -R frontend/src frontend/scripts frontend/public frontend/*.json $M/frontend/ \
    && ln -s "$PWD/frontend/node_modules" $M/frontend/node_modules; echo copy=$?
done
for k in 1 2 3; do
  python3 -I $C/mutate.py $side $C/mut-$side-$k --shard $k/3 <suite> > $C/mutate-$side-$label-$k.log 2>&1 &
  pids+=($!)
done
for p in $pids; do wait $p; echo mutate=$?; done
L=($C/mutate-$side-$label-{1,2,3}.log)
grep -hE "^control|^unexpected|matched|not caught" $L
echo total=$(grep -h '^mutations:' $L | awk '{s+=$2} END {print s}') distinct=$(grep -h ': ran=' $L | awk '{print $1}' | sort -u | wc -l | tr -d ' ') timeout=$(grep -h ': ran=' $L | grep -vc 'timeout=0')
```

期待: `copy=0` と `mutate=0` が 3 行ずつ、`control` の行がすべて `exit=0` で全件成功、`unexpected: []` が 3 行、`total` と `distinct` が各 Task に書いた件数、`timeout=0`。数分かかるので、バックグラウンドで実行する。全件のテストと同時には走らせない。写しの node_modules は絶対パスのリンクなので、リポジトリが動いたら最初からやり直す。結果が不安定になる場合は、`1 2 3` と `/3`、`{1,2,3}` を 2 つに減らす。

## 変異の道具

`python3 -I $C/mutate.py <before|after> <写し> [--suite S|U] [--shard K/N] [名前...]`（`$C` に作成済み）。写しの `sprint-detail.ts` か `users.ts` を 1 か所ずつ壊し、そのファイルの新しいスペックだけを走らせて、元に戻す。リポジトリのファイルには触れない。写しは `$C` の下に限る。`--shard K/N` は、変異の一覧を N 個おきに分けた K 番目だけを走らせる。

- 走らせる前に、すべての変異が名指しした場所にちょうど当たることを確かめる。当たらなければ、何も走らせずに終了コード 1。
- 次に、走らせる対象のスペックを無変更の写しで 1 回ずつ走らせる（`control` の行）。全件が実行されて成功し、終了コード 0 でなければ、変異を走らせずに終了コード 1。`mutations:` の数には含めない。
- 「検出」と数えるのは、105 件（users は 48 件）がすべて実行され、狙ったテストがすべて失敗し、時間切れでないとき。起動の失敗、ビルドのエラー、報告がない、件数が違う、は検出と数えない。
- `before` は共通の手順の変異を 5 つ（users は 4 つ）のメソッドに 1 つずつ当て、`after` は共通の private メソッドに 1 回当てる。呼び出し側の引数と確認の条件は、両方で 1 つずつ当てる。
- 期待どおりでない変異があれば、名前を並べて終了コード 1。各変異の失敗したテストと出力は `$C/mutate-<side>-<名前>.log` に残る。

実行は、共通の手順の「変異」で行う。全件の `mutations:` の合計は `before` が 206、`after` が 113。内訳は次の表（道具の出力とは別に、対象を掛け合わせて数えた値）。

| 対象 | before | after |
| --- | --- | --- |
| sprint の共通の手順（13 種類 × 5 操作、after は × 1） | 65 | 13 |
| 世代を進めない | 5 | 1 |
| 呼び出し側（印・出し先・引数 × 5） | 15 | 15 |
| ダイアログを閉じる行と順 | 2 | 2 |
| 確認の条件（3 項 × 5 操作 ＋ 状態など 4） | 19 | 19 |
| 値が同じ場合の 2 項 | 2 | 2 |
| OR の 5 項（before は 2 か所） | 10 | 5 |
| 離脱の確認の組み合わせ | 2 | 4 |
| 早期の return で変わらない側（確認の前 5 ＋ 検査 2 ＋ 変更なし 2） | 9 | 9 |
| sprint の小計 | 129 | 70 |
| users の共通の手順（8 種類 ＋ 解除 1、before は × 4） | 36 | 9 |
| 呼び出し側と確認（4 項目 × 4 操作） | 16 | 16 |
| 一覧の更新 | 13 | 6 |
| 入力 | 6 | 6 |
| 早期の return で変わらない側（確認の前 4 ＋ 取り消し 2） | 6 | 6 |
| users の小計 | 77 | 43 |
| 合計 | 206 | 113 |

`$C` の道具が消えていた場合は、次の表のとおりに作り直す。

| 変異（名前: 壊し方） | 落ちるテスト |
| --- | --- |
| `no-flag` / `no-clear`: 印を立てる行・エラーを消す行を消す。`flag-after-call` / `clear-after-call`: その行を購読の後へ移す | `has only its own flag on ...` |
| `no-project-id`: `projectId` を `undefined` にする | 同上 |
| `finalize-keeps-flag`: `finalize` で印を戻さない | 成功、失敗、値なしの完了 |
| `finalize-any-age` / `next-any-age` / `error-any-age`: 世代の比較を外す | 切り替え後の古い応答、破棄後の応答 |
| `flag-off-outside-finalize`: 印を戻すのを成功と失敗の中へ移す | 成功（読み直しの時点で印が true）、値なしの完了 |
| `wrong-reload-generation`: `generation - 1` を渡す。`no-reload`、`no-error` | 成功 / 読み直しの失敗 / 失敗 |
| `no-generation-bump`: 世代を進めない | その操作が後から始まる重なりの組 |
| `wrong-flag` / `wrong-error` / `wrong-argument`: 呼び出し側の印・出し先・引数を変える | その操作の 1 件目（出し先は失敗も） |
| `complete-stays-open`: ダイアログを閉じない。`close-after-reload`: 読み直しの後で閉じる | `confirmComplete` の成功 |
| `guard-<条件>:<操作>`: 確認の「または」の 1 項を `false` にする | その条件のテスト |
| `unchanged-same-value` / `unchanged-both-empty`: 値が同じ場合の 2 項を 1 つずつ外す | `3 stays` / `undefined stays` |
| `busy-without-<印>`: OR の 1 項を外す（`before` は `canLeave` と `beforeUnload` の両方に 1 つずつ） | その印の離脱のテスト |
| `unsaved-asked-first`、`unload-ignores-dirty`、`unload-ignores-busy`・`canleave-ignores-busy`（`after` だけ） | 優先順 / dirty だけ / 5 つの印 |
| `u-*`（users の共通の手順）: 印・エラーを消す行と順、成功・失敗で印を戻さない、失敗の文言を出さない、`complete` で印を戻す、`takeUntilDestroyed` を足す | 対応する名前のテスト |
| `u-wrong-patch` / `u-wrong-id` / `u-no-replace` / `u-reset-replaces`: 呼び出し側の引数と一覧の更新 | 1 件目、成功のテスト |
| `u-null-list-becomes-empty`、`u-replaces-every-row`、`u-list-read-early`（`before` だけ） | 一覧のテスト |
| `u-guard-*`、`u-reset-*`、`u-rename-*`: 確認と入力の 1 項ずつ | 確認と `prompts` のテスト |
| `guard-clears-error:<操作>` / `u-guard-clears-error:<操作>`: 確認の前でエラーを消す | その操作の確認のテスト |
| `u-cancel-clears-error`: `prompt` の前でエラーを消す | `prompts` の取り消しのテスト |
| `invalid-clears-dirty:<操作>`: 検査の失敗で `metaDirty` を false にする | 検査の失敗のテスト |
| `unchanged-clears-error:<操作>`: 変更がない場合に `saveError` を消す | `only clears the dirty mark` のテスト |

観測できない変異と、その理由は次のとおり。

- `guard-no-sprint:saveMembers`: `sprint` がなければ `membersEditable()` も false なので、次の項で同じく return する。道具は「どのテストも落ちない」ことを確かめる。
- `reloadSprint(generation)` を `reloadSprint(this.actionGeneration)` にする: 直前で 2 つが等しいことを確かめている。道具には入れない。
- `activeId()` を読む行をエラーを消す前へ移す、成功・失敗の中の `set` の順: 同期の代入だけで、間に処理が走らない。道具には入れない。
- `users.ts` を置き換えたあとの「一覧を応答より前に読む」: `replaceUser` は応答を受け取ってから呼ばれ、一覧を引数に持たない。`before` の写しだけで確かめる。

---

### Task 1: sprint-detail の今の振る舞いをテストで固定する

**Files:**
- Create: `frontend/src/app/sprint-detail-actions.spec.ts`

**Interfaces:**
- Consumes: `SprintDetail` の公開しているメソッドと signal、`Api` の `getSprint`・`board`・`patchSprint`・`replaceSprintItems`・`activateSprint`・`completeSprint`、`test/dialog-stub.ts`、`test/item-fixture.ts`。
- Produces: 置き換えの前後で変えずに通すスペック（105 件）。

設計書との対応: 設計書の「`sprint-detail-actions.spec.ts`」の項目を、すべてこのスペックのテストにする（並びは設計書と同じではない）。重なりは、5 つの操作がそれぞれ先と後の両方になる 7 組の表にした（後から始まる側が世代を進めることも確かめるため）。呼び出しの順は、代わりの API の中で記録した `atRequest` で確かめる。

- [ ] **Step 1: 「適用」を `N=1` で実行する。**

<!-- patch:task1 -->
```diff
diff --git a/frontend/src/app/sprint-detail-actions.spec.ts b/frontend/src/app/sprint-detail-actions.spec.ts
new file mode 100644
index 00000000..3397e1b0
--- /dev/null
+++ b/frontend/src/app/sprint-detail-actions.spec.ts
@@ -0,0 +1,568 @@
+import { TestBed } from '@angular/core/testing';
+import { ActivatedRoute } from '@angular/router';
+import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
+import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
+import { Api } from './api';
+import { AuthSession } from './auth-session';
+import { Sprint, SprintStatus } from './models';
+import { ProjectSession } from './project-session';
+import { SprintDetail } from './sprint-detail';
+import { SPRINT_VELOCITY_INPUT_ERROR } from './sprint-detail-helpers';
+import { stubDialog } from './test/dialog-stub';
+import { itemFixture } from './test/item-fixture';
+
+const FLAGS = [
+  'savingMeta',
+  'savingMembers',
+  'savingVelocity',
+  'activating',
+  'completing',
+] as const;
+type Flag = (typeof FLAGS)[number];
+
+type Operation = {
+  name: 'saveMeta' | 'saveVelocity' | 'saveMembers' | 'activate' | 'confirmComplete';
+  api: 'patchSprint' | 'replaceSprintItems' | 'activateSprint' | 'completeSprint';
+  status: SprintStatus;
+  flag: Flag;
+  errorName: 'saveError' | 'completeError';
+  args: unknown[];
+  prepare: (c: SprintDetail) => void;
+};
+
+const OPERATIONS: Operation[] = [
+  {
+    name: 'saveMeta',
+    api: 'patchSprint',
+    status: 'planned',
+    flag: 'savingMeta',
+    errorName: 'saveError',
+    args: [8, { goal: '更新ゴール' }, 1],
+    prepare: (c) => c.onGoalInput('更新ゴール'),
+  },
+  {
+    name: 'saveVelocity',
+    api: 'patchSprint',
+    status: 'completed',
+    flag: 'savingVelocity',
+    errorName: 'saveError',
+    args: [8, { velocity: 9 }, 1],
+    prepare: (c) => c.onVelocityInput('9'),
+  },
+  {
+    name: 'saveMembers',
+    api: 'replaceSprintItems',
+    status: 'planned',
+    flag: 'savingMembers',
+    errorName: 'saveError',
+    args: [8, [10, 11], 1],
+    prepare: (c) => c.toggleMember(11, true),
+  },
+  {
+    name: 'activate',
+    api: 'activateSprint',
+    status: 'planned',
+    flag: 'activating',
+    errorName: 'saveError',
+    args: [8, 1],
+    prepare: () => undefined,
+  },
+  {
+    name: 'confirmComplete',
+    api: 'completeSprint',
+    status: 'active',
+    flag: 'completing',
+    errorName: 'completeError',
+    args: [8, 4, 1],
+    prepare: (c) => c.openComplete(),
+  },
+];
+
+function operation(name: Operation['name']): Operation {
+  return OPERATIONS.find((op) => op.name === name)!;
+}
+
+function sprintSeed(status: SprintStatus, fields: Partial<Sprint> = {}): Sprint {
+  return {
+    id: 8,
+    projectId: 1,
+    name: 'Sprint 8',
+    goal: '初期ゴール',
+    startDate: '2026-11-21',
+    endDate: '2026-12-04',
+    status,
+    velocity: 3,
+    suggestedVelocity: 4,
+    itemCount: 1,
+    items: [{ id: 10, number: 10, title: 'Member A', columnId: 1 }],
+    createdAt: '',
+    updatedAt: '',
+    ...fields,
+  };
+}
+
+const OUTCOMES = ['success', 'failure'] as const;
+
+/** Ends a pending response with `value` or with an error. */
+function settle(response: Subject<Sprint>, outcome: (typeof OUTCOMES)[number], value: Sprint) {
+  if (outcome === 'success') {
+    response.next(value);
+    response.complete();
+  } else {
+    response.error({ error: { message: '捨てられる失敗' } });
+  }
+}
+
+/** What the user can see of the five actions. */
+function state(c: SprintDetail) {
+  return {
+    busy: FLAGS.filter((flag) => c[flag]()),
+    saveError: c.saveError(),
+    completeError: c.completeError(),
+    completeOpen: c.completeOpen(),
+  };
+}
+
+describe('SprintDetail actions', () => {
+  let restoreDialog: () => void;
+
+  beforeEach(() => {
+    restoreDialog = stubDialog();
+  });
+
+  afterEach(() => {
+    restoreDialog();
+    TestBed.resetTestingModule();
+    vi.restoreAllMocks();
+  });
+
+  function setup(status: SprintStatus, fields: Partial<Sprint> = {}) {
+    const seed = sprintSeed(status, fields);
+    const responses: Subject<Sprint>[] = [];
+    const atRequest: ReturnType<typeof state>[] = [];
+    let component: SprintDetail;
+    const request = () =>
+      vi.fn((..._args: unknown[]) => {
+        atRequest.push(state(component));
+        const response = new Subject<Sprint>();
+        responses.push(response);
+        return response;
+      });
+    const api = {
+      getSprint: vi.fn(() => of(seed)),
+      board: vi.fn(() =>
+        of({
+          columns: [{ id: 1, name: 'Todo', position: 0 }],
+          items: [
+            itemFixture({ id: 10, title: 'Member A', columnId: 1, position: 0, canEdit: true }),
+            itemFixture({ id: 11, title: 'Candidate B', columnId: 1, position: 1, canEdit: true }),
+          ],
+          settings: { cardLayout: 'pack', activeProjectId: 1 },
+        }),
+      ),
+      patchSprint: request(),
+      replaceSprintItems: request(),
+      activateSprint: request(),
+      completeSprint: request(),
+    };
+    TestBed.configureTestingModule({
+      imports: [SprintDetail],
+      providers: [
+        { provide: Api, useValue: api },
+        {
+          provide: ActivatedRoute,
+          useValue: { paramMap: new BehaviorSubject(new Map([['id', '8']])) },
+        },
+      ],
+    });
+    const session = TestBed.inject(ProjectSession);
+    session.activeId.set(1);
+    TestBed.inject(AuthSession).user.set({
+      id: 1,
+      loginName: 'admin',
+      displayName: 'Admin',
+      role: 'admin',
+      disabled: false,
+    });
+    const f = TestBed.createComponent(SprintDetail);
+    f.detectChanges();
+    component = f.componentInstance;
+    return { f, c: component, api, session, seed, responses, atRequest };
+  }
+
+  /** Puts an old message in both errors and returns the state to compare with. */
+  function withOldErrors(c: SprintDetail) {
+    c.saveError.set('古い保存の失敗');
+    c.completeError.set('古い完了の失敗');
+    return state(c);
+  }
+
+  /** A page where `op` is ready to be called and both errors hold an old message. */
+  function ready(op: Operation) {
+    const page = setup(op.status);
+    op.prepare(page.c);
+    withOldErrors(page.c);
+    return page;
+  }
+
+  describe.each(OPERATIONS)('$name', (op) => {
+    const otherError = op.errorName === 'saveError' ? 'completeError' : 'saveError';
+
+    it('has only its own flag on and only its own error cleared when the API is called', () => {
+      const { c, api, atRequest } = ready(op);
+      const before = state(c);
+
+      c[op.name]();
+
+      const expected = { ...before, busy: [op.flag], [op.errorName]: '' };
+      expect(atRequest).toEqual([expected]);
+      expect(state(c)).toEqual(expected);
+      expect(api[op.api].mock.calls).toEqual([op.args]);
+    });
+
+    it('does not call the API again while the first call is in flight', () => {
+      const { c, api } = ready(op);
+
+      c[op.name]();
+      c.saveError.set('実行中の保存の文言');
+      c.completeError.set('実行中の完了の文言');
+      const before = state(c);
+      c[op.name]();
+
+      expect(api[op.api]).toHaveBeenCalledTimes(1);
+      expect(state(c)).toEqual(before);
+    });
+
+    it('does not call the API without a sprint', () => {
+      const { c, api } = ready(op);
+      c.sprint.set(null);
+      const before = state(c);
+
+      c[op.name]();
+
+      expect(api[op.api]).not.toHaveBeenCalled();
+      expect(state(c)).toEqual(before);
+    });
+
+    it('does not call the API during a project switch', () => {
+      const { c, api, session } = ready(op);
+      session.switching.set(true);
+      const before = state(c);
+
+      c[op.name]();
+
+      expect(api[op.api]).not.toHaveBeenCalled();
+      expect(state(c)).toEqual(before);
+    });
+
+    it('reloads after a success with the flag on, and turns it off on completion', () => {
+      const { c, api, seed, responses } = ready(op);
+      c.completeOpen.set(true);
+      c[op.name]();
+      let atReload: ReturnType<typeof state> | undefined;
+      api.getSprint.mockClear();
+      api.getSprint.mockImplementation(() => {
+        atReload = state(c);
+        return of({ ...seed, name: '読み直し後' });
+      });
+
+      responses[0].next(seed);
+
+      expect(api.getSprint).toHaveBeenCalledTimes(1);
+      expect(atReload?.busy).toEqual([op.flag]);
+      expect(atReload?.completeOpen).toBe(op.name !== 'confirmComplete');
+      expect(c.sprint()?.name).toBe('読み直し後');
+      expect(state(c).busy).toEqual([op.flag]);
+
+      responses[0].complete();
+
+      expect(state(c).busy).toEqual([]);
+    });
+
+    it('shows a failure in its own error only, without reloading', () => {
+      const { c, api, responses } = ready(op);
+      c.completeOpen.set(true);
+      const before = state(c);
+      c[op.name]();
+      api.getSprint.mockClear();
+
+      responses[0].error({ error: { message: '失敗した' } });
+
+      expect(state(c)).toEqual({ ...before, busy: [], [op.errorName]: '失敗した' });
+      expect(state(c)[otherError]).not.toBe('');
+      expect(api.getSprint).not.toHaveBeenCalled();
+    });
+
+    it('turns the flag off when the response completes without a value', () => {
+      const { c, api, responses } = ready(op);
+      c.completeOpen.set(true);
+      const before = state(c);
+      c[op.name]();
+      api.getSprint.mockClear();
+
+      responses[0].complete();
+
+      expect(state(c)).toEqual({ ...before, busy: [], [op.errorName]: '' });
+      expect(api.getSprint).not.toHaveBeenCalled();
+    });
+
+    it.each(OUTCOMES)('ignores an old %s after a project switch', (outcome) => {
+      const { c, api, seed, responses } = ready(op);
+      c[op.name]();
+      c.reloadForProjectSwitch();
+      op.prepare(c);
+      c[op.name]();
+      expect(api[op.api]).toHaveBeenCalledTimes(2);
+      c.completeOpen.set(true);
+      const before = state(c);
+      api.getSprint.mockClear();
+
+      settle(responses[0], outcome, seed);
+
+      expect(before.busy).toEqual([op.flag]);
+      expect(state(c)).toEqual(before);
+      expect(api.getSprint).not.toHaveBeenCalled();
+    });
+
+    it.each(OUTCOMES)('ignores an old reload %s after a project switch', (outcome) => {
+      const { c, api, seed, responses } = ready(op);
+      c[op.name]();
+      const reload = new Subject<Sprint>();
+      api.getSprint.mockReturnValueOnce(reload);
+      responses[0].next(seed);
+      c.reloadForProjectSwitch();
+
+      settle(reload, outcome, { ...seed, name: '古い読み直し' });
+
+      expect(c.sprint()?.name).toBe('Sprint 8');
+      expect(c.saveError()).toBe('');
+    });
+
+    it('shows a reload failure in saveError', () => {
+      const { c, api, seed, responses } = ready(op);
+      c[op.name]();
+      const completeError = c.completeError();
+      api.getSprint.mockReturnValueOnce(
+        throwError(() => ({ error: { message: '読み直しの失敗' } })),
+      );
+
+      responses[0].next(seed);
+
+      expect(c.saveError()).toBe('読み直しの失敗');
+      expect(c.completeError()).toBe(completeError);
+    });
+
+    it.each(OUTCOMES)('ignores a %s after the page is destroyed', (outcome) => {
+      const { f, c, api, seed, responses } = ready(op);
+      c[op.name]();
+      const before = state(c);
+      api.getSprint.mockClear();
+      f.destroy();
+
+      settle(responses[0], outcome, seed);
+
+      expect(state(c)).toEqual(before);
+      expect(api.getSprint).not.toHaveBeenCalled();
+    });
+  });
+
+  /** Each action at least once as the earlier one and at least once as the later one. */
+  const OVERLAPS = [
+    ['saveMeta', 'saveMembers', 'planned'],
+    ['saveMembers', 'activate', 'planned'],
+    ['activate', 'saveMeta', 'planned'],
+    ['saveVelocity', 'saveMeta', 'completed'],
+    ['saveMeta', 'saveVelocity', 'completed'],
+    ['confirmComplete', 'saveMeta', 'active'],
+    ['saveMeta', 'confirmComplete', 'active'],
+  ] as const;
+
+  describe.each(OVERLAPS)('%s then %s on a %s sprint', (earlier, later, status) => {
+    it.each(OUTCOMES)('discards the earlier %s', (outcome) => {
+      const first = operation(earlier);
+      const second = operation(later);
+      const { c, api, seed, responses } = setup(status);
+      first.prepare(c);
+      c[first.name]();
+      second.prepare(c);
+      c[second.name]();
+      expect(responses).toHaveLength(2);
+      expect(api[second.api].mock.lastCall).toEqual(second.args);
+      const before = state(c);
+      api.getSprint.mockClear();
+
+      settle(responses[0], outcome, seed);
+
+      expect(state(c)).toEqual(before);
+      expect(api.getSprint).not.toHaveBeenCalled();
+
+      responses[1].next(seed);
+      responses[1].complete();
+
+      expect(api.getSprint).toHaveBeenCalledTimes(1);
+      // Known defect kept by the refactoring: the earlier flag stays on because the five actions
+      // share one generation. Change this expectation when that is fixed.
+      expect(state(c).busy).toEqual([first.flag]);
+    });
+  });
+
+  it.each([
+    ['saveVelocity', 'planned'],
+    ['saveVelocity', 'active'],
+    ['saveMembers', 'completed'],
+    ['activate', 'active'],
+    ['activate', 'completed'],
+  ] as const)('%s does not call the API on a %s sprint', (name, status) => {
+    const op = operation(name);
+    const { c, api } = setup(status);
+    op.prepare(c);
+    const before = withOldErrors(c);
+
+    c[name]();
+
+    expect(api[op.api]).not.toHaveBeenCalled();
+    expect(state(c)).toEqual(before);
+  });
+
+  it('confirmComplete does not call the API while the dialog is closed', () => {
+    const { c, api } = setup('active');
+    const before = withOldErrors(c);
+
+    c.confirmComplete();
+
+    expect(api.completeSprint).not.toHaveBeenCalled();
+    expect(state(c)).toEqual(before);
+  });
+
+  describe('input checks', () => {
+    it('saveMeta shows the validation error and does not call the API', () => {
+      const { c, api } = setup('planned');
+      c.onNameInput('');
+      c.completeOpen.set(true);
+      const before = withOldErrors(c);
+
+      c.saveMeta();
+
+      expect(state(c)).toEqual({ ...before, saveError: '名称を1〜120文字で入力してください。' });
+      expect(c.metaDirty()).toBe(true);
+      expect(api.patchSprint).not.toHaveBeenCalled();
+    });
+
+    it('saveMeta only clears the dirty mark when nothing changed', () => {
+      const { c, api } = setup('planned');
+      c.metaDirty.set(true);
+      c.completeOpen.set(true);
+      const before = withOldErrors(c);
+
+      c.saveMeta();
+
+      expect(c.metaDirty()).toBe(false);
+      expect(state(c)).toEqual(before);
+      expect(api.patchSprint).not.toHaveBeenCalled();
+    });
+
+    it('saveVelocity shows the parse error and does not call the API', () => {
+      const { c, api } = setup('completed');
+      c.onVelocityInput('-1');
+      c.completeOpen.set(true);
+      const before = withOldErrors(c);
+
+      c.saveVelocity();
+
+      expect(state(c)).toEqual({ ...before, saveError: SPRINT_VELOCITY_INPUT_ERROR });
+      expect(c.metaDirty()).toBe(true);
+      expect(api.patchSprint).not.toHaveBeenCalled();
+    });
+
+    it.each([
+      [3, '3'],
+      [null, ''],
+      [undefined, ''],
+    ])('saveVelocity only clears the dirty mark when %s stays "%s"', (velocity, draft) => {
+      const { c, api } = setup('completed', { velocity: velocity as number | null });
+      c.onVelocityInput(draft);
+      c.completeOpen.set(true);
+      const before = withOldErrors(c);
+
+      c.saveVelocity();
+
+      expect(c.metaDirty()).toBe(false);
+      expect(state(c)).toEqual(before);
+      expect(api.patchSprint).not.toHaveBeenCalled();
+    });
+
+    it('saveVelocity sends null when a set velocity is emptied', () => {
+      const { c, api } = setup('completed');
+      c.onVelocityInput('');
+
+      c.saveVelocity();
+
+      expect(api.patchSprint.mock.calls).toEqual([[8, { velocity: null }, 1]]);
+    });
+
+    it('confirmComplete shows the validation error in the dialog', () => {
+      const { c, api } = setup('active');
+      c.openComplete();
+      c.completeForm.setValue({ velocity: -1 });
+      const before = withOldErrors(c);
+
+      c.confirmComplete();
+
+      expect(before.completeOpen).toBe(true);
+      expect(state(c)).toEqual({ ...before, completeError: SPRINT_VELOCITY_INPUT_ERROR });
+      expect(api.completeSprint).not.toHaveBeenCalled();
+    });
+  });
+
+  describe('leaving the page', () => {
+    const SAVING = '保存中です。移動すると保存が中断される可能性があります。移動しますか？';
+    const UNSAVED = '未保存の変更があります。変更を破棄して移動しますか？';
+
+    function unloadPrevented(c: SprintDetail): boolean {
+      const event = new Event('beforeunload', { cancelable: true }) as BeforeUnloadEvent;
+      c.beforeUnload(event);
+      return event.defaultPrevented;
+    }
+
+    it.each(FLAGS)('is guarded while %s alone is on, and not after it is off', async (flag) => {
+      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
+      const { c } = setup('planned');
+
+      c[flag].set(true);
+
+      expect(await c.canLeave()).toBe(false);
+      expect(confirm.mock.calls).toEqual([[SAVING]]);
+      confirm.mockReturnValue(true);
+      expect(await c.canLeave()).toBe(true);
+      expect(unloadPrevented(c)).toBe(true);
+
+      c[flag].set(false);
+      confirm.mockClear();
+
+      expect(await c.canLeave()).toBe(true);
+      expect(confirm).not.toHaveBeenCalled();
+      expect(unloadPrevented(c)).toBe(false);
+    });
+
+    it('asks about saving, not about unsaved changes, when both apply', async () => {
+      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
+      const { c } = setup('planned');
+      c.onGoalInput('dirty');
+      c.savingMeta.set(true);
+
+      await c.canLeave();
+
+      expect(confirm.mock.calls).toEqual([[SAVING]]);
+    });
+
+    it('asks about unsaved changes when only a draft is dirty', async () => {
+      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
+      const { c } = setup('planned');
+      c.onGoalInput('dirty');
+
+      expect(await c.canLeave()).toBe(false);
+      expect(confirm.mock.calls).toEqual([[UNSAVED]]);
+      expect(unloadPrevented(c)).toBe(true);
+    });
+  });
+});
```

- [ ] **Step 2: 「検証」を `N=1` で実行する。** 置き換える前のコードで、足したテストがすべて通ることを確かめる（L-296）。
- [ ] **Step 3: 「保存」を実行する。** 値は `c180b883a06cd621eacc1ba07aa26881f03b8655`。

### Task 2: sprint-detail を置き換える

**Files:**
- Modify: `frontend/src/app/sprint-detail.ts`

**Interfaces:**
- Consumes: `reloadSprint(generation: number)`、`actionGeneration`、`errorMessage`。
- Produces（どれも private）: `actionInFlight: Signal<boolean>`、`runSprintAction(busy: WritableSignal<boolean>, errorTarget: WritableSignal<string>, request: (projectId: number | undefined) => Observable<unknown>, onSaved?: () => void): void`。

- [ ] **Step 1: 置き換える前の写しに変異を当てる。** 「変異」を `side=before`、`label=sprint`、`<suite>` を `--suite S` で実行する（`users.spec.ts` はまだない）。期待は `total=129 distinct=129`。

- [ ] **Step 2: 「適用」を `N=2` で実行する。**

<!-- patch:task2 -->
```diff
diff --git a/frontend/src/app/sprint-detail.ts b/frontend/src/app/sprint-detail.ts
index 4c2a7aa8..6dca77f0 100644
--- a/frontend/src/app/sprint-detail.ts
+++ b/frontend/src/app/sprint-detail.ts
@@ -4,6 +4,7 @@ import {
   DestroyRef,
   HostListener,
   OnInit,
+  WritableSignal,
   computed,
   inject,
   signal,
@@ -12,7 +13,7 @@ import {
 import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
 import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
 import { ActivatedRoute, RouterLink } from '@angular/router';
-import { Subscription, finalize, forkJoin } from 'rxjs';
+import { Observable, Subscription, finalize, forkJoin } from 'rxjs';
 import { Api } from './api';
 import { BoardConditionalFetcher } from './board-conditional-fetcher';
 import { errorMessage } from './api-error';
@@ -69,6 +70,14 @@ export class SprintDetail implements OnInit {
   readonly completeOpen = signal(false);
   readonly completeVelocity = signal(0);
   readonly completeError = signal('');
+  private readonly actionInFlight = computed(
+    () =>
+      this.savingMeta() ||
+      this.savingMembers() ||
+      this.savingVelocity() ||
+      this.activating() ||
+      this.completing(),
+  );
 
   /** Drafts live only on this component (L-542). */
   readonly draftName = signal('');
@@ -242,6 +251,36 @@ export class SprintDetail implements OnInit {
     });
   }
 
+  /** Runs one of the five sprint actions. They share `actionGeneration`: a newer one discards the older. */
+  private runSprintAction(
+    busy: WritableSignal<boolean>,
+    errorTarget: WritableSignal<string>,
+    request: (projectId: number | undefined) => Observable<unknown>,
+    onSaved?: () => void,
+  ): void {
+    const generation = ++this.actionGeneration;
+    busy.set(true);
+    errorTarget.set('');
+    const projectId = this.projectSession.activeId() ?? undefined;
+    request(projectId)
+      .pipe(
+        finalize(() => {
+          if (generation === this.actionGeneration) busy.set(false);
+        }),
+      )
+      .subscribe({
+        next: () => {
+          if (generation !== this.actionGeneration) return;
+          onSaved?.();
+          this.reloadSprint(generation);
+        },
+        error: (err) => {
+          if (generation !== this.actionGeneration) return;
+          errorTarget.set(errorMessage(err));
+        },
+      });
+  }
+
   onNameInput(value: string) {
     this.draftName.set(value);
     this.metaDirty.set(true);
@@ -305,27 +344,9 @@ export class SprintDetail implements OnInit {
       this.metaDirty.set(false);
       return;
     }
-    const generation = ++this.actionGeneration;
-    this.savingMeta.set(true);
-    this.saveError.set('');
-    const projectId = this.projectSession.activeId() ?? undefined;
-    this.api
-      .patchSprint(sprint.id, patch, projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.actionGeneration) this.savingMeta.set(false);
-        }),
-      )
-      .subscribe({
-        next: () => {
-          if (generation !== this.actionGeneration) return;
-          this.reloadSprint(generation);
-        },
-        error: (err) => {
-          if (generation !== this.actionGeneration) return;
-          this.saveError.set(errorMessage(err));
-        },
-      });
+    this.runSprintAction(this.savingMeta, this.saveError, (projectId) =>
+      this.api.patchSprint(sprint.id, patch, projectId),
+    );
   }
 
   saveVelocity() {
@@ -348,27 +369,9 @@ export class SprintDetail implements OnInit {
       this.metaDirty.set(false);
       return;
     }
-    const generation = ++this.actionGeneration;
-    this.savingVelocity.set(true);
-    this.saveError.set('');
-    const projectId = this.projectSession.activeId() ?? undefined;
-    this.api
-      .patchSprint(sprint.id, { velocity }, projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.actionGeneration) this.savingVelocity.set(false);
-        }),
-      )
-      .subscribe({
-        next: () => {
-          if (generation !== this.actionGeneration) return;
-          this.reloadSprint(generation);
-        },
-        error: (err) => {
-          if (generation !== this.actionGeneration) return;
-          this.saveError.set(errorMessage(err));
-        },
-      });
+    this.runSprintAction(this.savingVelocity, this.saveError, (projectId) =>
+      this.api.patchSprint(sprint.id, { velocity }, projectId),
+    );
   }
 
   saveMembers() {
@@ -376,27 +379,9 @@ export class SprintDetail implements OnInit {
     if (!sprint || !this.membersEditable() || this.savingMembers() || this.projectSwitching()) {
       return;
     }
-    const generation = ++this.actionGeneration;
-    this.savingMembers.set(true);
-    this.saveError.set('');
-    const projectId = this.projectSession.activeId() ?? undefined;
-    this.api
-      .replaceSprintItems(sprint.id, this.selectedIds(), projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.actionGeneration) this.savingMembers.set(false);
-        }),
-      )
-      .subscribe({
-        next: () => {
-          if (generation !== this.actionGeneration) return;
-          this.reloadSprint(generation);
-        },
-        error: (err) => {
-          if (generation !== this.actionGeneration) return;
-          this.saveError.set(errorMessage(err));
-        },
-      });
+    this.runSprintAction(this.savingMembers, this.saveError, (projectId) =>
+      this.api.replaceSprintItems(sprint.id, this.selectedIds(), projectId),
+    );
   }
 
   activate() {
@@ -404,27 +389,9 @@ export class SprintDetail implements OnInit {
     if (!sprint || sprint.status !== 'planned' || this.activating() || this.projectSwitching()) {
       return;
     }
-    const generation = ++this.actionGeneration;
-    this.activating.set(true);
-    this.saveError.set('');
-    const projectId = this.projectSession.activeId() ?? undefined;
-    this.api
-      .activateSprint(sprint.id, projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.actionGeneration) this.activating.set(false);
-        }),
-      )
-      .subscribe({
-        next: () => {
-          if (generation !== this.actionGeneration) return;
-          this.reloadSprint(generation);
-        },
-        error: (err) => {
-          if (generation !== this.actionGeneration) return;
-          this.saveError.set(errorMessage(err));
-        },
-      });
+    this.runSprintAction(this.activating, this.saveError, (projectId) =>
+      this.api.activateSprint(sprint.id, projectId),
+    );
   }
 
   openComplete() {
@@ -453,28 +420,12 @@ export class SprintDetail implements OnInit {
       return;
     }
     const velocity = validated.velocity;
-    const generation = ++this.actionGeneration;
-    this.completing.set(true);
-    this.completeError.set('');
-    const projectId = this.projectSession.activeId() ?? undefined;
-    this.api
-      .completeSprint(sprint.id, velocity, projectId)
-      .pipe(
-        finalize(() => {
-          if (generation === this.actionGeneration) this.completing.set(false);
-        }),
-      )
-      .subscribe({
-        next: () => {
-          if (generation !== this.actionGeneration) return;
-          this.completeOpen.set(false);
-          this.reloadSprint(generation);
-        },
-        error: (err) => {
-          if (generation !== this.actionGeneration) return;
-          this.completeError.set(errorMessage(err));
-        },
-      });
+    this.runSprintAction(
+      this.completing,
+      this.completeError,
+      (projectId) => this.api.completeSprint(sprint.id, velocity, projectId),
+      () => this.completeOpen.set(false),
+    );
   }
 
   isDirty() {
@@ -482,13 +433,7 @@ export class SprintDetail implements OnInit {
   }
 
   async canLeave(): Promise<boolean> {
-    if (
-      this.savingMeta() ||
-      this.savingMembers() ||
-      this.savingVelocity() ||
-      this.activating() ||
-      this.completing()
-    ) {
+    if (this.actionInFlight()) {
       return window.confirm(
         '保存中です。移動すると保存が中断される可能性があります。移動しますか？',
       );
@@ -499,14 +444,7 @@ export class SprintDetail implements OnInit {
 
   @HostListener('window:beforeunload', ['$event'])
   beforeUnload(event: BeforeUnloadEvent) {
-    if (
-      this.isDirty() ||
-      this.savingMeta() ||
-      this.savingMembers() ||
-      this.savingVelocity() ||
-      this.activating() ||
-      this.completing()
-    ) {
+    if (this.isDirty() || this.actionInFlight()) {
       event.preventDefault();
       event.returnValue = '';
     }
```

- [ ] **Step 3: 「検証」を `N=2` で実行する。**
- [ ] **Step 4: 置き換えた後の写しに変異を当てる。** 「変異」を `side=after`、`label=sprint`、`<suite>` を `--suite S` で実行する。期待は `total=70 distinct=70`。

- [ ] **Step 5: 「保存」を実行する。** 値は `1cf0121995da11ea9a30d41905b1fe49967a9f53`。次で、残った繰り返しがないことも確かめる。

```bash
f=frontend/src/app/sprint-detail.ts
echo generation=$(grep -c '++this.actionGeneration' $f) finalize=$(grep -c 'finalize(' $f) run=$(grep -c 'this.runSprintAction(' $f) inflight=$(grep -c 'this.actionInFlight()' $f)
```

期待: `generation=2`（`reloadForProjectSwitch` と `runSprintAction`）、`finalize=2`（`load` と `runSprintAction`）、`run=5`、`inflight=2`。

### Task 3: users の今の振る舞いをテストで固定する

**Files:**
- Create: `frontend/src/app/users.spec.ts`

**Interfaces:**
- Consumes: `UsersPage` の公開しているメソッドと signal、`UsersSession`（本物）、`Api` の `listUsers`・`patchUser`。
- Produces: 置き換えの前後で変えずに通すスペック（48 件）。

- [ ] **Step 1: 「適用」を `N=3` で実行する。**

<!-- patch:task3 -->
```diff
diff --git a/frontend/src/app/users.spec.ts b/frontend/src/app/users.spec.ts
new file mode 100644
index 00000000..d43e1917
--- /dev/null
+++ b/frontend/src/app/users.spec.ts
@@ -0,0 +1,261 @@
+import { TestBed } from '@angular/core/testing';
+import { provideRouter } from '@angular/router';
+import { of, Subject } from 'rxjs';
+import { afterEach, describe, expect, it, vi } from 'vitest';
+import { Api } from './api';
+import { UserPublic } from './auth';
+import { AuthSession } from './auth-session';
+import { UsersPage } from './users';
+
+type Operation = {
+  name: string;
+  run: (c: UsersPage, user: UserPublic) => void;
+  /** What `window.prompt` answers, for the two operations that ask. */
+  answer: string | null;
+  patch: Record<string, unknown>;
+  replacesRow: boolean;
+};
+
+const OPERATIONS: Operation[] = [
+  {
+    name: 'setDisabled',
+    run: (c, user) => c.setDisabled(user, true),
+    answer: null,
+    patch: { disabled: true },
+    replacesRow: true,
+  },
+  {
+    name: 'setRole',
+    run: (c, user) => c.setRole(user, 'admin'),
+    answer: null,
+    patch: { role: 'admin' },
+    replacesRow: true,
+  },
+  {
+    name: 'resetPassword',
+    run: (c, user) => c.resetPassword(user),
+    answer: 'secret',
+    patch: { password: 'secret' },
+    replacesRow: false,
+  },
+  {
+    name: 'rename',
+    run: (c, user) => c.rename(user),
+    answer: ' Bobby ',
+    patch: { displayName: 'Bobby' },
+    replacesRow: true,
+  },
+];
+
+function userFixture(id: number, loginName: string): UserPublic {
+  return { id, loginName, displayName: loginName, role: 'member', disabled: false };
+}
+
+const alice = userFixture(2, 'alice');
+const bob = userFixture(3, 'bob');
+const updatedBob: UserPublic = { ...bob, displayName: '応答の名前' };
+
+describe('UsersPage user updates', () => {
+  afterEach(() => {
+    TestBed.resetTestingModule();
+    vi.restoreAllMocks();
+  });
+
+  function setup(role: UserPublic['role'] = 'admin') {
+    const responses: Subject<UserPublic>[] = [];
+    const atRequest: { busyId: number | null; actionError: string }[] = [];
+    let component: UsersPage;
+    const api = {
+      listUsers: vi.fn(() => of([alice, bob])),
+      patchUser: vi.fn((_id: number, _patch: Record<string, unknown>) => {
+        atRequest.push({ busyId: component.busyId(), actionError: component.actionError() });
+        const response = new Subject<UserPublic>();
+        responses.push(response);
+        return response;
+      }),
+    };
+    TestBed.configureTestingModule({
+      imports: [UsersPage],
+      providers: [provideRouter([]), { provide: Api, useValue: api }],
+    });
+    TestBed.inject(AuthSession).user.set({ ...userFixture(1, 'me'), role });
+    const f = TestBed.createComponent(UsersPage);
+    f.detectChanges();
+    component = f.componentInstance;
+    return { f, c: component, api, responses, atRequest };
+  }
+
+  function answerPrompt(answer: string | null) {
+    return vi.spyOn(window, 'prompt').mockReturnValue(answer);
+  }
+
+  describe.each(OPERATIONS)('$name', (op) => {
+    /** A page where `op` has been called on bob and its response is pending. */
+    function requested() {
+      answerPrompt(op.answer);
+      const page = setup();
+      page.c.actionError.set('古い失敗');
+      op.run(page.c, bob);
+      return page;
+    }
+
+    it('has the row busy and the old error cleared when the API is called', () => {
+      const { c, api, atRequest } = requested();
+
+      expect(atRequest).toEqual([{ busyId: 3, actionError: '' }]);
+      expect(c.busyId()).toBe(3);
+      expect(c.actionError()).toBe('');
+      expect(api.patchUser.mock.calls).toStrictEqual([[3, op.patch]]);
+    });
+
+    it('does nothing for a user who is not an admin', () => {
+      const prompt = answerPrompt(op.answer);
+      const { c, api } = setup('member');
+      c.actionError.set('古い失敗');
+
+      op.run(c, bob);
+
+      expect(prompt).not.toHaveBeenCalled();
+      expect(api.patchUser).not.toHaveBeenCalled();
+      expect(c.busyId()).toBeNull();
+      expect(c.actionError()).toBe('古い失敗');
+    });
+
+    it('does nothing while another row is busy', () => {
+      const prompt = answerPrompt(op.answer);
+      const { c, api } = setup();
+      c.busyId.set(2);
+      c.actionError.set('古い失敗');
+
+      op.run(c, bob);
+
+      expect(prompt).not.toHaveBeenCalled();
+      expect(api.patchUser).not.toHaveBeenCalled();
+      expect(c.busyId()).toBe(2);
+      expect(c.actionError()).toBe('古い失敗');
+    });
+
+    it(op.replacesRow ? 'replaces the row on success' : 'keeps the list on success', () => {
+      const { c, responses } = requested();
+      const before = c.session.users();
+
+      responses[0].next(updatedBob);
+
+      if (op.replacesRow) {
+        expect(c.session.users()).toEqual([alice, updatedBob]);
+        expect(c.session.users()![0]).toBe(alice);
+      } else {
+        expect(c.session.users()).toBe(before);
+      }
+      expect(c.busyId()).toBeNull();
+      expect(c.actionError()).toBe('');
+    });
+
+    it('works on the list held when the response arrives', () => {
+      const { c, responses } = requested();
+      const carol = userFixture(4, 'carol');
+      const later = [bob, carol];
+      c.session.users.set(later);
+
+      responses[0].next(updatedBob);
+
+      expect(c.session.users()).toEqual(op.replacesRow ? [updatedBob, carol] : later);
+      expect(c.busyId()).toBeNull();
+    });
+
+    it('leaves a missing list alone', () => {
+      const { c, responses } = requested();
+      c.session.users.set(null);
+
+      responses[0].next(updatedBob);
+
+      expect(c.session.users()).toBeNull();
+      expect(c.busyId()).toBeNull();
+    });
+
+    it.each([
+      [{ error: { message: 'サーバーの失敗' } }, 'サーバーの失敗'],
+      [{}, '通信に失敗しました。接続を確認して再試行してください。'],
+    ])('shows the failure %j and releases the row', (error, message) => {
+      const { c, responses } = requested();
+      const before = c.session.users();
+
+      responses[0].error(error);
+
+      expect(c.actionError()).toBe(message);
+      expect(c.busyId()).toBeNull();
+      expect(c.session.users()).toBe(before);
+    });
+
+    it('keeps the row busy when the response completes without a value', () => {
+      const { c, responses } = requested();
+
+      responses[0].complete();
+
+      expect(c.busyId()).toBe(3);
+    });
+
+    it('still applies a success after the page is destroyed', () => {
+      const { f, c, responses } = requested();
+      f.destroy();
+
+      responses[0].next(updatedBob);
+
+      expect(c.session.users()).toEqual(op.replacesRow ? [alice, updatedBob] : [alice, bob]);
+      expect(c.busyId()).toBeNull();
+    });
+  });
+
+  describe('prompts', () => {
+    it('resetPassword asks with the login name', () => {
+      const prompt = answerPrompt(null);
+      const { c } = setup();
+
+      c.resetPassword(bob);
+
+      expect(prompt.mock.calls).toEqual([['「bob」の新しいパスワード']]);
+    });
+
+    it.each([null, ''])('resetPassword does nothing for the answer %j', (answer) => {
+      answerPrompt(answer);
+      const { c, api } = setup();
+      c.actionError.set('古い失敗');
+
+      c.resetPassword(bob);
+
+      expect(api.patchUser).not.toHaveBeenCalled();
+      expect(c.busyId()).toBeNull();
+      expect(c.actionError()).toBe('古い失敗');
+    });
+
+    it('resetPassword sends spaces as they are', () => {
+      answerPrompt('  ');
+      const { c, api } = setup();
+
+      c.resetPassword(bob);
+
+      expect(api.patchUser.mock.calls).toStrictEqual([[3, { password: '  ' }]]);
+    });
+
+    it('rename asks with the current display name', () => {
+      const prompt = answerPrompt(null);
+      const { c } = setup();
+
+      c.rename({ ...bob, displayName: 'Bob' });
+
+      expect(prompt.mock.calls).toEqual([['表示名', 'Bob']]);
+    });
+
+    it.each([null, '', '   '])('rename does nothing for the answer %j', (answer) => {
+      answerPrompt(answer);
+      const { c, api } = setup();
+      c.actionError.set('古い失敗');
+
+      c.rename(bob);
+
+      expect(api.patchUser).not.toHaveBeenCalled();
+      expect(c.busyId()).toBeNull();
+      expect(c.actionError()).toBe('古い失敗');
+    });
+  });
+});
```

- [ ] **Step 2: 「検証」を `N=3` で実行する。** 置き換える前のコードで通ることを確かめる（L-296）。
- [ ] **Step 3: 「保存」を実行する。** 値は `14dcfeb77c070ec5e5cdbfd81f1b2b0b1ae3f413`。

### Task 4: users を置き換える

**Files:**
- Modify: `frontend/src/app/users.ts`

**Interfaces:**
- Consumes: `Api['patchUser']`、`UsersSession.users`、`errorMessage`。
- Produces（どれも private）: `runUserPatch(userId: number, patch: Parameters<Api['patchUser']>[1], onUpdated?: (updated: UserPublic) => void): void`、`replaceUser(updated: UserPublic): void`。

- [ ] **Step 1: 置き換える前の写しに変異を当てる。** 「変異」を `side=before`、`label=users`、`<suite>` を `--suite U` で実行する（写しは `users.spec.ts` を含めて作り直される。`sprint-detail.ts` は置き換えた後のものなので、`--suite U` を省かない）。期待は `total=77 distinct=77`。

- [ ] **Step 2: 「適用」を `N=4` で実行する。**

<!-- patch:task4 -->
```diff
diff --git a/frontend/src/app/users.ts b/frontend/src/app/users.ts
index 19a09f0b..40410da3 100644
--- a/frontend/src/app/users.ts
+++ b/frontend/src/app/users.ts
@@ -69,55 +69,19 @@ export class UsersPage implements OnInit {
 
   setDisabled(user: UserPublic, disabled: boolean) {
     if (!this.isAdmin || this.busyId() != null) return;
-    this.busyId.set(user.id);
-    this.actionError.set('');
-    this.api.patchUser(user.id, { disabled }).subscribe({
-      next: (updated) => {
-        const list = this.session.users();
-        if (list) {
-          this.session.users.set(list.map((u) => (u.id === updated.id ? updated : u)));
-        }
-        this.busyId.set(null);
-      },
-      error: (err) => {
-        this.actionError.set(errorMessage(err));
-        this.busyId.set(null);
-      },
-    });
+    this.runUserPatch(user.id, { disabled }, (updated) => this.replaceUser(updated));
   }
 
   setRole(user: UserPublic, role: 'admin' | 'member') {
     if (!this.isAdmin || this.busyId() != null) return;
-    this.busyId.set(user.id);
-    this.actionError.set('');
-    this.api.patchUser(user.id, { role }).subscribe({
-      next: (updated) => {
-        const list = this.session.users();
-        if (list) {
-          this.session.users.set(list.map((u) => (u.id === updated.id ? updated : u)));
-        }
-        this.busyId.set(null);
-      },
-      error: (err) => {
-        this.actionError.set(errorMessage(err));
-        this.busyId.set(null);
-      },
-    });
+    this.runUserPatch(user.id, { role }, (updated) => this.replaceUser(updated));
   }
 
   resetPassword(user: UserPublic) {
     if (!this.isAdmin || this.busyId() != null) return;
     const password = window.prompt(`「${user.loginName}」の新しいパスワード`);
     if (password == null || password === '') return;
-    this.busyId.set(user.id);
-    this.actionError.set('');
-    this.api.patchUser(user.id, { password }).subscribe({
-      next: () => this.busyId.set(null),
-      error: (err) => {
-        this.actionError.set(errorMessage(err));
-        this.busyId.set(null);
-      },
-    });
+    this.runUserPatch(user.id, { password });
   }
 
   rename(user: UserPublic) {
@@ -126,14 +90,19 @@ export class UsersPage implements OnInit {
     if (name == null) return;
     const displayName = name.trim();
     if (!displayName) return;
-    this.busyId.set(user.id);
+    this.runUserPatch(user.id, { displayName }, (updated) => this.replaceUser(updated));
+  }
+
+  private runUserPatch(
+    userId: number,
+    patch: Parameters<Api['patchUser']>[1],
+    onUpdated?: (updated: UserPublic) => void,
+  ): void {
+    this.busyId.set(userId);
     this.actionError.set('');
-    this.api.patchUser(user.id, { displayName }).subscribe({
+    this.api.patchUser(userId, patch).subscribe({
       next: (updated) => {
-        const list = this.session.users();
-        if (list) {
-          this.session.users.set(list.map((u) => (u.id === updated.id ? updated : u)));
-        }
+        onUpdated?.(updated);
         this.busyId.set(null);
       },
       error: (err) => {
@@ -143,6 +112,13 @@ export class UsersPage implements OnInit {
     });
   }
 
+  private replaceUser(updated: UserPublic): void {
+    const list = this.session.users();
+    if (list) {
+      this.session.users.set(list.map((u) => (u.id === updated.id ? updated : u)));
+    }
+  }
+
   logout() {
     this.auth.logout().subscribe({
       next: () => void this.router.navigateByUrl('/login'),
```

- [ ] **Step 3: 「検証」を `N=4` で実行する。**
- [ ] **Step 4: 置き換えた後の写しに変異を当てる。** 「変異」を `side=after`、`label=users`、`<suite>` を `--suite U` で実行する。期待は `total=43 distinct=43`。

- [ ] **Step 5: 「保存」を実行する。** 値は `1ef2e30ac4dec5fe36e04bbd483d5d9e3beab7b3`。

### Task 5: 全体の確認

**Files:** なし（確認だけ）

- [ ] **Step 1: 変異を全件で当て直す。** 「変異」を `side=after`、`label=all`、`<suite>` を消して実行する。期待は `total=113 distinct=113`。
- [ ] **Step 2: 「検証」を `N=4` で実行し直す。**
- [ ] **Step 3: 全体の差分を確かめる。** 比べる元は変更前の `9fa78ff2` に固定する（コミットの前でも後でも同じ結果になる）。

```bash
C=/private/tmp/claude-501/s/584194714422/scratchpad/c390; rm -f $C/idx-check
T=$(export GIT_INDEX_FILE=$C/idx-check; git read-tree HEAD && git add -A frontend/src && git write-tree)
git diff --name-status 9fa78ff2 $T -- frontend/src
git diff --quiet 9fa78ff2 -- frontend/src/app/sprint-detail.html frontend/src/app/users.html frontend/src/app/sprint-detail.spec.ts frontend/src/app/sprint-detail-project.spec.ts frontend/src/app/users-session.spec.ts README.md; echo untouched=$?
npx --prefix frontend --no-install prettier --check frontend/src/app/sprint-detail.ts frontend/src/app/users.ts frontend/src/app/sprint-detail-actions.spec.ts frontend/src/app/users.spec.ts; echo prettier=$?
members() { git show "${1}:frontend/src/app/${2}" | grep -E '^  (async )?(readonly )?(get |set )?[A-Za-z_]+( =|\()' | sed -E 's/^  (async )?(readonly )?(get |set )?([A-Za-z_]+).*/\4/'; }
for f in sprint-detail.ts users.ts; do
  test "$(members 9fa78ff2 $f)" = "$(members $T $f)"; echo members=$? $f $(members $T $f | wc -l)
done
```

期待: 変わるのは 4 ファイル（`sprint-detail.ts`、`users.ts` が `M`、2 つのスペックが `A`）、`untouched=0`、`prettier=0`。`members=0` が 2 行で、公開のメンバーの数は `sprint-detail.ts` が 47、`users.ts` が 14（private を除いて数える）。
