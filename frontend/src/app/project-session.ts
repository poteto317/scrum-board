import { Injectable, computed, inject, signal } from '@angular/core';
import { BehaviorSubject, defer, EMPTY, Observable, Subject, forkJoin, throwError } from 'rxjs';
import { catchError, filter, map, take, takeUntil, tap } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { normalizeBoardMeta } from './board-data';
import { fetchBoardMeta } from './conditional-get';
import { Project, ProjectPlatform } from './models';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectVisibility } from './project-visibility';

export const PROJECT_NAME_REQUIRED = 'プロジェクト名を1〜80文字で入力してください。';

/** Positive integer project id, or null when missing/invalid. */
export function parseActiveProjectId(value: unknown): number | null {
  if (typeof value === 'number' && Number.isInteger(value) && value > 0) return value;
  return null;
}

/**
 * Project list and the active project for the workspace.
 *
 * `switching` is the only busy flag for a project switch. Board layout
 * saves keep using `settingsSaving` on the board.
 *
 * switchTo (L-842, L-040):
 * 1. Set `switching` true before the optimistic `activeId` write.
 * 2. Optimistic `activeId` (header select).
 * 3. PATCH /api/board/settings `{ activeProjectId }` only.
 * 4. Success: adopt `activeProjectId` from the response, then notify
 *    `onSwitched` listeners. `switching` stays true until the visible board
 *    or backlog finishes reloading and calls `endSwitch()`. Live poll must
 *    not apply a GET from the previous project in that window.
 *    If nothing is listening (item detail), `switchTo` clears `switching`
 *    itself after the PATCH.
 * 5. Failure: restore the previous `activeId`, set `error`, clear `switching`.
 *    Do not treat the switch as saved (L-001). Listeners are not notified.
 *
 * Board and backlog register with `onSwitched` in ngOnInit and must call
 * `endSwitch()` when their reload settles (success or error).
 */
@Injectable({ providedIn: 'root' })
export class ProjectSession {
  private readonly api = inject(Api);
  private readonly boardCache = inject(ProjectBoardCache);
  private readonly visibility = inject(ProjectVisibility);
  readonly projects = signal<Project[]>([]);
  readonly activeId = signal<number | null>(null);
  readonly activeProject = computed(() => {
    const id = this.activeId();
    return this.projects().find((project) => project.id === id);
  });
  /** True after the first successful load (projects + activeId hydrate). */
  readonly bootstrapped = signal(false);
  /** True once the load has shown that the user has no project. A failed load is not "none" (L-001). */
  readonly hasNoProjects = computed(() => this.bootstrapped() && this.projects().length === 0);
  /** The project on screen: undefined while not known yet, null when none is usable. */
  readonly shownProjectId = computed<number | null | undefined>(() =>
    this.hasNoProjects() ? null : (this.activeId() ?? undefined),
  );
  /** True from the start of a project switch until board/backlog reload ends. */
  readonly switching = signal(false);
  /**
   * True during create / rename / delete / reorder.
   * create 成功後は呼び出し側が `endMutating()` するまで true のまま（切替開始まで追加を塞ぐ）。
   * Not the switch busy flag (`switching`).
   */
  readonly mutating = signal(false);
  readonly error = signal('');
  /**
   * True while `activeId` was set from a board URL deep link without PATCH.
   * Poll / board GET must use `activeId`; syncActiveFromBoard must not rewind,
   * except for 0 (no usable project), which clears it.
   */
  readonly ephemeralActiveView = signal(false);

  private readonly switched$ = new Subject<number>();
  private readonly subjectClearedSubject = new Subject<void>();
  /** Emits after clearSubjectState(): what is kept for each project belongs to the previous user. */
  readonly subjectCleared$ = this.subjectClearedSubject.asObservable();
  private switchListeners = 0;
  private loadGeneration = 0;
  private readonly loading$ = new BehaviorSubject(false);

  constructor() {
    // The list may still have a project the user cannot use any more. A load in progress may have
    // read it before the change.
    this.visibility.saveFailed$.subscribe(() => {
      this.whenLoaded().subscribe(() => this.recheck());
    });
  }

  /** Reset workspace project state when the authenticated subject changes. */
  clearSubjectState(): void {
    this.loadGeneration++;
    this.loading$.next(false);
    this.projects.set([]);
    this.activeId.set(null);
    this.bootstrapped.set(false);
    this.switching.set(false);
    this.mutating.set(false);
    this.error.set('');
    this.ephemeralActiveView.set(false);
    this.visibility.clear();
    this.subjectClearedSubject.next();
  }

  /**
   * Adopt active project from a board GET.
   * `clearIfMissing`: ProjectSession.load だけ true（欠落時に null）。board/backlog 適用では false（poll 欠落で消さない）。
   * 既に正の `activeId` があるとき、欠落ではクリアしない（起動の二重 GET で消さない）。
   * `switching` 中は no-op（L-860）: switchTo 直後の遅延 GET が旧 activeProjectId で巻き戻さない。
   * GET 成功＝常に active 反映、ではない。
   * サーバの 0 は欠落と違い「使えるプロジェクトが無い」なので、一覧ごと空にする。
   */
  syncActiveFromBoard(activeProjectId: unknown, clearIfMissing = false): void {
    // While switchTo is in flight, a late board GET (initial load / poll) must not
    // rewind activeId to the previous project (L-860 / deep-link race).
    if (this.switching()) return;
    if (activeProjectId === 0) {
      this.enterNoProjects();
      return;
    }
    if (this.ephemeralActiveView()) return;
    const next = parseActiveProjectId(activeProjectId);
    if (next != null) {
      const previous = this.activeId();
      this.activeId.set(next);
      // Moved by the server: the user may have been removed from the previous project.
      const moved = previous != null && previous !== next;
      const list = this.projects();
      if (moved || (list.length > 0 && !list.some((p) => p.id === next))) this.recheck();
      return;
    }
    if (!clearIfMissing) return;
    const current = this.activeId();
    if (current != null && current > 0) return;
    this.activeId.set(null);
  }

  private enterNoProjects(): void {
    this.boardCache.retain([]);
    this.projects.set([]);
    this.activeId.set(null);
    this.ephemeralActiveView.set(false);
    // The view that would call endSwitch() is removed together with the last project.
    this.switching.set(false);
  }

  /**
   * Compare the active project named by a board answer with the one on screen, and move there when
   * they differ: the user was removed from the project, or switched in another tab. Returns true
   * when the answer belongs to another project than the one on screen, so the caller must drop it
   * (with its ETag, or the next poll would get a 304 and never learn of the move).
   */
  followServer(activeProjectId: unknown): boolean {
    if (activeProjectId === 0) {
      this.enterNoProjects();
      return true;
    }
    if (this.ephemeralActiveView()) return false;
    const next = parseActiveProjectId(activeProjectId);
    const current = this.activeId();
    if (next == null || current == null || next === current) return false;
    this.recheck();
    return true;
  }

  /**
   * Load again after a sign that the list or the active project is out of date. Silent: messages on
   * screen stay, and a failure is left to the next sign.
   */
  recheck(): void {
    if (this.bootstrapped() && !this.loading$.value) this.fetchWorkspace(true);
  }

  /**
   * Look at the list again when a request naming the project on screen failed the way a project the
   * user was removed from does: 404, or 400 where the project is a parameter. Both also have other
   * causes, and then the list just stays the same.
   */
  recheckIfRefused(projectId: number | null, status: number): void {
    if (projectId != null && projectId === this.activeId() && (status === 404 || status === 400)) {
      this.recheck();
    }
  }

  /** Emits once, at once or when the load in progress has ended (even if it failed). */
  whenLoaded(): Observable<void> {
    return this.loading$.pipe(
      filter((loading) => !loading),
      take(1),
      map(() => undefined),
    );
  }

  load(): void {
    this.fetchWorkspace(false);
  }

  private fetchWorkspace(silent: boolean): void {
    const generation = ++this.loadGeneration;
    const before = this.workspaceState();
    this.loading$.next(true);
    forkJoin({
      projects: this.api.listProjects(),
      meta: fetchBoardMeta(this.api),
    }).subscribe({
      next: ({ projects, meta }) => {
        if (generation !== this.loadGeneration) return;
        // The user switched, created, ... meanwhile: the answer may be from before that (L-860).
        if (this.bootstrapped() && this.workspaceState().some((v, i) => v !== before[i])) {
          this.fetchWorkspace(silent);
          return;
        }
        this.visibility.adopt(projects.hiddenProjectIds ?? []);
        const list = sortProjects(projects.projects ?? []);
        if (list.length === 0) {
          this.enterNoProjects();
        } else {
          // Resolve activeId before projects; header select mounts only after bootstrapped.
          // The list decides "none" here. Parse first, so that a 0 from the separate meta GET
          // counts as missing and does not empty the list.
          const metaActiveId = normalizeBoardMeta(meta).settings.activeProjectId;
          this.adoptProjects(list, parseActiveProjectId(metaActiveId));
        }
        this.bootstrapped.set(true);
        if (!silent) this.error.set('');
        this.loading$.next(false);
      },
      error: (e) => {
        if (generation !== this.loadGeneration) return;
        // Leave the previous list in place. A failed load is not an empty workspace (L-001).
        if (!silent) this.error.set(errorMessage(e));
        this.loading$.next(false);
      },
    });
  }

  /** Everything a change by the user replaces; `projects` and `hiddenIds` are new after each one. */
  private workspaceState(): readonly unknown[] {
    return [
      this.projects(),
      this.activeId(),
      this.ephemeralActiveView(),
      this.switching(),
      this.visibility.hiddenIds(),
    ];
  }

  /** Take over a non-empty list. The screens reload when the project on screen changes with it. */
  private adoptProjects(list: Project[], serverActiveId: number | null): void {
    const previous = this.activeId();
    let next = serverActiveId;
    const lost = previous != null && !list.some((p) => p.id === previous);
    if (lost && !this.switching()) {
      this.ephemeralActiveView.set(false);
      // The two GETs are separate: the meta may still name the project that is gone.
      if (!list.some((p) => p.id === next)) next = list[0].id;
    }
    this.syncActiveFromBoard(next, true);
    this.projects.set(list);
    this.boardCache.retain(list.map((p) => p.id));
    const current = this.activeId();
    if (previous != null && current != null && current !== previous) this.reloadScreens(current);
  }

  /** Have the screens reload for `id`. `switching` stays true until one calls `endSwitch()`. */
  private reloadScreens(id: number): void {
    this.switching.set(this.switchListeners > 0);
    this.switched$.next(id);
  }

  /**
   * Create a project. Does not switch activeId (caller runs switchTo).
   * On success, `mutating` stays true until `endMutating()`.
   */
  create(name: string): Observable<Project> {
    const trimmed = name.trim();
    return defer(() => {
      if (this.switching() || this.mutating()) return EMPTY;
      if (!trimmed || [...trimmed].length > 80) {
        return throwError(() => new Error(PROJECT_NAME_REQUIRED));
      }
      this.mutating.set(true);
      this.error.set('');
      return this.api.createProject(trimmed).pipe(
        tap((project) => {
          this.projects.update((list) => sortProjects([...list, project]));
        }),
        catchError((e) => {
          this.mutating.set(false);
          return throwError(() => e);
        }),
      );
    });
  }

  endMutating(): void {
    this.mutating.set(false);
  }

  /**
   * Reorder all projects. Busy / invalid id permutation → EMPTY (no HTTP).
   * Sets `mutating` while the PUT is in flight. Updates `projects` only on success.
   */
  reorder(projectIds: number[]): Observable<Project[]> {
    return defer(() => {
      if (this.switching() || this.mutating()) return EMPTY;
      if (!isFullProjectPermutation(projectIds, this.projects())) return EMPTY;
      this.mutating.set(true);
      this.error.set('');
      return this.api.reorderProjects(projectIds).pipe(
        map((res) => sortProjects(res.projects ?? [])),
        tap((list) => {
          this.projects.set(list);
          this.mutating.set(false);
        }),
        catchError((e) => {
          this.error.set(errorMessage(e));
          this.mutating.set(false);
          return throwError(() => e);
        }),
      );
    });
  }

  rename(id: number, name: string): void {
    const trimmed = name.trim();
    if (this.switching() || this.mutating()) return;
    if (!trimmed) {
      this.error.set(PROJECT_NAME_REQUIRED);
      return;
    }
    this.mutating.set(true);
    this.error.set('');
    this.api.patchProject(id, { name: trimmed }).subscribe({
      next: (project) => {
        this.projects.update((list) =>
          sortProjects(list.map((p) => (p.id === project.id ? project : p))),
        );
        this.mutating.set(false);
      },
      error: (e) => {
        this.error.set(errorMessage(e));
        this.mutating.set(false);
      },
    });
  }

  /** Persist repository URL (empty string clears). Caller validates before calling. */
  setRepositoryUrl(id: number, repositoryUrl: string): Observable<Project> {
    return this.patchDetails(id, { repositoryUrl });
  }

  setPlatforms(id: number, platforms: ProjectPlatform[]): Observable<Project> {
    return this.patchDetails(id, { platforms });
  }

  private patchDetails(
    id: number,
    patch: { repositoryUrl: string } | { platforms: ProjectPlatform[] },
  ): Observable<Project> {
    return defer(() => {
      if (this.switching() || this.mutating()) return EMPTY;
      this.mutating.set(true);
      this.error.set('');
      return this.api.patchProject(id, patch).pipe(
        // The response includes canManage for the user who submitted this patch.
        takeUntil(this.subjectCleared$),
        tap((project) => {
          this.projects.update((list) =>
            sortProjects(list.map((p) => (p.id === project.id ? project : p))),
          );
          this.mutating.set(false);
        }),
        catchError((e) => {
          this.error.set(errorMessage(e));
          this.mutating.set(false);
          return throwError(() => e);
        }),
      );
    });
  }

  /** Leave a project. The server then decides which project is active, so everything is loaded again. */
  leave(id: number, userId: number): Observable<void> {
    return defer(() => {
      if (this.switching() || this.mutating()) return EMPTY;
      this.mutating.set(true);
      this.error.set('');
      return this.api.removeProjectMember(id, userId).pipe(
        tap(() => {
          this.mutating.set(false);
          this.load();
        }),
        catchError((e) => {
          this.mutating.set(false);
          return throwError(() => e);
        }),
      );
    });
  }

  /**
   * Delete is allowed in the UI when at least two projects remain.
   * The server still rejects a project that has items (409). This method does
   * not remove the project from the list unless DELETE succeeds (L-001).
   */
  canDelete(): boolean {
    return this.projects().length >= 2 && !this.switching() && !this.mutating();
  }

  delete(id: number): void {
    if (!this.canDelete() || !this.projects().some((p) => p.id === id)) return;
    this.mutating.set(true);
    this.error.set('');
    const wasActive = this.activeId() === id;
    this.api.deleteProject(id).subscribe({
      next: () => {
        this.projects.update((list) => list.filter((p) => p.id !== id));
        if (!wasActive) {
          this.mutating.set(false);
          return;
        }
        // Busy before the select moves to the resolved project (L-842).
        this.switching.set(true);
        fetchBoardMeta(this.api).subscribe({
          next: (meta) => {
            const raw = normalizeBoardMeta(meta).settings.activeProjectId;
            if (raw === 0) {
              this.enterNoProjects();
              this.mutating.set(false);
              return;
            }
            const next = parseActiveProjectId(raw);
            this.activeId.set(next);
            this.mutating.set(false);
            if (next == null) this.switching.set(false);
            else this.reloadScreens(next);
          },
          error: (e) => {
            this.error.set(errorMessage(e));
            // DELETE already succeeded; clear stale activeId so the select is not orphaned (L-001).
            const fallback = this.projects()[0]?.id ?? null;
            this.activeId.set(fallback);
            this.switching.set(false);
            this.mutating.set(false);
          },
        });
      },
      error: (e) => {
        this.error.set(errorMessage(e));
        this.mutating.set(false);
      },
    });
  }

  /**
   * Board and backlog call this once on init. The handler reloads that view
   * and must call `endSwitch()` when the reload settles.
   * Returns an unsubscribe function.
   */
  onSwitched(handler: (activeId: number) => void): () => void {
    this.switchListeners++;
    const sub = this.switched$.subscribe(handler);
    return () => {
      sub.unsubscribe();
      this.switchListeners = Math.max(0, this.switchListeners - 1);
    };
  }

  /** Board/backlog call this after the post-switch reload settles. */
  endSwitch(): void {
    this.switching.set(false);
  }

  /**
   * Show a project from `/?project=` without persisting activeProjectId.
   * Notifies board/backlog to reload for `id` when listeners exist.
   */
  viewFromDeepLink(id: number): void {
    if (!Number.isFinite(id) || id <= 0) return;
    if (this.switching() || this.mutating()) return;
    this.ephemeralActiveView.set(true);
    this.switching.set(true);
    this.error.set('');
    this.activeId.set(id);
    this.reloadScreens(id);
  }

  /**
   * PATCH activeProjectId and update `activeId` only. Does **not** set
   * `switching` or notify board/backlog (item-detail move alignment).
   */
  patchActive(id: number): Observable<number> {
    if (!Number.isFinite(id) || id <= 0) {
      return throwError(() => new Error('invalid project id'));
    }
    return this.api.patchBoardSettings({ activeProjectId: id }).pipe(
      map((res) => resolvedActiveFromSettings(res.settings?.activeProjectId, id)),
      tap((next) => this.activeId.set(next)),
    );
  }

  /**
   * Switch the active project. Completes after the settings PATCH (not after
   * the board/backlog reload). `switching` stays true on success until
   * `endSwitch()`, unless no view is listening.
   */
  switchTo(id: number): Observable<number> {
    const persistingSameEphemeral =
      this.ephemeralActiveView() && id === this.activeId();
    if (
      !Number.isFinite(id) ||
      id <= 0 ||
      this.switching() ||
      (id === this.activeId() && !persistingSameEphemeral)
    ) {
      return EMPTY;
    }
    const previous = this.activeId();
    this.ephemeralActiveView.set(false);
    // L-842: busy before the optimistic select update.
    this.switching.set(true);
    this.activeId.set(id);
    this.error.set('');
    return this.api.patchBoardSettings({ activeProjectId: id }).pipe(
      map((res) => resolvedActiveFromSettings(res.settings?.activeProjectId, id)),
      tap((next) => {
        this.activeId.set(next);
        this.reloadScreens(next);
      }),
      catchError((err) => {
        this.activeId.set(previous);
        this.error.set(errorMessage(err));
        this.switching.set(false);
        return throwError(() => err);
      }),
    );
  }
}

function resolvedActiveFromSettings(raw: unknown, fallback: number): number {
  return typeof raw === 'number' && Number.isFinite(raw) ? Math.trunc(raw) : fallback;
}

function sortProjects(list: Project[]): Project[] {
  return [...list].sort((a, b) => a.position - b.position || a.id - b.id);
}

/** True when ids are a positive permutation of the current project list (no filter subset). */
function isFullProjectPermutation(ids: number[], list: Project[]): boolean {
  if (ids.length === 0 || ids.length !== list.length) return false;
  const known = new Set(list.map((p) => p.id));
  const seen = new Set<number>();
  for (const id of ids) {
    if (!Number.isInteger(id) || id <= 0 || !known.has(id) || seen.has(id)) return false;
    seen.add(id);
  }
  return seen.size === known.size;
}
