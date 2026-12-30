import {
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  HostListener,
  Injector,
  afterNextRender,
  inject,
  signal,
  untracked,
  viewChild,
  ChangeDetectionStrategy,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationCancel, NavigationCancellationCode, NavigationStart, Router } from '@angular/router';
import { filter } from 'rxjs';
import { Api } from './api';
import { Project } from './models';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import { ProjectBoardCache } from './project-board-cache';
import { shouldSyncProjectQuery, urlPathOf, withProjectQueryParam } from './project-query';
import { filterProjectsByQuery, projectsForSelectDisplay } from './project-select-display';
import {
  canOpenProjectMenu,
  moveProjectHighlight,
  resolveFilteredHighlightId,
} from './project-select-menu';
import { ProjectSession } from './project-session';
import { projectStatus } from './project-status-dots';
import { ProjectVisibility } from './project-visibility';
import { ProjectVisibilityPanel } from './project-visibility-panel';

/**
 * 選択中のプロジェクトを切り替える listbox（グローバルヘッダー中央の単一インスタンス）。
 * 開閉はローカル state。NavigationStart で閉じる（?project= の replaceUrl 含む）。
 * 一覧に出すプロジェクトを選ぶパネルは、一覧と同じ場所に、一覧の代わりに開く。
 */
@Component({
  selector: 'app-project-switcher',
  imports: [ProjectVisibilityPanel],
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
  private readonly injector = inject(Injector);
  private readonly visibility = inject(ProjectVisibility);
  private readonly projectSwitcherRef = viewChild<ElementRef<HTMLElement>>('projectSwitcher');
  private readonly projectSelectTriggerRef =
    viewChild<ElementRef<HTMLElement>>('projectSelectTrigger');
  private readonly projectSelectListRef = viewChild<ElementRef<HTMLElement>>('projectSelectList');
  private readonly projectSearchInputRef =
    viewChild<ElementRef<HTMLInputElement>>('projectSearchInput');

  readonly projectMenuOpen = signal(false);
  readonly visibilityPanelOpen = signal(false);
  readonly searchQuery = signal('');
  /** With one project there is nothing to choose. */
  readonly canChooseVisible = computed(() => this.projectSession.projects().length > 1);
  readonly highlightedProjectId = signal<number | null>(null);

  readonly displayProjects = computed(() =>
    projectsForSelectDisplay(
      this.projectSession.projects(),
      this.projectSession.activeId(),
      this.visibility.hiddenIds(),
    ),
  );

  readonly filteredProjects = computed(() =>
    filterProjectsByQuery(this.displayProjects(), this.searchQuery()),
  );

  /** Depends on cache.revision so open listbox refreshes when put/refresh lands. */
  readonly projectStatusById = computed(() => {
    this.projectBoardCache.revision();
    const map = new Map<number, ReturnType<typeof projectStatus>>();
    for (const p of this.projectSession.projects()) {
      const snap = this.projectBoardCache.peekBoardSnapshot(p.id);
      if (snap) map.set(p.id, projectStatus(snap.columns, snap.items));
    }
    return map;
  });

  /** Trigger text: active project name, or '…' until it resolves. */
  readonly triggerLabel = computed(() => this.projectSession.activeProject()?.name ?? '…');

  constructor() {
    effect(() => {
      const open = this.projectMenuOpen();
      const activeId = this.projectSession.activeId();
      const all = this.displayProjects();
      this.filteredProjects();
      if (!open) return;
      if (activeId == null || all.length === 0) {
        this.resetMenuState();
        return;
      }
      untracked(() => this.syncHighlightToFiltered());
    });

    effect(() => {
      const usable = this.canChooseVisible() && this.projectSession.activeId() != null;
      if (!usable) this.visibilityPanelOpen.set(false);
    });

    this.registerCloseOnNavigationStart();
  }

  /** ヘッダー単一インスタンス: 任意の NavigationStart（?project= replace 含む）で listbox とパネルを閉じる。 */
  private registerCloseOnNavigationStart() {
    this.router.events
      .pipe(
        filter((e): e is NavigationStart => e instanceof NavigationStart),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe(() => {
        this.closeProjectMenu(false);
      });
  }

  optionAriaLabel(project: Project): string {
    const counts = this.projectStatusById().get(project.id)?.counts ?? [];
    return [project.name, ...counts.map(({ label, count }) => `${label} ${count} 件`)].join(', ');
  }

  onProjectTriggerClick(event: MouseEvent) {
    event.preventDefault();
    if (this.projectMenuOpen() || this.visibilityPanelOpen()) {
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
    // Enter and Space come as a click, which closes the panel.
    if (this.visibilityPanelOpen()) return;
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

  onSearchInput(value: string) {
    this.searchQuery.set(value);
    this.syncHighlightToFiltered();
  }

  onSearchKeydown(event: KeyboardEvent) {
    if (!this.projectMenuOpen()) return;
    if (event.isComposing || event.keyCode === 229 || event.key === ' ') return;
    this.handleMenuNavigationKey(event);
  }

  onProjectListKeydown(event: KeyboardEvent) {
    if (!this.projectMenuOpen()) return;
    if (event.key === ' ') {
      if (event.repeat) {
        event.preventDefault();
        return;
      }
      event.preventDefault();
      this.closeProjectMenu(true);
      return;
    }
    this.handleMenuNavigationKey(event);
  }

  private handleMenuNavigationKey(event: KeyboardEvent) {
    if (event.key === 'Enter') {
      if (event.repeat) {
        event.preventDefault();
        return;
      }
      event.preventDefault();
      this.selectHighlightedIfVisible();
      return;
    }
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      this.moveHighlight(event.key === 'ArrowDown' ? 'down' : 'up');
    }
  }

  private syncHighlightToFiltered() {
    const current = this.highlightedProjectId();
    const next = resolveFilteredHighlightId(this.filteredProjects(), current);
    if (next !== current) {
      this.highlightedProjectId.set(next);
    }
  }

  private resetMenuState() {
    this.projectMenuOpen.set(false);
    this.searchQuery.set('');
    this.highlightedProjectId.set(null);
  }

  private selectHighlightedIfVisible() {
    const id = this.highlightedProjectId();
    if (id != null && this.filteredProjects().some((p) => p.id === id)) {
      this.onProjectOptionSelect(id);
    }
  }

  private moveHighlight(direction: 'down' | 'up') {
    const next = moveProjectHighlight(
      this.filteredProjects(),
      this.highlightedProjectId(),
      direction,
    );
    if (next != null) {
      this.highlightedProjectId.set(next);
      queueMicrotask(() => this.scrollHighlightedOptionIntoView(next));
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
    const previous = this.projectSession.activeId();
    if (id === previous && !this.projectSession.ephemeralActiveView()) {
      return;
    }
    // Skip URL sync if the path changed before switchTo finished (shouldSyncProjectQuery).
    const startUrl = this.router.url;
    this.projectSession.switchTo(id).subscribe({
      next: (resolved) => {
        if (!shouldSyncProjectQuery(startUrl, this.router.url)) return;
        this.syncProjectUrl(resolved, previous);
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
    this.searchQuery.set('');
    this.highlightedProjectId.set(this.projectSession.activeId() ?? list[0]?.id ?? null);
    this.projectMenuOpen.set(true);
    this.onProjectSelectWarmup();
    this.focusSearchInput();
  }

  openVisibilityPanel() {
    this.resetMenuState();
    this.visibilityPanelOpen.set(true);
  }

  /** Focuses the search input after rendering, only if the menu is still open. */
  private focusSearchInput() {
    afterNextRender(
      () => {
        if (this.projectMenuOpen()) {
          this.projectSearchInputRef()?.nativeElement.focus();
        }
      },
      { injector: this.injector },
    );
  }

  /**
   * Focus that moves elsewhere closes the list or the panel. A press on something that takes no
   * focus names no target: `mousedown` closes it then. Neither does a removed element.
   */
  onFocusOut(event: FocusEvent, selection: HTMLElement) {
    const to = event.relatedTarget;
    if (to instanceof Node && !selection.contains(to)) {
      this.closeProjectMenu(false);
    }
  }

  /** Closes the list, or the panel that is open in its place. */
  closeProjectMenu(restoreFocus: boolean) {
    if (!this.projectMenuOpen() && !this.visibilityPanelOpen()) return;
    this.resetMenuState();
    this.visibilityPanelOpen.set(false);
    if (restoreFocus) {
      queueMicrotask(() => {
        this.projectSelectTriggerRef()?.nativeElement.focus();
      });
    }
  }

  @HostListener('document:keydown.escape', ['$event'])
  onProjectMenuEscape(event?: Event) {
    if (event instanceof KeyboardEvent && (event.isComposing || event.keyCode === 229)) return;
    this.closeProjectMenu(true);
  }

  @HostListener('document:mousedown', ['$event'])
  onProjectMenuDocumentMouseDown(event: MouseEvent) {
    if (!this.projectMenuOpen() && !this.visibilityPanelOpen()) return;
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
      this.displayProjects().map((p) => p.id),
    );
    this.softPrefetchOtherBacklogs(activeId);
  }

  private softPrefetchOtherBacklogs(activeId: number) {
    if (!urlPathOf(this.router.url).startsWith('/backlog')) return;
    for (const { id } of this.displayProjects()) {
      if (id === activeId) continue;
      this.projectBoardCache.prefetchBacklog(this.api, id);
    }
  }

  private syncProjectUrl(id: number, previous: number | null) {
    if (!Number.isFinite(id) || id <= 0) return;
    const url = this.router.url;
    // Item numbers are local to a project, including on the solution page.
    if (previous !== id && urlPathOf(url).startsWith('/items/')) {
      void this.leaveItemForBoard(id, previous);
      return;
    }
    const tree = this.router.parseUrl(this.router.url);
    tree.queryParams = withProjectQueryParam(tree.queryParams, id);
    // Merge into a UrlTree (pure) and navigateByUrl; navigate([], merge) does not update the URL from a non-routed host.
    // replaceUrl still emits NavigationStart → registerCloseOnNavigationStart closes an open listbox.
    void this.router.navigateByUrl(tree, { replaceUrl: true });
  }

  private async leaveItemForBoard(id: number, previous: number | null) {
    const board = this.router.createUrlTree(['/'], { queryParams: { project: String(id) } });
    const info = { previous };
    // Only a guard refusal for this navigation should undo the settings PATCH.
    const subscription = this.router.events.subscribe((event) => {
      if (
        event instanceof NavigationCancel &&
        event.code === NavigationCancellationCode.GuardRejected &&
        this.router.currentNavigation()?.extras.info === info &&
        previous !== null &&
        this.projectSession.activeId() === id
      ) {
        this.projectSession.switchTo(previous).subscribe({
          error: () => { /* ProjectSession exposes the save error. */ },
        });
      }
    });
    try {
      await this.router.navigateByUrl(board, { replaceUrl: true, info });
    } finally {
      subscription.unsubscribe();
    }
  }
}
