# スプリントの詳細の「開始」「完了」 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 基本情報の欄を編集したまま「開始」「完了」を押しても、保存の後に 1 回で進むようにする。

**Architecture:** ボタンは `runAfterMetaSaved` を呼ぶ。未保存の入力があれば先に保存し、成功したら `activate` か `openComplete` へ進む。保存中もボタンは無効にしない。

**Tech Stack:** Angular 22、Vitest

設計書: `docs/superpowers/specs/2026-12-25-card398-sprint-heading-actions-design.md`

## Global Constraints

- 変えるのは `frontend/src/app/sprint-detail.ts`、`.html`、`sprint-detail-actions.spec.ts` と文書だけ
- `activate()` と `openComplete()` の動きは変えない。今あるテストは 1 件も書き換えない

### Task 1: 保存を待ってから進む

- [ ] **Step 1: テストを書く**

```diff
diff --git a/frontend/src/app/sprint-detail-actions.spec.ts b/frontend/src/app/sprint-detail-actions.spec.ts
index 585c3a73..44291927 100644
--- a/frontend/src/app/sprint-detail-actions.spec.ts
+++ b/frontend/src/app/sprint-detail-actions.spec.ts
@@ -653,6 +653,19 @@ describe('SprintDetail actions', () => {
       expect(c.isDirty()).toBe(false);
     });
 
+    it('does not show what was saved for one sprint on another', () => {
+      const { c, api, seed, responses, paramMap } = setup('planned');
+      c.onGoalInput('更新ゴール');
+      c.saveMeta();
+      api.getSprint.mockReturnValue(of({ ...seed, id: 9, goal: '別のゴール' }));
+      paramMap.next(new Map([['id', '9']]));
+      api.getSprint.mockReturnValue(new Subject<Sprint>());
+
+      settle(responses[0], 'success', seed);
+
+      expect(c.sprint()?.goal).toBe('別のゴール');
+    });
+
     it('is not carried over to another sprint', () => {
       const { c, api, seed, responses, paramMap } = setup('planned');
       c.onGoalInput('更新ゴール');
@@ -712,6 +725,184 @@ describe('SprintDetail actions', () => {
     expect(state(c)).toEqual(before);
   });
 
+  describe.each([
+    ['activate', 'planned', '開始', '開始中…'],
+    ['openComplete', 'active', '完了', '保存中…'],
+  ] as const)('the button for %s', (action, status, label, waiting) => {
+    // Before the dialog stub goes: an open dialog is closed with the page.
+    afterEach(() => TestBed.resetTestingModule());
+
+    /** The page with its button, and whether the action has run. */
+    function page() {
+      const made = setup(status);
+      const el = made.f.nativeElement as HTMLElement;
+      const button = () => el.querySelector<HTMLButtonElement>('.heading-actions button')!;
+      const goal = () => el.querySelector<HTMLTextAreaElement>('#sprint-detail-goal')!;
+      const ran = () =>
+        action === 'activate'
+          ? made.api.activateSprint.mock.calls.length > 0
+          : made.c.completeOpen();
+      const type = (field: HTMLInputElement | HTMLTextAreaElement, value: string) => {
+        field.value = value;
+        field.dispatchEvent(new Event('input'));
+      };
+      const leave = (field: HTMLElement) => {
+        field.dispatchEvent(new Event('blur'));
+        made.f.detectChanges();
+      };
+      const press = () => {
+        button().click();
+        made.f.detectChanges();
+      };
+      return { ...made, el, button, goal, ran, type, leave, press };
+    }
+
+    it('acts at once when nothing was edited', () => {
+      const { api, press, ran } = page();
+      press();
+      expect(ran()).toBe(true);
+      expect(api.patchSprint).not.toHaveBeenCalled();
+    });
+
+    it('acts at once on a sprint that the input check would reject but nobody edited', () => {
+      const { c, press, ran } = page();
+      c.sprint.update((s) => ({ ...s!, startDate: '2026-12-05' }));
+      c.draftStart.set('2026-12-05');
+      press();
+      expect(ran()).toBe(true);
+      expect(c.saveError()).toBe('');
+    });
+
+    it('takes a press during the save of an edited field, and acts once it is saved', () => {
+      const { f, api, seed, responses, button, goal, ran, type, leave, press } = page();
+      type(goal(), '更新ゴール');
+      leave(goal());
+      expect([button().disabled, button().textContent!.trim()]).toEqual([false, label]);
+      press();
+      expect([button().disabled, button().textContent!.trim()]).toEqual([false, waiting]);
+      press();
+      expect(ran()).toBe(false);
+
+      settle(responses[0], 'success', seed);
+      f.detectChanges();
+
+      expect(ran()).toBe(true);
+      expect(api.patchSprint.mock.calls).toEqual([[8, { goal: '更新ゴール' }, 1]]);
+      if (action === 'activate') {
+        expect(api.activateSprint).toHaveBeenCalledTimes(1);
+        expect([button().disabled, button().textContent!.trim()]).toEqual([true, waiting]);
+      }
+    });
+
+    it('does not act when the save fails, nor after a later save', () => {
+      const { f, c, seed, responses, button, goal, ran, type, leave, press } = page();
+      type(goal(), '更新ゴール');
+      leave(goal());
+      press();
+      settle(responses[0], 'failure', seed, '保存の失敗');
+      f.detectChanges();
+      expect(ran()).toBe(false);
+      expect(c.saveError()).toBe('保存の失敗');
+      expect(goal().value).toBe('更新ゴール');
+      expect(button().textContent!.trim()).toBe(label);
+
+      leave(goal());
+      settle(responses[1], 'success', seed);
+      expect(ran()).toBe(false);
+    });
+
+    it('saves again what an earlier save failed to, and then acts', () => {
+      const { f, api, seed, responses, goal, ran, type, leave, press } = page();
+      type(goal(), '更新ゴール');
+      leave(goal());
+      settle(responses[0], 'failure', seed, '保存の失敗');
+      f.detectChanges();
+      press();
+      expect(ran()).toBe(false);
+      expect(api.patchSprint).toHaveBeenCalledTimes(2);
+      settle(responses[1], 'success', seed);
+      expect(ran()).toBe(true);
+    });
+
+    it('does not act on input that the check rejects', () => {
+      const { c, el, api, ran, type, leave, press } = page();
+      const name = el.querySelector<HTMLInputElement>('#sprint-detail-name')!;
+      type(name, '');
+      leave(name);
+      press();
+      expect(ran()).toBe(false);
+      expect(api.patchSprint).not.toHaveBeenCalled();
+      expect(c.saveError()).toBe('名称を1〜120文字で入力してください。');
+      expect(name.value).toBe('');
+    });
+
+    it('does not send the fields again when pressed between the save and the reload', () => {
+      const { f, api, seed, responses, goal, ran, type, leave, press } = page();
+      api.getSprint.mockReturnValue(new Subject<Sprint>());
+      type(goal(), '更新ゴール');
+      leave(goal());
+      settle(responses[0], 'success', seed);
+      f.detectChanges();
+      press();
+      expect(ran()).toBe(true);
+      expect(api.patchSprint).toHaveBeenCalledTimes(1);
+    });
+
+    it.each([
+      ['a project switch', (p: ReturnType<typeof page>) => p.c.reloadForProjectSwitch()],
+      ['leaving the page', (p: ReturnType<typeof page>) => p.f.destroy()],
+      [
+        'opening another sprint',
+        (p: ReturnType<typeof page>) => {
+          p.api.getSprint.mockReturnValue(of({ ...p.seed, id: 9 }));
+          p.paramMap.next(new Map([['id', '9']]));
+        },
+      ],
+      [
+        'opening another sprint that is still loading',
+        (p: ReturnType<typeof page>) => {
+          p.api.getSprint.mockReturnValue(new Subject<Sprint>());
+          p.paramMap.next(new Map([['id', '9']]));
+        },
+      ],
+    ])('forgets the press on %s', (_name, leavePage) => {
+      const made = page();
+      const { seed, responses, goal, ran, type, leave, press } = made;
+      type(goal(), '更新ゴール');
+      leave(goal());
+      press();
+      leavePage(made);
+      settle(responses[0], 'success', seed);
+      expect(ran()).toBe(false);
+    });
+
+    it('keeps the members from being saved while a press waits', () => {
+      const { f, c, el, seed, responses, goal, type, leave, press } = page();
+      const members = () =>
+        [...el.querySelectorAll('button')].find((b) => b.textContent!.includes('メンバーを保存'))!;
+      c.toggleMember(11, true);
+      type(goal(), '更新ゴール');
+      leave(goal());
+      expect(members().disabled).toBe(false);
+      press();
+      expect(members().disabled).toBe(true);
+      settle(responses[0], 'failure', seed);
+      f.detectChanges();
+      expect(members().disabled).toBe(false);
+    });
+
+    it.each([
+      'savingMembers',
+      status === 'planned' ? 'activating' : 'completing',
+      'switching',
+    ] as const)('is disabled by %s', (flag) => {
+      const { f, c, session, button } = page();
+      (flag === 'switching' ? session.switching : c[flag]).set(true);
+      f.detectChanges();
+      expect(button().disabled).toBe(true);
+    });
+  });
+
   describe('input checks', () => {
     it('saveMeta shows the validation error and does not call the API', () => {
       const { c, api } = setup('planned');
```

- [ ] **Step 2: 落ちることを確かめる**

Run: `cd frontend && npx ng test --watch=false --include='src/app/sprint*.spec.ts'`
Expected: `waitingAction` が無いので、コンパイルで FAIL

- [ ] **Step 3: 直す**

```diff
diff --git a/frontend/src/app/sprint-detail.ts b/frontend/src/app/sprint-detail.ts
index 1bae3c87..0dfa97bb 100644
--- a/frontend/src/app/sprint-detail.ts
+++ b/frontend/src/app/sprint-detail.ts
@@ -36,6 +36,9 @@ import { validateSprintMetaForSave } from './sprint-meta';
 import { ProjectSession } from './project-session';
 import { bindProjectSwitchReload } from './project-switch-reload';
 
+/** What the 開始 and 完了 buttons do. */
+type HeadingAction = 'activate' | 'openComplete';
+
 @Component({
   selector: 'app-sprint-detail',
   imports: [RouterLink, ReactiveFormsModule, Modal, ActiveProjectContext],
@@ -87,6 +90,10 @@ export class SprintDetail implements OnInit {
       this.completing(),
   );
 
+  private readonly nextAction = signal<HeadingAction | null>(null);
+  /** The button that was pressed, while it waits for the fields to be saved. */
+  readonly waitingAction = computed(() => (this.savingMeta() ? this.nextAction() : null));
+
   /** Drafts live only on this component (L-542). */
   readonly draftName = signal('');
   readonly draftGoal = signal('');
@@ -132,6 +139,8 @@ export class SprintDetail implements OnInit {
     }
     const generation = ++this.loadGeneration;
     ++this.reloadGeneration;
+    // Another sprint may be opened during a save: the press was not meant for it.
+    this.nextAction.set(null);
     this.loading.set(true);
     this.error.set('');
     this.saveError.set('');
@@ -351,7 +360,20 @@ export class SprintDetail implements OnInit {
     return this.selectedIds().includes(id);
   }
 
-  saveMeta() {
+  /**
+   * The 開始 and 完了 buttons. Pressing one takes the focus from an edited field, which starts saving
+   * it. The action waits for that save, and does not run when the save or the input check fails.
+   */
+  runAfterMetaSaved(action: HeadingAction) {
+    const sprint = this.sprint();
+    if (!sprint) return;
+    if (this.savingMeta()) this.nextAction.set(action);
+    else if (buildSprintMetaPatch(sprint, this.metaDraft())) this.saveMeta(action);
+    else this[action]();
+  }
+
+  /** `next` runs after the save succeeded. */
+  saveMeta(next: HeadingAction | null = null) {
     const sprint = this.sprint();
     if (!sprint || this.savingMeta() || this.projectSwitching()) return;
     const draft = this.metaDraft();
@@ -370,8 +392,17 @@ export class SprintDetail implements OnInit {
       this.metaDirty.set(false);
       return;
     }
-    this.runSprintAction(this.savingMeta, this.saveError, (projectId) =>
-      this.api.patchSprint(sprint.id, patch, projectId),
+    this.nextAction.set(next);
+    this.runSprintAction(
+      this.savingMeta,
+      this.saveError,
+      (projectId) => this.api.patchSprint(sprint.id, patch, projectId),
+      () => {
+        // The reload comes later. A press before it must not send the same fields again.
+        this.sprint.update((shown) => (shown?.id === sprint.id ? { ...shown, ...patch } : shown));
+        const action = this.nextAction();
+        if (action) this[action]();
+      },
     );
   }
```

```diff
diff --git a/frontend/src/app/sprint-detail.html b/frontend/src/app/sprint-detail.html
index bb57189a..23010b1f 100644
--- a/frontend/src/app/sprint-detail.html
+++ b/frontend/src/app/sprint-detail.html
@@ -31,20 +31,20 @@
           <button
             class="primary"
             type="button"
-            (click)="activate()"
-            [disabled]="activating() || projectSwitching() || savingMeta() || savingMembers()"
+            (click)="runAfterMetaSaved('activate')"
+            [disabled]="activating() || projectSwitching() || savingMembers()"
           >
-            {{ activating() ? '開始中…' : '開始' }}
+            {{ activating() || waitingAction() ? '開始中…' : '開始' }}
           </button>
         }
         @if (s.status === 'active') {
           <button
             class="primary"
             type="button"
-            (click)="openComplete()"
-            [disabled]="completing() || projectSwitching() || savingMeta() || savingMembers()"
+            (click)="runAfterMetaSaved('openComplete')"
+            [disabled]="completing() || projectSwitching() || savingMembers()"
           >
-            完了
+            {{ waitingAction() ? '保存中…' : '完了' }}
           </button>
         }
       </div>
@@ -135,7 +135,9 @@
             class="secondary"
             type="button"
             (click)="saveMembers()"
-            [disabled]="!membersDirty() || savingMembers() || projectSwitching()"
+            [disabled]="
+              !membersDirty() || savingMembers() || projectSwitching() || waitingAction() !== null
+            "
           >
             {{ savingMembers() ? '保存中…' : 'メンバーを保存' }}
           </button>
```

- [ ] **Step 4: 通ることを確かめる**

Run: Step 2 と同じ。Expected: PASS（240 件）
Run: `cd frontend && npm test && npx ng build`。Expected: PASS

### Task 2: 実ブラウザで確かめて記録する

- [ ] **Step 1:** 使い捨ての環境で、`PATCH` を 1 秒遅らせて次を確かめる: ゴールを編集したまま「開始」をゆっくり押す、すぐ離す、名称を空にして「完了」を押す、保存を失敗させて「開始」を押す、欄から Tab でボタンへ移り Enter を押す
- [ ] **Step 2:** `docs/verification.md` に、直す前と後の結果、確かめていない物を書く

## 実装後の変更

レビューで次を変えた。上の差分には反映していない。今の形はソースを見る。

- 保存が成功したら、`sprint` だけでなく欄も、読み直しと同じ規則で合わせる（`showSprint`）。保存中に同じスプリントを開き直していると、古い値が未保存の編集として残るため。
