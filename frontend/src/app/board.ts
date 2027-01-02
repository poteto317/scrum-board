import { Modal } from './modal';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  afterNextRender,
  ChangeDetectorRef,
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
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import {
  CDK_DRAG_CONFIG,
  CdkDrag,
  CdkDragDrop,
  CdkDragHandle,
  CdkDragStart,
  CdkDropList,
} from '@angular/cdk/drag-drop';
import { Observable, Subscription, filter, finalize, map, tap } from 'rxjs';
import { AiChatContext } from './ai-chat-context';
import { Api } from './api';
import { errorMessage } from './api-error';
import { assigneeKind } from './assignee';
import { itemAppPath } from './item-link';
import { LabelCatalogChange, applyLabelCatalogChangeToItems } from './label';
import { normalizeBoardData, NormalizedBoardData, normalizeItem } from './board-data';
import { boardMobileMediaQuery } from './board-mobile';
import { cardLayoutToggleGate } from './board-layout-settings';
import {
  measurePackOffsetsAsItems,
  sameCardHeights,
  scheduleCardHeightMeasure,
} from './board-layout-measure';
import { switchFreeToPack, switchPackToFree } from './board-layout-switch';
import { freeListMinHeightPx } from './board-layout-y';
import {
  affectedColumnIds,
  applyFreeItemDrop,
  applyItemDrop,
  applyItemDropWithUpdatedSort,
  buildItemOrderPayload,
  ItemOrderColumn,
  ITEM_AUTO_SCROLL_INTERVAL_MS,
  ITEM_DRAG_THRESHOLD_PX,
  ITEM_TOUCH_DRAG_DELAY_MS,
  columnIdFromDropListId,
  dropListIdForColumn,
  placeBelowColumn,
  sortByUpdatedDesc,
  sortColumnItems,
} from './item-order';
import { computeAutoScrollDelta, moveColumn } from './column-order';
import { textLimit } from './form-validation';
import { formatItemNumber } from './item-number';
import { viewAccessLabel } from './item-acl';
import { BoardData, BoardSettings, CardLayout, Item, Column } from './models';
import { AppOrigin } from './app-origin';
import { CopyFeedbackBanner } from './copy-feedback-banner';
import { createItemCopyActions } from './item-copy-actions';
import { ConditionalGetResult, etagFetchKey, resolveBoardConditional } from './conditional-get';
import { sameJson, startLiveRefresh, zoneAwareTimers } from './live-refresh';
import { scheduleScrollRestore } from './list-scroll-restore';
import { isUnmodifiedPrimaryClick } from './primary-click';
import {
  clearBoardScroll,
  readBoardScroll,
  saveBoardScroll,
  saveReturnTo,
} from './list-scroll-session';
import {
  appliedListFilter,
  columnItemFilterActive,
  itemMatchesFilter,
  listFilterActive,
  visibleBoardColumns,
} from './list-filter';
import { ListFilterBar } from './list-filter-bar';
import { ListFilterSession } from './list-filter-session';
import { LabelBadges } from './label-badges';
import { LabelsSession, followProjectLabels } from './labels-session';
import { autoScrollPageVertically, pageScrollElement } from './page-scroll';
import { applyBoardDataWithActiveSync } from './board-active-sync';
import { ProjectBoardCache } from './project-board-cache';
import { itemsForActiveProject } from './project-items';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';
import { AuthSession } from './auth-session';
import { isDoneColumnName } from './column-role';
import { readDoneSortUpdated, writeDoneSortUpdated } from './done-sort-storage';
import { ItemTemplatesCreateSession } from './item-templates-create-session';
import { ATTACHMENT_IMAGE_ACCEPT } from './attachment-image';
import { scopedProjectId } from './api-query';
import { ColumnDragDirective } from './column-drag.directive';
import { AddColumnPanel } from './add-column-panel';
import { AddItemPanel } from './add-item-panel';
import { AddItemDraft } from './add-item-draft';
import { CommandMenuList } from './command-menu-list';
import { Trial } from './trial';

const UPDATED_SORT_FIXED_MESSAGE =
  'Done は更新日時の新しい順に並んでいるため、位置は変えられません';

@Component({
  selector: 'app-board',
  imports: [
    AddColumnPanel,
    AddItemPanel,
    ColumnDragDirective,
    ReactiveFormsModule,
    Modal,
    CdkDropList,
    CdkDrag,
    CdkDragHandle,
    CommandMenuList,
    CopyFeedbackBanner,
    ListFilterBar,
    LabelBadges,
  ],
  templateUrl: './board.html',
  styleUrl: './board.css',
  changeDetection: ChangeDetectionStrategy.Eager,
  providers: [
    ItemTemplatesCreateSession,
    {
      provide: CDK_DRAG_CONFIG,
      useValue: {
        dragStartThreshold: ITEM_DRAG_THRESHOLD_PX,
        dragStartDelay: { touch: ITEM_TOUCH_DRAG_DELAY_MS, mouse: 0 },
      },
    },
  ],
})
export class Board implements OnInit {
  readonly formatItemNumber = formatItemNumber;
  readonly assigneeKind = assigneeKind;
  readonly viewAccessLabel = viewAccessLabel;
  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  readonly itemTemplates = inject(ItemTemplatesCreateSession);
  private readonly aiChat = inject(AiChatContext);
  readonly projectSession = inject(ProjectSession);
  private readonly projectBoardCache = inject(ProjectBoardCache);
  /** Template-safe busy flag while active project reload is in flight. */
  readonly projectSwitching = computed(() => this.projectSession.switching());
  private boardLoadGeneration = 0;
  /** ETag by fetchKey (projectId query or 0). */
  private boardEtags = new Map<number, string>();
  private projectSwitchSub?: Subscription;
  private readonly router = inject(Router);
  private readonly location = inject(Location);
  private readonly injector = inject(Injector);
  /** Missing when a test makes the class without a view. */
  private readonly changeDetector = inject(ChangeDetectorRef, { optional: true });
  private readonly destroyRef = inject(DestroyRef);
  private readonly zone = inject(NgZone);
  readonly listFilter = inject(ListFilterSession);
  readonly labelsSession = inject(LabelsSession);
  readonly managingLabels = signal(false);
  readonly attachmentAccept = ATTACHMENT_IMAGE_ACCEPT;
  private readonly boardScroll = viewChild<ElementRef<HTMLElement>>('boardScroll');
  private readonly columnsContainer = viewChild<ElementRef<HTMLElement>>('columnsContainer');
  private scrollRestoreGeneration = 0;
  private scrollRestoreAttempted = false;

  readonly data = signal<NormalizedBoardData>(normalizeBoardData({ columns: [], items: [] }));
  readonly loading = signal(true);
  /**
   * True while the board of an earlier visit is on screen and the fresh one is still on its way
   * (`loading` stays true then, so editing and live refresh stay blocked until it arrives).
   */
  readonly showingCached = signal(false);
  readonly error = signal('');
  readonly saving = signal(false);
  readonly reordering = signal(false);
  readonly settingsSaving = signal(false);
  readonly layoutSwitching = signal(false);
  readonly reorderError = signal('');
  readonly reorderConflict = signal(false);
  readonly reorderAnnouncement = signal('');
  private autoScrollTimer: ReturnType<typeof setInterval> | null = null;
  private dragPointer: { x: number; y: number } | null = null;
  private dragMovedSub: Subscription | null = null;
  private dragMovedSinceTick = false;
  private readonly cardHeights = signal<ReadonlyMap<number, number>>(new Map(), {
    equal: sameCardHeights,
  });
  private readonly releaseDragOnDestroy = this.destroyRef.onDestroy(() => {
    this.stopAutoScrollTimer();
    this.stopDragMoved();
  });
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
  readonly draggingColumnId = signal<number | null>(null);
  /**
   * The card CDK is dragging: from (cdkDragStarted) until (cdkDragEnded), which CDK emits only after the preview has
   * settled (up to ~300ms after the pointer was let go) and just before the drop. CDK reports the drop's indexes
   * against the list as it was when the drag began, so the board must not be replaced while this is set.
   */
  readonly draggingItemId = signal<number | null>(null);
  readonly dropSlot = signal<number | null>(null);
  readonly modal = signal<'column' | 'item' | null>(null);
  readonly formError = signal('');
  private readonly addDraft = new AddItemDraft({
    api: this.api,
    projectSession: this.projectSession,
    itemTemplates: this.itemTemplates,
    saving: this.saving,
    formError: this.formError,
    trial: inject(Trial),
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
  readonly isBoardMobile = signal(false);
  /** A column's place is counted among all the columns, so none may be hidden. */
  readonly canReorder = computed(
    () =>
      !this.isBoardMobile() &&
      !this.hasHiddenColumns() &&
      !this.projectSwitching() &&
      !this.loading() &&
      !this.saving() &&
      !this.reordering() &&
      !this.layoutSwitching() &&
      !this.settingsSaving() &&
      this.modal() === null &&
      this.data().columns.length > 1,
  );
  readonly filterActive = computed(() =>
    listFilterActive(
      this.appliedFilter(),
      this.data().columns.map((c) => c.id),
      this.labelsSession.knownLabelIds(),
    ),
  );
  private readonly itemFilterActive = computed(() =>
    columnItemFilterActive(this.appliedFilter(), this.labelsSession.knownLabelIds()),
  );
  readonly canReorderItems = computed(
    () =>
      !this.loading() &&
      !this.saving() &&
      !this.reordering() &&
      !this.layoutSwitching() &&
      !this.settingsSaving() &&
      !this.projectSession.switching() &&
      this.modal() === null &&
      !this.managingLabels() &&
      !this.itemFilterActive(),
  );
  readonly cardLayout = computed(() =>
    this.data().settings.cardLayout === 'free' ? 'free' : 'pack',
  );
  /** Effective layout: the mobile view is always pack (persisted cardLayout unchanged). */
  readonly isFreeLayout = computed(() => !this.isBoardMobile() && this.cardLayout() === 'free');
  private readonly doneColumnId = computed(
    () => this.data().columns.find((c) => isDoneColumnName(c.name))?.id ?? null,
  );
  /** This browser's choice to show Done newest update first; the shared positions stay as they are. */
  readonly doneSortUpdated = signal(readDoneSortUpdated());
  readonly canToggleDoneSort = computed(
    () => !this.reordering() && !this.layoutSwitching() && this.draggingItemId() === null,
  );
  /** The column shown newest update first, so its cards' places on the screen are not their positions; or null. */
  readonly updatedSortColumnId = computed(() => {
    if (!this.doneSortUpdated() || this.isFreeLayout() || this.layoutSwitching()) return null;
    return this.doneColumnId();
  });
  readonly visibleColumns = computed(() =>
    visibleBoardColumns(this.data().columns, this.appliedFilter().statusIds),
  );
  readonly hasHiddenColumns = computed(
    () => this.visibleColumns().length < this.data().columns.length,
  );
  /** The dragged column was hidden (the filter arrived late): no dragend can come, so end the drag here. */
  private readonly endDragWhenColumnGone = effect(() => {
    const dragging = this.draggingColumnId();
    if (dragging !== null && !this.visibleColumns().some((c) => c.id === dragging)) {
      untracked(() => {
        this.draggingColumnId.set(null);
        this.dropSlot.set(null);
      });
    }
  });
  readonly boardLoadState = computed(() => {
    if (this.loading()) return 'loading' as const;
    if (this.error()) return 'failed' as const;
    return 'ready' as const;
  });
  readonly layoutToggleGate = computed(() =>
    cardLayoutToggleGate({
      boardLoad: this.boardLoadState(),
      settingsSave: this.settingsSaving() ? 'saving' : 'idle',
      itemReorder: this.reordering() ? 'saving' : 'idle',
      layoutSwitchSeq: this.layoutSwitching() ? 'in progress' : 'idle',
      itemDragging: this.draggingItemId() !== null ? 'dragging' : 'idle',
    }),
  );
  readonly canToggleCardLayout = computed(
    () => this.layoutToggleGate().allowed && !this.projectSession.switching(),
  );
  readonly columns = computed(() => this.data().columns);
  readonly dropListIds = computed(() => this.visibleColumns().map((c) => this.dropListId(c.id)));
  readonly columnForm = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [textLimit(60, true)] }),
  });
  readonly appliedFilter = computed(() =>
    appliedListFilter(
      this.listFilter.filter('board'),
      this.data().columns.map((c) => c.id),
      this.labelsSession.knownLabelIds(),
    ),
  );
  readonly grouped = computed(() => {
    const free = this.isFreeLayout();
    const updatedSortColumnId = this.updatedSortColumnId();
    const filter = this.appliedFilter();
    const groups = new Map<number, Item[]>();
    for (const column of this.data().columns) groups.set(column.id, []);
    const scoped = itemsForActiveProject(this.data().items, this.projectSession.activeId());
    for (const card of scoped) {
      if (!itemMatchesFilter(card, filter)) continue;
      groups.get(card.columnId)?.push(card);
    }
    for (const [columnId, list] of groups) {
      groups.set(
        columnId,
        columnId === updatedSortColumnId ? sortByUpdatedDesc(list) : sortColumnItems(list, free),
      );
    }
    return groups;
  });
  readonly filteredItemCount = computed(() => {
    let n = 0;
    for (const list of this.grouped().values()) n += list.length;
    return n;
  });
  dropListId(columnId: number) {
    return dropListIdForColumn(columnId);
  }
  connectedLists(columnId: number) {
    return this.dropListIds().filter((id) => id !== dropListIdForColumn(columnId));
  }

  freeListMinHeight(columnId: number): number {
    return freeListMinHeightPx(this.grouped().get(columnId) ?? [], this.cardHeights());
  }
  toggleDoneSort() {
    if (!this.canToggleDoneSort()) return;
    const on = !this.doneSortUpdated();
    this.doneSortUpdated.set(on);
    writeDoneSortUpdated(on);
  }
  /** テンプレートから使う。 */
  readonly isDoneColumn = isDoneColumnName;
  readonly done = computed(() => this.grouped().get(this.doneColumnId() ?? -1)?.length ?? 0);

  constructor() {
    followProjectLabels(
      () => this.projectSession.shownProjectId(),
      () => this.addDraft.dropLabels(),
    );
  }

  ngOnInit() {
    this.aiChat.setBoard();
    this.bindBoardMobileMedia();
    this.load({ useCache: true });
    this.listFilter.load();
    this.labelsSession.changes$
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((change) => this.applyCatalogLabelChange(change));
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadAfterProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => {
      this.scrollRestoreGeneration++;
      this.boardLoadGeneration++;
      this.projectSwitchSub?.unsubscribe();
      // Navigating away mid-switch must not leave the next view stuck in `switching`.
      this.projectSession.endSwitch();
      if (this.aiChat.pageKind() === 'board') this.aiChat.clear();
    });
    const stop = startLiveRefresh({
      enabled: () =>
        !this.loading() &&
        !this.reordering() &&
        !this.saving() &&
        !this.settingsSaving() &&
        !this.layoutSwitching() &&
        !this.projectSession.switching() &&
        this.modal() === null &&
        !this.managingLabels() &&
        this.draggingColumnId() === null &&
        this.draggingItemId() === null,
      fetch: () => this.pollBoard(),
      apply: (d) => {
        this.error.set('');
        this.labelsSession.syncWithObservedItems(d.items);
        // Always refresh cache: local mutations may match poll JSON while cache is stale.
        this.rememberBoardCache(d);
        if (sameJson(this.data(), d)) return;
        this.data.set(d);
        this.scheduleCardHeightMeasure();
      },
      ...zoneAwareTimers(this.zone),
    });
    this.destroyRef.onDestroy(stop);
  }

  private bindBoardMobileMedia() {
    if (typeof matchMedia !== 'function') return;
    const mq = matchMedia(boardMobileMediaQuery());
    const sync = () => {
      const wasMobile = this.isBoardMobile();
      this.isBoardMobile.set(mq.matches);
      if (wasMobile && this.isFreeLayout()) this.scheduleCardHeightMeasure();
    };
    sync();
    mq.addEventListener('change', sync);
    this.destroyRef.onDestroy(() => mq.removeEventListener('change', sync));
  }

  private scheduleBoardScrollRestore() {
    if (this.scrollRestoreAttempted) return;
    const saved = readBoardScroll();
    if (!saved) return;
    this.scrollRestoreAttempted = true;
    const generation = ++this.scrollRestoreGeneration;
    // Baseline at schedule time — not saved values (mount is 0, saved is not).
    scheduleScrollRestore({
      shouldApply: () => generation === this.scrollRestoreGeneration && !this.destroyRef.destroyed,
      injector: this.injector,
      captureBaseline: () => {
        const page = pageScrollElement();
        const boardEl = this.boardScroll()?.nativeElement;
        return [page?.scrollTop ?? 0, boardEl?.scrollLeft ?? 0];
      },
      readCurrent: () => {
        const pageNow = pageScrollElement();
        const boardNow = this.boardScroll()?.nativeElement;
        return [pageNow ? pageNow.scrollTop : null, boardNow ? boardNow.scrollLeft : null];
      },
      targets: [saved.scrollY, saved.scrollLeft],
      apply: ([scrollY, scrollLeft]) => {
        const pageNow = pageScrollElement();
        const boardNow = this.boardScroll()?.nativeElement;
        if (pageNow) pageNow.scrollTop = scrollY;
        if (boardNow) boardNow.scrollLeft = scrollLeft;
        clearBoardScroll();
      },
      onSkipped: () => clearBoardScroll(),
    });
  }

  /**
   * A poll's answer is only good for the board it was requested for. If anything changed the board in the meantime
   * (a move, its saved answer, a created card, a reload), the answer is older than that change and would undo it
   * until the next poll, so it is dropped.
   */
  private pollBoard() {
    const requestedFor = this.data();
    const projectId = this.deepLinkProjectId();
    const key = etagFetchKey(projectId);
    const etag = this.boardEtags.get(key);
    return this.boardGetConditional(projectId, etag).pipe(
      filter(
        (r): r is Extract<ConditionalGetResult<BoardData>, { status: 'ok' }> => r.status === 'ok',
      ),
      filter(
        (r) =>
          !this.projectSession.switching() &&
          !this.projectSession.followServer(r.body.settings?.activeProjectId),
      ),
      tap((r) => {
        if (r.etag) this.boardEtags.set(key, r.etag);
      }),
      map((r) => normalizeBoardData(r.body)),
      filter(() => this.data() === requestedFor),
    );
  }

  private boardGetConditional(
    projectId?: number,
    etag?: string | null,
  ): Observable<ConditionalGetResult<BoardData>> {
    return resolveBoardConditional(this.api, projectId, etag);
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

  /** `useCache`: on first entry, show the board of the earlier visit while the fresh one loads. */
  load(options: { useCache?: boolean } = {}) {
    const generation = ++this.boardLoadGeneration;
    this.loading.set(true);
    this.showCachedBoard(options.useCache === true);
    this.error.set('');
    this.reorderError.set('');
    this.reorderConflict.set(false);
    this.boardEtags.clear();
    const projectId = this.deepLinkProjectId();
    this.boardGetConditional(projectId)
      .pipe(
        finalize(() => {
          if (generation !== this.boardLoadGeneration) return;
          this.loading.set(false);
          this.showingCached.set(false);
        }),
      )
      .subscribe({
        next: (r) => {
          if (generation !== this.boardLoadGeneration) return;
          if (r.status !== 'ok') return;
          if (r.etag) this.boardEtags.set(etagFetchKey(projectId), r.etag);
          applyBoardDataWithActiveSync(
            this.projectSession,
            normalizeBoardData(r.body),
            (board) => {
              this.labelsSession.syncWithObservedItems(board.items);
              this.rememberBoardCache(board);
              // Unchanged since the cached view: skip rebuilding every card.
              if (!sameJson(this.data(), board)) this.data.set(board);
              // Schedule after data arrives so the first afterNextRender sees #boardScroll
              // (not the loading-only first paint).
              this.scheduleBoardScrollRestore();
              this.scheduleCardHeightMeasure();
            },
          );
        },
        error: (e) => {
          if (generation !== this.boardLoadGeneration) return;
          // The error panel replaces the cached board, so nothing stale may stay in data().
          if (this.showingCached()) this.data.set(normalizeBoardData({ columns: [], items: [] }));
          this.error.set(errorMessage(e));
        },
      });
  }

  /**
   * Puts the board of the earlier visit on screen at once (no loading panel). Only a snapshot that
   * has its settings can be laid out; anything else falls back to the loading panel.
   */
  private showCachedBoard(useCache: boolean) {
    this.showingCached.set(false);
    if (!useCache) return;
    // Only a board that is certainly the active project's: its settings name the same project.
    const activeId = this.projectSession.activeId();
    if (activeId == null || this.projectSession.switching()) return;
    const snap = this.projectBoardCache.getBoardSnapshot(activeId);
    if (!snap?.settings || snap.settings.activeProjectId !== activeId) return;
    this.data.set(
      normalizeBoardData({ columns: snap.columns, items: snap.items, settings: snap.settings }),
    );
    this.showingCached.set(true);
    this.scheduleBoardScrollRestore();
    this.scheduleCardHeightMeasure();
  }

  /**
   * Reload after ProjectSession.switchTo. `switching` stays true until this
   * request settles so a poll of the previous project cannot apply (L-040).
   */
  private reloadAfterProjectSwitch() {
    const generation = ++this.boardLoadGeneration;
    // The cached view of the old project must not stay on screen next to the new project's items.
    this.showingCached.set(false);
    const activeId = this.projectSession.activeId();
    const cached = activeId != null ? this.projectBoardCache.getBoardSnapshot(activeId) : undefined;
    // Columns and settings belong to the project: without a cached board, start from the defaults.
    this.data.update((d) => ({
      items: cached?.items ?? d.items, // the project filter hides the cards of the other project
      columns: cached?.columns ?? [],
      settings: {
        ...(cached?.settings ?? { cardLayout: 'pack' }),
        activeProjectId: d.settings.activeProjectId, // the cached one may be stale
      },
    }));
    this.projectSwitchSub?.unsubscribe();
    const projectId = this.deepLinkProjectId();
    const key = etagFetchKey(projectId);
    this.boardEtags.delete(key);
    this.projectSwitchSub = this.boardGetConditional(projectId)
      .pipe(
        finalize(() => {
          if (generation !== this.boardLoadGeneration) return;
          this.loading.set(false);
          this.projectSession.endSwitch();
        }),
      )
      .subscribe({
        next: (r) => {
          if (generation !== this.boardLoadGeneration) return;
          if (r.status !== 'ok') return;
          if (this.projectSession.followServer(r.body.settings?.activeProjectId)) return;
          if (r.etag) this.boardEtags.set(key, r.etag);
          this.error.set('');
          applyBoardDataWithActiveSync(
            this.projectSession,
            normalizeBoardData(r.body),
            (board) => {
              this.labelsSession.syncWithObservedItems(board.items);
              this.rememberBoardCache(board);
              this.data.set(board);
              this.scheduleCardHeightMeasure();
            },
          );
        },
        error: (e) => {
          if (generation !== this.boardLoadGeneration) return;
          this.error.set(errorMessage(e));
        },
      });
  }

  private rememberBoardCache(board: {
    items: Item[];
    columns: Column[];
    settings?: BoardSettings;
  }) {
    const activeId = this.projectSession.activeId();
    if (activeId != null && activeId > 0) {
      this.projectBoardCache.putBoard(activeId, board.items, board.columns, board.settings);
    }
  }

  /** The project of a deep link; undefined otherwise, and the server then answers for the active one. */
  private deepLinkProjectId(): number | undefined {
    if (!this.projectSession.ephemeralActiveView()) return undefined;
    const id = this.projectSession.activeId();
    return scopedProjectId(id ?? undefined);
  }

  /** A failed save may roll back only the board on which it started. */
  private currentBoardGuard() {
    const projectId = this.projectSession.activeId();
    const generation = this.boardLoadGeneration;
    return () => generation === this.boardLoadGeneration && this.projectSession.activeId() === projectId;
  }

  onCardLayoutToggle(checked: boolean): Promise<void> | void {
    if (!this.canToggleCardLayout()) return;
    const next: CardLayout = checked ? 'free' : 'pack';
    const current = this.cardLayout();
    if (next === current) return;
    if (next === 'free') return this.switchPackToFree();
    return this.switchFreeToPack();
  }

  openColumn() {
    if (this.loading() || this.reordering() || this.projectSwitching()) return;
    this.columnForm.reset();
    this.formError.set('');
    this.modal.set('column');
  }

  openItem(_columnId?: number) {
    if (this.loading() || this.reordering() || this.projectSession.switching()) return;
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

  addColumn() {
    if (this.columnForm.invalid || this.saving() || this.reordering() || this.projectSwitching()) {
      this.columnForm.markAllAsTouched();
      return;
    }
    this.saving.set(true);
    this.formError.set('');
    const name = this.columnForm.controls.name.value.trim();
    const projectId = this.projectSession.activeId();
    this.columnForm.disable({ emitEvent: false });
    this.api
      .createColumn(name, projectId ?? undefined)
      .pipe(
        finalize(() => {
          this.saving.set(false);
          this.columnForm.enable({ emitEvent: false });
        }),
      )
      .subscribe({
        next: (column) => {
          this.modal.set(null);
          if (this.projectSession.switching() || this.projectSession.activeId() !== projectId) return;
          this.showNewColumn(column.id);
          if (this.data().columns.some((c) => c.id === column.id)) return; // a reload was faster
          this.data.update((d) => ({ ...d, columns: [...d.columns, column] }));
          this.rememberBoardCache(this.data());
        },
        error: (e) => this.formError.set(errorMessage(e)),
      });
  }

  /** A new column would stay hidden while the board is filtered by status. */
  private showNewColumn(columnId: number) {
    if (this.appliedFilter().statusIds.length === 0) return;
    const known = new Set([...this.data().columns.map((c) => c.id), columnId]);
    this.listFilter.setStatusShown('board', [...known], columnId, true);
  }

  addItem() {
    this.addDraft.submit({
      blocked: () => this.reordering() || this.projectSession.switching(),
      columns: () => this.data().columns,
      created: (card) => {
        const normalized = normalizeItem(card);
        this.data.update((d) => ({ ...d, items: [...d.items, normalized] }));
        this.rememberBoardCache(this.data());
        return normalized;
      },
      closeDialog: () => this.modal.set(null),
      afterClose: () => this.scheduleCardHeightMeasure(),
    });
  }

  private applyCatalogLabelChange(change: LabelCatalogChange) {
    const res = applyLabelCatalogChangeToItems(this.data().items, change);
    if (res.changed) {
      this.data.update((d) => ({ ...d, items: res.items }));
      this.scheduleCardHeightMeasure();
    }
    this.boardEtags.clear();
  }

  /**
   * CDK's own edge scrolling is off (it would fight page scrolling), so this scrolls the board sideways and the
   * document vertically. It runs on every pointer move and, like a column drag's repeating dragover, keeps going on a
   * timer while the pointer rests at an edge.
   */
  onItemDragMoved(event: { pointerPosition: { x: number; y: number } }) {
    this.dragPointer = event.pointerPosition;
    this.dragMovedSinceTick = true;
    this.autoScrollAt(event.pointerPosition);
  }

  onItemDragStarted(event: CdkDragStart<Item>, card: Item) {
    this.draggingItemId.set(card.id);
    // Subscribed here, not as a (cdkDragMoved) output in the template: a template output marks the
    // view dirty on every pointer move, and the whole board would be checked again each time.
    this.stopDragMoved();
    this.dragMovedSub = event.source.moved.subscribe((moved) => this.onItemDragMoved(moved));
    this.stopAutoScrollTimer();
    this.dragMovedSinceTick = false;
    this.autoScrollTimer = setInterval(() => {
      // A move in this interval already scrolled; only a resting pointer needs the timer.
      if (!this.dragMovedSinceTick && this.dragPointer) this.autoScrollAt(this.dragPointer);
      this.dragMovedSinceTick = false;
    }, ITEM_AUTO_SCROLL_INTERVAL_MS);
  }

  /** The pointer was let go: CDK reports the end only after the preview has settled (up to ~300ms), too late to keep scrolling. */
  onItemDragReleased() {
    this.stopAutoScrollTimer();
  }

  /** CDK emits this and then the drop, one straight after the other, so no poll can run in between. */
  onItemDragEnded() {
    this.draggingItemId.set(null);
    this.stopDragMoved();
    this.stopAutoScrollTimer();
    this.dragPointer = null;
  }

  private stopDragMoved() {
    this.dragMovedSub?.unsubscribe();
    this.dragMovedSub = null;
  }

  private stopAutoScrollTimer() {
    if (this.autoScrollTimer !== null) clearInterval(this.autoScrollTimer);
    this.autoScrollTimer = null;
  }

  private autoScrollAt(pointer: { x: number; y: number }) {
    const scrollEl = this.boardScroll()?.nativeElement;
    if (scrollEl) {
      const scrollRect = scrollEl.getBoundingClientRect();
      const delta = computeAutoScrollDelta(pointer.x, scrollRect.left, scrollRect.right);
      if (delta !== 0) scrollEl.scrollLeft += delta;
    }
    // Columns grow with their cards; vertical browsing is the page, not each .card-list.
    autoScrollPageVertically(pageScrollElement(), pointer.y, window.innerHeight);
  }

  /** Real URL of a card, so the browser's own link features (new tab, copy link, status bar) keep working. */
  itemHref(card: Item): string {
    const projectId = scopedProjectId(card.projectId);
    return this.location.prepareExternalUrl(itemAppPath(card.number, projectId));
  }

  /**
   * A press must not focus the link while it moves the card by the arrow keys: an arrow pressed later to scroll would
   * reorder the board for everyone. A Ctrl-press must not arm a drag either: on macOS it opens the context menu, and
   * the mouseup that would disarm it may never come.
   */
  onItemBodyMouseDown(event: MouseEvent): void {
    if (this.canReorderItems()) {
      event.preventDefault();
      // A prevented press leaves the focus on the card or column focused before: drop it, as an ordinary press would.
      (document.activeElement as HTMLElement | null)?.blur();
    }
    if (event.ctrlKey) event.stopPropagation();
  }

  /** A long press is the drag: keep the browser's link menu (Android) from opening over it. A right click keeps it. */
  onItemContextMenu(event: MouseEvent): void {
    const { pointerType } = event as PointerEvent;
    if (this.canReorderItems() && (pointerType === 'touch' || pointerType === 'pen')) event.preventDefault();
  }

  onItemClick(event: MouseEvent, card: Item) {
    // Ctrl/Cmd/Shift/Alt-click and non-primary buttons are the browser's: let the href do its job.
    if (!isUnmodifiedPrimaryClick(event)) {
      return;
    }
    // A second click of a double-tap must not open the detail (L-408). Keyboard clicks are detail 0.
    if (event.detail > 1) {
      event.preventDefault();
      return;
    }
    event.preventDefault();
    const page = pageScrollElement();
    const boardEl = this.boardScroll()?.nativeElement;
    saveBoardScroll({
      scrollY: page?.scrollTop ?? 0,
      scrollLeft: boardEl?.scrollLeft ?? 0,
    });
    saveReturnTo('/');
    if (card.projectId > 0) {
      void this.router.navigate(['/items', card.number], {
        queryParams: { project: card.projectId },
      });
    } else {
      void this.router.navigate(['/items', card.number]);
    }
  }

  /**
   * Bound on the card's link only (not the article or the copy buttons), so arrow keys pressed on those never move
   * the card. Enter on the link is its native click; only the arrow keys are handled here.
   * Keyboard column reorder is pack only (L-472).
   */
  onItemKeydown(event: KeyboardEvent, columnId: number, index: number) {
    if (this.isFreeLayout()) return;
    const list = this.grouped().get(columnId) ?? [];
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    if (!this.canReorderItems()) return;
    if (columnId === this.updatedSortColumnId()) {
      event.preventDefault();
      this.reorderAnnouncement.set(UPDATED_SORT_FIXED_MESSAGE);
      return;
    }
    const toIndex = event.key === 'ArrowUp' ? index - 1 : index + 1;
    if (toIndex < 0 || toIndex >= list.length) return;
    event.preventDefault();
    const movedId = list[index].id;
    const next = applyItemDrop(this.data().items, columnId, columnId, index, toIndex);
    if (!next) return;
    this.persistItemOrder(
      next,
      [columnId],
      `${list[index].title}を${toIndex + 1}番目に移動しました`,
      { focusItemId: movedId },
    );
  }

  onItemDrop(event: CdkDragDrop<Item[]>, columnId: number) {
    this.stopAutoScrollTimer();
    if (!this.canReorderItems()) return;
    const previousColumnId = columnIdFromDropListId(event.previousContainer.id);
    if (previousColumnId === null) return;
    const visible = this.visibleColumns();
    if (!visible.some((c) => c.id === previousColumnId) || !visible.some((c) => c.id === columnId)) {
      return;
    }
    const dragged = event.item.data as Item | undefined;
    if (!dragged) return;
    // The free layout goes by the card alone: its placeholder is not displayed, so CDK's indexes are wrong there.
    if (this.isFreeLayout()) {
      this.onFreeItemDrop(event, previousColumnId, columnId, dragged);
      return;
    }

    // CDK's indexes refer to the list as it was when the drag began; if the card there is not the dragged one, the
    // list changed underneath the drag and the indexes would move some other card.
    const source = this.grouped().get(previousColumnId) ?? [];
    if (source[event.previousIndex]?.id !== dragged.id) return;

    const updatedSortColumnId = this.updatedSortColumnId();
    if (previousColumnId === columnId && columnId === updatedSortColumnId) {
      this.reorderAnnouncement.set(UPDATED_SORT_FIXED_MESSAGE);
      return;
    }
    const dropped = applyItemDropWithUpdatedSort(this.data().items, {
      itemId: dragged.id,
      previousColumnId,
      currentColumnId: columnId,
      currentIndex: event.currentIndex,
      updatedSortColumnId,
      now: Date.now(),
    });
    if (!dropped) return;
    const { items: next, index: toIndex } = dropped;
    // A free project is drawn packed on a phone, so its heights are not seen there: do not carry the old one over.
    const placesFree = this.cardLayout() === 'free' && previousColumnId !== columnId;
    const title = dragged.title;
    const columnName = this.data().columns.find((c) => c.id === columnId)?.name ?? '';
    this.persistItemOrder(
      placesFree ? placeBelowColumn(next, dragged.id) : next,
      affectedColumnIds(previousColumnId, columnId),
      `${title}を${columnName}の${toIndex + 1}番目へ移動しました`,
      { includeOffsetYs: placesFree },
    );
  }

  private onFreeItemDrop(
    event: CdkDragDrop<Item[]>,
    previousColumnId: number,
    columnId: number,
    dragged: Item,
  ) {
    const sameColumn = previousColumnId === columnId;
    // CDK's distance already includes what the page scrolled during the drag.
    const nextOffsetY = (dragged.offsetY ?? 0) + (sameColumn ? Math.round(event.distance.y) : 0);
    const next = applyFreeItemDrop(
      this.data().items,
      previousColumnId,
      columnId,
      dragged.id,
      nextOffsetY,
    );
    if (!next) return;
    const columnName = this.data().columns.find((c) => c.id === columnId)?.name ?? '';
    this.persistItemOrder(
      next,
      affectedColumnIds(previousColumnId, columnId),
      sameColumn
        ? `${dragged.title}の位置を更新しました`
        : `${dragged.title}を${columnName}へ移動しました`,
      { includeOffsetYs: true },
    );
  }

  private persistItemOrder(
    nextCards: Item[],
    columnIds: number[],
    announcement: string,
    options?: { focusItemId?: number; includeOffsetYs?: boolean },
  ) {
    if (this.reordering()) return;
    const isCurrent = this.currentBoardGuard();
    const previous = this.data().items;
    const focusItemId = options?.focusItemId;
    const includeOffsetYs = options?.includeOffsetYs === true || this.isFreeLayout();
    const restoreFocus = () => {
      if (focusItemId !== undefined) this.focusItemAfterRender(focusItemId);
    };
    this.reordering.set(true);
    this.reorderError.set('');
    this.reorderConflict.set(false);
    this.data.update((d) => ({ ...d, items: nextCards }));
    this.rememberBoardCache(this.data());
    this.scheduleCardHeightMeasure();
    restoreFocus();
    this.api
      .reorderItems(buildItemOrderPayload(nextCards, columnIds, { includeOffsetYs }))
      .pipe(finalize(() => this.reordering.set(false)))
      .subscribe({
        next: (res) => {
          if (!isCurrent()) return;
          this.data.update((d) => ({
            ...d,
            items: (res.items ?? []).map((item) => normalizeItem(item)),
          }));
          this.rememberBoardCache(this.data());
          this.reorderAnnouncement.set(announcement);
          this.scheduleCardHeightMeasure();
          restoreFocus();
        },
        error: (e) => {
          if (!isCurrent()) return;
          this.data.update((d) => ({ ...d, items: previous }));
          this.rememberBoardCache(this.data());
          this.reorderError.set(errorMessage(e));
          this.reorderConflict.set((e as { status?: number } | null)?.status === 409);
          this.reorderAnnouncement.set('アイテムの移動を保存できませんでした');
          this.scheduleCardHeightMeasure();
          restoreFocus();
        },
      });
  }

  private layoutSwitchDeps() {
    const projectId = this.projectSession.activeId() ?? undefined;
    return {
      isCurrent: this.currentBoardGuard(),
      isBusy: () => this.layoutSwitching() || this.settingsSaving(),
      setLayoutSwitching: (busy: boolean) => this.layoutSwitching.set(busy),
      setSettingsSaving: (busy: boolean) => this.settingsSaving.set(busy),
      getData: () => this.data(),
      setData: (data: NormalizedBoardData) => {
        this.data.set(data);
        this.rememberBoardCache(this.data());
      },
      updateData: (fn: (data: NormalizedBoardData) => NormalizedBoardData) => {
        this.data.update(fn);
        this.rememberBoardCache(this.data());
      },
      setReorderError: (message: string) => this.reorderError.set(message),
      setReorderConflict: (conflict: boolean) => this.reorderConflict.set(conflict),
      setReorderAnnouncement: (message: string) => this.reorderAnnouncement.set(message),
      measurePackOffsetsAsItems: () => this.measurePackOffsetsAsItems(),
      scheduleCardHeightMeasure: () => this.scheduleCardHeightMeasure(),
      reorderItems: (columns: ItemOrderColumn[]) => this.api.reorderItems(columns),
      patchBoardSettings: (body: { cardLayout?: CardLayout }) =>
        this.api.patchBoardSettings(body, projectId),
    };
  }

  private switchPackToFree() {
    return switchPackToFree(this.layoutSwitchDeps());
  }

  private switchFreeToPack() {
    return switchFreeToPack(this.layoutSwitchDeps());
  }

  private measurePackOffsetsAsItems(): Item[] {
    // The offsets are saved for everyone: draw Done by position first, not in this browser's own order.
    this.changeDetector?.detectChanges();
    const d = this.data();
    return measurePackOffsetsAsItems(this.columnsContainer()?.nativeElement, d.columns, d.items);
  }

  private scheduleCardHeightMeasure() {
    scheduleCardHeightMeasure({
      destroyRef: this.destroyRef,
      injector: this.injector,
      getRoot: () => this.columnsContainer()?.nativeElement,
      isEnabled: () => this.isFreeLayout(),
      setHeights: (heights) => this.cardHeights.set(heights),
    });
  }

  private focusItemAfterRender(itemId: number) {
    this.focusAfterRender(`[data-card-id="${itemId}"] .task-card-body`);
  }

  applyReorder(fromIndex: number, toIndex: number, focusColumnId?: number) {
    const previousColumns = this.data().columns;
    const projectId = this.projectSession.activeId();
    const isCurrent = this.currentBoardGuard();
    if (
      this.projectSwitching() ||
      this.reordering() ||
      fromIndex < 0 ||
      fromIndex >= previousColumns.length ||
      toIndex < 0 ||
      toIndex >= previousColumns.length ||
      fromIndex === toIndex
    ) {
      return;
    }
    const nextColumns = moveColumn(previousColumns, fromIndex, toIndex);
    const movedColumn = nextColumns[toIndex];
    const restoreFocus = () => {
      if (focusColumnId !== undefined) this.focusHandleAfterRender(focusColumnId);
    };
    this.reordering.set(true);
    this.reorderError.set('');
    this.reorderConflict.set(false);
    this.data.update((d) => ({ ...d, columns: nextColumns }));
    this.rememberBoardCache(this.data());
    restoreFocus();

    this.api
      .reorderColumns(nextColumns.map((c) => c.id), projectId ?? undefined)
      .pipe(finalize(() => this.reordering.set(false)))
      .subscribe({
        next: (res) => {
          if (!isCurrent()) return;
          this.data.update((d) => ({ ...d, columns: res.columns }));
          this.rememberBoardCache(this.data());
          this.reorderAnnouncement.set(`${movedColumn.name}列を${toIndex + 1}番目に移動しました`);
          restoreFocus();
        },
        error: (e) => {
          if (!isCurrent()) return;
          this.data.update((d) => ({ ...d, columns: previousColumns }));
          this.rememberBoardCache(this.data());
          this.reorderError.set(errorMessage(e));
          this.reorderConflict.set((e as { status?: number } | null)?.status === 409);
          this.reorderAnnouncement.set('列の移動を保存できませんでした');
          restoreFocus();
        },
      });
  }

  private focusHandleAfterRender(columnId: number) {
    this.focusAfterRender(`[data-column-id="${columnId}"] .column-drag-handle`);
  }

  private focusAfterRender(selector: string) {
    if (this.destroyRef.destroyed || this.modal() !== null) return;
    afterNextRender(
      () => {
        if (this.destroyRef.destroyed || this.modal() !== null) return;
        const el = this.columnsContainer()?.nativeElement?.querySelector<HTMLElement>(selector);
        if (!el) return;
        el.focus();
        el.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
      },
      { injector: this.injector },
    );
  }
}
