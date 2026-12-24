# #400 プロジェクトの参加者の権限 第 3 段階 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 使えるプロジェクトが 0 件の利用者に、プロジェクトが必要な画面の代わりに「プロジェクトがありません。」と作成への導線を出す。

**Architecture:** 設計書（`docs/superpowers/specs/2026-12-24-card400-project-members-design.md`）の「分けて出す順」の 3。`ProjectSession.hasNoProjects` で 0 件を判定し、経路の `data` に印の付いた画面では、`App` が `router-outlet` を外して案内に差し替える。画面ごとの分岐は足さない。

**Tech Stack:** Angular 22、Vitest

## Global Constraints

- 最後の 1 つのプロジェクトは削除できないので、第 4 段階が入るまで、この画面は利用者に出ない。サーバは変えない。
- 読み込みの失敗を 0 件とみなさない（L-001）。読み込みが終わるまでは今までどおり画面を出す。
- 切り替え中に遅れて届いた応答で、使用中のプロジェクトを変えない（L-860）。

設計書とプランは、Task 1 の前に `docs:` で別にコミットする。

---

### Task 1: 0 件の状態

**Files:**
- Modify: `frontend/src/app/project-session.ts`
- Test: `frontend/src/app/project-session.spec.ts`

**Interfaces:**
- Produces: `ProjectSession.hasNoProjects: Signal<boolean>`。`syncActiveFromBoard(0)` は一覧ごと空にする。

- [ ] **Step 1: テストを足す**

```diff
diff --git a/frontend/src/app/project-session.spec.ts b/frontend/src/app/project-session.spec.ts
index 694e4bd8..b18c9ab1 100644
--- a/frontend/src/app/project-session.spec.ts
+++ b/frontend/src/app/project-session.spec.ts
@@ -66,8 +66,62 @@ describe('ProjectSession', () => {
     session.activeId.set(2);
     session.syncActiveFromBoard(undefined, true);
     expect(session.activeId()).toBe(2);
-    session.syncActiveFromBoard(0, true);
-    expect(session.activeId()).toBe(2);
+  });
+
+  it('drops every project when the server reports that none is usable', () => {
+    session.load();
+    flushLoad(2);
+    expect(session.hasNoProjects()).toBe(false);
+    session.viewFromDeepLink(1);
+    session.syncActiveFromBoard(0);
+    expect(session.projects()).toEqual([]);
+    expect(session.activeId()).toBeNull();
+    expect(session.ephemeralActiveView()).toBe(false);
+    expect(session.hasNoProjects()).toBe(true);
+  });
+
+  it('ignores a late 0 while switching', () => {
+    session.projects.set([main, next]);
+    session.activeId.set(1);
+    session.switching.set(true);
+    session.syncActiveFromBoard(0);
+    expect(session.activeId()).toBe(1);
+    expect(session.projects()).toHaveLength(2);
+  });
+
+  it('loads an empty workspace and ends a pending switch', () => {
+    expect(session.hasNoProjects()).toBe(false);
+    session.activeId.set(9);
+    session.switching.set(true);
+    session.load();
+    http.expectOne('/api/projects').flush({ projects: [] });
+    http.expectOne('/api/board/meta').flush({
+      columns: [],
+      settings: { cardLayout: 'pack', activeProjectId: 0 },
+    });
+    expect(session.hasNoProjects()).toBe(true);
+    expect(session.activeId()).toBeNull();
+    expect(session.switching()).toBe(false);
+  });
+
+  it('trusts the project list over a 0 from the separate meta request', () => {
+    session.projects.set([main, next]);
+    session.viewFromDeepLink(1);
+    session.load();
+    flushLoad(0);
+    expect(session.projects()).toHaveLength(2);
+    expect(session.activeId()).toBe(1);
+    expect(session.ephemeralActiveView()).toBe(true);
+  });
+
+  it('does not treat a failed load as an empty workspace', () => {
+    session.load();
+    http.expectOne('/api/board/meta').flush({
+      columns: [],
+      settings: { cardLayout: 'pack', activeProjectId: 0 },
+    });
+    http.expectOne('/api/projects').flush('x', { status: 500, statusText: 'error' });
+    expect(session.hasNoProjects()).toBe(false);
   });
 
   it('clears activeId on clearIfMissing only when it was not a positive id', () => {
```

- [ ] **Step 2: 失敗を確かめる**

Run: `cd frontend && npx ng test --watch=false --include='src/app/project-session.spec.ts'`
Expected: `hasNoProjects` が無くてビルドに失敗する。

- [ ] **Step 3: 実装する**

```diff
diff --git a/frontend/src/app/project-session.ts b/frontend/src/app/project-session.ts
index 0da64e70..b8d29828 100644
--- a/frontend/src/app/project-session.ts
+++ b/frontend/src/app/project-session.ts
@@ -1,4 +1,4 @@
-import { Injectable, inject, signal } from '@angular/core';
+import { Injectable, computed, inject, signal } from '@angular/core';
 import { defer, EMPTY, Observable, Subject, forkJoin, throwError } from 'rxjs';
 import { catchError, map, tap } from 'rxjs';
 import { Api } from './api';
@@ -44,6 +44,8 @@ export class ProjectSession {
   readonly activeId = signal<number | null>(null);
   /** True after the first successful load (projects + activeId hydrate). */
   readonly bootstrapped = signal(false);
+  /** True once the load has shown that the user has no project. A failed load is not "none" (L-001). */
+  readonly hasNoProjects = computed(() => this.bootstrapped() && this.projects().length === 0);
   /** True from the start of a project switch until board/backlog reload ends. */
   readonly switching = signal(false);
   /**
@@ -55,7 +57,8 @@ export class ProjectSession {
   readonly error = signal('');
   /**
    * True while `activeId` was set from a board URL deep link without PATCH.
-   * Poll / board GET must use `activeId`; syncActiveFromBoard must not rewind.
+   * Poll / board GET must use `activeId`; syncActiveFromBoard must not rewind,
+   * except for 0 (no usable project), which clears it.
    */
   readonly ephemeralActiveView = signal(false);
 
@@ -81,12 +84,17 @@ export class ProjectSession {
    * 既に正の `activeId` があるとき、欠落ではクリアしない（起動の二重 GET で消さない）。
    * `switching` 中は no-op（L-860）: switchTo 直後の遅延 GET が旧 activeProjectId で巻き戻さない。
    * GET 成功＝常に active 反映、ではない。
+   * サーバの 0 は欠落と違い「使えるプロジェクトが無い」なので、一覧ごと空にする。
    */
   syncActiveFromBoard(activeProjectId: unknown, clearIfMissing = false): void {
-    if (this.ephemeralActiveView()) return;
     // While switchTo is in flight, a late board GET (initial load / poll) must not
     // rewind activeId to the previous project (L-860 / deep-link race).
     if (this.switching()) return;
+    if (activeProjectId === 0) {
+      this.enterNoProjects();
+      return;
+    }
+    if (this.ephemeralActiveView()) return;
     const next = parseActiveProjectId(activeProjectId);
     if (next != null) {
       this.activeId.set(next);
@@ -98,6 +106,14 @@ export class ProjectSession {
     this.activeId.set(null);
   }
 
+  private enterNoProjects(): void {
+    this.projects.set([]);
+    this.activeId.set(null);
+    this.ephemeralActiveView.set(false);
+    // The view that would call endSwitch() is removed together with the last project.
+    this.switching.set(false);
+  }
+
   load(): void {
     const generation = ++this.loadGeneration;
     forkJoin({
@@ -106,9 +122,17 @@ export class ProjectSession {
     }).subscribe({
       next: ({ projects, meta }) => {
         if (generation !== this.loadGeneration) return;
-        // Resolve activeId before projects; header select mounts only after bootstrapped.
-        this.syncActiveFromBoard(normalizeBoardMeta(meta).settings.activeProjectId, true);
-        this.projects.set(sortProjects(projects.projects ?? []));
+        const list = sortProjects(projects.projects ?? []);
+        if (list.length === 0) {
+          this.enterNoProjects();
+        } else {
+          // Resolve activeId before projects; header select mounts only after bootstrapped.
+          // The list decides "none" here. Parse first, so that a 0 from the separate meta GET
+          // counts as missing and does not empty the list.
+          const metaActiveId = normalizeBoardMeta(meta).settings.activeProjectId;
+          this.syncActiveFromBoard(parseActiveProjectId(metaActiveId), true);
+          this.projects.set(list);
+        }
         this.bootstrapped.set(true);
         this.error.set('');
       },
```

- [ ] **Step 4: 通ることを確かめてコミット**

Run: Step 2 と同じ。Expected: すべて成功。`feat(frontend): 使えるプロジェクトが無い状態を判定する`

### Task 2: 画面の差し替え

**Files:**
- Create: `frontend/src/app/needs-project.ts`、`frontend/src/app/no-project.ts`、`frontend/src/app/no-project.spec.ts`
- Modify: `frontend/src/app/app.ts`、`frontend/src/app/app.html`、`frontend/src/app/app.routes.ts`、`frontend/src/app/project-switcher.html`（0 件の表示）

**Interfaces:**
- Consumes: `ProjectSession.hasNoProjects`
- Produces: `NEEDS_PROJECT`、`routeNeedsProject(root)`、`NoProject`

- [ ] **Step 1: テストを足す**

```diff
diff --git a/frontend/src/app/no-project.spec.ts b/frontend/src/app/no-project.spec.ts
new file mode 100644
index 00000000..0c5b97f8
--- /dev/null
+++ b/frontend/src/app/no-project.spec.ts
@@ -0,0 +1,181 @@
+import { Component } from '@angular/core';
+import { provideHttpClient } from '@angular/common/http';
+import { provideHttpClientTesting } from '@angular/common/http/testing';
+import { TestBed } from '@angular/core/testing';
+import { provideRouter, Route, Router } from '@angular/router';
+import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
+import { App } from './app';
+import { routes } from './app.routes';
+import { AuthSession } from './auth-session';
+import { ProjectSession } from './project-session';
+
+let created = 0;
+let initialized = 0;
+let destroyed = 0;
+let leavable = true;
+
+@Component({ template: '<p class="screen">screen</p>' })
+class Screen {
+  constructor() {
+    created++;
+  }
+  ngOnInit() {
+    initialized++;
+  }
+  ngOnDestroy() {
+    destroyed++;
+  }
+  canLeave() {
+    return leavable;
+  }
+}
+
+/** The real routes with their data and leave guards, but a stub in place of each screen. */
+const stubbed: Route[] = routes.map((route) =>
+  route.loadComponent
+    ? { ...route, loadComponent: undefined, component: Screen, canActivate: [] }
+    : route,
+);
+
+const replaced = [
+  '/',
+  '/backlog',
+  '/sprints',
+  '/sprints/3',
+  '/recurring',
+  '/archive',
+  '/trash',
+  '/roadmap',
+  '/coverage',
+  '/perf',
+  '/code-lines',
+  '/item-templates',
+  '/ai-chat',
+];
+const kept = [
+  '/projects',
+  '/users',
+  '/settings',
+  '/weekly-report',
+  '/items/5',
+  '/items/5/solution',
+];
+
+const main = { id: 1, name: 'メイン', position: 0 };
+
+describe('no project', () => {
+  let session: ProjectSession;
+  let router: Router;
+  let f: ReturnType<typeof TestBed.createComponent<App>>;
+
+  beforeEach(() => {
+    created = initialized = destroyed = 0;
+    leavable = true;
+    TestBed.configureTestingModule({
+      imports: [App],
+      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter(stubbed)],
+    });
+    session = TestBed.inject(ProjectSession);
+    router = TestBed.inject(Router);
+    TestBed.inject(AuthSession).status.set('authenticated');
+    vi.spyOn(session, 'load').mockImplementation(() => {});
+    f = TestBed.createComponent(App);
+    f.detectChanges();
+  });
+
+  afterEach(() => TestBed.resetTestingModule());
+
+  async function open(url: string) {
+    const moved = await router.navigateByUrl(url);
+    f.detectChanges();
+    return moved;
+  }
+
+  const shows = (selector: string) =>
+    f.nativeElement.querySelector(`.app-main ${selector}`) != null;
+
+  it.each(replaced)('replaces %s with a link to create one', async (url) => {
+    session.bootstrapped.set(true);
+    await open(url);
+    expect(shows('.screen')).toBe(false);
+    expect(shows('app-no-project a[href="/projects"]')).toBe(true);
+    // The router builds the screen before App removes it. Screens send requests from ngOnInit on.
+    expect(initialized).toBe(0);
+  });
+
+  it('has decided for every screen whether it needs a project', () => {
+    const paths = routes
+      .filter((r) => r.loadComponent && r.path !== 'login')
+      .map((r) => `/${r.path}`);
+    const decided = [...replaced, ...kept].map((url) =>
+      url.replace('/3', '/:id').replace('/5', '/:number'),
+    );
+    expect(decided.sort()).toEqual(paths.sort());
+  });
+
+  it.each(kept)('keeps %s', async (url) => {
+    session.bootstrapped.set(true);
+    await open(url);
+    expect(shows('.screen')).toBe(true);
+    expect(shows('app-no-project')).toBe(false);
+  });
+
+  it('says in the header that there is no project, not that it is loading', () => {
+    const trigger = () =>
+      f.nativeElement.querySelector('#project-select-trigger').textContent.trim();
+    expect(trigger()).toBe('…');
+    session.bootstrapped.set(true);
+    f.detectChanges();
+    expect(trigger()).toBe('プロジェクトなし');
+  });
+
+  it('shows a project error once', async () => {
+    session.bootstrapped.set(true);
+    await open('/');
+    session.error.set('読み込めませんでした');
+    f.detectChanges();
+    expect(f.nativeElement.querySelectorAll('[role="alert"]')).toHaveLength(1);
+  });
+
+  it('keeps the screen until the load has finished', async () => {
+    await open('/backlog');
+    expect(shows('.screen')).toBe(true);
+  });
+
+  it('removes the open screen when the last project is gone, and builds it again after a create', async () => {
+    session.projects.set([main]);
+    session.activeId.set(1);
+    session.bootstrapped.set(true);
+    await open('/backlog');
+    expect([created, destroyed]).toEqual([1, 0]);
+
+    session.syncActiveFromBoard(0);
+    f.detectChanges();
+    expect(shows('app-no-project')).toBe(true);
+    expect([created, destroyed]).toEqual([1, 1]);
+
+    session.projects.set([main]);
+    f.detectChanges();
+    expect(shows('.screen')).toBe(true);
+    expect([created, destroyed]).toEqual([2, 1]);
+  });
+
+  it('still asks the sprint detail before leaving while its screen is there', async () => {
+    session.projects.set([main]);
+    session.bootstrapped.set(true);
+    await open('/sprints/3');
+    leavable = false;
+    expect(await open('/projects')).toBe(false);
+    expect(router.url).toBe('/sprints/3');
+  });
+
+  it('can leave the sprint detail after its screen was removed', async () => {
+    session.projects.set([main]);
+    session.bootstrapped.set(true);
+    await open('/sprints/3');
+    session.syncActiveFromBoard(0);
+    f.detectChanges();
+    expect(await open('/projects')).toBe(true);
+    expect(shows('.screen')).toBe(true);
+  });
+});
```

- [ ] **Step 2: 失敗を確かめる**

Run: `cd frontend && npx ng test --watch=false --include='src/app/no-project.spec.ts'`
Expected: 差し替えのテストが失敗する。

- [ ] **Step 3: 実装する**

画面を外した後は、`canDeactivate` に渡る部品が `null` になる。スプリントの詳細のガードは `null` なら移動を許す。

```diff
diff --git a/frontend/src/app/app.html b/frontend/src/app/app.html
index 47313809..2d16466f 100644
--- a/frontend/src/app/app.html
+++ b/frontend/src/app/app.html
@@ -358,7 +358,11 @@
       </aside>
     }
     <div class="app-main">
-      <router-outlet />
+      @if (showNoProject()) {
+        <app-no-project />
+      } @else {
+        <router-outlet />
+      }
     </div>
   </div>
   <app-back-to-top [aiChatFab]="showAiChatFab()" [dockOpen]="dockOpen()" />
diff --git a/frontend/src/app/app.routes.ts b/frontend/src/app/app.routes.ts
index d215677c..c0d95a31 100644
--- a/frontend/src/app/app.routes.ts
+++ b/frontend/src/app/app.routes.ts
@@ -3,43 +3,57 @@ import type { ItemDetail } from './item-detail';
 import type { ItemSolution } from './item-solution';
 import type { SprintDetail } from './sprint-detail';
 import { authGuard, guestGuard } from './auth.guard';
+import { NEEDS_PROJECT } from './needs-project';
+
 export const routes: Routes = [
   {
     path: 'login',
     loadComponent: () => import('./login').then((m) => m.Login),
     canActivate: [guestGuard],
   },
-  { path: '', loadComponent: () => import('./board').then((m) => m.Board), canActivate: [authGuard] },
+  {
+    path: '',
+    loadComponent: () => import('./board').then((m) => m.Board),
+    canActivate: [authGuard],
+    data: NEEDS_PROJECT,
+  },
   {
     path: 'backlog',
     loadComponent: () => import('./backlog').then((m) => m.Backlog),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'roadmap',
     loadComponent: () => import('./roadmap').then((m) => m.Roadmap),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'sprints',
     loadComponent: () => import('./sprints').then((m) => m.Sprints),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'sprints/:id',
     loadComponent: () => import('./sprint-detail').then((m) => m.SprintDetail),
     canActivate: [authGuard],
-    canDeactivate: [(component: SprintDetail) => component.canLeave()],
+    data: NEEDS_PROJECT,
+    // App removes the outlet when no project is left, so there may be no component to ask.
+    canDeactivate: [(component: SprintDetail | null) => component?.canLeave() ?? true],
   },
   {
     path: 'trash',
     loadComponent: () => import('./trash').then((m) => m.Trash),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'archive',
     loadComponent: () => import('./archive').then((m) => m.Archive),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'users',
@@ -55,21 +69,25 @@ export const routes: Routes = [
     path: 'recurring',
     loadComponent: () => import('./recurring').then((m) => m.RecurringPage),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'coverage',
     loadComponent: () => import('./coverage').then((m) => m.CoveragePage),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'perf',
     loadComponent: () => import('./perf').then((m) => m.PerfPage),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'code-lines',
     loadComponent: () => import('./code-lines').then((m) => m.CodeLinesPage),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'settings',
@@ -80,6 +98,7 @@ export const routes: Routes = [
     path: 'item-templates',
     loadComponent: () => import('./item-templates').then((m) => m.ItemTemplatesPage),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'weekly-report',
@@ -90,6 +109,7 @@ export const routes: Routes = [
     path: 'ai-chat',
     loadComponent: () => import('./ai-chat-page').then((m) => m.AiChatPage),
     canActivate: [authGuard],
+    data: NEEDS_PROJECT,
   },
   {
     path: 'items/:number/solution',
diff --git a/frontend/src/app/app.ts b/frontend/src/app/app.ts
index 8ded63f6..d5e05333 100644
--- a/frontend/src/app/app.ts
+++ b/frontend/src/app/app.ts
@@ -24,6 +24,8 @@ import { FavoritesSession, displayFavoriteTitle } from './favorites-session';
 import { HeaderMenuSession } from './header-menu-session';
 import { HeaderMenu } from './header-menu.component';
 import { ProjectSession } from './project-session';
+import { routeNeedsProject } from './needs-project';
+import { NoProject } from './no-project';
 import { ItemSearch } from './item-search';
 import { TodoCount } from './todo-count';
 import { ProjectSwitcher } from './project-switcher';
@@ -40,7 +42,7 @@ import {
 
 @Component({
   selector: 'app-root',
-  imports: [SidebarHistoryMenu, RouterLink, RouterLinkActive, RouterOutlet, HeaderMenu, ProjectSwitcher, ItemSearch, TodoCount, AiChatFab, BackToTop],
+  imports: [SidebarHistoryMenu, RouterLink, RouterLinkActive, RouterOutlet, HeaderMenu, ProjectSwitcher, ItemSearch, TodoCount, AiChatFab, BackToTop, NoProject],
   templateUrl: './app.html',
   changeDetection: ChangeDetectionStrategy.Eager,
   styleUrl: './app.css',
@@ -64,6 +66,12 @@ export class App implements OnInit {
     return s === 'authenticated' || s === 'error';
   });
 
+  private readonly needsProject = signal(false);
+  /** プロジェクトが無い間は、必要な画面を外して案内を出す。画面が無くなるので、その要求も止まる。 */
+  readonly showNoProject = computed(
+    () => this.needsProject() && this.projectSession.hasNoProjects(),
+  );
+
   /** 専用の AI チャット画面は、左メニューを出さず横幅いっぱいに使う（#374） */
   readonly showSidebar = computed(() => !isAiChatPageRoute(this.routeUrl()));
   readonly showAiChatFab = computed(() => isAiChatRoute(this.routeUrl()));
@@ -198,6 +206,7 @@ export class App implements OnInit {
       .subscribe((e) => {
         this.loginPath.set(e.urlAfterRedirects.split('?')[0] === '/login');
         this.routeUrl.set(e.urlAfterRedirects);
+        this.needsProject.set(routeNeedsProject(this.router.routerState.snapshot.root));
         if (!this.showSidebar()) this.cancelSidebarResize();
       });
     this.auth.ensureMe().subscribe({
diff --git a/frontend/src/app/project-switcher.html b/frontend/src/app/project-switcher.html
index 9ba65645..9c8ffd45 100644
--- a/frontend/src/app/project-switcher.html
+++ b/frontend/src/app/project-switcher.html
@@ -69,7 +69,7 @@
         aria-haspopup="listbox"
         aria-expanded="false"
       >
-        …
+        {{ projectSession.hasNoProjects() ? 'プロジェクトなし' : '…' }}
       </button>
     }
   </div>
diff --git a/frontend/src/app/needs-project.ts b/frontend/src/app/needs-project.ts
new file mode 100644
index 00000000..7863917c
--- /dev/null
+++ b/frontend/src/app/needs-project.ts
@@ -0,0 +1,10 @@
+import type { ActivatedRouteSnapshot, Data } from '@angular/router';
+
+/** Route data of the screens that show one project. App replaces them while the user has none. */
+export const NEEDS_PROJECT: Data = { needsProject: true };
+
+export function routeNeedsProject(root: ActivatedRouteSnapshot): boolean {
+  let route = root;
+  while (route.firstChild) route = route.firstChild;
+  return route.data['needsProject'] === true;
+}
diff --git a/frontend/src/app/no-project.ts b/frontend/src/app/no-project.ts
new file mode 100644
index 00000000..72111d59
--- /dev/null
+++ b/frontend/src/app/no-project.ts
@@ -0,0 +1,24 @@
+import { ChangeDetectionStrategy, Component } from '@angular/core';
+import { RouterLink } from '@angular/router';
+
+/** Shown in place of a screen that needs a project while the user has none. */
+@Component({
+  selector: 'app-no-project',
+  imports: [RouterLink],
+  changeDetection: ChangeDetectionStrategy.OnPush,
+  template: `
+    <main>
+      <div class="state-panel">
+        <h1>プロジェクトがありません。</h1>
+        <a routerLink="/projects">プロジェクトを追加する</a>
+      </div>
+    </main>
+  `,
+  styles: `
+    h1 {
+      margin: 0;
+      font: inherit;
+    }
+  `,
+})
+export class NoProject {}
```

- [ ] **Step 4: 通ることを確かめてコミット**

Run: Step 2 と同じ。続けて `npm test`、`npx tsc --noEmit -p tsconfig.app.json`、`npm run build`。
Expected: すべて成功。`feat(frontend): プロジェクトが無い間は、必要な画面の代わりに作成への導線を出す`
