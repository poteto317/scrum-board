# スプリントの詳細で重なった操作をそれぞれ終わらせる Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** スプリントの詳細で操作が重なっても、それぞれの印と失敗が自分の応答で片付き、未保存の入力が読み直しで消えないようにする。

**Architecture:** 操作の世代はプロジェクトの切り替えと画面を離れるときだけ進め、読み直しには別の世代を使う。読み直しのときに残す入力は、`sprint-detail-helpers.ts` の純粋関数で決める。

**Tech Stack:** Angular 22、RxJS、Vitest。依存の追加はしない。

設計書: `docs/superpowers/specs/2026-12-24-card397-overlapping-sprint-actions-design.md`

## Global Constraints

- 操作の始める前の確認、API の引数、無効にする条件、確認の文言は変えない。
- 変更した場所のほかは整形しない。
- コマンドは `frontend/` で実行する。diff はリポジトリのルートで `git apply` を使って当てる。
- 気をつける知見: L-037、L-868、L-1849。

---

### Task 1: 読み直しのときに残す入力を決める関数

**Files:**
- Modify: `frontend/src/app/sprint-detail-helpers.ts`
- Test: `frontend/src/app/sprint-detail-helpers.spec.ts`

**Interfaces:**
- Produces: `isSprintVelocityChanged(sprint: Sprint, velocity: number | null): boolean`、`hasUnsavedSprintMeta(sprint: Sprint, draft: SprintMetaDraft): boolean`、`carryOverSprintMetaDraft(previous: Sprint, next: Sprint, draft: SprintMetaDraft): SprintMetaDraft`

- [ ] **Step 1: 下の diff のうち spec を当て、落ちることを確かめる**

Run: `node scripts/run-ng-test.mjs --watch=false --include='src/app/sprint-detail-helpers.spec.ts'`
Expected: 関数が export されていないというコンパイルエラーで失敗する（spec が使う 2 つについて出る）

- [ ] **Step 2: diff の残りを当て、通ることを確かめる**

Run: Step 1 と同じ
Expected: すべて成功

```diff
--- a/frontend/src/app/sprint-detail-helpers.ts
+++ b/frontend/src/app/sprint-detail-helpers.ts
@@ -70,6 +70,41 @@ export function buildSprintMetaPatch(sprint: Sprint, draft: SprintMetaDraft): Sp
   return patch;
 }
 
+export function isSprintVelocityChanged(sprint: Sprint, velocity: number | null): boolean {
+  return velocity !== (sprint.velocity ?? null);
+}
+
+function isVelocityEdited(sprint: Sprint, raw: string): boolean {
+  const parsed = parseOptionalSprintVelocityInput(raw);
+  return !parsed.ok || isSprintVelocityChanged(sprint, parsed.velocity);
+}
+
+/** Whether the draft holds anything that saveMeta or saveVelocity would still have to send. */
+export function hasUnsavedSprintMeta(sprint: Sprint, draft: SprintMetaDraft): boolean {
+  return buildSprintMetaPatch(sprint, draft) !== null || isVelocityEdited(sprint, draft.velocity);
+}
+
+/**
+ * The draft to show after a reload replaced `previous` by `next`. A field keeps the user's input only
+ * while it differs from both; an untouched or saved field follows the server.
+ */
+export function carryOverSprintMetaDraft(
+  previous: Sprint,
+  next: Sprint,
+  draft: SprintMetaDraft,
+): SprintMetaDraft {
+  const edited = buildSprintMetaPatch(previous, draft) ?? {};
+  const unsaved = buildSprintMetaPatch(next, draft) ?? {};
+  const kept = sprintMetaDraftFromSprint(next);
+  for (const field of ['name', 'goal', 'startDate', 'endDate'] as const) {
+    if (edited[field] !== undefined && unsaved[field] !== undefined) kept[field] = draft[field];
+  }
+  if (isVelocityEdited(previous, draft.velocity) && isVelocityEdited(next, draft.velocity)) {
+    kept.velocity = draft.velocity;
+  }
+  return kept;
+}
+
 function memberAsCandidateItem(member: SprintItemRef, projectId: number): Item {
   return {
     id: member.id,
--- a/frontend/src/app/sprint-detail-helpers.spec.ts
+++ b/frontend/src/app/sprint-detail-helpers.spec.ts
@@ -4,6 +4,8 @@ import { Item, SPRINT_GOAL_MAX_SCALARS, Sprint } from './models';
 import {
   buildSprintMemberCandidates,
   buildSprintMetaPatch,
+  carryOverSprintMetaDraft,
+  hasUnsavedSprintMeta,
   sprintMetaDraftFromSprint,
   parseOptionalSprintVelocityInput,
   validateSprintCompleteVelocity,
@@ -85,6 +87,81 @@ describe('sprint-detail-helpers', () => {
     expect(buildSprintMetaPatch(s, { ...draft, goal: 'new' })).toEqual({ goal: 'new' });
   });
 
+  describe('unsaved input across a reload', () => {
+    const before = sprint({
+      id: 1,
+      name: 'S',
+      status: 'completed',
+      goal: 'old',
+      startDate: '2026-01-01',
+      endDate: '2026-01-14',
+      velocity: 3,
+    });
+    const after: Sprint = {
+      ...before,
+      name: 'server',
+      goal: 'server',
+      startDate: '2026-02-01',
+      endDate: '2026-02-14',
+      velocity: 5,
+    };
+    const typed = {
+      name: 'typed',
+      goal: 'typed',
+      startDate: '2026-03-01',
+      endDate: '2026-03-14',
+      velocity: '9',
+    };
+    const untouched = sprintMetaDraftFromSprint(before);
+    const loaded = sprintMetaDraftFromSprint(after);
+
+    it('follows the server when nothing was typed', () => {
+      expect(carryOverSprintMetaDraft(before, after, untouched)).toEqual(loaded);
+    });
+
+    it.each(['name', 'goal', 'startDate', 'endDate', 'velocity'] as const)(
+      'keeps only the typed %s',
+      (field) => {
+        const draft = { ...untouched, [field]: typed[field] };
+
+        const kept = carryOverSprintMetaDraft(before, after, draft);
+
+        expect(kept).toEqual({ ...loaded, [field]: typed[field] });
+        expect(hasUnsavedSprintMeta(after, kept)).toBe(true);
+        expect(hasUnsavedSprintMeta(after, loaded)).toBe(false);
+      },
+    );
+
+    it('keeps input that is not valid yet', () => {
+      const draft = { ...untouched, name: '', velocity: '-1' };
+
+      expect(carryOverSprintMetaDraft(before, after, draft)).toEqual({
+        ...loaded,
+        name: '',
+        velocity: '-1',
+      });
+    });
+
+    it('shows a saved field the way the server stored it', () => {
+      const draft = { ...untouched, name: ' server ', velocity: '05' };
+
+      expect(carryOverSprintMetaDraft(before, after, draft)).toEqual(loaded);
+    });
+
+    it('follows the server for an emptied end date, which is never sent', () => {
+      const draft = { ...untouched, endDate: '' };
+
+      expect(carryOverSprintMetaDraft(before, after, draft)).toEqual(loaded);
+    });
+
+    it('treats a missing velocity as an empty one', () => {
+      const none = { ...before, velocity: undefined as unknown as null };
+
+      expect(hasUnsavedSprintMeta(none, sprintMetaDraftFromSprint(none))).toBe(false);
+      expect(hasUnsavedSprintMeta(before, { ...untouched, velocity: '' })).toBe(true);
+    });
+  });
+
   it('buildSprintMemberCandidates filters project + edit and retains members', () => {
     const s = sprint({
       id: 1,
```

### Task 2: 操作と読み直しの世代を分ける

**Files:**
- Modify: `frontend/src/app/sprint-detail.ts`、`frontend/src/app/sprint-detail.html`
- Test: `frontend/src/app/sprint-detail-actions.spec.ts`

**Interfaces:**
- Consumes: Task 1 の 3 つの関数
- Produces: `readonly reloadError: WritableSignal<string>`（テンプレートとテストが使う）

- [ ] **Step 1: 下の diff のうち spec を当て、落ちることを確かめる**

`reloadError` がまだ無くコンパイルできないので、先に `sprint-detail.ts` へ `readonly reloadError = signal('');` だけを足して実行する。

Run: `node scripts/run-ng-test.mjs --watch=false --include='src/app/sprint-detail-actions.spec.ts'`
Expected: 重なりのテスト（`settles each on its own`）などが失敗する。確かめたら、足した 1 行を戻す

- [ ] **Step 2: diff の残りを当て、通ることを確かめる**

Run: `node scripts/run-ng-test.mjs --watch=false --include='src/app/sprint-detail*.spec.ts'`
Expected: 4 ファイル、195 件すべて成功

- [ ] **Step 3: 実装を 1 か所ずつ壊し、テストが落ちることを確かめる**

対象: 操作ごとに世代を進める、印を戻す条件を外す、読み直しの世代の比較と 4 か所の加算を外す、`reloadError` を消す 3 か所を外す、操作を始めるときにも `reloadError` を消す、切り替えの読み込みでも入力を残す、入力を残さない・常に残す・別のスプリントにも残す、失敗の文言をつながない・重ねる、`membersDirty` と `metaDirty` の更新を外す、候補にない選択を外さない、Task 1 の各条件を外す。
Expected: どれも 1 件以上が失敗する

- [ ] **Step 4: 全件のテストとビルド**

Run: `npm test -- --watch=false` と `npm run build`
Expected: 202 ファイル、2978 件すべて成功。ビルドは終了コード 0

```diff
--- a/frontend/src/app/sprint-detail.ts
+++ b/frontend/src/app/sprint-detail.ts
@@ -22,8 +22,12 @@ import { formatItemNumber } from './item-number';
 import { Modal } from './modal';
 import { Item, SPRINT_GOAL_MAX_SCALARS, Sprint, sprintStatusLabel } from './models';
 import {
+  SprintMetaDraft,
   buildSprintMemberCandidates,
   buildSprintMetaPatch,
+  carryOverSprintMetaDraft,
+  hasUnsavedSprintMeta,
+  isSprintVelocityChanged,
   sprintMetaDraftFromSprint,
   parseOptionalSprintVelocityInput,
   validateSprintCompleteVelocity,
@@ -53,7 +57,10 @@ export class SprintDetail implements OnInit {
 
   readonly projectSwitching = computed(() => this.projectSession.switching());
   private loadGeneration = 0;
+  /** Advanced by a project switch and by leaving the page: responses to earlier actions are ignored. */
   private actionGeneration = 0;
+  /** Advanced by every read and by leaving the page: only the newest reload is applied. */
+  private reloadGeneration = 0;
   private projectSwitchSub?: Subscription;
   private routeId = 0;
 
@@ -62,6 +69,7 @@ export class SprintDetail implements OnInit {
   readonly loading = signal(true);
   readonly error = signal('');
   readonly saveError = signal('');
+  readonly reloadError = signal('');
   readonly savingMeta = signal(false);
   readonly savingMembers = signal(false);
   readonly activating = signal(false);
@@ -111,6 +119,7 @@ export class SprintDetail implements OnInit {
       this.projectSwitchSub?.unsubscribe();
       this.loadGeneration++;
       this.actionGeneration++;
+      this.reloadGeneration++;
     });
   }
 
@@ -122,9 +131,11 @@ export class SprintDetail implements OnInit {
       return;
     }
     const generation = ++this.loadGeneration;
+    ++this.reloadGeneration;
     this.loading.set(true);
     this.error.set('');
     this.saveError.set('');
+    this.reloadError.set('');
     const projectId = this.projectSession.activeId() ?? undefined;
     forkJoin({
       sprint: this.api.getSprint(this.routeId, projectId),
@@ -156,6 +167,7 @@ export class SprintDetail implements OnInit {
     this.projectSwitchSub?.unsubscribe();
     const generation = ++this.loadGeneration;
     ++this.actionGeneration;
+    ++this.reloadGeneration;
     this.completeOpen.set(false);
     this.activating.set(false);
     this.completing.set(false);
@@ -165,6 +177,7 @@ export class SprintDetail implements OnInit {
     this.loading.set(true);
     this.error.set('');
     this.saveError.set('');
+    this.reloadError.set('');
     if (this.routeId <= 0) {
       this.loading.set(false);
       this.projectSession.endSwitch();
@@ -192,29 +205,37 @@ export class SprintDetail implements OnInit {
     });
   }
 
-  private applyLoaded(sprint: Sprint, boardItems: Item[]) {
+  /** Shows a loaded sprint. Unsaved input is discarded, unless it was made on `previous`. */
+  private applyLoaded(sprint: Sprint, boardItems: Item[], previous: Sprint | null = null) {
+    this.reloadError.set('');
+    if (!previous) this.saveError.set('');
     if (!this.sprintBelongsToActiveProject(sprint)) {
       return;
     }
+    const draft = previous
+      ? carryOverSprintMetaDraft(previous, sprint, this.metaDraft())
+      : sprintMetaDraftFromSprint(sprint);
     this.sprint.set(sprint);
-    const draft = sprintMetaDraftFromSprint(sprint);
     this.draftName.set(draft.name);
     this.draftGoal.set(draft.goal);
     this.draftStart.set(draft.startDate);
     this.draftEnd.set(draft.endDate);
     this.draftVelocity.set(draft.velocity);
-    this.selectedIds.set((sprint.items ?? []).map((i) => i.id));
-    this.membersDirty.set(false);
-    this.metaDirty.set(false);
-    this.saveError.set('');
-    this.candidates.set(
-      buildSprintMemberCandidates(
-        boardItems,
-        this.projectSession.activeId(),
-        sprint,
-        this.auth.user(),
-      ),
+    this.metaDirty.set(hasUnsavedSprintMeta(sprint, draft));
+    const candidates = buildSprintMemberCandidates(
+      boardItems,
+      this.projectSession.activeId(),
+      sprint,
+      this.auth.user(),
     );
+    this.candidates.set(candidates);
+    if (previous && this.membersDirty() && this.membersEditable()) {
+      // An item without a checkbox could not be deselected, and the server would reject it.
+      this.selectedIds.update((ids) => ids.filter((id) => candidates.some((c) => c.id === id)));
+    } else {
+      this.selectedIds.set((sprint.items ?? []).map((i) => i.id));
+      this.membersDirty.set(false);
+    }
   }
 
   private sprintBelongsToActiveProject(sprint: Sprint): boolean {
@@ -228,37 +249,44 @@ export class SprintDetail implements OnInit {
     return false;
   }
 
-  private reloadSprint(generation: number, onDone?: () => void) {
+  private metaDraft(): SprintMetaDraft {
+    return {
+      name: this.draftName(),
+      goal: this.draftGoal(),
+      startDate: this.draftStart(),
+      endDate: this.draftEnd(),
+      velocity: this.draftVelocity(),
+    };
+  }
+
+  /** Reads the sprint again after an action, keeping the input that is not saved yet. */
+  private reloadSprint() {
+    const generation = ++this.reloadGeneration;
     const projectId = this.projectSession.activeId() ?? undefined;
     forkJoin({
       sprint: this.api.getSprint(this.routeId, projectId),
       fetched: this.boardFetcher.fetch(this.api, projectId),
     }).subscribe({
       next: ({ sprint, fetched }) => {
-        if (generation !== this.actionGeneration) {
-          onDone?.();
-          return;
-        }
-        this.applyLoaded(sprint, fetched.board.items ?? []);
-        onDone?.();
+        if (generation !== this.reloadGeneration) return;
+        const shown = this.sprint();
+        this.applyLoaded(sprint, fetched.board.items ?? [], shown?.id === sprint.id ? shown : null);
       },
       error: (err) => {
-        if (generation === this.actionGeneration) {
-          this.saveError.set(errorMessage(err));
-        }
-        onDone?.();
+        if (generation !== this.reloadGeneration) return;
+        this.reloadError.set(errorMessage(err));
       },
     });
   }
 
-  /** Runs one of the five sprint actions. They share `actionGeneration`: a newer one discards the older. */
+  /** Runs one of the five sprint actions. Different actions may overlap; each settles on its own. */
   private runSprintAction(
     busy: WritableSignal<boolean>,
     errorTarget: WritableSignal<string>,
     request: (projectId: number | undefined) => Observable<unknown>,
     onSaved?: () => void,
   ): void {
-    const generation = ++this.actionGeneration;
+    const generation = this.actionGeneration;
     busy.set(true);
     errorTarget.set('');
     const projectId = this.projectSession.activeId() ?? undefined;
@@ -272,11 +300,15 @@ export class SprintDetail implements OnInit {
         next: () => {
           if (generation !== this.actionGeneration) return;
           onSaved?.();
-          this.reloadSprint(generation);
+          this.reloadSprint();
         },
         error: (err) => {
           if (generation !== this.actionGeneration) return;
-          errorTarget.set(errorMessage(err));
+          const message = errorMessage(err);
+          // An overlapping action may have failed first: keep its message too.
+          errorTarget.update((shown) =>
+            shown && shown !== message ? `${shown} ${message}` : message,
+          );
         },
       });
   }
@@ -322,13 +354,7 @@ export class SprintDetail implements OnInit {
   saveMeta() {
     const sprint = this.sprint();
     if (!sprint || this.savingMeta() || this.projectSwitching()) return;
-    const draft = {
-      name: this.draftName(),
-      goal: this.draftGoal(),
-      startDate: this.draftStart(),
-      endDate: this.draftEnd(),
-      velocity: this.draftVelocity(),
-    };
+    const draft = this.metaDraft();
     const validationError = validateSprintMetaForSave(
       draft.name,
       draft.goal,
@@ -365,7 +391,7 @@ export class SprintDetail implements OnInit {
       return;
     }
     const velocity = parsed.velocity;
-    if (velocity === sprint.velocity || (velocity === null && sprint.velocity == null)) {
+    if (!isSprintVelocityChanged(sprint, velocity)) {
       this.metaDirty.set(false);
       return;
     }
@@ -379,8 +405,11 @@ export class SprintDetail implements OnInit {
     if (!sprint || !this.membersEditable() || this.savingMembers() || this.projectSwitching()) {
       return;
     }
-    this.runSprintAction(this.savingMembers, this.saveError, (projectId) =>
-      this.api.replaceSprintItems(sprint.id, this.selectedIds(), projectId),
+    this.runSprintAction(
+      this.savingMembers,
+      this.saveError,
+      (projectId) => this.api.replaceSprintItems(sprint.id, this.selectedIds(), projectId),
+      () => this.membersDirty.set(false),
     );
   }
 
--- a/frontend/src/app/sprint-detail.html
+++ b/frontend/src/app/sprint-detail.html
@@ -53,6 +53,9 @@
     @if (saveError()) {
       <div class="state-panel" role="alert">{{ saveError() }}</div>
     }
+    @if (reloadError()) {
+      <div class="state-panel" role="alert">{{ reloadError() }}</div>
+    }
 
     <section class="detail-section" aria-labelledby="sprint-meta-heading">
       <h2 id="sprint-meta-heading">基本情報</h2>
--- a/frontend/src/app/sprint-detail-actions.spec.ts
+++ b/frontend/src/app/sprint-detail-actions.spec.ts
@@ -1,6 +1,6 @@
 import { TestBed } from '@angular/core/testing';
 import { ActivatedRoute } from '@angular/router';
-import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
+import { BehaviorSubject, map, of, Subject, throwError } from 'rxjs';
 import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
 import { Api } from './api';
 import { AuthSession } from './auth-session';
@@ -104,12 +104,17 @@ function sprintSeed(status: SprintStatus, fields: Partial<Sprint> = {}): Sprint
 const OUTCOMES = ['success', 'failure'] as const;
 
 /** Ends a pending response with `value` or with an error. */
-function settle(response: Subject<Sprint>, outcome: (typeof OUTCOMES)[number], value: Sprint) {
+function settle(
+  response: Subject<Sprint>,
+  outcome: (typeof OUTCOMES)[number],
+  value: Sprint,
+  message = '捨てられる失敗',
+) {
   if (outcome === 'success') {
     response.next(value);
     response.complete();
   } else {
-    response.error({ error: { message: '捨てられる失敗' } });
+    response.error({ error: { message } });
   }
 }
 
@@ -119,6 +124,7 @@ function state(c: SprintDetail) {
     busy: FLAGS.filter((flag) => c[flag]()),
     saveError: c.saveError(),
     completeError: c.completeError(),
+    reloadError: c.reloadError(),
     completeOpen: c.completeOpen(),
   };
 }
@@ -139,6 +145,7 @@ describe('SprintDetail actions', () => {
   function setup(status: SprintStatus, fields: Partial<Sprint> = {}) {
     const seed = sprintSeed(status, fields);
     const responses: Subject<Sprint>[] = [];
+    const paramMap = new BehaviorSubject(new Map([['id', '8']]));
     const atRequest: ReturnType<typeof state>[] = [];
     let component: SprintDetail;
     const request = () =>
@@ -171,7 +178,7 @@ describe('SprintDetail actions', () => {
         { provide: Api, useValue: api },
         {
           provide: ActivatedRoute,
-          useValue: { paramMap: new BehaviorSubject(new Map([['id', '8']])) },
+          useValue: { paramMap },
         },
       ],
     });
@@ -187,17 +194,18 @@ describe('SprintDetail actions', () => {
     const f = TestBed.createComponent(SprintDetail);
     f.detectChanges();
     component = f.componentInstance;
-    return { f, c: component, api, session, seed, responses, atRequest };
+    return { f, c: component, api, session, seed, responses, atRequest, paramMap };
   }
 
-  /** Puts an old message in both errors and returns the state to compare with. */
+  /** Puts an old message in every error and returns the state to compare with. */
   function withOldErrors(c: SprintDetail) {
     c.saveError.set('古い保存の失敗');
     c.completeError.set('古い完了の失敗');
+    c.reloadError.set('古い読み直しの失敗');
     return state(c);
   }
 
-  /** A page where `op` is ready to be called and both errors hold an old message. */
+  /** A page where `op` is ready to be called and every error holds an old message. */
   function ready(op: Operation) {
     const page = setup(op.status);
     op.prepare(page.c);
@@ -335,21 +343,26 @@ describe('SprintDetail actions', () => {
       settle(reload, outcome, { ...seed, name: '古い読み直し' });
 
       expect(c.sprint()?.name).toBe('Sprint 8');
-      expect(c.saveError()).toBe('');
+      expect(c.reloadError()).toBe('');
     });
 
-    it('shows a reload failure in saveError', () => {
+    it('shows a reload failure in reloadError until a reload succeeds', () => {
       const { c, api, seed, responses } = ready(op);
       c[op.name]();
-      const completeError = c.completeError();
+      const { saveError, completeError } = c;
+      const before = [saveError(), completeError()];
       api.getSprint.mockReturnValueOnce(
         throwError(() => ({ error: { message: '読み直しの失敗' } })),
       );
 
       responses[0].next(seed);
 
-      expect(c.saveError()).toBe('読み直しの失敗');
-      expect(c.completeError()).toBe(completeError);
+      expect(c.reloadError()).toBe('読み直しの失敗');
+      expect([saveError(), completeError()]).toEqual(before);
+
+      responses[0].next(seed);
+
+      expect(c.reloadError()).toBe('');
     });
 
     it.each(OUTCOMES)('ignores a %s after the page is destroyed', (outcome) => {
@@ -378,31 +391,296 @@ describe('SprintDetail actions', () => {
   ] as const;
 
   describe.each(OVERLAPS)('%s then %s on a %s sprint', (earlier, later, status) => {
-    it.each(OUTCOMES)('discards the earlier %s', (outcome) => {
-      const first = operation(earlier);
-      const second = operation(later);
-      const { c, api, seed, responses } = setup(status);
-      first.prepare(c);
-      c[first.name]();
-      second.prepare(c);
-      c[second.name]();
-      expect(responses).toHaveLength(2);
-      expect(api[second.api].mock.lastCall).toEqual(second.args);
-      const before = state(c);
-      api.getSprint.mockClear();
+    describe.each([
+      ['the earlier', 0],
+      ['the later', 1],
+    ] as const)('when %s one settles first', (_which, firstIndex) => {
+      it.each([
+        ['success', 'success'],
+        ['success', 'failure'],
+        ['failure', 'success'],
+        ['failure', 'failure'],
+      ] as const)('settles each on its own: %s, then %s', (...outcomes) => {
+        const { c, api, seed, responses } = setup(status);
+        const ops = [operation(earlier), operation(later)];
+        for (const op of ops) {
+          op.prepare(c);
+          c[op.name]();
+        }
+        expect(responses).toHaveLength(2);
+        expect(api[ops[1].api].mock.lastCall).toEqual(ops[1].args);
+        expect(state(c).busy).toHaveLength(2);
+        api.getSprint.mockClear();
+
+        const errors = { saveError: '', completeError: '' };
+        let reloads = 0;
+        [firstIndex, 1 - firstIndex].forEach((index, step) => {
+          const message = `失敗${step}`;
+          settle(responses[index], outcomes[step], seed, message);
+
+          if (outcomes[step] === 'success') reloads++;
+          else {
+            const name = ops[index].errorName;
+            errors[name] = [errors[name], message].filter(Boolean).join(' ');
+          }
+          expect(state(c)).toMatchObject({
+            ...errors,
+            busy: step === 0 ? [ops[1 - index].flag] : [],
+          });
+          expect(api.getSprint).toHaveBeenCalledTimes(reloads);
+        });
+      });
+    });
+  });
 
-      settle(responses[0], outcome, seed);
+  it('shows the same message once when overlapping actions fail alike', () => {
+    const { c, seed, responses } = setup('planned');
+    c.onGoalInput('更新ゴール');
+    c.saveMeta();
+    c.saveMembers();
 
-      expect(state(c)).toEqual(before);
-      expect(api.getSprint).not.toHaveBeenCalled();
+    settle(responses[0], 'failure', seed, '同じ失敗');
+    settle(responses[1], 'failure', seed, '同じ失敗');
 
-      responses[1].next(seed);
-      responses[1].complete();
+    expect(c.saveError()).toBe('同じ失敗');
+  });
 
-      expect(api.getSprint).toHaveBeenCalledTimes(1);
-      // Known defect kept by the refactoring: the earlier flag stays on because the five actions
-      // share one generation. Change this expectation when that is fixed.
-      expect(state(c).busy).toEqual([first.flag]);
+  it('applies only the newest reload when two overlap', () => {
+    const { c, api, seed, responses } = setup('planned');
+    const reloads = [new Subject<Sprint>(), new Subject<Sprint>()];
+    api.getSprint.mockReturnValueOnce(reloads[0]).mockReturnValueOnce(reloads[1]);
+    c.onGoalInput('更新ゴール');
+    c.saveMeta();
+    c.saveMembers();
+    settle(responses[0], 'success', seed);
+    settle(responses[1], 'success', seed);
+
+    settle(reloads[1], 'success', { ...seed, name: '新しい読み直し' });
+    settle(reloads[0], 'success', { ...seed, name: '古い読み直し' });
+
+    expect(c.sprint()?.name).toBe('新しい読み直し');
+  });
+
+  it.each(OUTCOMES)('ignores an old reload %s after the page is destroyed', (outcome) => {
+    const { f, c, api, seed, responses } = setup('planned');
+    const reload = new Subject<Sprint>();
+    api.getSprint.mockReturnValueOnce(reload);
+    c.activate();
+    settle(responses[0], 'success', seed);
+    f.destroy();
+
+    settle(reload, outcome, { ...seed, name: '古い読み直し' });
+
+    expect(c.sprint()?.name).toBe('Sprint 8');
+    expect(c.reloadError()).toBe('');
+  });
+
+  it.each(['load', 'reloadForProjectSwitch'] as const)('%s clears old failures at once', (name) => {
+    const { c, api } = setup('planned');
+    api.getSprint.mockReturnValue(new Subject<Sprint>());
+    c.saveError.set('保存の失敗');
+    c.reloadError.set('読み直しの失敗');
+
+    c[name]();
+
+    expect(c.saveError()).toBe('');
+    expect(c.reloadError()).toBe('');
+  });
+
+  it('clears a reload failure that came before the page finished loading', () => {
+    const { c, api, seed, responses, paramMap } = setup('planned');
+    c.activate();
+    const load = new Subject<Sprint>();
+    api.getSprint
+      .mockReturnValueOnce(load)
+      .mockReturnValueOnce(throwError(() => ({ error: { message: '読み直しの失敗' } })));
+    paramMap.next(new Map([['id', '9']]));
+    settle(responses[0], 'success', seed);
+    expect(c.reloadError()).toBe('読み直しの失敗');
+
+    settle(load, 'success', { ...seed, id: 9 });
+
+    expect(c.sprint()?.id).toBe(9);
+    expect(c.reloadError()).toBe('');
+  });
+
+  it('clears an action failure that came before another sprint finished loading', () => {
+    const { c, api, seed, responses, paramMap } = setup('planned');
+    c.activate();
+    const load = new Subject<Sprint>();
+    api.getSprint.mockReturnValueOnce(load);
+    paramMap.next(new Map([['id', '9']]));
+    settle(responses[0], 'failure', seed, '前のスプリントの失敗');
+    expect(c.saveError()).toBe('前のスプリントの失敗');
+
+    settle(load, 'success', { ...seed, id: 9 });
+
+    expect(c.sprint()?.id).toBe(9);
+    expect(c.saveError()).toBe('');
+  });
+
+  it('lets the page be used again after overlapping actions', () => {
+    const { f, c, api, seed, responses } = setup('planned');
+    const el = f.nativeElement as HTMLElement;
+    const buttons = () => {
+      f.detectChanges();
+      return [...el.querySelectorAll('button')].map((b) => [b.textContent?.trim(), b.disabled]);
+    };
+    c.toggleMember(11, true);
+    c.saveMembers();
+    c.onGoalInput('更新ゴール');
+    c.saveMeta();
+    expect(buttons()).toEqual([
+      ['開始', true],
+      ['保存中…', true],
+    ]);
+
+    settle(responses[0], 'success', seed);
+    api.getSprint.mockReturnValueOnce(throwError(() => ({ error: { message: '読み直しの失敗' } })));
+    settle(responses[1], 'success', seed);
+
+    expect(buttons()).toEqual([
+      ['開始', false],
+      ['メンバーを保存', true],
+    ]);
+    expect(el.querySelector('[role="alert"]')?.textContent).toContain('読み直しの失敗');
+  });
+
+  describe('unsaved input across a reload', () => {
+    it('keeps the input and the message of a failed saveMeta', () => {
+      const { c, seed, responses } = setup('planned');
+      c.toggleMember(11, true);
+      c.saveMembers();
+      c.onGoalInput('更新ゴール');
+      c.saveMeta();
+
+      settle(responses[1], 'failure', seed, '基本情報の失敗');
+      settle(responses[0], 'success', { ...seed });
+
+      expect(c.draftGoal()).toBe('更新ゴール');
+      expect(c.metaDirty()).toBe(true);
+      expect(c.membersDirty()).toBe(false);
+      expect(c.saveError()).toBe('基本情報の失敗');
+    });
+
+    it('keeps the selection of a failed saveMembers', () => {
+      const { c, api, seed, responses } = setup('planned');
+      c.toggleMember(11, true);
+      c.saveMembers();
+      c.onGoalInput('更新ゴール');
+      c.saveMeta();
+      api.getSprint.mockReturnValue(of({ ...seed, goal: '更新ゴール' }));
+
+      settle(responses[0], 'failure', seed, 'メンバーの失敗');
+      settle(responses[1], 'success', seed);
+
+      expect(c.selectedIds()).toEqual([10, 11]);
+      expect(c.membersDirty()).toBe(true);
+      expect(c.metaDirty()).toBe(false);
+    });
+
+    it('follows the server for saved input', () => {
+      const { c, api, seed, responses } = setup('planned');
+      c.toggleMember(11, true);
+      c.saveMembers();
+      c.onNameInput(' 新しい名前 ');
+      c.saveMeta();
+      const items = [{ id: 12, number: 12, title: 'Member C', columnId: 1 }];
+      api.getSprint.mockReturnValue(of({ ...seed, name: '新しい名前', items }));
+
+      settle(responses[0], 'success', seed);
+      settle(responses[1], 'success', seed);
+
+      expect(c.draftName()).toBe('新しい名前');
+      expect(c.selectedIds()).toEqual([12]);
+      expect(c.isDirty()).toBe(false);
+    });
+
+    it('keeps a selection changed while the reload is pending', () => {
+      const { c, api, seed, responses } = setup('planned');
+      const reload = new Subject<Sprint>();
+      api.getSprint.mockReturnValueOnce(reload);
+      c.toggleMember(11, true);
+      c.saveMembers();
+      settle(responses[0], 'success', seed);
+
+      c.toggleMember(10, false);
+      settle(reload, 'success', seed);
+
+      expect(c.selectedIds()).toEqual([11]);
+      expect(c.membersDirty()).toBe(true);
+    });
+
+    it('drops a selected item that is no longer a candidate', () => {
+      const { c, api, seed, responses } = setup('planned');
+      c.toggleMember(11, true);
+      c.toggleMember(10, false);
+      c.activate();
+      const board = api.board();
+      api.board.mockReturnValue(
+        board.pipe(map((b) => ({ ...b, items: b.items.filter((i) => i.id !== 11) }))),
+      );
+
+      settle(responses[0], 'success', seed);
+
+      expect(c.candidates().map((i) => i.id)).toEqual([10]);
+      expect(c.selectedIds()).toEqual([]);
+      expect(c.membersDirty()).toBe(true);
+    });
+
+    it('drops an unsaved selection once the sprint is completed', () => {
+      const { c, api, seed, responses } = setup('active');
+      c.toggleMember(11, true);
+      c.openComplete();
+      c.confirmComplete();
+      api.getSprint.mockReturnValue(of({ ...seed, status: 'completed' as const }));
+
+      settle(responses[0], 'success', seed);
+
+      expect(c.selectedIds()).toEqual([10]);
+      expect(c.membersDirty()).toBe(false);
+    });
+
+    it.each(['load', 'reloadForProjectSwitch'] as const)('is discarded by %s', (name) => {
+      const { c } = setup('planned');
+      c.onGoalInput('更新ゴール');
+      c.toggleMember(11, true);
+
+      c[name]();
+
+      expect(c.draftGoal()).toBe('初期ゴール');
+      expect(c.selectedIds()).toEqual([10]);
+      expect(c.isDirty()).toBe(false);
+    });
+
+    it('is not carried over to another sprint', () => {
+      const { c, api, seed, responses, paramMap } = setup('planned');
+      c.onGoalInput('更新ゴール');
+      c.toggleMember(11, true);
+      c.activate();
+      const other = { ...seed, id: 9, goal: '別のゴール' };
+      api.getSprint.mockReturnValueOnce(new Subject<Sprint>()).mockReturnValue(of(other));
+      paramMap.next(new Map([['id', '9']]));
+
+      settle(responses[0], 'success', seed);
+
+      expect(c.sprint()?.id).toBe(9);
+      expect(c.draftGoal()).toBe('別のゴール');
+      expect(c.selectedIds()).toEqual([10]);
+      expect(c.isDirty()).toBe(false);
+    });
+
+    it('ignores an old reload after another sprint is opened', () => {
+      const { c, api, seed, responses, paramMap } = setup('planned');
+      const reload = new Subject<Sprint>();
+      api.getSprint.mockReturnValueOnce(reload).mockReturnValue(of({ ...seed, id: 9 }));
+      c.activate();
+      settle(responses[0], 'success', seed);
+      paramMap.next(new Map([['id', '9']]));
+
+      settle(reload, 'success', seed);
+
+      expect(c.sprint()?.id).toBe(9);
     });
   });
 
```
