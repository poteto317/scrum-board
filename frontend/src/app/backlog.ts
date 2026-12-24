import { columnsForProject } from './column-scope';
import { Modal } from './modal';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  afterNextRender,
  Component,
  computed,
  DestroyRef,
  effect,
  ElementRef,
  HostListener,
  inject,
  Injector,
  NgZone,
  OnInit,
  signal,
  untracked,
  viewChild,
  ChangeDetectionStrategy,
} from '@angular/core';
import { Location } from '@angular/common';
import { Router, RouterLink } from '@angular/router';
import {
  EMPTY,
  Observable,
  Subscription,
  filter,
  finalize,
  forkJoin,
  map,
  mergeMap,
  tap,
} from 'rxjs';
import { mergeBacklogBoardPoll } from './backlog-board-poll';
import {
  ConditionalGetResult,
  resolveBacklogConditional,
  resolveBoardMetaConditional,
} from './conditional-get';
import { AiChatContext } from './ai-chat-context';
import { Api } from './api';
import { errorMessage } from './api-error';
import { computeAutoScrollDelta, computeDropSlot, moveItem, targetIndex } from './backlog-order';
import { mergeReorderedCards } from './backlog-reorder-merge';
import { applyBoardDataWithActiveSync } from './board-active-sync';
import { normalizeBoardMeta } from './board-data';
import { formatItemNumber } from './item-number';
import { viewAccessLabel } from './item-acl';
import { itemAppPath } from './item-link';
import { AppOrigin } from './app-origin';
import { CopyFeedbackBanner } from './copy-feedback-banner';
import { createItemCopyActions } from './item-copy-actions';
import { scheduleScrollRestore } from './list-scroll-restore';
import { isUnmodifiedPrimaryClick } from './primary-click';
import {
  clearBacklogScroll,
  readBacklogScroll,
  saveBacklogScroll,
  saveReturnTo,
} from './list-scroll-session';
import { appliedListFilter, itemMatchesFilter, listFilterActive } from './list-filter';
import { ListFilterBar } from './list-filter-bar';
import { ListFilterSession } from './list-filter-session';
import { LabelCatalogChange, applyLabelCatalogChangeToItems } from './label';
import { LabelBadges } from './label-badges';
import { LabelsSession, followProjectLabels } from './labels-session';
import { BoardMeta, Item, Column } from './models';
import { sameJson, startLiveRefresh, zoneAwareTimers } from './live-refresh';
import { itemsForActiveProject } from './project-items';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';
import { AuthSession } from './auth-session';
import { ItemTemplatesCreateSession } from './item-templates-create-session';
import { ATTACHMENT_IMAGE_ACCEPT } from './attachment-image';
import { scopedProjectId } from './api-query';
import { CommandMenuList } from './command-menu-list';
import { AddItemPanel } from './add-item-panel';
import { AddItemDraft } from './add-item-draft';

type RowBounds = { top: number; height: number };
type RowSnapshot = { elements: HTMLElement[]; bounds: RowBounds[]; scrollOffset: number };

@Component({
  selector: 'app-backlog',
  imports: [
    AddItemPanel,
    RouterLink,
    Modal,
    ListFilterBar,
    LabelBadges,
    CopyFeedbackBanner,
    CommandMenuList,
  ],
  templateUrl: './backlog.html',
  styleUrl: './backlog.css',
  changeDetection: ChangeDetectionStrategy.Eager,
  providers: [ItemTemplatesCreateSession],
})
export class Backlog implements OnInit {
  readonly formatItemNumber = formatItemNumber;
  readonly viewAccessLabel = viewAccessLabel;
  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  readonly itemTemplates = inject(ItemTemplatesCreateSession);
  private readonly aiChat = inject(AiChatContext);
  readonly projectSession = inject(ProjectSession);
  private readonly projectBoardCache = inject(ProjectBoardCache);
  /** Template-safe busy flag while active project reload is in flight. */
  readonly projectSwitching = computed(() => this.projectSession.switching());
  private backlogLoadGeneration = 0;
  /** ETag by resource for the last load or poll. */
  private backlogEtag = '';
  private boardMetaEtag = '';
  private projectSwitchSub?: Subscription;
  private readonly router = inject(Router);
  private readonly location = inject(Location);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private readonly zone = inject(NgZone);
  private readonly copyActions = createItemCopyActions({
    api: this.api,
    appOrigin: inject(AppOrigin),
    destroyRef: this.destroyRef,
    zone: this.zone,
    injector: this.injector,
  });
  readonly copyLinkAnnouncement = this.copyActions.copyLinkAnnouncement;
  readonly copyCommandAnnouncement = this.copyActions.copyCommandAnnouncement;
  readonly copyFeedback = this.copyActions.copyFeedback;
  readonly copyFeedbackKind = this.copyActions.copyFeedbackKind;
  readonly commandMenu = this.copyActions.commandMenu;
  /** An alias of commandMenu.openItemId that backlog.spec reads. */
  readonly openCommandItemId = this.commandMenu.openItemId;
  readonly listFilter = inject(ListFilterSession);
  readonly labelsSession = inject(LabelsSession);
  readonly managingLabels = signal(false);
  readonly attachmentAccept = ATTACHMENT_IMAGE_ACCEPT;
  private readonly backlogScroll = viewChild<ElementRef<HTMLElement>>('backlogScroll');
  private readonly listContainer = viewChild<ElementRef<HTMLElement>>('listContainer');
  private scrollRestoreGeneration = 0;
  private scrollRestoreAttempted = false;
  private removeDragListeners: (() => void) | null = null;
  /** The rows as measured when the current drag began; null when none is under way or they have to be measured again. */
  private dragRows: RowSnapshot | null = null;

  readonly items = signal<Item[]>([]);
  private readonly allColumns = signal<Column[]>([]);
  readonly columns = computed(() => columnsForProject(this.allColumns(), this.projectSession.activeId()));
  readonly loading = signal(true);
  /**
   * True while the backlog of an earlier visit is on screen and the fresh one is still on its way
   * (`loading` stays true then, so editing and live refresh stay blocked until it arrives).
   */
  readonly showingCached = signal(false);
  readonly error = signal('');
  readonly saving = signal(false);
  readonly reordering = signal(false);
  readonly reorderError = signal('');
  readonly reorderConflict = signal(false);
  readonly reorderAnnouncement = signal('');
  readonly draggingItemId = signal<number | null>(null);
  readonly dropSlot = signal<number | null>(null);
  readonly modal = signal<'item' | null>(null);
  readonly formError = signal('');
  private readonly addDraft = new AddItemDraft({
    api: this.api,
    projectSession: this.projectSession,
    itemTemplates: this.itemTemplates,
    saving: this.saving,
    formError: this.formError,
  });
  readonly itemForm = this.addDraft.form;
  readonly titleErrorArmed = this.addDraft.titleErrorArmed;
  readonly newItemLabelIds = this.addDraft.labelIds;
  readonly newItemLabelNotice = this.addDraft.labelNotice;
  readonly createPending = this.addDraft.pending;
  readonly pendingFiles = this.createPending.pendingFiles;
  readonly pendingHint = this.createPending.pendingHint;
  readonly pendingBusy = this.createPending.pendingBusy;
  readonly createAttachError = this.addDraft.attachError;
  readonly appliedFilter = computed(() =>
    appliedListFilter(
      this.listFilter.filter('backlog'),
      this.columns().map((c) => c.id),
      this.labelsSession.knownLabelIds(),
    ),
  );
  readonly activeItems = computed(() =>
    itemsForActiveProject(this.items(), this.projectSession.activeId()),
  );
  readonly filteredItems = computed(() => {
    const filter = this.appliedFilter();
    return this.activeItems().filter((card) => itemMatchesFilter(card, filter));
  });
  /** AC5: filter / live refresh で開中行が一覧から消えたらメニューを閉じ generation を進める */
  private readonly closeCommandMenuWhenRowHidden = effect(() => {
    const openId = this.commandMenu.openItemId();
    if (openId === null) return;
    if (!this.filteredItems().some((card) => card.id === openId)) {
      this.commandMenu.close();
    }
  });
  /** The dragged row went away (a refresh removed it): no dragend can come, so end the drag here. */
  private readonly endDragWhenRowGone = effect(() => {
    const dragging = this.draggingItemId();
    if (dragging !== null && !this.items().some((card) => card.id === dragging)) {
      untracked(() => this.resetDragState());
    }
  });
  readonly filterActive = computed(() =>
    listFilterActive(
      this.appliedFilter(),
      this.columns().map((c) => c.id),
      this.labelsSession.knownLabelIds(),
    ),
  );
  readonly canReorder = computed(
    () =>
      // The server reorders the backlog of the active project only.
      !this.projectSession.ephemeralActiveView() &&
      !this.loading() &&
      !this.saving() &&
      !this.reordering() &&
      !this.projectSession.switching() &&
      this.modal() === null &&
      !this.managingLabels() &&
      this.filteredItems().length > 1 &&
      !this.filterActive(),
  );
  readonly columnName = computed(() => {
    const map = new Map<number, string>();
    for (const column of this.columns()) map.set(column.id, column.name);
    return map;
  });

  constructor() {
    followProjectLabels(
      () => this.projectSession.shownProjectId(),
      () => this.addDraft.dropLabels(),
    );
  }

  ngOnInit() {
    this.aiChat.setBacklog();
    this.load({ useCache: true });
    this.listFilter.load();
    this.labelsSession.changes$
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((change) => this.applyCatalogLabelChange(change));
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadAfterProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => {
      this.endDragTracking();
      this.scrollRestoreGeneration++;
      this.backlogLoadGeneration++;
      this.commandMenu.close();
      this.projectSwitchSub?.unsubscribe();
      // Navigating away mid-switch must not leave the board stuck in `switching`.
      this.projectSession.endSwitch();
      if (this.aiChat.pageKind() === 'backlog') this.aiChat.clear();
    });
    const stop = startLiveRefresh({
      enabled: () =>
        !this.loading() &&
        !this.reordering() &&
        !this.saving() &&
        !this.projectSession.switching() &&
        this.modal() === null &&
        !this.managingLabels() &&
        this.draggingItemId() === null,
      fetch: () => this.pollBacklogBoard(),
      apply: ({ items, columns }) => {
        this.error.set('');
        this.labelsSession.syncWithObservedItems(items);
        const itemsChanged = !sameJson(this.items(), items);
        const columnsChanged = !sameJson(this.allColumns(), columns);
        if (itemsChanged || columnsChanged) this.rememberBacklogCache(items, columns);
        if (itemsChanged) this.items.set(items);
        if (columnsChanged) this.allColumns.set(columns);
      },
      ...zoneAwareTimers(this.zone),
    });
    this.destroyRef.onDestroy(stop);
  }

  private scheduleBacklogScrollRestore() {
    if (this.scrollRestoreAttempted) return;
    const saved = readBacklogScroll();
    if (!saved) return;
    this.scrollRestoreAttempted = true;
    const generation = ++this.scrollRestoreGeneration;
    // Baseline at schedule time — not saved values (mount is 0, saved is not).
    scheduleScrollRestore({
      shouldApply: () => generation === this.scrollRestoreGeneration && !this.destroyRef.destroyed,
      injector: this.injector,
      captureBaseline: () => {
        const el = this.backlogScroll()?.nativeElement;
        return [el?.scrollTop ?? 0, el?.scrollLeft ?? 0];
      },
      readCurrent: () => {
        const elNow = this.backlogScroll()?.nativeElement;
        if (!elNow) return [null, null];
        return [elNow.scrollTop, elNow.scrollLeft];
      },
      targets: [saved.scrollTop, saved.scrollLeft],
      apply: ([scrollTop, scrollLeft]) => {
        const elNow = this.backlogScroll()?.nativeElement;
        if (elNow) {
          elNow.scrollTop = scrollTop;
          elNow.scrollLeft = scrollLeft;
        }
        clearBacklogScroll();
      },
      onSkipped: () => clearBacklogScroll(),
    });
  }

  /** `useCache`: on first entry, show the backlog of the earlier visit while the fresh one loads. */
  load(options: { useCache?: boolean } = {}) {
    this.commandMenu.close();
    const generation = ++this.backlogLoadGeneration;
    this.loading.set(true);
    this.showCachedBacklog(options.useCache === true);
    this.error.set('');
    this.reorderError.set('');
    this.reorderConflict.set(false);
    this.backlogEtag = '';
    this.boardMetaEtag = '';
    forkJoin({
      backlog: this.backlogGetConditional(),
      board: this.boardMetaGetConditional(),
    })
      .pipe(
        finalize(() => {
          if (generation !== this.backlogLoadGeneration) return;
          this.loading.set(false);
          this.showingCached.set(false);
        }),
      )
      .subscribe({
        next: ({ backlog, board }) => {
          if (generation !== this.backlogLoadGeneration) return;
          if (backlog.status !== 'ok' || board.status !== 'ok') return;
          if (this.belongsToAnotherProject(board)) return;
          this.rememberEtagsFromOk(backlog, board);
          const normalized = normalizeBoardMeta(board.body);
          applyBoardDataWithActiveSync(this.projectSession, normalized, (meta) => {
            this.labelsSession.syncWithObservedItems(backlog.body.items);
            this.rememberBacklogCache(backlog.body.items, meta.columns);
            // Unchanged since the cached view: skip rebuilding every card.
            if (!sameJson(this.items(), backlog.body.items)) this.items.set(backlog.body.items);
            if (!sameJson(this.allColumns(), meta.columns)) this.allColumns.set(meta.columns);
            // Schedule after data arrives so the first afterNextRender sees .backlog-scroll
            // (not the loading-only first paint).
            this.scheduleBacklogScrollRestore();
          });
        },
        error: (e) => {
          if (generation !== this.backlogLoadGeneration) return;
          // The error panel replaces the cached backlog, so nothing stale may stay in items().
          if (this.showingCached()) {
            this.items.set([]);
            this.allColumns.set([]);
          }
          this.error.set(errorMessage(e));
        },
      });
  }

  /**
   * Puts the backlog of the earlier visit on screen at once (no loading panel). Needs the items and
   * the columns they were loaded with; anything less falls back to the loading panel.
   */
  private showCachedBacklog(useCache: boolean) {
    this.showingCached.set(false);
    if (!useCache) return;
    const activeId = this.projectSession.activeId();
    // Unlike the board, the cache is keyed by project and holds no settings that could name another one.
    if (activeId == null || this.projectSession.switching()) return;
    const view = this.projectBoardCache.getBacklogView(activeId);
    if (!view) return;
    this.items.set(view.items);
    this.allColumns.set(view.columns);
    this.showingCached.set(true);
    this.scheduleBacklogScrollRestore();
  }

  private pollBacklogBoard(): Observable<{ items: Item[]; columns: Column[] }> {
    const prev = { items: this.items(), columns: this.allColumns() };
    const generation = this.backlogLoadGeneration;
    return forkJoin({
      backlog: this.backlogGetConditional(this.backlogEtag || null),
      board: this.boardMetaGetConditional(this.boardMetaEtag || null),
    }).pipe(
      filter(
        ({ board }) =>
          generation === this.backlogLoadGeneration && // else asked before a switch or a reload
          !this.projectSession.switching() &&
          !this.belongsToAnotherProject(board),
      ),
      tap(({ backlog, board }) => this.rememberEtagsFromOk(backlog, board)),
      map(({ backlog, board }) => mergeBacklogBoardPoll(prev, backlog, board)),
      mergeMap((merged) => (merged ? [merged] : EMPTY)),
    );
  }

  /** 列と設定だけ（アイテム本体は backlog 側から取る）。GET /api/board/meta。 */
  private boardMetaGetConditional(
    etag?: string | null,
  ): Observable<ConditionalGetResult<BoardMeta>> {
    return resolveBoardMetaConditional(this.api, this.projectIdForFetch(), etag);
  }

  private backlogGetConditional(
    etag?: string | null,
  ): Observable<ConditionalGetResult<{ items: Item[] }>> {
    return resolveBacklogConditional(this.api, this.projectIdForFetch(), etag);
  }

  /** The project on screen; the server takes the active one while it is not known yet. */
  private projectIdForFetch(): number | undefined {
    return this.projectSession.activeId() ?? undefined;
  }

  private belongsToAnotherProject(board: ConditionalGetResult<BoardMeta>): boolean {
    return (
      board.status === 'ok' &&
      this.projectSession.followServer(board.body.settings?.activeProjectId)
    );
  }

  private rememberEtagsFromOk(
    backlog: ConditionalGetResult<{ items: Item[] }>,
    board: ConditionalGetResult<BoardMeta>,
  ) {
    if (backlog.status === 'ok' && backlog.etag) this.backlogEtag = backlog.etag;
    if (board.status === 'ok' && board.etag) this.boardMetaEtag = board.etag;
  }

  /**
   * Reload after ProjectSession.switchTo. `switching` stays true until this
   * request settles so a poll of the previous project cannot apply (L-040).
   */
  private reloadAfterProjectSwitch() {
    this.commandMenu.close();
    const generation = ++this.backlogLoadGeneration;
    // The cached view of the old project must not stay on screen next to the new project's items.
    this.showingCached.set(false);
    const activeId = this.projectSession.activeId();
    const cached = activeId != null ? this.projectBoardCache.getBacklog(activeId) : undefined;
    if (cached) {
      this.items.set(cached);
    }
    this.allColumns.set(this.cachedColumns(activeId));
    this.projectSwitchSub?.unsubscribe();
    this.backlogEtag = '';
    this.boardMetaEtag = '';
    this.projectSwitchSub = forkJoin({
      backlog: this.backlogGetConditional(),
      board: this.boardMetaGetConditional(),
    })
      .pipe(
        finalize(() => {
          if (generation !== this.backlogLoadGeneration) return;
          this.loading.set(false);
          this.projectSession.endSwitch();
        }),
      )
      .subscribe({
        next: ({ backlog, board }) => {
          if (generation !== this.backlogLoadGeneration) return;
          if (backlog.status !== 'ok' || board.status !== 'ok') return;
          if (this.belongsToAnotherProject(board)) return;
          this.rememberEtagsFromOk(backlog, board);
          this.error.set('');
          const normalized = normalizeBoardMeta(board.body);
          applyBoardDataWithActiveSync(this.projectSession, normalized, (meta) => {
            this.labelsSession.syncWithObservedItems(backlog.body.items);
            this.rememberBacklogCache(backlog.body.items, meta.columns);
            this.items.set(backlog.body.items);
            this.allColumns.set(meta.columns);
          });
        },
        error: (e) => {
          if (generation !== this.backlogLoadGeneration) return;
          this.error.set(errorMessage(e));
        },
      });
  }

  /** A prefetched backlog has no columns, but a prefetched board does. */
  private cachedColumns(projectId: number | null): Column[] {
    if (projectId == null) return [];
    return (
      this.projectBoardCache.getBacklogView(projectId)?.columns ??
      this.projectBoardCache.getBoardSnapshot(projectId)?.columns ??
      []
    );
  }

  private rememberBacklogCache(items: Item[], columns: Column[]) {
    const activeId = this.projectSession.activeId();
    if (activeId != null && activeId > 0) {
      this.projectBoardCache.putBacklog(activeId, items, columns);
    }
  }

  copyItemLink(number: number, projectId?: number) {
    return this.copyActions.copyItemLink(number, projectId);
  }

  @HostListener('document:click', ['$event'])
  closeCommandMenuFromPointer(event: Event) {
    this.commandMenu.closeOnOutsideClick(event.target);
  }

  @HostListener('document:keydown.escape')
  closeCommandMenuFromKeyboard() {
    this.commandMenu.close();
  }

  @HostListener('window:resize')
  @HostListener('window:scroll')
  closeCommandMenuOnViewportChange() {
    this.commandMenu.closeIfOpen();
  }

  closeCommandMenuOnBacklogScroll() {
    this.commandMenu.closeIfOpen();
  }

  preventCopyDrag(event: DragEvent) {
    event.preventDefault();
  }

  /** Real URL so modifier-clicks / copy-link keep working via href. */
  itemHref(card: Item): string {
    const projectId = scopedProjectId(card.projectId);
    return this.location.prepareExternalUrl(itemAppPath(card.number, projectId));
  }

  onDetailClick(event: MouseEvent, card: Item) {
    if (!isUnmodifiedPrimaryClick(event)) {
      return;
    }
    event.preventDefault();
    const el = this.backlogScroll()?.nativeElement;
    saveBacklogScroll({
      scrollTop: el?.scrollTop ?? 0,
      scrollLeft: el?.scrollLeft ?? 0,
    });
    saveReturnTo('/backlog');
    if (card.projectId > 0) {
      void this.router.navigate(['/items', card.number], {
        queryParams: { project: card.projectId },
      });
    } else {
      void this.router.navigate(['/items', card.number]);
    }
  }

  statusName(columnId: number): string {
    return this.columnName().get(columnId) ?? '不明';
  }

  openItem() {
    if (
      this.loading() ||
      this.reordering() ||
      this.saving() ||
      this.projectSession.switching() ||
      this.error() ||
      this.columns().length === 0
    ) {
      return;
    }
    this.addDraft.reset();
    this.modal.set('item');
  }

  onItemTemplateApplied(fields: { title: string; description: string }) {
    this.itemForm.patchValue(fields);
  }

  close() {
    if (!this.saving()) {
      this.newItemLabelIds.set([]);
      this.modal.set(null);
    }
  }

  dismissReorderError() {
    if (this.reorderConflict()) return;
    this.reorderError.set('');
  }

  dismissCreateAttachError() {
    this.createAttachError.set('');
  }

  onCreateDescriptionPaste(event: ClipboardEvent) {
    this.addDraft.paste(event);
  }

  onCreateAttachmentSelected(event: Event) {
    this.addDraft.selectFiles(event);
  }

  removeCreatePendingAt(index: number) {
    this.addDraft.removeFile(index);
  }

  chooseNewItemLabels(ids: number[]) {
    this.addDraft.chooseLabels(ids);
  }

  addItem() {
    this.addDraft.submit({
      blocked: () => this.projectSession.switching(),
      columns: () => this.columns(),
      created: (card) => {
        this.items.update((list) => [...list, card]);
        this.rememberBacklogCache(this.items(), this.columns());
        return card;
      },
      closeDialog: () => this.modal.set(null),
    });
  }

  private applyCatalogLabelChange(change: LabelCatalogChange) {
    this.items.update((list) => {
      const res = applyLabelCatalogChangeToItems(list, change);
      return res.changed ? res.items : list;
    });
    this.backlogEtag = '';
  }

  onItemDragStart(event: DragEvent, card: Item, rowEl: HTMLElement) {
    const target = event.target instanceof Element ? event.target : null;
    if (
      !this.canReorder() ||
      !target ||
      target.closest('.backlog-detail-link') ||
      target.closest('.copy-command') ||
      target.closest('.copy-card-link')
    ) {
      event.preventDefault();
      return;
    }
    this.draggingItemId.set(card.id);
    this.dropSlot.set(null);
    this.beginDragTracking();
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', String(card.id));
      const rect = rowEl.getBoundingClientRect();
      event.dataTransfer.setDragImage?.(
        rowEl,
        Math.max(0, event.clientX - rect.left),
        Math.max(0, event.clientY - rect.top),
      );
    }
  }

  /**
   * Starts following a drag over the list. `dragover` fires every few tens of milliseconds: as a
   * template output it would mark the view dirty each time and re-check every row. So it is
   * listened to here, for the length of one drag (together with `resize`, which makes the rows be
   * measured again), and the rows are measured once, now.
   */
  private beginDragTracking() {
    this.endDragTracking();
    // On the document, not on the scroll element (`backlogScroll`): that element is re-created when
    // the view switches between loading, error and list, and a listener on the old one would be lost.
    const listener = (event: DragEvent) => {
      const scrollEl = this.backlogScroll()?.nativeElement;
      if (scrollEl && event.target instanceof Node && scrollEl.contains(event.target)) {
        this.onListDragOver(event);
      }
    };
    // The rows move without the list changing when the viewport does: measure again then.
    const onResize = () => (this.dragRows = null);
    document.addEventListener('dragover', listener);
    window.addEventListener('resize', onResize);
    this.removeDragListeners = () => {
      document.removeEventListener('dragover', listener);
      window.removeEventListener('resize', onResize);
    };
    this.dragRows = this.snapshotRows();
  }

  private endDragTracking() {
    this.removeDragListeners?.();
    this.removeDragListeners = null;
    this.dragRows = null;
  }

  private onListDragOver(event: DragEvent) {
    const draggingId = this.draggingItemId();
    if (draggingId === null) return;
    event.preventDefault();
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    const scrollEl = this.backlogScroll()?.nativeElement;
    if (scrollEl) {
      const scrollRect = scrollEl.getBoundingClientRect();
      const delta = computeAutoScrollDelta(event.clientY, scrollRect.top, scrollRect.bottom);
      if (delta !== 0) scrollEl.scrollTop += delta;
    }
    const slot = this.computeSlotFromPointer(event.clientY);
    if (slot === null) return;
    const cards = this.items();
    const fromIndex = cards.findIndex((c) => c.id === draggingId);
    const to = targetIndex(fromIndex, slot, cards.length);
    this.dropSlot.set(to === null ? null : slot);
  }

  onListDragLeave(event: DragEvent) {
    const scrollEl = this.backlogScroll()?.nativeElement;
    if (!scrollEl) return;
    if (!scrollEl.contains(event.relatedTarget as Node | null)) {
      this.dropSlot.set(null);
    }
  }

  onListDrop(event: DragEvent) {
    const draggingId = this.draggingItemId();
    if (draggingId === null) return;
    event.preventDefault();
    const slot = this.dropSlot() ?? this.computeSlotFromPointer(event.clientY);
    this.resetDragState();
    if (slot === null || !this.canReorder()) return;
    const cards = this.items();
    const fromIndex = cards.findIndex((c) => c.id === draggingId);
    const toIndex = targetIndex(fromIndex, slot, cards.length);
    if (toIndex !== null) {
      this.applyReorder(fromIndex, toIndex);
    }
  }

  onItemDragEnd() {
    this.resetDragState();
  }

  onRankKeydown(event: KeyboardEvent, cardIndex: number) {
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    const cards = this.items();
    if (!this.canReorder() || cardIndex < 0 || cardIndex >= cards.length) return;
    const toIndex = event.key === 'ArrowUp' ? cardIndex - 1 : cardIndex + 1;
    if (toIndex < 0 || toIndex >= cards.length) return;
    event.preventDefault();
    this.applyReorder(cardIndex, toIndex, cards[cardIndex].id);
  }

  private computeSlotFromPointer(clientY: number): number | null {
    if (!this.listContainer()) return null;
    return computeDropSlot(clientY, this.currentRowBounds());
  }

  /**
   * Where the rows are now. During a drag they were measured when it began and only the scroll since
   * then is added (measuring each dragover forces a layout). They are measured again if they are not
   * the rows that were measured (the list was re-rendered or re-ordered) or the window was resized.
   */
  private currentRowBounds(): RowBounds[] {
    let drag = this.dragRows;
    if (!drag || !this.sameRows(drag.elements)) drag = this.dragRows = this.snapshotRows();
    const moved = this.scrollOffset() - drag.scrollOffset;
    return drag.bounds.map((r) => ({ top: r.top - moved, height: r.height }));
  }

  private rowElements(): HTMLElement[] {
    const container = this.listContainer()?.nativeElement;
    return container ? Array.from(container.querySelectorAll<HTMLElement>('.backlog-row')) : [];
  }

  private sameRows(elements: HTMLElement[]): boolean {
    const now = this.rowElements();
    return now.length === elements.length && now.every((el, i) => el === elements[i]);
  }

  /** The rows' positions on screen, with the scroll they were measured at. */
  private snapshotRows(): RowSnapshot {
    const elements = this.rowElements();
    const bounds = elements.map((el) => {
      const rect = el.getBoundingClientRect();
      return { top: rect.top, height: rect.height };
    });
    return { elements, bounds, scrollOffset: this.scrollOffset() };
  }

  /** How far the list and the page are scrolled: rows move on screen by the change of this. */
  private scrollOffset(): number {
    return (this.backlogScroll()?.nativeElement.scrollTop ?? 0) + window.scrollY;
  }

  private resetDragState() {
    this.endDragTracking();
    this.draggingItemId.set(null);
    this.dropSlot.set(null);
  }

  private applyReorder(fromIndex: number, toIndex: number, focusItemId?: number) {
    const previous = this.items();
    if (
      this.reordering() ||
      fromIndex < 0 ||
      fromIndex >= previous.length ||
      toIndex < 0 ||
      toIndex >= previous.length ||
      fromIndex === toIndex
    ) {
      return;
    }
    const next = moveItem(previous, fromIndex, toIndex);
    const moved = next[toIndex];
    const restoreFocus = () => {
      if (focusItemId !== undefined) this.focusRankAfterRender(focusItemId);
    };
    this.reordering.set(true);
    this.reorderError.set('');
    this.reorderConflict.set(false);
    this.items.set(next);
    this.rememberBacklogCache(next, this.columns());
    restoreFocus();

    this.api
      .reorderBacklog(next.map((c) => c.id))
      .pipe(finalize(() => this.reordering.set(false)))
      .subscribe({
        next: (res) => {
          // The response holds only the cards whose position changed: merge into what is shown now.
          const merged = mergeReorderedCards(this.items(), res.items);
          this.items.set(merged);
          this.rememberBacklogCache(merged, this.columns());
          this.reorderAnnouncement.set(
            `${formatItemNumber(moved.number)} を${toIndex + 1}番目に移動しました`,
          );
          restoreFocus();
        },
        error: (e) => {
          this.items.set(previous);
          this.rememberBacklogCache(previous, this.columns());
          this.reorderError.set(errorMessage(e));
          this.reorderConflict.set((e as { status?: number } | null)?.status === 409);
          this.reorderAnnouncement.set('バックログの移動を保存できませんでした');
          restoreFocus();
        },
      });
  }

  private focusRankAfterRender(cardId: number) {
    if (this.destroyRef.destroyed || this.modal() !== null) return;
    afterNextRender(
      () => {
        if (this.destroyRef.destroyed || this.modal() !== null) return;
        const container = this.listContainer()?.nativeElement;
        if (!container) return;
        const ranks = Array.from(container.querySelectorAll<HTMLButtonElement>('.backlog-rank'));
        const target = ranks.find(
          (el) => Number(el.closest('[data-card-id]')?.getAttribute('data-card-id')) === cardId,
        );
        if (!target) return;
        target.focus();
        target.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
      },
      { injector: this.injector },
    );
  }
}
