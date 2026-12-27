import {
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  OnInit,
  signal,
  untracked,
  viewChild,
  ChangeDetectionStrategy,
} from '@angular/core';
import { Location } from '@angular/common';
import { initProjectUrlSync } from './project-url-sync';
import { NavigationEnd, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { filter } from 'rxjs';
import { RecentPages } from './recent-pages';
import { SidebarHistoryMenu } from './sidebar-history-menu';
import { AiChatFab } from './ai-chat-fab';
import { BackToTop } from './back-to-top.component';
import { isAiChatPageRoute, isAiChatRoute } from './ai-chat-target';
import { AuthSession } from './auth-session';
import { FavoritesSession, displayFavoriteTitle } from './favorites-session';
import { HeaderMenuSession } from './header-menu-session';
import { HeaderMenu } from './header-menu.component';
import { AppBarHeight } from './header-band';
import { ProjectSession } from './project-session';
import { routeNeedsProject } from './needs-project';
import { NoProject } from './no-project';
import { ItemSearch } from './item-search';
import { TodoCount } from './todo-count';
import { isGuestPage } from './guest-page';
import { InvitationNotice } from './invitation-notice';
import { NavigationFailure } from './navigation-failure';
import { ProjectInvitations } from './project-invitations';
import { ProjectSwitcher } from './project-switcher';
import { Trial } from './trial';
import { TrialBanner } from './trial-banner';
import { isBoardPath, resolveProjectDeepLinkAction } from './project-query';
import { initAiChatDockWidthSync } from './ai-chat-dock-width-prefs';
import { readSidebarCollapsed, writeSidebarCollapsed } from './sidebar-collapse-storage';
import {
  SIDEBAR_WIDTH_DEFAULT_PX,
  applySavedSidebarWidthCss,
  applySidebarWidthCss,
  clampSidebarWidthPx,
  writeSidebarWidthPx,
} from './sidebar-width-prefs';

@Component({
  selector: 'app-root',
  imports: [SidebarHistoryMenu, RouterLink, RouterLinkActive, RouterOutlet, HeaderMenu, AppBarHeight, ProjectSwitcher, ItemSearch, TodoCount, AiChatFab, BackToTop, NoProject, TrialBanner, InvitationNotice, NavigationFailure],
  templateUrl: './app.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './app.css',
})
export class App implements OnInit {
  readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);
  private readonly headerMenuSession = inject(HeaderMenuSession);
  readonly auth = inject(AuthSession);
  protected readonly trial = inject(Trial);
  readonly favorites = inject(FavoritesSession);
  protected readonly recent = inject(RecentPages);
  protected readonly recentLinks = computed(() => this.recent.forProject(this.projectSession.activeId()));
  readonly displayFavoriteTitle = displayFavoriteTitle;
  private readonly router = inject(Router);
  private readonly guestPage = signal(false);
  private readonly location = inject(Location);
  private readonly routeUrl = signal(this.currentUrl());
  readonly showChrome = computed(() => {
    if (this.guestPage()) return false;
    const s = this.auth.status();
    return s === 'authenticated' || s === 'error';
  });

  private readonly invitations = inject(ProjectInvitations);
  /** 読めなかったときは、件数が古いので出さない。プロジェクト画面では、届いた招待そのものを出している */
  protected readonly showInvitationNotice = computed(
    () =>
      this.invitations.received().length > 0 &&
      !this.invitations.loadError() &&
      !/^\/projects(?:[?#]|$)/.test(this.routeUrl()),
  );

  private readonly needsProject = signal(false);
  /** プロジェクトが無い間は、必要な画面を外して案内を出す。画面が無くなるので、その要求も止まる。 */
  readonly showNoProject = computed(
    () => this.needsProject() && this.projectSession.hasNoProjects(),
  );

  /** 専用の AI チャット画面は、左メニューを出さず横幅いっぱいに使う（#374） */
  readonly showSidebar = computed(() => !isAiChatPageRoute(this.routeUrl()));
  readonly showAiChatFab = computed(() => isAiChatRoute(this.routeUrl()));
  private readonly aiChatFab = viewChild(AiChatFab);
  readonly dockOpen = computed(() => this.aiChatFab()?.open() === true);

  /** Sidebar rail vs expanded. Read once from localStorage; showChrome changes do not re-read. */
  readonly collapsed = signal(readSidebarCollapsed());
  private projectDeepLinkApplied = false;
  private sidebarResizePointerId: number | null = null;
  private sidebarResizeStartX = 0;
  private sidebarResizeStartWidthPx = 0;
  private sidebarResizeLastWidthPx = 0;

  constructor() {
    if (typeof document !== 'undefined') {
      applySavedSidebarWidthCss();
      const stopDockWidthSync = initAiChatDockWidthSync(document);
      this.destroyRef.onDestroy(stopDockWidthSync);
    }
    // 下の deep link と最近のページより先に登録する（古い一覧で URL を読ませない）
    initProjectUrlSync(this.projectSession.projects, this.projectSession.bootstrapped, this.router, this.location, this.destroyRef);
    effect(() => {
      if (!this.projectSession.bootstrapped()) return;
      if (this.projectDeepLinkApplied) return;
      // Wait until board: load may finish on /login before returnUrl navigate (L-044 race).
      const path = this.routeUrl().split('?')[0];
      if (!isBoardPath(path)) return;
      // 名前を解決するガードが終わるまで待つ（先に読むと「見つかりません」のまま再適用されない）
      if (this.router.currentNavigation()) return;
      this.projectDeepLinkApplied = true;
      untracked(() => this.applyProjectDeepLink());
    });

    // Wait for the initial project load without replaying the last page after a project switch.
    let recordedNavigation: number | undefined;
    effect(() => {
      const navigation = this.router.lastSuccessfulNavigation();
      if (!navigation?.finalUrl || navigation.id === recordedNavigation) return;
      if (this.auth.status() !== 'authenticated' || !this.auth.user()) return;
      if (!this.projectSession.bootstrapped() || this.projectSession.switching()) return;
      const projectId = this.projectSession.activeId();
      if (!projectId) return;
      recordedNavigation = navigation.id;
      const url = this.router.serializeUrl(navigation.finalUrl);
      untracked(() => this.recent.record(url, projectId));
    });
  }

  /** ハンドルが消える操作（折りたたみ、専用画面への移動）では、ドラッグ中の幅の変更を取り消す。 */
  private cancelSidebarResize() {
    if (this.sidebarResizePointerId == null) return;
    this.sidebarResizeLastWidthPx = this.sidebarResizeStartWidthPx;
    this.finishSidebarResize();
  }

  toggleSidebar() {
    this.cancelSidebarResize();
    const next = !this.collapsed();
    this.collapsed.set(next);
    writeSidebarCollapsed(next);
  }

  onSidebarToggleKeydown(event: KeyboardEvent) {
    if ((event.key === 'Enter' || event.key === ' ') && event.repeat) {
      event.preventDefault();
    }
  }

  onSidebarResizePointerDown(event: PointerEvent) {
    if (this.collapsed()) return;
    const handle = event.currentTarget;
    if (!(handle instanceof HTMLElement)) return;
    const sidebar = handle.closest('.app-sidebar');
    event.preventDefault();
    handle.setPointerCapture?.(event.pointerId);
    this.sidebarResizePointerId = event.pointerId;
    this.sidebarResizeStartX = event.clientX;
    const rawWidth =
      sidebar instanceof HTMLElement
        ? sidebar.getBoundingClientRect().width
        : SIDEBAR_WIDTH_DEFAULT_PX;
    this.sidebarResizeStartWidthPx = clampSidebarWidthPx(rawWidth);
    this.sidebarResizeLastWidthPx = this.sidebarResizeStartWidthPx;
  }

  onSidebarResizePointerMove(event: PointerEvent) {
    if (this.sidebarResizePointerId !== event.pointerId) return;
    const next = clampSidebarWidthPx(this.sidebarResizeStartWidthPx + (event.clientX - this.sidebarResizeStartX));
    this.sidebarResizeLastWidthPx = next;
    applySidebarWidthCss(next);
  }

  onSidebarResizePointerUp(event: PointerEvent) {
    if (this.sidebarResizePointerId !== event.pointerId) return;
    const handle = event.currentTarget;
    if (handle instanceof HTMLElement && handle.hasPointerCapture?.(event.pointerId)) {
      handle.releasePointerCapture(event.pointerId);
    }
    this.finishSidebarResize();
  }

  onSidebarResizeLostCapture(event: PointerEvent) {
    if (this.sidebarResizePointerId !== event.pointerId) return;
    this.finishSidebarResize();
  }

  private finishSidebarResize() {
    if (
      this.sidebarResizeLastWidthPx > 0 &&
      this.sidebarResizeLastWidthPx !== this.sidebarResizeStartWidthPx
    ) {
      writeSidebarWidthPx(this.sidebarResizeLastWidthPx);
      applySidebarWidthCss(this.sidebarResizeLastWidthPx);
    } else {
      // Drop click-only preview so unset prefs keep the CSS fallback (L-1611).
      applySavedSidebarWidthCss();
    }
    this.sidebarResizePointerId = null;
  }

  /** 最初の遷移が終わるまで router.url は '/' のままなので、ブラウザの URL を先に見る。 */
  private currentUrl(): string {
    return this.location.path() || this.router.url;
  }

  ngOnInit() {
    this.guestPage.set(isGuestPage(this.currentUrl()));
    this.routeUrl.set(this.currentUrl());
    this.router.events
      .pipe(filter((e): e is NavigationEnd => e instanceof NavigationEnd))
      .subscribe((e) => {
        this.guestPage.set(isGuestPage(e.urlAfterRedirects));
        this.routeUrl.set(e.urlAfterRedirects);
        this.needsProject.set(routeNeedsProject(this.router.routerState.snapshot.root));
        if (!this.showSidebar()) this.cancelSidebarResize();
      });
    this.auth.ensureMe().subscribe({
      next: () => {
        this.projectSession.load();
        this.headerMenuSession.load();
      },
      error: () => {
        /* guest/login or transient error — guard / login handle UX */
      },
    });
  }

  private applyProjectDeepLink() {
    const url = this.routeUrl();
    const path = url.split('?')[0];
    const values = this.router.parseUrl(url).queryParamMap.getAll('project');
    const action = resolveProjectDeepLinkAction({
      path,
      projectValues: values,
      projectIds: this.projectSession.projects().map((p) => p.id),
      activeId: this.projectSession.activeId(),
    });
    if (action.kind === 'skip') return;
    if (action.kind === 'error') {
      this.projectSession.error.set(action.message);
      return;
    }
    this.projectSession.viewFromDeepLink(action.id);
  }
}
