import {
  afterNextRender,
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  OnInit,
  computed,
  effect,
  inject,
  signal,
  untracked,
  viewChild,
  ChangeDetectionStrategy,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Location } from '@angular/common';
import { NavigationEnd, Router } from '@angular/router';
import { filter } from 'rxjs';
import { AiChatContext } from './ai-chat-context';
import { isEditableFocusTarget } from './ai-chat-focus-target';
import {
  aiChatPageQueryParams,
  isAiChatRoute,
  resolveChatProjectId,
  toFocusItem,
} from './ai-chat-target';
import { AuthSession } from './auth-session';
import { Item } from './models';
// Only `imports` and the @defer block may use ProjectAiChat; any other value reference keeps
// the chat in the initial bundle.
import { ProjectAiChat } from './project-ai-chat';
import type { ConversationRef } from './api';
import { ProjectSession } from './project-session';
import {
  applyAiChatDockWidthCss,
  clampAiChatDockWidthPx,
  isAiChatDockMobileViewport,
  writeAiChatDockWidthPx,
} from './ai-chat-dock-width-prefs';

const OPEN_GUARD_MS = 300;
const CLOSE_GUARD_MS = 300;

@Component({
  selector: 'app-ai-chat-fab',
  imports: [ProjectAiChat],
  templateUrl: './ai-chat-fab.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './ai-chat-fab.css',
})
export class AiChatFab implements OnInit {
  private readonly ctx = inject(AiChatContext);
  private readonly auth = inject(AuthSession);
  private readonly router = inject(Router);
  private readonly location = inject(Location);
  private readonly projects = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);

  private readonly entryRef = viewChild<ElementRef<HTMLButtonElement>>('entryBtn');
  private readonly panelRef = viewChild<ElementRef<HTMLElement>>('panel');

  readonly open = signal(false);
  readonly expanding = signal(false);
  /** ドックのチャットが送信中か。送信中に専用画面へ移ると、応答が捨てられる */
  readonly chatSending = signal(false);
  /** ドックのチャットが表示中の会話。最初の読み込みが終わるまでは null */
  private readonly chatConversation = signal<ConversationRef | null>(null);
  private readonly routeUrl = signal(this.router.url);
  private openedAt = 0;
  private closedAt = 0;
  private lastActiveProjectId: number | null = null;
  private dockResizePointerId: number | null = null;
  private dockResizeStartX = 0;
  private dockResizeStartWidthPx = 0;
  private dockResizeLastWidthPx = 0;

  /** アイテム詳細ではそのアイテムのプロジェクト、それ以外では選択中のプロジェクト */
  readonly projectId = computed(() =>
    resolveChatProjectId({
      pageKind: this.ctx.pageKind(),
      detailProjectId: this.ctx.detailProjectId(),
      activeProjectId: this.projects.activeId(),
    }),
  );

  readonly focusItem = computed(() => toFocusItem(this.ctx.pageKind(), this.ctx.focusItem()));

  /**
   * FAB シェル（ルート・認証・project）を出すか。ドック開閉とは独立。
   * true でも `open()` 中は入口ボタン自体はテンプレートで出さない。
   */
  readonly showEntry = computed(() => {
    if (!isAiChatRoute(this.routeUrl())) return false;
    if (this.auth.status() !== 'authenticated' || !this.auth.user() || this.auth.user()?.disabled) {
      return false;
    }
    return this.projectId() != null;
  });

  constructor() {
    this.lastActiveProjectId = this.projects.activeId();
    effect(() => {
      const activeId = this.projects.activeId();
      if (activeId === this.lastActiveProjectId) return;
      this.lastActiveProjectId = activeId;
      this.closePanel({ restoreFocus: false });
    });

    // チャットの部品は、showEntry かつ project がある間だけある。showEntry が落ちたとき（パネルは
    // 開いたままでも）と、プロジェクトが変わって読み直すときは、前のチャットの状態を捨てる。
    // 破棄された部品は sendingChange(false) を出さず、作り直された部品は最初から false なので
    // 出さない。この effect は、この部品のテンプレート（チャットの生成と入力の更新）より前に
    // 走るので、新しいチャットが伝える値は消さない。
    effect(() => {
      this.showEntry();
      this.projectId();
      untracked(() => this.resetChatState());
    });

    if (typeof document !== 'undefined') {
      document.addEventListener('keydown', this.onDocumentKeydown);
      this.destroyRef.onDestroy(() =>
        document.removeEventListener('keydown', this.onDocumentKeydown),
      );
    }
  }

  ngOnInit() {
    this.router.events
      .pipe(
        filter((e): e is NavigationEnd => e instanceof NavigationEnd),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((e) => {
        this.routeUrl.set(e.urlAfterRedirects);
        this.onNavigation();
      });
  }

  onNavigation() {
    if (!isAiChatRoute(this.routeUrl())) this.closePanel({ restoreFocus: false });
  }

  openPanel() {
    if (!this.showEntry()) return;
    this.resetChatState();
    this.open.set(true);
    this.openedAt = Date.now();
    afterNextRender(
      () => {
        if (this.destroyRef.destroyed) return;
        if (document.querySelector('dialog[open]')) return;
        const root = this.panelRef()?.nativeElement;
        const focusable = root?.querySelector<HTMLElement>(
          'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
        );
        focusable?.focus();
      },
      { injector: this.injector },
    );
  }

  closePanel(opts: { restoreFocus: boolean }) {
    if (!this.open()) {
      if (opts.restoreFocus) {
        afterNextRender(
          () => {
            if (this.destroyRef.destroyed) return;
            if (document.querySelector('dialog[open]')) return;
            this.entryRef()?.nativeElement.focus();
          },
          { injector: this.injector },
        );
      }
      return;
    }
    const panel = this.panelRef()?.nativeElement;
    const active = document.activeElement;
    if (panel && active instanceof HTMLElement && panel.contains(active)) {
      active.blur();
    }
    this.open.set(false);
    this.closedAt = Date.now();
    if (!opts.restoreFocus) return;
    afterNextRender(
      () => {
        if (this.destroyRef.destroyed) return;
        if (document.querySelector('dialog[open]')) return;
        this.entryRef()?.nativeElement.focus();
      },
      { injector: this.injector },
    );
  }

  onDocumentKeydown = (event: KeyboardEvent) => {
    if (!this.open()) {
      if ((event.key === 'Enter' || event.key === ' ' || event.key === 'Escape') && event.repeat) {
        if (Date.now() - this.closedAt < CLOSE_GUARD_MS) event.preventDefault();
      }
      return;
    }
    if (event.key !== 'Escape') return;
    if (event.isComposing || event.keyCode === 229 || event.repeat) return;
    if (Date.now() - this.openedAt < OPEN_GUARD_MS) return;
    if (document.querySelector('dialog[open]')) return;
    const active = document.activeElement;
    const panel = this.panelRef()?.nativeElement;
    if (
      panel &&
      active instanceof Node &&
      panel.contains(active) &&
      isEditableFocusTarget(active)
    ) {
      return;
    }
    event.preventDefault();
    this.closePanel({ restoreFocus: true });
  };

  expandToPage() {
    if (!this.open() || this.expanding() || this.chatSending()) return;
    this.expanding.set(true);
    try {
      const tree = this.router.createUrlTree(['/ai-chat'], {
        queryParams: aiChatPageQueryParams(this.projectId(), this.chatConversation()),
      });
      const url = this.location.prepareExternalUrl(this.router.serializeUrl(tree));
      // 第3引数に noopener を付けると成功時も null になるブラウザがあるため、
      // 戻り値で成否を見てから opener を切る（tabnabbing 防止。Referer は残る）。
      const opened = window.open(url, '_blank');
      if (opened) {
        opened.opener = null;
        this.closePanel({ restoreFocus: false });
      }
    } catch {
      // createUrlTree / serializeUrl / prepareExternalUrl 失敗時はドックを開いたまま（L-001）
    } finally {
      this.expanding.set(false);
    }
  }

  onConversationChange(conversation: ConversationRef) {
    this.chatConversation.set(conversation);
  }

  /** チャットは、閉じるか showEntry が落ちると破棄される。開くたび・破棄のたびに、前のチャットの状態を捨てる */
  private resetChatState() {
    this.chatSending.set(false);
    this.chatConversation.set(null);
  }

  onDescriptionApplied(item: Item) {
    this.ctx.onDescriptionApplied()?.(item);
  }

  onCommentApplied() {
    this.ctx.onCommentApplied()?.();
  }

  onDockResizePointerDown(event: PointerEvent) {
    if (isAiChatDockMobileViewport()) {
      return;
    }
    const handle = event.currentTarget;
    if (!(handle instanceof HTMLElement)) return;
    const panel = this.panelRef()?.nativeElement;
    if (!panel) return;
    event.preventDefault();
    handle.setPointerCapture?.(event.pointerId);
    this.dockResizePointerId = event.pointerId;
    this.dockResizeStartX = event.clientX;
    this.dockResizeStartWidthPx = panel.getBoundingClientRect().width;
    this.dockResizeLastWidthPx = this.dockResizeStartWidthPx;
  }

  onDockResizePointerMove(event: PointerEvent) {
    if (this.dockResizePointerId !== event.pointerId) return;
    const delta = this.dockResizeStartX - event.clientX;
    const next = clampAiChatDockWidthPx(this.dockResizeStartWidthPx + delta, window);
    this.dockResizeLastWidthPx = next;
    applyAiChatDockWidthCss(next, document.documentElement, window);
  }

  onDockResizePointerUp(event: PointerEvent) {
    if (this.dockResizePointerId !== event.pointerId) return;
    const handle = event.currentTarget;
    if (handle instanceof HTMLElement && handle.hasPointerCapture?.(event.pointerId)) {
      handle.releasePointerCapture(event.pointerId);
    }
    this.finishDockResize();
  }

  onDockResizeLostCapture(event: PointerEvent) {
    if (this.dockResizePointerId !== event.pointerId) return;
    this.finishDockResize();
  }

  private finishDockResize() {
    if (
      this.dockResizeLastWidthPx > 0 &&
      this.dockResizeLastWidthPx !== this.dockResizeStartWidthPx
    ) {
      writeAiChatDockWidthPx(this.dockResizeLastWidthPx, localStorage, window);
    }
    this.dockResizePointerId = null;
  }
}
