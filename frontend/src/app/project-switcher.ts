import {
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  HostListener,
  inject,
  signal,
  untracked,
  viewChild,
  ChangeDetectionStrategy,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationStart, Router } from '@angular/router';
import { filter } from 'rxjs';
import { Api } from './api';
import { Project } from './models';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import { ProjectBoardCache } from './project-board-cache';
import { shouldSyncProjectQuery, urlPathOf, withProjectQueryParam } from './project-query';
import { projectsForSelectDisplay } from './project-select-display';
import {
  canOpenProjectMenu,
  moveProjectHighlight,
  resolveHighlightedProjectId,
} from './project-select-menu';
import { isAllowedRepositoryUrl } from './project-repository-url';
import { ProjectSession } from './project-session';
import {
  projectStatusAriaLabel,
  projectStatusDots,
  projectTodoCount,
  StatusKind,
} from './project-status-dots';

/**
 * 選択中のプロジェクトを切り替える listbox（グローバルヘッダー中央の単一インスタンス）。
 * 開閉はローカル state。NavigationStart で閉じる（?project= の replaceUrl 含む）。
 */
@Component({
  selector: 'app-project-switcher',
  templateUrl: './project-switcher.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './project-switcher.css',
})
export class ProjectSwitcher {
  readonly projectSession = inject(ProjectSession);
  private readonly api = inject(Api);
  private readonly projectBoardCache = inject(ProjectBoardCache);
  private readonly boardFetcher = inject(BoardConditionalFetcher);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly projectSwitcherRef = viewChild<ElementRef<HTMLElement>>('projectSwitcher');
  private readonly projectSelectTriggerRef =
    viewChild<ElementRef<HTMLElement>>('projectSelectTrigger');
  private readonly projectSelectListRef = viewChild<ElementRef<HTMLElement>>('projectSelectList');

  readonly projectMenuOpen = signal(false);
  readonly highlightedProjectId = signal<number | null>(null);

  readonly displayProjects = computed(() =>
    projectsForSelectDisplay(this.projectSession.projects(), this.projectSession.activeId()),
  );

  /** Depends on cache.revision so open listbox refreshes when put/refresh lands. */
  readonly projectStatusById = computed(() => {
    this.projectBoardCache.revision();
    const map = new Map<number, StatusKind[]>();
    for (const p of this.projectSession.projects()) {
      const snap = this.projectBoardCache.peekBoardSnapshot(p.id);
      map.set(p.id, snap ? projectStatusDots(snap.columns, snap.items) : []);
    }
    return map;
  });

  /**
   * Todo counts for projects whose board snapshot is cached. Projects without a snapshot are absent,
   * so "unknown" stays distinct from 0 (the active project has none until the board screen puts one).
   */
  readonly todoCountById = computed(() => {
    this.projectBoardCache.revision();
    const map = new Map<number, number>();
    for (const p of this.projectSession.projects()) {
      const snap = this.projectBoardCache.peekBoardSnapshot(p.id);
      if (snap) map.set(p.id, projectTodoCount(snap.columns, snap.items));
    }
    return map;
  });

  /** Trigger text: active project name, or '…' until it resolves. */
  readonly triggerLabel = computed(() => {
    const id = this.projectSession.activeId();
    return this.projectSession.projects().find((p) => p.id === id)?.name ?? '…';
  });

  /** Active project's repository URL when valid https; otherwise null (hide link). */
  readonly repositoryUrl = computed(() => {
    const id = this.projectSession.activeId();
    const url = this.projectSession.projects().find((p) => p.id === id)?.repositoryUrl;
    if (typeof url !== 'string') return null;
    const trimmed = url.trim();
    return isAllowedRepositoryUrl(trimmed) ? trimmed : null;
  });

  constructor() {
    effect(() => {
      const open = this.projectMenuOpen();
      const activeId = this.projectSession.activeId();
      const list = this.displayProjects();
      if (!open) return;
      const current = untracked(() => this.highlightedProjectId());
      const next = resolveHighlightedProjectId(list, activeId, current);
      if (next == null) {
        this.projectMenuOpen.set(false);
        this.highlightedProjectId.set(null);
        return;
      }
      if (next !== current) {
        this.highlightedProjectId.set(next);
      }
    });

    this.registerCloseOnNavigationStart();
  }

  /** ヘッダー単一インスタンス: 任意の NavigationStart（?project= replace 含む）で listbox を閉じる。 */
  private registerCloseOnNavigationStart() {
    this.router.events
      .pipe(
        filter((e): e is NavigationStart => e instanceof NavigationStart),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe(() => {
        if (this.projectMenuOpen()) this.closeProjectMenu(false);
      });
  }

  optionAriaLabel(project: Project): string {
    return projectStatusAriaLabel(
      project.name,
      this.optionStatusDots(project),
      this.optionTodoCount(project),
    );
  }

  optionTodoCount(project: Project): number | undefined {
    return this.todoCountById().get(project.id);
  }

  optionStatusDots(project: Project): StatusKind[] {
    return this.projectStatusById().get(project.id) ?? [];
  }

  onProjectTriggerClick(event: MouseEvent) {
    event.preventDefault();
    if (this.projectMenuOpen()) {
      this.closeProjectMenu(false);
      return;
    }
    this.openProjectMenu();
  }

  onProjectTriggerKeydown(event: KeyboardEvent) {
    if (this.projectMenuOpen()) {
      this.onProjectListKeydown(event);
      return;
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      return;
    }
    if (event.key === 'Enter' || event.key === ' ' || event.key === 'ArrowDown') {
      if (event.repeat) {
        event.preventDefault();
        return;
      }
      event.preventDefault();
      this.openProjectMenu();
    }
  }

  onProjectListKeydown(event: KeyboardEvent) {
    if (!this.projectMenuOpen()) return;
    const list = this.displayProjects();
    if (event.key === ' ') {
      if (event.repeat) {
        event.preventDefault();
        return;
      }
      event.preventDefault();
      this.closeProjectMenu(true);
      return;
    }
    if (event.key === 'Enter') {
      if (event.repeat) {
        event.preventDefault();
        return;
      }
      event.preventDefault();
      const id = this.highlightedProjectId();
      if (id != null) this.onProjectOptionSelect(id);
      return;
    }
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const next = moveProjectHighlight(
        list,
        this.highlightedProjectId(),
        event.key === 'ArrowDown' ? 'down' : 'up',
      );
      if (next != null) {
        this.highlightedProjectId.set(next);
        queueMicrotask(() => this.scrollHighlightedOptionIntoView(next));
      }
    }
  }

  private scrollHighlightedOptionIntoView(id: number) {
    const option = this.projectSelectListRef()?.nativeElement.querySelector(
      `#project-option-${id}`,
    ) as HTMLElement | null;
    option?.scrollIntoView({ block: 'nearest' });
  }

  onProjectOptionSelect(id: number) {
    if (!Number.isFinite(id) || id <= 0) return;
    this.closeProjectMenu(true);
    if (id === this.projectSession.activeId() && !this.projectSession.ephemeralActiveView()) {
      return;
    }
    // Skip URL sync if the path changed before switchTo finished (shouldSyncProjectQuery).
    const startUrl = this.router.url;
    this.projectSession.switchTo(id).subscribe({
      next: (resolved) => {
        if (!shouldSyncProjectQuery(startUrl, this.router.url)) return;
        this.syncProjectQueryToUrl(resolved);
      },
      error: () => {
        /* activeId restored inside switchTo; trigger text follows triggerLabel */
      },
    });
  }

  openProjectMenu() {
    if (
      !canOpenProjectMenu({
        switching: this.projectSession.switching(),
        modalOpen: false,
        saving: this.projectSession.mutating(),
        activeId: this.projectSession.activeId(),
        projectCount: this.projectSession.projects().length,
      })
    ) {
      return;
    }
    const list = this.displayProjects();
    this.highlightedProjectId.set(this.projectSession.activeId() ?? list[0]?.id ?? null);
    this.projectMenuOpen.set(true);
    this.onProjectSelectWarmup();
    queueMicrotask(() => this.applyProjectListMaxHeight());
  }

  private applyProjectListMaxHeight() {
    const trigger = this.projectSelectTriggerRef()?.nativeElement;
    const panel = this.projectSelectListRef()?.nativeElement;
    if (!trigger || !panel) return;
    const room = Math.max(80, window.innerHeight - trigger.getBoundingClientRect().bottom - 8);
    panel.style.maxHeight = `${Math.min(360, room)}px`;
  }

  closeProjectMenu(restoreFocus: boolean) {
    if (!this.projectMenuOpen()) return;
    this.projectMenuOpen.set(false);
    this.highlightedProjectId.set(null);
    if (restoreFocus) {
      queueMicrotask(() => {
        this.projectSelectTriggerRef()?.nativeElement.focus();
      });
    }
  }

  @HostListener('document:keydown.escape')
  onProjectMenuEscape() {
    if (this.projectMenuOpen()) this.closeProjectMenu(true);
  }

  @HostListener('document:mousedown', ['$event'])
  onProjectMenuDocumentMouseDown(event: MouseEvent) {
    if (!this.projectMenuOpen()) return;
    const root = this.projectSwitcherRef()?.nativeElement;
    if (!root?.contains(event.target as Node)) {
      this.closeProjectMenu(false);
    }
  }

  /** Listbox open path: force-refresh status boards; soft-prefetch backlog on that route. */
  onProjectSelectWarmup() {
    if (this.projectSession.switching() || this.projectSession.mutating()) return;
    const activeId = this.projectSession.activeId();
    if (activeId == null || activeId <= 0) return;
    this.projectBoardCache.refreshOthers(
      this.api,
      this.boardFetcher,
      activeId,
      this.projectSession.projects().map((p) => p.id),
    );
    this.softPrefetchOtherBacklogs(activeId);
  }

  private softPrefetchOtherBacklogs(activeId: number) {
    if (!urlPathOf(this.router.url).startsWith('/backlog')) return;
    for (const id of this.projectSession.projects().map((p) => p.id)) {
      if (id === activeId) continue;
      this.projectBoardCache.prefetchBacklog(this.api, id);
    }
  }

  private syncProjectQueryToUrl(id: number) {
    if (!Number.isFinite(id) || id <= 0) return;
    const tree = this.router.parseUrl(this.router.url);
    tree.queryParams = withProjectQueryParam(tree.queryParams, id);
    // Merge into a UrlTree (pure) and navigateByUrl; navigate([], merge) does not update the URL from a non-routed host.
    // replaceUrl still emits NavigationStart → registerCloseOnNavigationStart closes an open listbox.
    void this.router.navigateByUrl(tree, { replaceUrl: true });
  }
}
