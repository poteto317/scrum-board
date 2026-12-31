import {
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  OnChanges,
  SimpleChanges,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  viewChild,
  viewChildren,
  afterNextRender,
  ChangeDetectionStrategy,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';
import { isSameItem, type AiChatFocusItem } from './ai-chat-target';
import {
  Api,
  AICredits,
  AIProvider,
  ConversationRef,
  ProjectAIChatPostResponse,
  ProjectAIConversation,
  ProjectAIMessage,
  ProjectAIProposal,
} from './api';
import { createChatTodoWithImages } from './project-ai-todo';
import { errorMessage, isNotFound } from './api-error';
import { AuthSession } from './auth-session';
import { ProjectSession } from './project-session';
import { blockedReason, isComposeBlocked, isLowRemaining } from './ai-credits-state';
import { TRIAL_NO_FILES, Trial } from './trial';
import { dailyLimitOf, dailyQuotaMessage, isDailyQuotaUsedUp } from './ai-daily-quota';
import { AI_LOW_REMAINING_MESSAGE } from './ai-unavailable-copy';
import {
  isAiChatAttachableType,
  isVideoAttachmentType,
  withVideoMimeFromExtension,
} from './attachment-image';
import { clipboardFilesToAttach, dataTransferHasFiles, filesFromDataTransfer } from './paste-content';
import { Item } from './models';
import { AI_CHAT_IMAGE_ACCEPT } from './prepare-ai-chat-image-uploads';
import { executeProposalUndoAll, ProposalUndoSlot, type ProposalUndoSnapshot } from './project-ai-proposal-undo';
import {
  AI_CHAT_IMAGE_BUSY_HINT,
  AI_CHAT_IMAGE_TURN_MAX,
  clearPendingChatImages,
  revokePendingPreview,
  removePendingChatImage,
  toStreamingUserImages,
  uploadAiChatComposeImages,
  type PendingChatImage,
} from './project-ai-chat-compose-images';
import {
  PROJECT_AI_CHAT_EMPTY_MESSAGE,
  PROJECT_AI_CHAT_SENDING_MESSAGE,
  PROJECT_AI_CONVERSATIONS_EMPTY_MESSAGE,
  PROJECT_AI_CONVERSATION_DELETE_CONFIRM,
  PROJECT_AI_CONVERSATION_GONE_ON_SEND,
  PROJECT_AI_CONVERSATION_NOT_FOUND,
  PROJECT_AI_EDIT_NEEDS_CONVERSATION,
  PROJECT_AI_NEW_CONVERSATION_LABEL,
  PROJECT_AI_QUEUED_SEND_DROPPED_BLOCKED,
  PROJECT_AI_QUEUED_SEND_DROPPED_SWITCH,
  PROJECT_AI_TODO_NO_PROOFREAD_HINT,
  PROJECT_AI_TODO_PROOFREAD_HINT,
  applyCommentConfirm,
  applyDescriptionConfirm,
  droppedAttachmentsMessage,
  queuedSendCountMessage,
  todoCreatedMessage,
} from './project-ai-chat-copy';
import {
  blockedReasonMessage,
  checkDraft,
  commentApplyError,
  sameChatScope,
  type ChatScope,
} from './project-ai-chat-rules';
import { isSendKey } from './send-key';
import { restoreRefusedSends } from './project-ai-chat-restore';
import { ProjectAiConversationList } from './project-ai-conversation-list';
import { ProjectAiProposalCard } from './project-ai-proposal-card';
import { attachImagesFailureMessage, autoApplyTargets, replaceProposal } from './project-ai-proposal-rules';
import {
  conversationActionsLocked,
  conversationListView,
  conversationRef,
  conversationUpdatedLabel,
  deleteConversationLabel,
  initialConversationTarget,
  isConversationGoneOnSend,
  isConversationSettled,
  removeConversation,
  sameConversation,
  storedInSentConversation,
  upsertConversationFirst,
} from './project-ai-conversations';
import { canScheduleStickScroll, isNearBottom, scrollElementToBottom } from './ai-chat-scroll';
import {
  CROSS_PROJECT_SEARCH_KEY,
  readCrossProjectSearch,
  writeCrossProjectSearch,
} from './project-ai-chat-cross-project-prefs';
import { chatModelLabel, providerNotice } from './project-ai-chat-provider-copy';
import { ProjectAiProviderChoice } from './project-ai-chat-provider-choice';
import { readAiChatReopenMode } from './project-ai-chat-reopen-prefs';
import {
  STREAMING_ASSISTANT_MESSAGE_ID,
  STREAMING_USER_MESSAGE_ID,
} from './project-ai-chat-stream';

export { CROSS_PROJECT_SEARCH_KEY };

type QueuedSend = {
  text: string;
  imageIds?: number[];
  pendingForStream?: PendingChatImage[];
  conversation: ConversationRef;
  sentTo: number | null;
  replaceFrom: number | null;
  /** 押したときに選んでいた AI。待っている間に選び直しても変えない */
  provider: AIProvider | null;
  model?: string;
  scope: ChatScope;
};

@Component({
  selector: 'app-project-ai-chat',
  imports: [FormsModule, RouterLink, ProjectAiProposalCard],
  templateUrl: './project-ai-chat.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './project-ai-chat.css',
})
export class ProjectAiChat implements OnChanges {
  readonly projectId = input.required<number>();
  /** 開いているアイテム（アイテム詳細だけ）。送信の文脈と、反映の対象になる */
  readonly focusItem = input<AiChatFocusItem | null>(null);
  /** fab=従来の高さ制限、dock/page=一覧を伸ばす */
  readonly layout = input<'fab' | 'dock' | 'page'>('fab');
  /** 最初の読み込みだけで使う、開く会話の指定（ID、'new'=空、null=再表示 prefs） */
  readonly initialConversationId = input<ConversationRef | null>(null);
  readonly descriptionApplied = output<Item>();
  readonly commentApplied = output<void>();
  /** 表示中の会話が変わるたび（最初の読み込みが終わってから） */
  readonly conversationChange = output<ConversationRef>();
  readonly sendingChange = output<boolean>();
  /** 提案の適用でアイテムが変わった */
  readonly itemsChanged = output<void>();

  private readonly api = inject(Api);
  private readonly injector = inject(Injector);
  private readonly auth = inject(AuthSession);
  private readonly projectSession = inject(ProjectSession);
  protected readonly trial = inject(Trial);
  private readonly inputRef = viewChild<ElementRef<HTMLTextAreaElement>>('messageInput');
  private readonly messageList = viewChild<ElementRef<HTMLElement>>('messageList');
  private readonly proposalCards = viewChildren(ProjectAiProposalCard);
  /** 即時適用の Undo（タブ内・直近の回答の分） */
  readonly proposalUndo = new ProposalUndoSlot();
  private autoApplyTail: Promise<void> = Promise.resolve();
  readonly undoAvailable = signal(false);
  /** 最下部付近にいるときだけ自動スクロールする */
  private stickToBottom = true;
  private generation = 0;
  private imageUploadGeneration = 0;
  /** 会話の一覧（読み込みと、送信・削除の後の書き換え） */
  private readonly conversationList = new ProjectAiConversationList(this.api);
  private userId = this.currentUserId();
  /** 最初の読み込みで開く会話。読めたとき、projectId・ユーザーが変わったときに外す */
  private initialTarget: ConversationRef | null = null;
  /** conversationChange で最後に伝えた会話。まだ伝えていなければ null */
  private announced: ConversationRef | null = null;
  private shownRequest?: Subscription;
  private creditsRequest?: Subscription;
  private sendRequest?: Subscription;
  private sendAbort?: AbortController;
  /** ストリーム開始前の messages（失敗時に戻す） */
  private streamRestoreMessages: ProjectAIMessage[] | null = null;
  private switchRequest?: Subscription;
  private deleteRequest?: Subscription;
  private applyRequest?: Subscription;
  /**
   * FIFO of follow-up sends while a stream is in flight (#245).
   * Mutate only via enqueue (send), drainSendQueue shift, or clearSendQueue —
   * each path must call syncQueuedCount (#246).
   */
  private sendQueue: QueuedSend[] = [];

  readonly messages = signal<ProjectAIMessage[]>([]);
  /** 表示中の会話。null は、まだ保存されていない新しい会話 */
  readonly conversationId = signal<number | null>(null);
  readonly conversations = this.conversationList.conversations.asReadonly();
  readonly listState = this.conversationList.state.asReadonly();
  readonly listError = this.conversationList.error.asReadonly();
  readonly historyOpen = signal(false);
  readonly draft = signal('');
  /** アップロード済み・未送信の画像 */
  readonly pendingImages = signal<PendingChatImage[]>([]);
  readonly imageBusy = signal(false);
  readonly imageAccept = AI_CHAT_IMAGE_ACCEPT;
  /** プロジェクト横断検索（localStorage に保存。送信中も変更可） */
  readonly crossProjectSearch = signal(readCrossProjectSearch());
  /** 編集中の直前 user メッセージ id。null は通常送信 */
  readonly editingFromMessageId = signal<number | null>(null);
  /** 最初の読み込み（表示する会話を決める）の途中 */
  readonly loading = signal(false);
  readonly switching = signal(false);
  readonly deleting = signal(false);
  readonly credits = signal<AICredits | null>(null);
  readonly creditsLoading = signal(false);
  /** 使う AI の選択 */
  readonly aiChoice = new ProjectAiProviderChoice(() => {
    const credits = this.credits();
    // 一覧を返さない前の版のサーバーは provider を受け付けない。空の一覧にして、付けずに送る
    return credits ? (credits.chatModels ?? []) : undefined;
  });
  /** 送り先の案内。校正できない Todo の作成は、どこへも送らないので出さない */
  readonly providerNotice = computed(() => {
    if (!this.todoMode()) return providerNotice(this.aiChoice.resolved());
    return this.canProofread() ? providerNotice(this.aiChoice.resolved(), 'todo') : '';
  });
  private todoRequest?: Subscription;
  readonly todoMode = signal(false);
  readonly creatingTodo = signal(false);
  readonly todoNotice = signal('');
  readonly todoLocked = computed(
    () => this.actionsLocked() || this.applying() || this.editing() || this.imageBusy(),
  );
  readonly sending = signal(false);
  readonly applying = signal(false);
  readonly error = signal('');
  /** FIFO 待機件数（sendQueue 正本と同期。#246） */
  readonly queuedCount = signal(0);
  /** 最初の読み込みの失敗だけ（入力欄ごと隠す） */
  readonly loadError = signal('');

  readonly canApply = computed(
    () => this.layout() !== 'page' && this.focusItem()?.canEdit === true,
  );
  readonly composeBlocked = computed(() => isComposeBlocked(this.credits()));
  readonly lowRemaining = computed(() => isLowRemaining(this.credits()));
  readonly blockReason = computed(() => blockedReason(this.credits()));
  /**
   * サーバーが校正できるか。分からないときは、できるものとして頼む。表示する AI が無いときは、
   * 付けずに頼むと非表示にした AI が校正するので、頼まない
   */
  readonly canProofread = computed(() => {
    const credits = this.credits();
    return credits?.formatConfigured !== false && credits?.chatModels?.length !== 0;
  });
  /** 今日の残り（1 人ごとの上限）。使えない理由を別に出しているときは出さない */
  readonly dailyMessage = computed(() =>
    this.blockReason() || (this.todoMode() && !this.canProofread())
      ? ''
      : dailyQuotaMessage(this.credits()?.daily, this.todoMode() ? 'format' : 'chat'),
  );
  /** Todo の作成で、AI が校正するかの案内（残りが無いときは dailyMessage が原文で作ると伝える） */
  readonly proofreadHint = computed(() => {
    if (!this.todoMode() || this.creatingTodo()) return '';
    if (!this.canProofread()) return PROJECT_AI_TODO_NO_PROOFREAD_HINT;
    return this.blockReason() || !isDailyQuotaUsedUp(this.credits()?.daily, 'format')
      ? PROJECT_AI_TODO_PROOFREAD_HINT
      : '';
  });
  /** 入力欄の説明にする案内の id */
  readonly inputDescribedBy = computed(
    () =>
      [this.providerNotice() && 'ai-chat-provider', this.dailyMessage() && 'ai-chat-daily']
        .filter(Boolean)
        .join(' ') || null,
  );
  /** 表示中の会話が決まっているか（決まるまでは送れない） */
  readonly settled = computed(() =>
    isConversationSettled({
      loading: this.loading(),
      loadFailed: this.loadError() !== '',
      switching: this.switching(),
    }),
  );
  /** Loading, deleting, applying or creating a Todo. Excludes image processing, sending and AI availability. */
  readonly composeBusy = computed(
    () => !this.settled() || this.deleting() || this.applying() || this.creatingTodo(),
  );
  readonly composeInactive = computed(
    () =>
      this.composeBusy() ||
      (!this.todoMode() && (this.creditsLoading() || this.composeBlocked())),
  );
  /**
   * 画像を追加できない状態（入力無効・送信中・編集中）。送信中に足した画像は回答の保存時に消え、編集再送では画像を差し替えられない。
   * 添付ボタンとドロップはここで見送る（貼り付けは既存の挙動のまま、送信中も追加する）。
   * 画像の処理中と枚数の上限は含めない（ボタンは押せなくなるが、ドロップは `attachImages` が文言を出す）。
   */
  readonly imageAttachLocked = computed(
    () => this.composeInactive() || this.sending() || this.editing(),
  );
  /** 画像の追加 UI。`imageAttachLocked` に、画像の処理中と枚数の上限を足したもの（添付ボタンの無効化に使う）。 */
  readonly imageAttachInactive = computed(
    () =>
      this.imageAttachLocked() ||
      this.imageBusy() ||
      this.pendingImages().length >= AI_CHAT_IMAGE_TURN_MAX,
  );
  readonly actionsLocked = computed(() =>
    conversationActionsLocked({
      settled: this.settled(),
      sending: this.sending() || this.creatingTodo() || (this.todoMode() && this.imageBusy()),
      deleting: this.deleting(),
    }),
  );
  readonly listView = computed(() =>
    conversationListView({
      historyOpen: this.historyOpen(),
    }),
  );
  /** 上限を変えられる人か。上限に達したときの文と、「設定を開く」を出すかを決める */
  readonly isAdmin = computed(() => this.auth.isAdmin());
  readonly blockedMessage = computed(() =>
    blockedReasonMessage(this.blockReason(), this.isAdmin()),
  );
  /** 編集できる直前の user メッセージ（表示条件を満たすときだけ。送信中は出さない） */
  readonly lastEditableUserMessage = computed(() => {
    if (this.todoMode() || !this.settled() || this.composeInactive() || this.sending()) return null;
    const msgs = this.messages();
    for (let i = msgs.length - 1; i >= 0; i--) {
      if (msgs[i].role === 'user') return msgs[i];
    }
    return null;
  });
  readonly editing = computed(() => this.editingFromMessageId() != null);

  readonly lowRemainingMessage = AI_LOW_REMAINING_MESSAGE;
  readonly emptyMessage = PROJECT_AI_CHAT_EMPTY_MESSAGE;
  readonly sendingMessage = PROJECT_AI_CHAT_SENDING_MESSAGE;
  readonly queuedCountMessage = queuedSendCountMessage;
  readonly chatModelLabel = chatModelLabel;
  readonly conversationsEmptyMessage = PROJECT_AI_CONVERSATIONS_EMPTY_MESSAGE;
  readonly newConversationLabel = PROJECT_AI_NEW_CONVERSATION_LABEL;
  readonly conversationUpdatedLabel = conversationUpdatedLabel;
  readonly deleteConversationLabel = deleteConversationLabel;

  constructor() {
    // 履歴はユーザーごと。ユーザーが変わったら、前のユーザーの履歴と応答を出さない
    effect(() => {
      const userId = this.currentUserId();
      if (userId === this.userId) return;
      this.userId = userId;
      this.initialTarget = null;
      untracked(() => this.resetScope());
    });
    // 件数・末尾 id・loading 解除のあと、stick 中なら最下部へ（sending はトリガーにしない）
    effect(() => {
      const msgs = this.messages();
      void msgs.length;
      void msgs[msgs.length - 1]?.id;
      void this.loading();
      void this.loadError();
      untracked(() => this.scheduleScrollToBottomIfStuck());
    });
    const destroyRef = inject(DestroyRef);
    destroyRef.onDestroy(() => {
      // Invalidate late upload callbacks before releasing pending previews.
      this.generation++;
      this.clearSendQueue();
      this.cancelScopedRequests();
      this.applyRequest?.unsubscribe();
      this.clearPendingImages();
    });
  }

  ngOnChanges(changes: SimpleChanges) {
    const project = changes['projectId'];
    if (project) {
      this.initialTarget = project.firstChange
        ? initialConversationTarget(this.initialConversationId())
        : null;
      this.resetScope();
    }
    const focus = changes['focusItem'];
    if (focus && !focus.firstChange && !isSameItem(focus.previousValue, focus.currentValue)) {
      // 反映の応答は別のアイテムのものになったので捨てる（履歴はプロジェクトのものなので残す）
      this.applying.set(false);
    }
  }

  reload() {
    const scope = this.scope(++this.generation);
    this.loadShownConversation(scope);
    this.loadConversations();
    this.loadCredits(scope);
  }

  /** projectId かユーザーが変わった: 進行中の応答を捨て、空にして読み直す */
  private resetScope() {
    this.clearSendQueue();
    this.cancelScopedRequests();
    this.messages.set([]);
    this.conversationId.set(null);
    this.announced = null;
    this.conversationList.reset();
    this.historyOpen.set(false);
    this.clearEditing();
    this.clearPendingImages();
    this.draft.set('');
    this.error.set('');
    this.loadError.set('');
    this.loading.set(false);
    this.switching.set(false);
    this.deleting.set(false);
    this.setSending(false);
    this.proposalUndo.clear();
    this.undoAvailable.set(false);
    this.credits.set(null);
    this.creditsLoading.set(false);
    this.aiChoice.load(this.currentUserId());
    if (this.currentUserId() == null) {
      // ログアウト後は誰の履歴でもないので読まない
      this.generation++;
      return;
    }
    this.reload();
  }

  private cancelScopedRequests() {
    this.todoRequest?.unsubscribe();
    this.creatingTodo.set(false);
    this.todoMode.set(false);
    this.todoNotice.set('');
    this.shownRequest?.unsubscribe();
    this.conversationList.cancel();
    this.creditsRequest?.unsubscribe();
    this.sendRequest?.unsubscribe();
    this.sendAbort?.abort();
    this.sendAbort = undefined;
    this.switchRequest?.unsubscribe();
    this.deleteRequest?.unsubscribe();
  }

  /** 最初に表示する会話を決める: 明示指定 ＞ Settings の再表示モード（new / latest） */
  private loadShownConversation(scope: ChatScope) {
    this.shownRequest?.unsubscribe();
    this.loading.set(true);
    this.loadError.set('');
    const target = this.initialTarget;
    if (target === 'new') {
      this.showLoaded(null, []);
      return;
    }
    if (target == null) {
      this.openByReopenPrefs(scope);
      return;
    }
    this.shownRequest = this.api.getProjectAIConversation(scope.projectId, target).subscribe({
      next: (view) => {
        if (!this.stillCurrent(scope)) return;
        this.showLoaded(view.conversation.id, view.messages);
      },
      error: (err) => {
        if (!this.stillCurrent(scope)) return;
        if (!isNotFound(err)) {
          this.failLoad(err);
          return;
        }
        // 指定の会話はもう無い。再表示モードと同じ既定へ落ちる
        this.initialTarget = null;
        this.openByReopenPrefs(scope);
      },
    });
  }

  /** prefs を毎回読み、new なら空、latest なら最新会話（チャット再マウント時に効く） */
  private openByReopenPrefs(scope: ChatScope) {
    if (readAiChatReopenMode() === 'latest') {
      this.loadLatestConversation(scope);
      return;
    }
    this.showLoaded(null, []);
  }

  private loadLatestConversation(scope: ChatScope) {
    this.shownRequest = this.api.getLatestProjectAIChat(scope.projectId).subscribe({
      next: (view) => {
        if (!this.stillCurrent(scope)) return;
        this.showLoaded(view.conversation?.id ?? null, view.messages);
      },
      error: (err) => {
        if (!this.stillCurrent(scope)) return;
        this.failLoad(err);
      },
    });
  }

  private showLoaded(conversationId: number | null, messages: ProjectAIMessage[]) {
    this.initialTarget = null;
    this.enableStickToBottom();
    this.messages.set(messages);
    this.loading.set(false);
    this.showConversation(conversationId);
  }

  private failLoad(err: unknown) {
    this.loadError.set(errorMessage(err));
    this.loading.set(false);
  }

  /** 表示中の会話を切り替え、変わっていれば外へ伝える（stick/scroll は触らない） */
  private showConversation(conversationId: number | null) {
    // 会話削除などで Todo モードを抜けるとき、画像を AI 送信へ持ち越さない。
    if (this.todoMode()) this.clearPendingImages();
    this.todoMode.set(false);
    this.todoNotice.set('');
    this.conversationId.set(conversationId);
    const ref = conversationRef(conversationId);
    if (ref === this.announced) return;
    this.announced = ref;
    this.conversationChange.emit(ref);
  }

  loadConversations() {
    const scope = this.scope();
    this.conversationList.load(scope.projectId, () => this.stillCurrent(scope));
  }

  /** 送信・削除の結果を一覧に反映する。一覧をまだ読めていなければ、読み直す */
  private patchConversations(update: (list: ProjectAIConversation[]) => ProjectAIConversation[]) {
    if (!this.conversationList.patch(update)) this.loadConversations();
  }

  /**
   * Workspace credits（プロジェクト非依存）と今日の残り。
   * keep は送信などの後の読み直し。読めるまで今の値を残し、入力と待機中の送信を止めない。
   */
  private loadCredits(scope: ChatScope, { keep = false } = {}) {
    this.creditsRequest?.unsubscribe();
    if (!keep) {
      this.creditsLoading.set(true);
      this.credits.set(null);
    }
    this.creditsRequest = this.api.getAICredits().subscribe({
      next: (view) => {
        if (!this.stillCurrent(scope)) return;
        this.credits.set(view);
        this.creditsLoading.set(false);
      },
      error: () => {
        if (!this.stillCurrent(scope)) return;
        if (!keep) this.credits.set(null);
        this.creditsLoading.set(false);
      },
    });
  }

  /**
   * 押した行が一覧ごと消えた・削除で消えたとき、フォーカスを body に落とさずに入力欄へ移す。
   * ほかの場所へ移っていたら、奪わない。
   */
  private focusInputIfLost() {
    afterNextRender(
      () => {
        const active = document.activeElement;
        if (active && active !== document.body && active.isConnected) return;
        this.inputRef()?.nativeElement.focus();
      },
      { injector: this.injector },
    );
  }

  onMessageListScroll(event: Event) {
    const el = event.currentTarget;
    if (!(el instanceof HTMLElement)) return;
    this.stickToBottom = isNearBottom(el);
  }

  /** 追従を有効にする（スクロール予約は messages/loading の effect、または明示 schedule） */
  private enableStickToBottom() {
    this.stickToBottom = true;
  }

  /** 送信直後など、messages がまだ変わらないときに stick on して即予約する */
  private stickAndScrollToBottom() {
    this.enableStickToBottom();
    this.scheduleScrollToBottomIfStuck();
  }

  /**
   * stick 中なら描画後に list を最下部へ。
   * list ref の有無は afterNextRender 内で見る（成功直後の未 CD でも描画後に拾う）。
   */
  private scheduleScrollToBottomIfStuck() {
    if (
      !canScheduleStickScroll({
        loading: this.loading(),
        loadFailed: this.loadError() !== '',
        stickToBottom: this.stickToBottom,
      })
    ) {
      return;
    }
    afterNextRender(
      () => {
        if (!this.stickToBottom) return;
        const el = this.messageList()?.nativeElement;
        if (!el) return;
        scrollElementToBottom(el);
      },
      { injector: this.injector },
    );
  }

  toggleHistory() {
    this.historyOpen.update((open) => !open);
  }

  /** 空の新しい会話にする。サーバーには、最初に送ったときに作られる */
  startNew() {
    if (this.actionsLocked()) return;
    this.clearSendQueue();
    this.clearEditing();
    this.clearPendingImages();
    this.enableStickToBottom();
    this.messages.set([]);
    this.error.set('');
    this.historyOpen.set(false);
    this.showConversation(null);
    this.inputRef()?.nativeElement.focus();
  }

  startEdit(msg: ProjectAIMessage, event?: MouseEvent) {
    if (event && event.detail > 1) return;
    if (this.lastEditableUserMessage()?.id !== msg.id) return;
    this.clearPendingImages();
    this.draft.set(msg.body);
    this.editingFromMessageId.set(msg.id);
    this.error.set('');
    this.inputRef()?.nativeElement.focus();
  }

  cancelEdit() {
    this.clearEditing();
    this.draft.set('');
  }

  private clearEditing() {
    this.editingFromMessageId.set(null);
  }

  onComposePaste(event: ClipboardEvent, imagesOnly = false) {
    if (event.defaultPrevented || this.editing() || this.composeInactive()) return;
    if (imagesOnly && this.imageAttachLocked()) return;
    // 入力欄以外からは画像・動画だけを受け取り、入力欄では従来の添付エラーも表示する。
    const pasted = clipboardFilesToAttach(event.clipboardData);
    // 拡張子から種類を補った結果だけで判定する。File.type の補完は prepareAiChatImageUploads に任せる。
    const files = imagesOnly
      ? pasted.filter((f) => isAiChatAttachableType(withVideoMimeFromExtension(f).type))
      : pasted;
    if (!files.length) return;
    event.preventDefault();
    void this.attachImages(files);
  }

  /**
   * ファイルのドラッグの既定の動作（ブラウザが画像を開いてしまうことがある）を、状態によらず止める。テキストは触らない。
   * 追加できない間（`imageAttachLocked()`）は、落としても何も起きないので、カーソルを「不可」にする。
   */
  onChatDragOver(event: DragEvent) {
    const dt = event.dataTransfer;
    if (!dt || !dataTransferHasFiles(dt)) return;
    event.preventDefault();
    if (this.imageAttachLocked()) dt.dropEffect = 'none';
  }

  /** ドロップされた画像を添付する。`imageAttachLocked()` の間は無言で見送る。 */
  onChatDrop(event: DragEvent) {
    if (!dataTransferHasFiles(event.dataTransfer)) return;
    event.preventDefault();
    if (this.imageAttachLocked()) return;
    const files = filesFromDataTransfer(event.dataTransfer);
    if (!files.length) return;
    void this.attachImages(files);
  }

  onComposeImageSelected(event: Event) {
    const input = event.target as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = '';
    if (!files.length) return;
    void this.attachImages(files);
  }

  /** 添付が動画か（サムネイルを `<video>` にする）。 */
  isVideo(contentType: string): boolean {
    return isVideoAttachmentType(contentType);
  }

  /** 動画サムネイルのボタン（クリック・Enter・Space）で再生・一時停止する。 */
  toggleThumbVideo(event: Event) {
    const video = (event.currentTarget as HTMLElement).querySelector('video');
    if (!video) return;
    if (video.paused) void video.play()?.catch(() => undefined);
    else video.pause();
  }

  removePendingImage(id: number) {
    this.pendingImages.set(removePendingChatImage(this.pendingImages(), id));
  }

  private clearPendingImages() {
    this.imageUploadGeneration++;
    this.pendingImages.set(clearPendingChatImages(this.pendingImages()));
    this.imageBusy.set(false);
  }

  private attachImages(files: readonly File[]): Promise<void> {
    if (this.editing()) return Promise.resolve();
    if (this.trial.active()) {
      this.error.set(TRIAL_NO_FILES);
      return Promise.resolve();
    }
    if (this.composeInactive() || this.imageBusy()) {
      this.error.set(AI_CHAT_IMAGE_BUSY_HINT);
      return Promise.resolve();
    }
    this.imageBusy.set(true);
    this.error.set('');
    return this.attachImagesAfterPrepare(files);
  }

  private async attachImagesAfterPrepare(files: readonly File[]): Promise<void> {
    const scope = this.scope();
    const generation = ++this.imageUploadGeneration;
    const stillCurrent = () => generation === this.imageUploadGeneration && this.stillCurrent(scope);
    let dropped = 0;
    try {
      const result = await uploadAiChatComposeImages(files, {
        remainingSlots: AI_CHAT_IMAGE_TURN_MAX - this.pendingImages().length,
        upload: (file) => this.api.uploadProjectAIChatImage(scope.projectId, file),
        stillCurrent,
        onUploaded: (uploaded, file) => {
          // アップロードの間に、断られた送信の画像が戻っていることがある
          if (this.pendingImages().length >= AI_CHAT_IMAGE_TURN_MAX) {
            dropped++;
            return;
          }
          this.pendingImages.update((list) => [
            ...list,
            {
              id: uploaded.id,
              contentType: uploaded.contentType,
              contentUrl: uploaded.contentUrl,
              previewUrl: URL.createObjectURL(file),
            },
          ]);
        },
      });
      if (stillCurrent() && (result.message || dropped)) {
        // アップロードの間に入った文のうち、送信が断られた理由は残し、処理中の案内は消す
        this.error.update(
          (error) => (error === AI_CHAT_IMAGE_BUSY_HINT ? '' : error) + result.message,
        );
      }
      if (stillCurrent() && dropped) this.addDroppedAttachmentsError(dropped);
    } finally {
      if (stillCurrent()) this.imageBusy.set(false);
    }
  }

  private addDroppedAttachmentsError(dropped: number) {
    const message = droppedAttachmentsMessage(AI_CHAT_IMAGE_TURN_MAX, dropped);
    this.error.update((error) => error + message);
  }

  selectConversation(conversationId: number) {
    if (this.actionsLocked()) return;
    if (sameConversation(conversationId, this.conversationId())) {
      this.historyOpen.set(false);
      this.focusInputIfLost();
      return;
    }
    this.clearSendQueue();
    this.switchRequest?.unsubscribe();
    const scope = this.scope();
    this.switching.set(true);
    this.error.set('');
    this.switchRequest = this.api
      .getProjectAIConversation(scope.projectId, conversationId)
      .subscribe({
        next: (view) => {
          if (!this.stillCurrent(scope)) return;
          this.clearEditing();
          this.clearPendingImages();
          this.enableStickToBottom();
          this.messages.set(view.messages);
          this.switching.set(false);
          this.historyOpen.set(false);
          this.showConversation(view.conversation.id);
          this.focusInputIfLost();
        },
        error: (err) => {
          if (!this.stillCurrent(scope)) return;
          // 前の会話を表示したままにする
          this.switching.set(false);
          if (isNotFound(err)) {
            this.loadConversations();
            this.error.set(PROJECT_AI_CONVERSATION_NOT_FOUND);
            return;
          }
          this.error.set(errorMessage(err));
        },
      });
  }

  onComposeKeydown(event: Event) {
    const e = event as KeyboardEvent;
    if (!isSendKey(e)) return;
    e.preventDefault();
    this.send(e);
  }

  private createTodo(text: string) {
    const scope = this.scope();
    if (scope.userId == null || scope.userId !== this.userId) return;
    const isCurrent = () => this.stillCurrent(scope);
    this.creatingTodo.set(true);
    this.error.set('');
    const imageIds = this.pendingImages().map((img) => img.id);
    const provider = this.aiChoice.provider();
    const ai = provider
      ? { provider, model: this.aiChoice.selected()?.model || undefined }
      : undefined;
    this.todoRequest = createChatTodoWithImages(
      this.api, scope.projectId, text, imageIds, isCurrent, this.canProofread(), ai,
    ).subscribe({
      next: ({ item, failed, reason, ...proofread }) => {
        if (!isCurrent()) return;
        this.creatingTodo.set(false);
        this.draft.set('');
        this.clearPendingImages();
        this.todoMode.set(false);
        this.error.set(attachImagesFailureMessage(failed, imageIds.length, reason));
        this.todoNotice.set(todoCreatedMessage(item.number, proofread, this.trial.active()));
        this.loadCredits(scope, { keep: true });
      },
      error: (err) => {
        if (!isCurrent()) return;
        this.creatingTodo.set(false);
        this.error.set(errorMessage(err));
        this.loadCredits(scope, { keep: true });
      },
    });
  }

  send(event?: Event) {
    if (event instanceof KeyboardEvent && event.repeat) return;
    if (this.composeInactive()) return;
    if (this.imageBusy()) {
      this.error.set(AI_CHAT_IMAGE_BUSY_HINT);
      return;
    }
    const pending = this.pendingImages();
    const draft = checkDraft(this.draft(), pending.length);
    if (!draft.ok) {
      this.error.set(draft.error);
      return;
    }
    this.todoNotice.set('');
    if (this.todoMode()) {
      if (!this.todoLocked()) this.createTodo(draft.text);
      return;
    }
    if (this.credits()?.chatModels?.length === 0) {
      this.error.set('現在選べるモデルがありません。管理者に設定を確認してください。');
      return;
    }
    const target = this.resolveSendTarget();
    if (!target.ok) {
      this.error.set(target.error);
      return;
    }
    // 編集再送では imageIds を送らない（サーバも 400）
    const imageIds =
      target.replaceFrom == null && pending.length > 0 ? pending.map((img) => img.id) : undefined;
    const job: QueuedSend = {
      text: draft.text,
      imageIds,
      pendingForStream: imageIds ? [...pending] : undefined,
      conversation: target.conversation,
      sentTo: target.sentTo,
      replaceFrom: target.replaceFrom,
      provider: this.aiChoice.provider(),
      model: this.aiChoice.selected()?.model,
      scope: this.scope(),
    };
    // Accept immediately: clear compose so the next message can be typed (#245).
    this.draft.set('');
    // 送る画像の previewUrl は、仮の user 行のサムネイルがまだ使う。revoke は送信が終わったとき（releaseJobPreviews）。
    // 送らない画像（編集再送の間に足された分）は、行に載らないのでここで解放する。
    this.pendingImages.set(imageIds ? [] : clearPendingChatImages(pending));
    this.clearEditing();
    this.error.set('');
    this.stickAndScrollToBottom();
    if (this.sending()) {
      this.sendQueue.push(job);
      this.syncQueuedCount();
      return;
    }
    this.startSendJob(job);
  }

  /**
   * 送信ジョブが持つ画像のローカルプレビュー（blob URL）を解放する。何度呼んでも害は無い。
   * 実行中のジョブは完了・失敗・中止のハンドラ、待機中のジョブは破棄する経路（clearSendQueue・drainSendQueue）が解放する。
   */
  private releaseJobPreviews(job: QueuedSend) {
    for (const img of job.pendingForStream ?? []) revokePendingPreview(img);
  }

  private clearSendQueue() {
    for (const job of this.sendQueue) this.releaseJobPreviews(job);
    this.sendQueue = [];
    this.syncQueuedCount();
  }

  private syncQueuedCount() {
    this.queuedCount.set(this.sendQueue.length);
  }

  /**
   * 1 日の上限で断られた文と、待機中の文（どれも断られる）を入力欄に戻す。
   * ほかの失敗では戻さない（すぐに送り直せる）。画像のプレビューは入力欄が引き継ぐ。
   */
  private restoreRefused(job: QueuedSend) {
    const sends = [job, ...this.sendQueue].map(({ text, replaceFrom, pendingForStream }) => ({
      text,
      replaceFrom,
      images: pendingForStream ?? [],
    }));
    this.sendQueue = [];
    this.syncQueuedCount();
    const restored = restoreRefusedSends(
      sends,
      { draft: this.draft(), images: this.pendingImages() },
      AI_CHAT_IMAGE_TURN_MAX,
    );
    this.draft.set(restored.draft);
    this.pendingImages.set(restored.images);
    // アップロード中の画像は、終わると入力欄に並ぶ。編集の再送信では画像を送れない
    this.editingFromMessageId.set(this.imageBusy() ? null : restored.editingFrom);
    if (restored.dropped.length) {
      clearPendingChatImages(restored.dropped);
      this.addDroppedAttachmentsError(restored.dropped.length);
    }
  }

  /** After a stream settles, start the next queued send if still valid. */
  private drainSendQueue() {
    while (this.sendQueue.length > 0) {
      const job = this.sendQueue.shift()!;
      this.syncQueuedCount();
      if (!this.stillCurrent(job.scope)) {
        this.releaseJobPreviews(job);
        continue;
      }
      // Brand-new chat jobs enqueue with sentTo=null; after the first reply the
      // shown id is set. Bind to the current conversation unless the user switched
      // away from a *different* concrete id (queue is cleared on switch).
      if (job.sentTo != null && !sameConversation(job.sentTo, this.conversationId())) {
        this.error.set(PROJECT_AI_QUEUED_SEND_DROPPED_SWITCH);
        this.releaseJobPreviews(job);
        continue;
      }
      const sentTo = job.sentTo ?? this.conversationId();
      const bound: QueuedSend = {
        ...job,
        sentTo,
        conversation: conversationRef(sentTo),
      };
      if (this.composeInactive() || this.imageBusy()) {
        this.error.set(
          this.imageBusy()
            ? AI_CHAT_IMAGE_BUSY_HINT
            : this.blockedMessage() || PROJECT_AI_QUEUED_SEND_DROPPED_BLOCKED,
        );
        this.releaseJobPreviews(job);
        continue;
      }
      this.startSendJob(bound);
      return;
    }
  }

  private startSendJob(job: QueuedSend) {
    // job の画像プレビューは、abort・onDone・onError のどれで終わっても releaseJobPreviews で解放する。
    const scope = job.scope;
    this.setSending(true);
    this.error.set('');
    const focusNumber = this.focusItem()?.number;
    const cross = this.crossProjectSearch();
    this.beginStreamingTurn(
      scope.projectId,
      job.sentTo,
      job.text,
      job.replaceFrom,
      job.pendingForStream,
    );
    const abort = new AbortController();
    this.sendAbort = abort;
    abort.signal.addEventListener('abort', () => this.releaseJobPreviews(job), { once: true });
    void this.api
      .postProjectAIChatStream(
        scope.projectId,
        job.text,
        job.conversation,
        {
          onDelta: (text) => {
            if (!this.stillCurrent(scope)) return;
            this.appendStreamingAssistant(text);
          },
          onDone: (res) => {
            if (!this.stillCurrent(scope)) {
              this.restorePreStreamMessages();
              this.releaseJobPreviews(job);
              this.setSending(false);
              this.clearSendQueue();
              return;
            }
            this.streamRestoreMessages = null;
            this.clearStreamingPlaceholder();
            this.onSent(job.sentTo, res, cross);
            this.releaseJobPreviews(job);
            this.loadCredits(scope, { keep: true });
            this.drainSendQueue();
          },
          onError: (err) => {
            if (!this.stillCurrent(scope)) {
              this.restorePreStreamMessages();
              this.releaseJobPreviews(job);
              this.setSending(false);
              this.clearSendQueue();
              return;
            }
            this.restorePreStreamMessages();
            this.onSendFailed(job.sentTo, err);
            this.loadCredits(scope, { keep: true });
            if (dailyLimitOf(err) && sameConversation(job.sentTo, this.conversationId())) {
              this.restoreRefused(job);
              return;
            }
            this.releaseJobPreviews(job);
            // The stream uses fetch, so projectAccessInterceptor does not see it.
            this.projectSession.recheckIfRefused(
              scope.projectId,
              (err as { status?: number }).status ?? 0,
            );
            this.drainSendQueue();
          },
        },
        focusNumber,
        job.replaceFrom ?? undefined,
        cross,
        abort.signal,
        job.imageIds,
        job.provider ?? undefined,
        job.model,
      )
      .finally(() => {
        if (this.sendAbort === abort) this.sendAbort = undefined;
      });
  }

  /** ストリーム開始時に user と空の assistant を仮表示する */
  private beginStreamingTurn(
    projectId: number,
    conversationId: number | null,
    userBody: string,
    replaceFrom: number | null,
    pending?: PendingChatImage[],
  ) {
    const cid = conversationId ?? 0;
    const at = new Date().toISOString();
    this.streamRestoreMessages = this.messages();
    let base = this.messages();
    if (replaceFrom != null) {
      const idx = base.findIndex((m) => m.id === replaceFrom);
      base = idx >= 0 ? base.slice(0, idx) : base;
    }
    const images = pending ? toStreamingUserImages(pending) : undefined;
    const userMsg: ProjectAIMessage = {
      id: STREAMING_USER_MESSAGE_ID,
      projectId,
      conversationId: cid,
      role: 'user',
      body: userBody,
      createdAt: at,
      ...(images ? { images } : {}),
    };
    const assistantMsg: ProjectAIMessage = {
      id: STREAMING_ASSISTANT_MESSAGE_ID,
      projectId,
      conversationId: cid,
      role: 'assistant',
      body: '',
      createdAt: at,
    };
    this.messages.set([...base, userMsg, assistantMsg]);
  }

  private appendStreamingAssistant(text: string) {
    this.messages.update((list) =>
      list.map((m) =>
        m.id === STREAMING_ASSISTANT_MESSAGE_ID ? { ...m, body: m.body + text } : m,
      ),
    );
    this.scheduleScrollToBottomIfStuck();
  }

  private clearStreamingPlaceholder() {
    this.messages.update((list) =>
      list.filter(
        (m) => m.id !== STREAMING_USER_MESSAGE_ID && m.id !== STREAMING_ASSISTANT_MESSAGE_ID,
      ),
    );
  }

  private restorePreStreamMessages() {
    if (this.streamRestoreMessages) {
      this.messages.set(this.streamRestoreMessages);
      this.streamRestoreMessages = null;
      return;
    }
    this.clearStreamingPlaceholder();
  }

  /** 通常送信と編集再送信の会話／replace 引数を決める */
  private resolveSendTarget():
    | { ok: true; conversation: ConversationRef; sentTo: number | null; replaceFrom: number | null }
    | { ok: false; error: string } {
    const replaceFrom = this.editingFromMessageId();
    const sentTo = this.conversationId();
    if (replaceFrom != null) {
      if (sentTo == null) {
        return { ok: false, error: PROJECT_AI_EDIT_NEEDS_CONVERSATION };
      }
      return { ok: true, conversation: sentTo, sentTo, replaceFrom };
    }
    return { ok: true, conversation: conversationRef(sentTo), sentTo, replaceFrom: null };
  }

  /** 回答が保存された。一覧に反映し、送った先がまだ表示中なら、やりとりも出す */
  private onSent(sentTo: number | null, res: ProjectAIChatPostResponse, crossProject: boolean) {
    this.setSending(false);
    if (storedInSentConversation(sentTo, res.conversation.id)) {
      this.patchConversations((list) => upsertConversationFirst(list, res.conversation));
    } else {
      // サーバーが会話を作った。刈り込まれた会話や、消された送り先を手元に残さない
      this.loadConversations();
    }
    // 表示中の会話が送ったときと違えば、回答は別の会話のものなので表示しない
    if (!sameConversation(sentTo, this.conversationId())) return;
    this.messages.set(res.messages);
    this.draft.set('');
    this.clearPendingImages();
    this.clearEditing();
    this.showConversation(res.conversation.id);
    this.queueAutoApply(res.conversation.id, autoApplyTargets(res.assistant, crossProject));
  }

  /** 即時適用は回答ごとに順番に行い、取り消し対象が 2 回分混ざらないようにする */
  private queueAutoApply(sentTo: number | null, ids: number[]) {
    if (ids.length === 0) return;
    this.autoApplyTail = this.autoApplyTail
      .then(() => this.autoApply(sentTo, ids))
      .catch((err) => {
        this.error.set(errorMessage(err) || '提案の即時適用に失敗しました');
      });
  }

  /** onDone の回答の提案を直列に即時適用する（履歴 GET では呼ばない） */
  private async autoApply(sentTo: number | null, ids: number[]) {
    await new Promise<void>((resolve) => {
      afterNextRender(() => resolve(), { injector: this.injector });
    });
    if (!sameConversation(sentTo, this.conversationId())) return;
    this.proposalUndo.nextBatch();
    this.undoAvailable.set(false);
    const before = this.proposalUndo.peek();
    try {
      for (const id of ids) {
        if (!sameConversation(sentTo, this.conversationId())) return;
        const card = this.proposalCards().find((c) => c.proposal().id === id);
        if (!card) {
          this.error.set('提案カードを表示できず、即時適用できませんでした');
          continue;
        }
        await card.applyFromAuto();
      }
    } finally {
      const last = this.proposalUndo.peek();
      this.undoAvailable.set(last != null);
      // 会話を切り替えたカードは破棄されて変更を知らせられない（戻っても同じ）ので、ここでも知らせる
      if (last !== before) this.itemsChanged.emit();
    }
  }

  /** 取り出すのは押した時点の対象。戻すのは、実行中の適用の後で、次の適用の前 */
  undoLastProposalApply(): Promise<void> {
    const epoch = this.proposalUndo.epoch();
    const snaps = this.proposalUndo.takeAll();
    this.undoAvailable.set(false);
    if (snaps.length === 0) return this.autoApplyTail;
    this.autoApplyTail = this.autoApplyTail
      .then(() => this.runUndo(snaps, epoch))
      .catch((err) => this.error.set(errorMessage(err) || 'Undo できませんでした'));
    return this.autoApplyTail;
  }

  private async runUndo(snaps: ProposalUndoSnapshot[], epoch: number) {
    const result = await executeProposalUndoAll(this.api, snaps);
    if (result.undone) this.itemsChanged.emit();
    // 途中でプロジェクトやユーザーが変わった
    if (this.proposalUndo.epoch() !== epoch) return;
    this.proposalUndo.restore(result.remaining, epoch);
    this.undoAvailable.set(this.proposalUndo.peek() != null);
    this.error.set(result.reasons.join(' '));
  }

  /** 送信が失敗した。送った先がまだ表示中なら、理由を出す */
  private onSendFailed(sentTo: number | null, err: unknown) {
    this.setSending(false);
    if (!sameConversation(sentTo, this.conversationId())) return;
    if (isConversationGoneOnSend(sentTo, err)) {
      // 会話消失: 待機中の送信もこの会話向けなので捨てる。下書きは受付時に空済み。
      this.clearSendQueue();
      this.loadConversations();
      this.clearEditing();
      this.clearPendingImages();
      this.messages.set([]);
      this.showConversation(null);
      this.error.set(PROJECT_AI_CONVERSATION_GONE_ON_SEND);
      return;
    }
    // 紐づけ済み ID の再送は 400 になる。400 のときだけ UI pending を捨て再添付を促す。
    // モデル失敗（未紐づけ）では pending を残し、同じ imageIds で再送できるようにする。
    const status = (err as { status?: number } | null)?.status;
    if (status === 400 && this.pendingImages().length) {
      this.clearPendingImages();
    }
    this.error.set(errorMessage(err));
  }

  deleteConversation(conversationId: number, event?: MouseEvent) {
    if (event && event.detail > 1) return;
    if (this.actionsLocked()) return;
    if (!window.confirm(PROJECT_AI_CONVERSATION_DELETE_CONFIRM)) return;
    this.clearSendQueue();
    this.deleteRequest?.unsubscribe();
    const scope = this.scope();
    this.deleting.set(true);
    this.error.set('');
    const deleted = () => {
      this.deleting.set(false);
      this.patchConversations((list) => removeConversation(list, conversationId));
      this.focusInputIfLost();
      if (!sameConversation(conversationId, this.conversationId())) return;
      this.clearEditing();
      this.enableStickToBottom();
      this.messages.set([]);
      this.showConversation(null);
    };
    this.deleteRequest = this.api
      .deleteProjectAIConversation(scope.projectId, conversationId)
      .subscribe({
        next: () => {
          if (!this.stillCurrent(scope)) return;
          deleted();
        },
        error: (err) => {
          if (!this.stillCurrent(scope)) return;
          // 404 は、別のタブなどで既に消えていた。消えたことに変わりはない
          if (isNotFound(err)) {
            deleted();
            return;
          }
          this.deleting.set(false);
          this.error.set(errorMessage(err));
        },
      });
  }

  /** 提案の状態が変わった（カードがサーバーから受け取った提案）。表示中のメッセージを置き換える */
  onProposalChanged(proposal: ProjectAIProposal) {
    this.messages.update((list) => replaceProposal(list, proposal));
  }

  applyToDescription(body: string) {
    const focus = this.applyTarget();
    if (!focus) return;
    if (!window.confirm(applyDescriptionConfirm(focus))) return;
    this.startApply();
    this.applyRequest = this.api.updateItem(focus.itemId, { description: body }).subscribe({
      next: (item) => {
        if (!this.stillFocused(focus)) return;
        this.descriptionApplied.emit(item);
        this.applying.set(false);
      },
      error: (err) => this.failApply(focus, err),
    });
  }

  applyAsComment(body: string) {
    const focus = this.applyTarget();
    if (!focus) return;
    const tooLong = commentApplyError(body);
    if (tooLong) {
      this.error.set(tooLong);
      return;
    }
    if (!window.confirm(applyCommentConfirm(focus))) return;
    this.startApply();
    this.applyRequest = this.api.createComment(focus.number, { body }, this.projectId()).subscribe({
      next: () => {
        if (!this.stillFocused(focus)) return;
        this.commentApplied.emit();
        this.applying.set(false);
      },
      error: (err) => this.failApply(focus, err),
    });
  }

  /** 反映できる対象（開いていて編集できるアイテム）。無ければ null */
  private applyTarget(): AiChatFocusItem | null {
    if (this.creatingTodo() || this.applying() || this.sending()) return null;
    const focus = this.focusItem();
    return focus?.canEdit ? focus : null;
  }

  private startApply() {
    this.applyRequest?.unsubscribe();
    this.applying.set(true);
    this.error.set('');
  }

  private failApply(focus: AiChatFocusItem, err: unknown) {
    if (!this.stillFocused(focus)) return;
    this.error.set(errorMessage(err));
    this.applying.set(false);
  }

  /** 押したときのアイテムがまだ開いているか */
  private stillFocused(focus: AiChatFocusItem) {
    return isSameItem(this.focusItem(), focus);
  }

  private setSending(sending: boolean) {
    if (this.sending() === sending) return;
    this.sending.set(sending);
    this.sendingChange.emit(sending);
  }

  private currentUserId(): number | null {
    return this.auth.user()?.id ?? null;
  }

  private scope(generation = this.generation): ChatScope {
    return { generation, projectId: this.projectId(), userId: this.currentUserId() };
  }

  private stillCurrent(scope: ChatScope) {
    return sameChatScope(scope, this.scope());
  }

  setCrossProjectSearch(on: boolean) {
    this.crossProjectSearch.set(on);
    writeCrossProjectSearch(on);
  }

  /** Todo の作成は AI に校正を頼むだけなので、横断検索は使えない。チェックを残さず外す（#442） */
  setTodoMode(on: boolean) {
    this.todoMode.set(on);
    if (on) this.setCrossProjectSearch(false);
  }
}
