import { formatItemNumber } from './item-number';
import { ItemHistory } from './item-history';
import { ItemComments } from './item-comments';
import { AiChatContext } from './ai-chat-context';
import { detailChatAction } from './ai-chat-target';
import { Modal } from './modal';
import {
  Component,
  computed,
  DestroyRef,
  effect,
  HostListener,
  inject,
  NgZone,
  OnInit,
  signal,
  untracked,
  viewChild,
  ChangeDetectionStrategy,
} from '@angular/core';
import { DatePipe, Location } from '@angular/common';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { ReactiveFormsModule } from '@angular/forms';
import { CdkDrag, CdkDragDrop, CdkDragHandle, CdkDropList } from '@angular/cdk/drag-drop';
import {
  Observable,
  catchError,
  combineLatest,
  defer,
  EMPTY,
  filter,
  finalize,
  forkJoin,
  map,
  startWith,
  Subject,
  switchMap,
  takeUntil,
  tap,
} from 'rxjs';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Api } from './api';
import { errorMessage } from './api-error';
import {
  fetchBoardMeta,
  ItemByNumberEtagStore,
  resolveBoardMetaConditional,
} from './conditional-get';
import { Column, Item, RelatedItem } from './models';
import { ASSIGNEE_PRESETS, assigneeKind } from './assignee';
import { UsersSession } from './users-session';
import { AuthSession } from './auth-session';
import { canEditItem, canManageItem, viewAccessLabel } from './item-acl';
import { ItemAclPanel } from './item-acl-panel';
import { formatDueAtLocal } from './due-at';
import { DueAtPicker } from './due-at-picker';
import { ItemAssignee } from './item-assignee';
import { ItemAutosave } from './item-autosave';
import { ItemFavorite } from './item-favorite';
import { ItemCloseTransition } from './item-close-transition';
import { ItemColumns } from './item-columns';
import { ItemDueAt } from './item-due-at';
import { ItemPrLinks } from './item-pr-links';
import { ItemRelatedItems } from './item-related-items';
import { displayLabel } from './related-item';
import { prDisplayLabel } from './pr-display';
import { ItemCommandsSession } from './item-commands-session';
import { CommandTemplatesSession } from './command-templates-session';
import { AppOrigin } from './app-origin';
import { CopyCommandFeedback } from './copy-command-feedback';
import { CopyFeedbackBanner } from './copy-feedback-banner';
import { CopyLinkFeedback } from './copy-link-feedback';
import { LatestCopyFeedback } from './latest-copy-feedback';
import { sameJson, startLiveRefresh, zoneAwareTimers } from './live-refresh';
import { isUnmodifiedPrimaryClick } from './primary-click';
import { clearBoardScroll, clearReturnTo, ListReturnTo, readReturnTo } from './list-scroll-session';
import { DescriptionEditor } from './description-editor';
import { DescriptionBlocksEditor } from './description-blocks-editor';
import { ProjectSession } from './project-session';
import { favoriteMenuLabel, ItemMenuActions } from './item-menu-actions';
import { normalizeLabels } from './label';
import { LabelBadges } from './label-badges';
import { LabelPicker } from './label-picker';
import { LabelManagerDialog } from './label-manager-dialog';
import { LabelsSession, followProjectLabels } from './labels-session';
import { ItemLabels } from './item-labels';
import { scopedProjectId } from './api-query';
import { parseProjectQueryParam, PROJECT_QUERY_NOT_FOUND } from './project-query';
import { isInsideCommandMenu } from './command-menu';
import { CommandMenuList } from './command-menu-list';

@Component({
  selector: 'app-item-detail',
  imports: [
    CommandMenuList,
    ReactiveFormsModule,
    RouterLink,
    DatePipe,
    Modal,
    ItemComments,
    ItemHistory,
    CdkDropList,
    CdkDrag,
    CdkDragHandle,
    CopyFeedbackBanner,
    DueAtPicker,
    DescriptionBlocksEditor,
    LabelBadges,
    LabelPicker,
    LabelManagerDialog,
  ],
  providers: [
    ItemAutosave,
    ItemColumns,
    ItemPrLinks,
    ItemRelatedItems,
    ItemAssignee,
    ItemFavorite,
    ItemAclPanel,
    ItemDueAt,
    ItemCloseTransition,
    ItemLabels,
    DescriptionEditor,
    CommandTemplatesSession,
    ItemCommandsSession,
  ],
  templateUrl: './item-detail.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './item-detail.css',
})
export class ItemDetail implements OnInit {
  readonly formatItemNumber = formatItemNumber;
  private readonly api = inject(Api);
  readonly projectSession = inject(ProjectSession);
  private readonly aiChat = inject(AiChatContext);
  private readonly appOrigin = inject(AppOrigin);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly location = inject(Location);
  private readonly destroyRef = inject(DestroyRef);
  private readonly zone = inject(NgZone);
  private readonly reload$ = new Subject<void>();
  private readonly changed$ = new Subject<void>();
  readonly autosave = inject(ItemAutosave);
  readonly prLinks = inject(ItemPrLinks);
  readonly relatedItems = inject(ItemRelatedItems);
  readonly assignee = inject(ItemAssignee);
  readonly usersSession = inject(UsersSession);
  private readonly auth = inject(AuthSession);
  readonly favorite = inject(ItemFavorite);
  readonly acl = inject(ItemAclPanel);
  private readonly itemMenuActions = inject(ItemMenuActions);
  readonly dueAt = inject(ItemDueAt);
  readonly closeTransition = inject(ItemCloseTransition);
  readonly itemLabels = inject(ItemLabels);
  readonly labelsSession = inject(LabelsSession);
  readonly managingLabels = signal(false);
  readonly selectedLabelIds = computed(() => (this.item()?.labels ?? []).map((l) => l.id));
  readonly descriptionEditor = inject(DescriptionEditor);
  private readonly blocksEditor = viewChild(DescriptionBlocksEditor);
  readonly commentsPanel = viewChild(ItemComments);
  private readonly dueAtPicker = viewChild(DueAtPicker);
  readonly relatedDisplayLabel = displayLabel;
  readonly commands = inject(CommandTemplatesSession);
  readonly itemCommands = inject(ItemCommandsSession);
  readonly presets = ASSIGNEE_PRESETS;
  /** Users (incl. disabled) + presets (deduped, users first). */
  readonly assigneeChips = computed(() => {
    const chips = [...this.usersSession.assigneeChipUsers()];
    const names = new Set(chips.map((c) => c.name));
    for (const p of ASSIGNEE_PRESETS) {
      if (!names.has(p)) chips.push({ name: p, disabled: false });
    }
    return chips;
  });
  readonly usersLoadError = this.usersSession.loadError;
  readonly assigneeKind = assigneeKind;
  readonly viewAccessLabel = viewAccessLabel;
  readonly item = this.autosave.item;
  readonly form = this.autosave.form;
  private readonly itemPollEtag = new ItemByNumberEtagStore();
  readonly isArchived = computed(() => this.item()?.archivedAt != null);
  readonly canEdit = computed(() => {
    const card = this.item();
    return !!card && !card.archivedAt && canEditItem(card, this.auth.user());
  });
  readonly canManage = computed(() => {
    const card = this.item();
    return !!card && !card.archivedAt && canManageItem(card, this.auth.user());
  });
  readonly canRestoreArchive = computed(() => {
    const card = this.item();
    return !!card?.archivedAt && canEditItem(card, this.auth.user());
  });
  readonly authReady = computed(() => this.auth.status() !== 'unknown');
  readonly isAuthenticated = computed(
    () => this.auth.status() === 'authenticated' && !!this.auth.user(),
  );
  /** L-463: /me 未確定 or 編集不可ならサイド操作も止める。 */
  readonly editLocked = computed(() => !this.authReady() || !this.canEdit());
  /** Admin-only: catalog CRUD, defaults, and apply-all. */
  readonly canAdministerCommandTemplates = computed(() => this.authReady() && this.auth.isAdmin());
  /** 共通の一覧を読む人。null は、まだ分からないか、ログアウトした */
  private readonly catalogReader = computed(() => {
    const user = this.auth.user();
    return user && `${user.id}:${user.role}`;
  });
  /** コマンドのボタンと欄を出すか。共通の一覧で決める。見られない人には空の一覧が返る。読み込みの失敗は、空と区別して伝える */
  readonly showCommands = computed(
    () =>
      this.canAdministerCommandTemplates() ||
      this.commands.templates().length > 0 ||
      this.commands.listError() !== '',
  );
  private readonly itemColumns = inject(ItemColumns);
  readonly columns = this.itemColumns.columns;
  readonly loading = signal(true);
  readonly deleting = signal(false);
  readonly archiveRestoreBusy = signal(false);
  readonly archiveRestoreError = signal('');
  readonly projectSaving = signal(false);
  readonly projectMoveError = signal('');
  readonly error = signal('');
  private projectMoveGeneration = 0;
  readonly confirmDelete = signal(false);
  private readonly routeNumber = signal(0);
  /** The project the URL names, if it names one. */
  private routeProjectId: number | null = null;
  /** The project the item was in when the URL loaded it. */
  private loadedProjectId = 0;
  /** The URL is catching up with a moved item: the route change must not reload it. */
  private replacingUrl = false;
  private readonly copyStatus = new LatestCopyFeedback(this.destroyRef);
  private readonly linkCopy = new CopyLinkFeedback(this.destroyRef, this.copyStatus);
  private readonly commandCopy = new CopyCommandFeedback(this.destroyRef, this.copyStatus);
  readonly copyLinkFeedback = this.linkCopy.message;
  readonly copyCommandFeedback = this.commandCopy.message;
  readonly copyFeedback = this.copyStatus.message;
  readonly copyFeedbackKind = this.copyStatus.kind;
  readonly commandUrlHelp = '{{url}} はこのアイテムのリンクに置き換わります。';
  readonly commandMenuOpen = signal(false);
  readonly managingCommands = signal(false);
  /** True while a PR/related list item is being dragged (pause live refresh). */
  readonly listDragging = signal(false);
  private deleted = false;
  /** URL の project が引けず、何も読まない状態 */
  private projectUnresolved = false;

  prLabel(url: string, index: number) {
    return prDisplayLabel(url, this.item()?.prTitles, index);
  }
  onDescriptionText(text: string): void {
    this.form.controls.description.setValue(text, { emitEvent: true });
    this.form.controls.description.markAsDirty();
  }
  onDescriptionComposition(composing: boolean): void {
    this.autosave.composition('description', composing);
  }
  onDescriptionLinkRequest(sel: {
    blockIndex: number;
    start: number;
    end: number;
    selectedText: string;
  }): void {
    this.descriptionEditor.begin(sel);
  }
  onAttachmentDeleted(): void {
    // Drop in-flight description PATCH so it cannot resurrect stripped markup (L-001).
    this.autosave.dropInFlight();
    this.reload$.next();
  }
  confirmDescriptionLink(): void {
    const editor = this.blocksEditor();
    const blocks = editor?.blocks() ?? [this.form.controls.description.value ?? ''];
    const result = this.descriptionEditor.apply(blocks);
    if (!result) return;
    this.form.controls.description.setValue(result.text, { emitEvent: true });
    this.form.controls.description.markAsDirty();
    editor?.syncFromSerialized(result.text);
    this.autosave.flush();
    editor?.focusBlock(result.blockIndex, result.caret);
  }

  cancelDescriptionLink(): void {
    this.descriptionEditor.cancel();
    this.blocksEditor()?.resumeEditing();
  }

  constructor() {
    this.prLinks.bind({
      item: () => this.item(),
      applyPrSave: (updated) => this.autosave.applyPrSave(updated),
      markPrSideDirty: () => this.autosave.markPrSideDirty(),
      onError: (message) => this.error.set(message),
      cancel$: this.changed$,
    });
    this.relatedItems.bind({
      item: () => this.item(),
      applyRelatedSave: (updated) => this.autosave.applyRelatedSave(updated),
      markRelatedSideDirty: () => this.autosave.markRelatedSideDirty(),
      onError: (message) => this.error.set(message),
      cancel$: this.changed$,
    });
    this.assignee.bind({
      item: () => this.item(),
      applyAssigneeSave: (updated) => this.autosave.applyAssigneeSave(updated),
      onError: (message) => this.error.set(message),
      cancel$: this.changed$,
    });
    this.favorite.bind({
      item: () => this.item(),
      applyFavoriteSave: (updated) => this.autosave.applyFavoriteSave(updated),
      onError: (message) => this.error.set(message),
      cancel$: this.changed$,
    });
    this.dueAt.bind({
      item: () => this.item(),
      applyDueSave: (updated) => this.autosave.applyDueSave(updated),
      markDueSideDirty: () => this.autosave.markDueSideDirty(),
      onError: (message) => this.error.set(message),
      cancel$: this.changed$,
    });
    this.itemLabels.bind({
      item: () => this.item(),
      applyLabelsSave: (updated) => this.autosave.applyLabelsSave(updated),
      cancel$: this.changed$,
    });
    // The item's own project, which may not be the active one.
    followProjectLabels(() =>
      this.isAuthenticated() ? scopedProjectId(this.item()?.projectId) : undefined,
    );
    effect(() => this.followItemUrl());
    // 別のタブで利用者が替わっても、この画面は残ることがある。見てよい一覧は人によって違うので、読み直す
    effect(() => {
      if (this.catalogReader()) untracked(() => this.commands.load());
    });
    this.closeTransition.bind({
      item: () => this.item(),
      columns: () => this.columns(),
      columnId: this.form.controls.columnId,
      suspendFlush: (active) => this.autosave.suspendFlush(active),
      dropInFlight: () => this.autosave.dropInFlight(),
      flush: () => this.autosave.flush(),
      applyCloseSave: (updated) => this.autosave.applyCloseSave(updated),
      onError: (message) => this.error.set(message),
      findMovedItem: () => this.autosave.findMovedItem(),
      cancel$: this.changed$,
    });
    this.acl.bind({
      item: () => this.item(),
      canManage: () => this.canManage(),
      applySaved: (saved) => this.autosave.reset(saved),
    });
    effect(() => {
      const card = this.item();
      const locked = this.editLocked();
      const moving = this.projectSaving();
      if (!card) return;
      if (locked) {
        this.form.disable({ emitEvent: false });
        this.assignee.draft.disable({ emitEvent: false });
        this.prLinks.draft.disable({ emitEvent: false });
        this.relatedItems.draft.disable({ emitEvent: false });
        this.relatedItems.labelDraft.disable({ emitEvent: false });
      } else {
        this.form.enable({ emitEvent: false });
        // A status change could close the item while it moves.
        if (moving || !this.itemColumns.ready())
          this.form.controls.columnId.disable({ emitEvent: false });
        this.assignee.draft.enable({ emitEvent: false });
        this.prLinks.draft.enable({ emitEvent: false });
        this.relatedItems.draft.enable({ emitEvent: false });
        this.relatedItems.labelDraft.enable({ emitEvent: false });
      }
    });
    effect(() => {
      const card = this.item();
      const routeNum = this.routeNumber();
      const action = detailChatAction(
        card
          ? { hasItem: true }
          : {
              hasItem: false,
              pageKind: this.aiChat.pageKind(),
              routeNumber: routeNum,
              focusNumber: this.aiChat.focusItem()?.number ?? null,
              loading: this.loading(),
            },
      );
      if (card && action === 'set') {
        // 閲覧だけでもチャットは使える。反映のボタンは canEdit のときだけ出る
        this.aiChat.setDetail(
          {
            projectId: card.projectId,
            item: {
              number: card.number,
              itemId: card.id,
              title: card.title,
              canEdit: this.canEdit(),
            },
          },
          {
            onDescriptionApplied: (updated) => this.autosave.applyDescriptionSave(updated),
            onCommentApplied: () => this.commentsPanel()?.reload(),
          },
        );
      } else if (action === 'release') {
        this.aiChat.releaseDetailItem();
      } else if (action === 'clear') {
        this.aiChat.clear();
      }
    });
    this.destroyRef.onDestroy(() => {
      if (this.aiChat.pageKind() === 'detail') this.aiChat.clear();
    });
  }

  async copyItemLink(): Promise<void> {
    const card = this.item();
    if (!card) return;
    const origin = await this.appOrigin.resolve();
    const projectId = scopedProjectId(card.projectId);
    return this.linkCopy.copyItemNumber(card.number, origin, projectId);
  }

  private scrollToHistorySection() {
    requestAnimationFrame(() => {
      document
        .querySelector('app-item-history')
        ?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  }

  private navigateToSolution(): boolean {
    const card = this.item();
    if (!card) return false;
    const queryParams = card.projectId > 0 ? { project: card.projectId } : {};
    void this.router.navigate(['/items', card.number, 'solution'], { queryParams });
    return true;
  }

  ngOnInit() {
    this.labelsSession.changes$.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((change) => {
      if (change.kind === 'updated') this.autosave.applyCatalogLabelUpdate(change.label);
      else this.autosave.applyCatalogLabelDelete(change.id);
    });
    this.itemMenuActions.register({
      scrollToHistory: () => this.scrollToHistorySection(),
      goToSolution: () => this.navigateToSolution(),
      toggleFavorite: () => this.favorite.toggle(),
      favoriteLabel: () => favoriteMenuLabel(this.item()?.favorite),
      favoriteDisabled: () => this.favorite.saving() || this.editLocked(),
    });
    this.destroyRef.onDestroy(() => this.itemMenuActions.unregister());
    this.usersSession.load();
    this.route.paramMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((params) => {
      this.routeNumber.set(Number(params.get('number')));
    });
    this.route.queryParamMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe((query) => {
      const requested = parseProjectQueryParam(query.getAll('project'));
      this.routeProjectId = requested.kind === 'ok' ? requested.id : null;
    });
    combineLatest([
      this.route.paramMap,
      this.route.queryParamMap,
      this.reload$.pipe(startWith(undefined)),
    ])
      .pipe(
        filter(() => !this.replacingUrl),
        switchMap(([params, query]) => {
          this.changed$.next();
          this.itemPollEtag.clear();
          this.itemColumns.reset();
          this.autosave.reset(null);
          this.prLinks.reset();
          this.relatedItems.reset();
          this.assignee.reset();
          this.favorite.reset();
          this.dueAt.reset();
          this.closeTransition.reset();
          this.itemLabels.reset();
          this.managingLabels.set(false);
          this.descriptionEditor.reset();
          this.listDragging.set(false);
          this.deleted = false;
          this.confirmDelete.set(false);
          this.projectMoveGeneration++;
          this.projectSaving.set(false);
          this.projectMoveError.set('');
          this.loading.set(true);
          this.error.set('');
          const requested = parseProjectQueryParam(query.getAll('project'));
          this.projectUnresolved = requested.kind === 'invalid';
          if (this.projectUnresolved) {
            // アクティブなプロジェクトの同じ番号は別のアイテムなので、読まない
            this.loading.set(false);
            this.error.set(PROJECT_QUERY_NOT_FOUND);
            return EMPTY;
          }
          const num = Number(params.get('number'));
          const queryProjectId = requested.kind === 'ok' ? requested.id : 0;
          return this.loadCardForRoute(num, queryProjectId).pipe(
            map((data) => ({ ...data, query })),
          );
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe(({ meta, card, query }) => {
        const normalized = this.normalizeDetailItem(card);
        const projectId = normalized.projectId;
        this.itemColumns.set(projectId, meta.columns);
        this.loadedProjectId = projectId;
        this.autosave.reset(normalized);
        this.labelsSession.syncWithObservedItems([normalized]);
        this.acl.syncFrom(normalized);
        this.itemCommands.load(card.number, scopedProjectId(projectId));
        if (query.get('scrollHistory') === '1') {
          // finalize() clears loading after this next; wait a macrotask so history is rendered.
          setTimeout(() => this.scrollToHistorySection(), 0);
        }
      });
    const stop = startLiveRefresh({
      enabled: () =>
        !this.projectUnresolved &&
        !this.loading() &&
        this.routeNumber() > 0 &&
        !this.autosave.hasChanges() &&
        !this.itemCommands.isDirty() &&
        !this.listDragging() &&
        !this.busy(),
      fetch: () => {
        const number = this.routeNumber();
        const card = this.item();
        const moveGeneration = this.projectMoveGeneration;
        const projectId =
          card && card.projectId > 0
            ? card.projectId
            : (this.projectSession.activeId() ?? undefined);
        const scopedId = scopedProjectId(projectId);
        const etag = this.itemPollEtag.get(number, scopedId);
        return forkJoin({
          meta: this.itemColumns.poll(scopedId),
          card: this.api.itemByNumberConditional(number, scopedId, etag),
        }).pipe(
          tap(({ card: cardRes }) => this.itemPollEtag.remember(number, scopedId, cardRes.etag)),
          map(({ meta, card: cardRes }) => ({
            meta,
            card: cardRes.status === 'ok' ? cardRes.body : null,
            moveGeneration,
            askedProjectId: card?.projectId,
          })),
        );
      },
      apply: ({ meta, card, moveGeneration, askedProjectId }) => {
        if (
          moveGeneration !== this.projectMoveGeneration ||
          askedProjectId !== this.item()?.projectId
        ) {
          // Read before a move, by this user or by someone else. Its ETag is remembered already
          // and would answer 304 from now on.
          this.itemPollEtag.clear();
          return;
        }
        if (this.autosave.hasChanges() || this.listDragging() || this.busy()) return;
        this.error.set('');
        if (meta.status === 'ok')
          this.itemColumns.set(askedProjectId, meta.body.columns, meta.etag);
        if (!card) return;
        const shown = this.item();
        if (shown ? card.id !== shown.id : card.number !== this.routeNumber()) return;
        const next = this.normalizeDetailItem(card);
        this.labelsSession.syncWithObservedItems([next]);
        if (this.item() && sameJson(this.item(), next)) return;
        this.autosave.reset(next);
        this.acl.syncFrom(next);
      },
      ...zoneAwareTimers(this.zone),
    });
    this.destroyRef.onDestroy(stop);
  }

  /**
   * An item gets a new number in the project it moves to, and its old one may name another item
   * there. Keeps the URL on the item shown, without reloading it: drafts stay.
   */
  private followItemUrl() {
    const card = this.item();
    if (!card || !scopedProjectId(card.projectId)) return;
    untracked(() => {
      if (this.replacingUrl) return;
      const movedAway = (this.routeProjectId ?? this.loadedProjectId) !== card.projectId;
      if (card.number === this.routeNumber() && !movedAway) return;
      this.replacingUrl = true;
      void this.router
        .navigate(['/items', card.number], {
          queryParams: { project: card.projectId },
          replaceUrl: true,
        })
        .finally(() => (this.replacingUrl = false));
      // Commands are saved under the number: a choice not saved yet is dropped, or it would go to
      // another item. A move of our own waits for it; only a move by someone else gets here.
      this.itemCommands.load(card.number, scopedProjectId(card.projectId));
    });
  }

  private normalizeDetailItem(card: Item): Item {
    return {
      ...card,
      projectId: card.projectId ?? 0,
      prUrls: card.prUrls ?? [],
      relatedItems: card.relatedItems ?? [],
      labels: normalizeLabels(card.labels),
      assignee: card.assignee ?? '',
      closeReason: card.closeReason ?? '',
      solution: card.solution ?? '',
      favorite: card.favorite === true,
      dueAt: card.dueAt ?? null,
    };
  }
  load() {
    this.reload$.next();
  }

  restoreFromArchive() {
    const card = this.item();
    if (!card?.archivedAt || this.archiveRestoreBusy() || !this.canRestoreArchive()) return;
    this.archiveRestoreBusy.set(true);
    this.archiveRestoreError.set('');
    this.api
      .restoreArchivedItem(card.id, card.projectId)
      .pipe(finalize(() => this.archiveRestoreBusy.set(false)))
      .subscribe({
        next: () => {
          if (this.item()?.id === card.id) this.load();
        },
        error: (error) => this.archiveRestoreError.set(errorMessage(error)),
      });
  }

  private loadCardForRoute(number: number, projectId: number) {
    const scopedId = scopedProjectId(projectId);
    const load$ = () =>
      forkJoin({
        meta: fetchBoardMeta(this.api, scopedId),
        // Unconditional GET; the next poll fills the ETag store on its first 200.
        card: this.api.itemByNumber(number, scopedId),
      });
    const settleLoad = (source: ReturnType<typeof load$>) =>
      source.pipe(
        catchError((error) => {
          this.error.set(errorMessage(error));
          return EMPTY;
        }),
        finalize(() => this.loading.set(false)),
      );
    return this.projectSession.whenLoaded().pipe(
      switchMap(() =>
        this.withProjectShown(
          projectId,
          defer(() => settleLoad(load$())),
        ),
      ),
    );
  }

  /** Switch to the item's project first when another one is shown. */
  private withProjectShown<T>(projectId: number, load: Observable<T>): Observable<T> {
    if (
      projectId > 0 &&
      projectId !== this.projectSession.activeId() &&
      !this.projectSession.hasNoProjects() // the switch could only fail
    ) {
      // Temporary listener so switchTo keeps switching until endSwitch (L-037).
      // Do not leave a permanent onSwitched — that would block header switches.
      const releaseListener = this.projectSession.onSwitched(() => undefined);
      return this.projectSession.switchTo(projectId).pipe(
        switchMap(() => load),
        catchError((error) => {
          this.error.set(errorMessage(error));
          this.loading.set(false);
          return EMPTY;
        }),
        finalize(() => {
          this.projectSession.endSwitch();
          releaseListener();
          // switchTo may complete EMPTY (already switching); ensure spinner clears.
          this.loading.set(false);
        }),
      );
    }
    return load;
  }

  /**
   * A move waits for saves whose answer can put back the project or the labels (access replaces the
   * whole item, labels may adopt a move), and for commands, which are saved under the old number.
   */
  readonly moveLocked = computed(
    () =>
      this.projectSaving() ||
      this.itemLabels.saving() ||
      this.acl.saving() ||
      this.itemCommands.saving() ||
      this.itemCommands.isDirty(),
  );

  /**
   * A status chosen just before a move is saved first: the new project may not have that column,
   * and the save would be refused from then on. Not a computed: a form value is not a signal.
   */
  statusUnsaved() {
    const card = this.item();
    return (
      !!card &&
      (this.autosave.savingColumn() || this.form.controls.columnId.value !== card.columnId)
    );
  }

  onProjectChange(event: Event) {
    const select = event.target as HTMLSelectElement;
    const nextId = Number(select.value);
    const card = this.item();
    if (!card || !Number.isFinite(nextId) || nextId <= 0) return;
    if (nextId === card.projectId || this.moveLocked() || this.statusUnsaved()) {
      select.value = String(card.projectId);
      return;
    }
    this.moveToProject(nextId, select);
  }

  /**
   * Move the item, then align the active project when it differs.
   * A failed settings PATCH is shown once and is not retried automatically (L-001).
   * Opening this screen does not call this method (no deep-link auto-switch).
   */
  moveToProject(nextId: number, select?: HTMLSelectElement) {
    const card = this.item();
    if (!card || this.moveLocked() || this.statusUnsaved()) return;
    const generation = ++this.projectMoveGeneration;
    this.projectSaving.set(true);
    this.projectMoveError.set('');
    this.error.set('');
    this.api.updateItem(card.id, { projectId: nextId }).subscribe({
      next: (updated) => {
        if (generation !== this.projectMoveGeneration) return;
        const projectId = typeof updated.projectId === 'number' ? updated.projectId : nextId;
        this.autosave.applyProjectSave({
          projectId,
          number: updated.number ?? card.number,
          labels: updated.labels,
          columnId: updated.columnId ?? card.columnId,
          doneAt: updated.doneAt,
          updatedAt: updated.updatedAt || card.updatedAt,
        });
        if (this.projectSession.activeId() === projectId) {
          this.projectSaving.set(false);
          return;
        }
        this.alignActiveProject(projectId, generation);
      },
      error: (e) => {
        if (generation !== this.projectMoveGeneration) return;
        if (select) select.value = String(card.projectId);
        this.projectMoveError.set(errorMessage(e));
        this.projectSaving.set(false);
      },
    });
  }

  /** Manual retry of the settings half after the item has already moved. */
  retryAlignActiveProject() {
    const card = this.item();
    if (!card || this.projectSaving()) return;
    if (this.projectSession.activeId() === card.projectId) return;
    const generation = ++this.projectMoveGeneration;
    this.alignActiveProject(card.projectId, generation);
  }

  private alignActiveProject(projectId: number, generation: number) {
    this.projectSaving.set(true);
    this.projectMoveError.set('');
    this.projectSession.patchActive(projectId).subscribe({
      next: () => {
        if (generation !== this.projectMoveGeneration) return;
        this.projectMoveError.set('');
        this.projectSaving.set(false);
      },
      error: (e) => {
        if (generation !== this.projectMoveGeneration) return;
        this.projectMoveError.set(errorMessage(e));
        this.projectSaving.set(false);
      },
    });
  }
  dueAtDisplay(): string {
    const value = this.item()?.dueAt;
    if (value == null) return '期限なし';
    return formatDueAtLocal(value) || '期限なし';
  }

  confirmDueAt() {
    this.dueAt.confirm(this.dueAtPicker()?.readPartsFromWheels() ?? null);
  }

  /** True while any immediate save or destructive action is in flight. */
  busy() {
    return (
      this.autosave.saving() ||
      this.prLinks.saving() ||
      this.relatedItems.saving() ||
      this.assignee.saving() ||
      this.favorite.saving() ||
      this.acl.saving() ||
      this.dueAt.open() ||
      this.dueAt.saving() ||
      this.itemLabels.saving() ||
      this.managingLabels() ||
      this.itemCommands.saving() ||
      this.confirmDelete() ||
      this.closeTransition.open() ||
      this.closeTransition.saving() ||
      this.descriptionEditor.open() ||
      this.projectSaving() ||
      this.projectSession.switching() ||
      this.deleting()
    );
  }
  /** Saving in flight (excludes delete confirmation UI / uncommitted picker open). */
  savingBusy() {
    return (
      this.autosave.saving() ||
      this.prLinks.saving() ||
      this.relatedItems.saving() ||
      this.assignee.saving() ||
      this.favorite.saving() ||
      this.acl.saving() ||
      this.dueAt.saving() ||
      this.itemLabels.saving() ||
      this.itemCommands.saving() ||
      this.closeTransition.saving() ||
      this.projectSaving() ||
      this.deleting()
    );
  }
  async canLeave(): Promise<boolean> {
    // Replacing the URL after a move stays on this item.
    if (this.deleted || this.replacingUrl) return true;
    if (
      this.prLinks.saving() ||
      this.relatedItems.saving() ||
      this.assignee.saving() ||
      this.acl.saving() ||
      this.dueAt.saving() ||
      this.itemLabels.saving() ||
      this.closeTransition.saving() ||
      this.itemCommands.saving() ||
      this.projectSaving()
    ) {
      return window.confirm(
        '保存中です。移動すると保存が中断される可能性があります。移動しますか？',
      );
    }
    if (this.itemCommands.isDirty()) {
      return window.confirm('未保存の変更があります。変更を破棄して移動しますか？');
    }
    if (!this.autosave.hasChanges()) return true;
    if (await this.autosave.settle()) return true;
    return window.confirm('未保存の変更があります。変更を破棄して移動しますか？');
  }
  @HostListener('window:beforeunload', ['$event'])
  beforeUnload(event: BeforeUnloadEvent) {
    if (
      !this.deleted &&
      (this.autosave.hasChanges() ||
        this.itemCommands.isDirty() ||
        this.prLinks.saving() ||
        this.relatedItems.saving() ||
        this.assignee.saving() ||
        this.acl.saving() ||
        this.dueAt.saving() ||
        this.itemLabels.saving() ||
        this.closeTransition.saving() ||
        this.itemCommands.saving() ||
        this.projectSaving())
    ) {
      event.preventDefault();
      event.returnValue = '';
    }
  }
  remove() {
    if (
      this.deleting() ||
      this.autosave.saving() ||
      this.prLinks.saving() ||
      this.relatedItems.saving() ||
      this.assignee.saving() ||
      this.dueAt.saving() ||
      this.itemLabels.saving() ||
      !this.item()
    )
      return;
    this.autosave.cancel();
    this.form.disable({ emitEvent: false });
    this.deleting.set(true);
    this.error.set('');
    this.api
      .deleteItem(this.item()!.id)
      .pipe(
        takeUntil(this.changed$),
        takeUntilDestroyed(this.destroyRef),
        finalize(() => {
          this.deleting.set(false);
          this.form.enable({ emitEvent: false });
        }),
      )
      .subscribe({
        next: () => {
          clearReturnTo();
          clearBoardScroll();
          this.deleted = true;
          this.confirmDelete.set(false);
          void this.router.navigate(['/']);
        },
        error: (error) => {
          this.confirmDelete.set(false);
          this.error.set(errorMessage(error));
        },
      });
  }

  private listReturnPath(): ListReturnTo {
    return readReturnTo() ?? '/';
  }

  backLinkLabel(): string {
    return this.listReturnPath() === '/backlog' ? '← バックログに戻る' : '← ボードに戻る';
  }

  /** Real list URL so middle-click / open-in-new-tab work via href. */
  backLinkHref(): string {
    return this.location.prepareExternalUrl(this.listReturnPath());
  }

  onBackClick(event: MouseEvent) {
    if (!isUnmodifiedPrimaryClick(event)) return;
    event.preventDefault();
    void this.goBackToList();
  }

  async goBackToList() {
    const to = this.listReturnPath();
    const ok = await this.router.navigateByUrl(to);
    if (ok) clearReturnTo();
  }

  toggleCommandMenu(event: Event) {
    event.preventDefault();
    event.stopPropagation();
    // Loading / load failure: toggle menu so the existing status rows show (spec).
    if (this.itemCommands.loading() || this.itemCommands.loadError()) {
      this.commandMenuOpen.update((open) => !open);
      return;
    }
    const templates = this.itemCommands.templates();
    if (templates.length === 1) {
      void this.copyCommand(templates[0].template, event);
      return;
    }
    this.commandMenuOpen.update((open) => !open);
  }

  async copyCommand(templateText: string, event: Event) {
    event.preventDefault();
    event.stopPropagation();
    const current = this.item();
    if (!current) return;
    this.commandMenuOpen.set(false);
    const origin = await this.appOrigin.resolve();
    const projectId = scopedProjectId(current.projectId);
    return this.commandCopy.copyResolved(templateText, current.number, origin, projectId);
  }

  openCommandManager() {
    this.commandMenuOpen.set(false);
    this.commands.adminMessage.set('');
    this.commands.cancelEdit();
    this.managingCommands.set(true);
  }

  closeCommandManager() {
    if (this.commands.saving()) return;
    this.managingCommands.set(false);
    this.commands.cancelEdit();
  }

  applyCommandsToAllItems() {
    if (!this.canAdministerCommandTemplates()) return;
    this.commands.applyToAllItems(undefined, () => this.itemCommands.reload());
  }

  setCommandDefaults() {
    if (!this.canAdministerCommandTemplates()) return;
    this.commands.setAsDefaults();
  }

  deleteCatalogCommand(id: number) {
    if (!this.canAdministerCommandTemplates()) return;
    this.commands.delete(id, () => this.itemCommands.reload());
  }

  @HostListener('document:click', ['$event'])
  closeCommandMenuFromPointer(event: Event) {
    if (isInsideCommandMenu(event.target)) return;
    this.commandMenuOpen.set(false);
  }

  @HostListener('document:keydown.escape')
  closeCommandMenuFromKeyboard() {
    this.commandMenuOpen.set(false);
  }

  onPrDrop(event: CdkDragDrop<string[]>) {
    if (event.previousIndex === event.currentIndex) return;
    this.prLinks.reorder(event.previousIndex, event.currentIndex);
  }

  onRelatedDrop(event: CdkDragDrop<RelatedItem[]>) {
    if (event.previousIndex === event.currentIndex) return;
    this.relatedItems.reorder(event.previousIndex, event.currentIndex);
  }

  onListDragStarted() {
    this.listDragging.set(true);
  }

  onListDragEnded() {
    this.listDragging.set(false);
  }
}
