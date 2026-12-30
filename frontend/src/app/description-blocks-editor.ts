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
  input,
  output,
  signal,
  untracked,
  viewChild,
  viewChildren,
  ChangeDetectionStrategy,
} from '@angular/core';
import { Subscription } from 'rxjs';
import { Api, ItemAttachment } from './api';
import {
  ATTACHMENT_IMAGE_ACCEPT,
  ATTACHMENT_IMAGE_BUSY_HINT,
  imageUploadDoneMessage,
  imageUploadPlanNotice,
  attachmentMarkupKind,
} from './attachment-image';
import {
  DESCRIPTION_MAX_LEN,
  descriptionLength,
  insertEmptyBlockAt,
  mergeDescriptionBlockWithPrevious,
  normalizeDescriptionBlocks,
  parseDescriptionBlocks,
  serializeDescriptionBlocks,
  splitDescriptionBlock,
} from './description-blocks';
import {
  ImageDisplaySize,
  attachmentContentPath,
  buildAttachmentMarkupForKind,
  insertMarkupAt,
  parseDescriptionLinks,
  setAttachmentImageDisplaySize,
} from './description-link';
import { DescriptionEditMode } from './description-edit-mode';
import { hasDescriptionBlockSyntax } from './description-markdown';
import { buildDescriptionView, collectBookmarkUrls } from './description-view';
import { DescriptionRichText } from './description-rich-text';
import { loadLinkPreviews } from './link-preview';
import {
  clipboardFilesToAttach,
  filesFromDataTransfer,
  pasteLinkOverSelection,
} from './paste-content';
import { prepareAttachmentUploads } from './prepare-attachment-uploads';
import { TRIAL_NO_FILES, Trial } from './trial';
import { uploadImagesInOrder } from './upload-images-in-order';

/** 整形表示の中で、押しても編集を始めないもの（それぞれの操作がある）。 */
const RENDERED_CONTROLS = 'a, button, img, video, dialog';

const DEFAULT_LENGTH_ERROR = `説明は${DESCRIPTION_MAX_LEN}文字以内で入力してください。`;

@Component({
  selector: 'app-description-blocks-editor',
  imports: [DescriptionRichText],
  templateUrl: './description-blocks-editor.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './description-blocks-editor.css',
  host: { '(focusout)': 'editMode.leaveIfUnfocused()' },
})
export class DescriptionBlocksEditor {
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private readonly host = inject(ElementRef<HTMLElement>);
  private readonly api = inject(Api);
  protected readonly editMode = new DescriptionEditMode();
  protected readonly trial = inject(Trial);
  private readonly areas = viewChildren<ElementRef<HTMLTextAreaElement>>('blockArea');
  private readonly fileInput = viewChild<ElementRef<HTMLInputElement>>('imageFile');

  readonly value = input.required<string>();
  readonly disabled = input(false);
  /** Overridable length error (solution page uses「ソリューションは…」). */
  readonly lengthErrorMessage = input(DEFAULT_LENGTH_ERROR);
  /** When set with attachmentField, enables image upload / preview. */
  readonly itemNumber = input(0);
  readonly projectId = input<number | undefined>(undefined);
  readonly attachmentField = input<'description' | 'solution' | null>(null);
  readonly textChange = output<string>();
  readonly compositionChange = output<boolean>();
  readonly linkRequest = output<{
    blockIndex: number;
    start: number;
    end: number;
    selectedText: string;
  }>();
  /** Fired after attachment DELETE so parent can reload item bodies. */
  readonly attachmentDeleted = output<void>();
  /** Fired when focus leaves the editor (not to toolbar / another block). */
  readonly blurLeave = output<void>();
  readonly lengthError = signal('');
  readonly imageError = signal('');
  readonly imageAccept = ATTACHMENT_IMAGE_ACCEPT;
  readonly imageBusy = signal(false);
  readonly confirmDeleteId = signal<number | null>(null);
  readonly attachments = signal<ItemAttachment[]>([]);
  /** Server-copied chat images are attachments without inline Markdown. */
  readonly attachmentPreviews = computed(() => this.unreferencedPreviews('image'));
  /** Same for chat videos (shown with `<video controls>` in the attachment list). */
  readonly attachmentVideoPreviews = computed(() => this.unreferencedPreviews('video'));
  readonly blocks = signal<string[]>(['']);
  /** Insertion index for open menu; null when closed. */
  readonly insertMenuIndex = signal<number | null>(null);
  readonly linkTitles = signal<Record<string, string>>({});
  /** Description/solution editors promote bookmarks; comments use another component. */
  readonly promoteBookmarks = true;
  private uploadGuard = false;
  private deleteGuard = false;
  private linkPreviewGeneration = 0;
  private attachmentListSub?: Subscription;
  private linkPreviewSub: Subscription | null = null;
  private lastPreviewURLKey = '';
  /** Gap slots: 0..blocks.length inclusive. */
  readonly gapIndexes = computed(() => {
    const n = this.blocks().length;
    return Array.from({ length: n + 1 }, (_, i) => i);
  });

  /** Headings, lists, tasks, quotes, code and rules are rendered for the description only. */
  readonly blockSyntax = computed(() => this.attachmentField() === 'description');

  /**
   * The body has something to render: links/images or, for the description, block markup.
   * Plain text always stays in the textareas.
   */
  readonly hasRichContent = computed(() => {
    const number = this.itemNumber();
    const text = this.value();
    if (number <= 0 || text === '') return false;
    if (this.blockSyntax() && hasDescriptionBlockSyntax(text)) return true;
    return parseDescriptionLinks(text, number).some(
      (seg) =>
        seg.kind === 'link' ||
        seg.kind === 'image' ||
        seg.kind === 'video' ||
        seg.kind === 'file' ||
        seg.kind === 'item-ref',
    );
  });

  /** Rendered body and textareas are never shown together: the same text would appear twice. */
  readonly rendering = computed(
    () => this.hasRichContent() && (this.disabled() || !this.editMode.editing()),
  );

  /** When set, skip the next value() update only if it equals this string (echo). */
  private pendingEcho: string | null = null;
  /** External value() while IME composing; applied after compositionend. */
  private deferredExternalValue: string | null = null;
  private focusedIndex = 0;
  private composing = false;
  /** Pending caret restore after external blocks sync (null = none). */
  private restoreSelection: { index: number; start: number; end: number } | null = null;

  constructor() {
    effect(() => {
      const next = this.value();
      // Do not track blocks() here — local edits would re-run this effect and a
      // stale parent value would wipe inserts before the echo arrives (#243).
      const current = untracked(() => serializeDescriptionBlocks(this.blocks()));
      // 1: pendingEcho match
      if (this.pendingEcho !== null && next === this.pendingEcho) {
        this.pendingEcho = null;
        return;
      }
      // 2: same serialized body
      if (next === current) {
        this.pendingEcho = null;
        return;
      }
      // 3: defer while IME composing (card switch uses the itemNumber effect instead)
      if (this.composing) {
        this.deferredExternalValue = next;
        this.pendingEcho = null;
        return;
      }
      // 4: external body change
      this.pendingEcho = null;
      this.deferredExternalValue = null;
      this.applyExternalValue(next);
    });
    effect(() => {
      // Keep textarea DOM in sync without always rewriting focused caret (#243).
      this.blocks();
      this.syncDomSoon();
    });
    effect(() => {
      // Card switch only (itemNumber): end IME, drop restore/deferred, apply value now.
      // Same-item value() updates stay in the value() effect above.
      this.itemNumber();
      untracked(() => this.cancelComposition());
      this.restoreSelection = null;
      this.deferredExternalValue = null;
      this.pendingEcho = null;
      const next = untracked(() => this.value());
      const current = untracked(() => serializeDescriptionBlocks(this.blocks()));
      if (next !== current) this.applyExternalValue(next);
    });
    effect(() => {
      this.itemNumber();
      this.projectId();
      untracked(() => {
        this.stopEditing();
        this.focusedIndex = Math.max(0, this.focusedAreaIndex());
      });
    });
    effect(() => {
      if (this.disabled()) untracked(() => this.stopEditing());
    });
    effect(() => {
      this.attachments.set([]);
      this.reloadAttachments();
    });
    effect(() => {
      const number = this.itemNumber();
      const text = this.value();
      this.refreshLinkPreviews(number, text);
    });
    this.destroyRef.onDestroy(() => {
      this.attachmentListSub?.unsubscribe();
      this.linkPreviewSub?.unsubscribe();
      this.linkPreviewSub = null;
    });
  }

  private focusedAreaIndex(): number {
    return this.areas().findIndex((ref) => ref.nativeElement === document.activeElement);
  }

  /** Leave edit mode without waiting for blur, which may never reach a removed textarea. */
  private stopEditing(): void {
    this.editMode.end();
    this.cancelComposition();
  }

  /** Drop the unconfirmed IME text and apply the external value deferred meanwhile. */
  private cancelComposition(): void {
    if (!this.composing) return;
    this.composing = false;
    this.compositionChange.emit(false);
    const deferred = this.deferredExternalValue;
    this.deferredExternalValue = null;
    if (deferred !== null) this.applyExternalValue(deferred);
    // The textareas of a plain body stay, still holding the unconfirmed text.
    this.writeTextareaValuesFromBlocks({ force: true });
  }

  /** Snapshot caret on the actually focused textarea, if any. */
  private captureRestoreSelection(): void {
    const areas = this.areas();
    for (let i = 0; i < areas.length; i++) {
      const el = areas[i]?.nativeElement;
      if (!el || document.activeElement !== el) continue;
      this.restoreSelection = {
        index: i,
        start: el.selectionStart ?? 0,
        end: el.selectionEnd ?? 0,
      };
      return;
    }
    this.restoreSelection = null;
  }

  /**
   * Apply a parent value that differs from current blocks (not an echo).
   * The blocks() effect calls syncDomSoon for DOM.
   */
  private applyExternalValue(next: string): void {
    this.captureRestoreSelection();
    this.blocks.set(parseDescriptionBlocks(next));
    this.lengthError.set('');
    this.closeInsertMenu();
    // The focused textarea may be gone, and its focusout is not guaranteed.
    this.editMode.leaveIfUnfocused();
  }

  private refreshLinkPreviews(itemNumber: number, text: string): void {
    this.linkPreviewSub?.unsubscribe();
    this.linkPreviewSub = null;
    const generation = ++this.linkPreviewGeneration;
    // Description/solution editors always pass itemNumber>0; comments use a different component.
    if (itemNumber <= 0 || text === '') {
      this.lastPreviewURLKey = '';
      this.linkTitles.set({});
      return;
    }
    const view = buildDescriptionView(text, itemNumber, this.blockSyntax(), {
      promoteBookmarks: this.promoteBookmarks,
    });
    const urls = collectBookmarkUrls(view);
    if (urls.length === 0) {
      this.lastPreviewURLKey = '';
      this.linkTitles.set({});
      return;
    }
    const urlKey = urls.slice().sort().join('\0');
    if (urlKey === this.lastPreviewURLKey && Object.keys(this.linkTitles()).length > 0) {
      return;
    }
    this.lastPreviewURLKey = urlKey;
    this.linkPreviewSub = loadLinkPreviews(this.api, urls).subscribe({
      next: (titles) => {
        if (generation !== this.linkPreviewGeneration) return;
        this.linkTitles.set(titles);
      },
    });
  }

  /** Description attachments of `kind` whose markup is not in the body yet, id → project-scoped path. */
  private unreferencedPreviews(kind: 'image' | 'video'): Map<number, string> {
    const paths = new Map<number, string>();
    const number = this.itemNumber();
    const project = this.projectId();
    if (this.attachmentField() !== 'description' || number <= 0 || !project) return paths;
    for (const a of this.attachments()) {
      if (a.field === 'description' && attachmentMarkupKind(a.contentType) === kind) {
        paths.set(a.id, attachmentContentPath(number, a.id) + '?projectId=' + project);
      }
    }
    if (paths.size) {
      for (const segment of parseDescriptionLinks(this.value(), number)) {
        if (segment.kind === kind) paths.delete(segment.attachmentId);
      }
    }
    return paths;
  }

  private reloadAttachments(): void {
    this.attachmentListSub?.unsubscribe();
    if (this.destroyRef.destroyed) return;
    const number = this.itemNumber();
    if (number <= 0) return;
    this.attachmentListSub = this.api.listAttachments(number, this.projectId()).subscribe({
      next: (list) => this.attachments.set(list),
      error: () => this.attachments.set([]),
    });
  }

  @HostListener('document:click', ['$event'])
  onDocumentClick(event: MouseEvent): void {
    if (this.insertMenuIndex() === null) return;
    const t = event.target as Node | null;
    if (t && this.host.nativeElement.contains(t)) return;
    this.closeInsertMenu();
  }

  /** Apply serialized text from outside (e.g. link insert) without waiting on value echo. */
  syncFromSerialized(text: string): void {
    this.pendingEcho = text;
    this.deferredExternalValue = null;
    this.captureRestoreSelection();
    this.blocks.set(parseDescriptionBlocks(text));
    this.lengthError.set('');
  }

  /** Show the textareas and focus one (the last one when `blockIndex` no longer exists). */
  focusBlock(blockIndex: number, caret: number): void {
    this.editMode.begin();
    afterNextRender(
      () => {
        this.syncTextareaDom();
        const areas = this.areas();
        const el = areas[Math.min(blockIndex, areas.length - 1)]?.nativeElement;
        if (!el) return;
        el.focus();
        const at = Math.max(0, Math.min(caret, el.value.length));
        el.setSelectionRange(at, at);
        this.resize(el);
      },
      { injector: this.injector },
    );
  }

  startEditing(): void {
    if (this.disabled()) return;
    this.focusBlock(this.focusedIndex, Number.MAX_SAFE_INTEGER);
  }

  /**
   * Call after closing a dialog. The focus was on a button that is gone, so no focusout would
   * ever end the edit: hand the focus back while editing.
   */
  resumeEditing(): void {
    if (this.disabled() || !this.editMode.editing()) return;
    const caret = this.areas()[this.focusedIndex]?.nativeElement.selectionEnd;
    this.focusBlock(this.focusedIndex, caret ?? Number.MAX_SAFE_INTEGER);
  }

  onRenderedClick(event: MouseEvent): void {
    if ((event.target as Element).closest(RENDERED_CONTROLS)) return;
    if (document.getSelection()?.isCollapsed === false) return;
    this.startEditing();
  }

  onFocus(index: number): void {
    this.focusedIndex = index;
    this.editMode.begin();
  }

  onInput(index: number, event: Event): void {
    // Focus may have stayed here through an item switch, which ended the edit.
    this.editMode.begin();
    // Match Angular DefaultValueAccessor: do not push to the form mid-IME (composition).
    if (this.composing) return;
    // Drop pending external caret restore — user input owns the caret now.
    this.restoreSelection = null;
    const el = event.target as HTMLTextAreaElement;
    const next = [...this.blocks()];
    next[index] = el.value;
    const normalized = normalizeDescriptionBlocks(next);
    if (descriptionLength(serializeDescriptionBlocks(normalized)) > DESCRIPTION_MAX_LEN) {
      this.lengthError.set(this.lengthErrorMessage());
      el.value = this.blocks()[index] ?? '';
      this.resize(el);
      return;
    }
    this.lengthError.set('');
    const structureChanged =
      normalized.length !== next.length || normalized.some((b, i) => b !== next[i]);
    if (structureChanged) this.closeInsertMenu();
    this.blocks.set(normalized);
    this.emitText();
    if (structureChanged) {
      // Paste introduced newlines — refocus the block that absorbed the caret roughly.
      this.focusBlock(Math.min(index, normalized.length - 1), 0);
    } else {
      this.resize(el);
    }
  }

  onKeydown(index: number, event: KeyboardEvent): void {
    if (
      (event.key === 'Enter' || event.key === 'Backspace') &&
      (this.composing || event.isComposing || event.keyCode === 229)
    ) {
      return;
    }
    // 画像のアップロード・削除の間（imageBusy）は、挿入位置がずれないように本文の構造を変えない。
    if (this.imageBusy() && (event.key === 'Enter' || event.key === 'Backspace')) {
      event.preventDefault();
      return;
    }
    if (event.key === 'Enter') {
      event.preventDefault();
      const el = event.target as HTMLTextAreaElement;
      const caret = el.selectionStart ?? 0;
      const split = splitDescriptionBlock(this.blocks(), index, caret);
      if (!split) {
        this.lengthError.set(this.lengthErrorMessage());
        return;
      }
      this.lengthError.set('');
      this.closeInsertMenu();
      this.blocks.set(split);
      this.emitText();
      this.focusBlock(index + 1, 0);
      return;
    }
    if (event.key === 'Backspace') {
      const el = event.target as HTMLTextAreaElement;
      if ((el.selectionStart ?? 0) !== 0 || (el.selectionEnd ?? 0) !== 0) return;
      const merged = mergeDescriptionBlockWithPrevious(this.blocks(), index);
      if (!merged) return;
      event.preventDefault();
      this.lengthError.set('');
      this.closeInsertMenu();
      this.blocks.set(merged.blocks);
      this.emitText();
      this.focusBlock(index - 1, merged.caret);
    }
  }

  onComposition(start: boolean): void {
    this.composing = start;
    this.compositionChange.emit(start);
    if (start) {
      this.restoreSelection = null;
      return;
    }
    this.flushCompositionEnd();
  }

  /** Confirm DOM → blocks after IME, then apply any deferred external value. */
  private flushCompositionEnd(): void {
    const next = this.areas().map((ref) => ref.nativeElement.value);
    const normalized = normalizeDescriptionBlocks(next.length ? next : this.blocks());
    if (descriptionLength(serializeDescriptionBlocks(normalized)) > DESCRIPTION_MAX_LEN) {
      this.lengthError.set(this.lengthErrorMessage());
      this.writeTextareaValuesFromBlocks({ force: true });
      this.applyDeferredExternalAfterComposition();
      return;
    }
    this.lengthError.set('');
    this.blocks.set(normalized);
    this.emitText();
    this.applyDeferredExternalAfterComposition();
  }

  private applyDeferredExternalAfterComposition(): void {
    const deferred = this.deferredExternalValue;
    if (deferred === null) return;
    this.deferredExternalValue = null;
    if (deferred === serializeDescriptionBlocks(this.blocks())) return;
    this.applyExternalValue(deferred);
    // Parent may have been overwritten by the local emitText above; push deferred.
    this.emitText();
  }

  onBlur(event: FocusEvent): void {
    const next = event.relatedTarget as HTMLElement | null;
    if (next?.closest('.blocks-editor, .description-link-dialog')) return;
    this.blurLeave.emit();
  }

  requestLink(): void {
    const index = this.focusedIndex;
    const el = this.areas().at(index)?.nativeElement;
    if (!el || this.disabled() || this.imageBusy()) return;
    const start = el.selectionStart ?? 0;
    const end = el.selectionEnd ?? 0;
    this.linkRequest.emit({
      blockIndex: index,
      start,
      end,
      selectedText: el.value.slice(start, end),
    });
  }

  onGapPointerDown(event: MouseEvent): void {
    event.preventDefault();
  }

  openInsertMenu(index: number, event?: MouseEvent): void {
    event?.stopPropagation();
    if (this.disabled() || this.imageBusy()) return;
    if (this.insertMenuIndex() === index) {
      this.closeInsertMenu();
      return;
    }
    this.insertMenuIndex.set(index);
  }

  closeInsertMenu(): void {
    this.insertMenuIndex.set(null);
  }

  gapAriaLabel(index: number): string {
    if (index === 0) return 'ブロックを挿入（先頭）';
    if (index >= this.blocks().length) return 'ブロックを挿入（末尾）';
    return `ブロックを挿入（${index + 1}番目の前）`;
  }

  insertTextAtMenu(): void {
    this.insertEmptyFromMenu(false);
  }

  insertLinkAtMenu(): void {
    this.insertEmptyFromMenu(true);
  }

  imagesEnabled(): boolean {
    return this.itemNumber() > 0 && this.attachmentField() != null && !this.disabled();
  }

  pickImage(): void {
    if (!this.imagesEnabled() || this.imageBusy() || this.uploadGuard) return;
    this.fileInput()?.nativeElement.click();
  }

  onImageFileChange(event: Event): void {
    const input = event.target as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = '';
    if (files.length) this.uploadImages(files);
  }

  onDragOver(event: DragEvent): void {
    if (!this.imagesEnabled()) return;
    event.preventDefault();
  }

  onDrop(event: DragEvent): void {
    if (!this.imagesEnabled()) return;
    event.preventDefault();
    const files = filesFromDataTransfer(event.dataTransfer);
    if (files.length) this.uploadImages(files);
  }

  /**
   * 貼り付け: 画像ならアップロードして本文へ入れ、選択した文字への URL ならリンクにする。
   * どちらでもなければ、ブラウザの通常の貼り付けに任せる。
   */
  onPaste(index: number, event: ClipboardEvent): void {
    if (this.disabled()) return;
    this.editMode.begin();
    const dt = event.clipboardData;
    if (!dt) return;
    const files = clipboardFilesToAttach(dt);
    if (files.length) {
      if (!this.imagesEnabled()) return;
      event.preventDefault();
      this.focusedIndex = index;
      this.uploadImages(files);
      return;
    }
    const el = event.target as HTMLTextAreaElement;
    const block = this.blocks()[index] ?? '';
    // 変換中などで入力欄と手元の本文がずれていたら、位置が合わないので通常の貼り付けに任せる。
    if (this.composing || el.value !== block) return;
    // 画像のアップロード・削除の間は本文を変えない（入力欄は読み取り専用なので、通常の貼り付けも入らない）。
    if (this.imageBusy()) return;
    const others =
      descriptionLength(serializeDescriptionBlocks(this.blocks())) - descriptionLength(block);
    const result = pasteLinkOverSelection(
      block,
      el.selectionStart ?? 0,
      el.selectionEnd ?? 0,
      dt.getData('text/plain').trim(),
      DESCRIPTION_MAX_LEN - others,
    );
    if (result.kind === 'default') return;
    event.preventDefault();
    if (result.kind === 'error') {
      this.lengthError.set(this.lengthErrorMessage());
      return;
    }
    this.lengthError.set('');
    this.replaceBlockText(index, result.text, result.caret);
  }

  /** 画像を 1 件ずつ順にアップロードし、成功するたびにキャレットの位置へ入れる。 */
  uploadImages(files: readonly File[]): Promise<void> {
    if (!this.imagesEnabled()) return Promise.resolve();
    if (this.trial.active()) {
      this.imageError.set(TRIAL_NO_FILES);
      return Promise.resolve();
    }
    if (this.imageBusy() || this.uploadGuard) {
      // 黙って捨てない（貼り付け・ドロップは既定の動作を止めているので、何も起きないように見える）。
      this.imageError.set(ATTACHMENT_IMAGE_BUSY_HINT);
      return Promise.resolve();
    }
    const field = this.attachmentField();
    const number = this.itemNumber();
    if (!field || number <= 0) return Promise.resolve();
    const projectId = this.projectId();
    this.uploadGuard = true;
    this.imageBusy.set(true);
    this.imageError.set('');
    return this.uploadImagesAfterPrepare(files, field, number, projectId);
  }

  private async uploadImagesAfterPrepare(
    files: readonly File[],
    field: 'description' | 'solution',
    number: number,
    projectId: number | undefined,
  ): Promise<void> {
    // 縮小のあいだにキャレットが動いても、開始時点の挿入位置を使う。
    const index = this.focusedIndex;
    const el = this.areas().at(index)?.nativeElement;
    const start = el?.selectionStart ?? this.blocks()[index]?.length ?? 0;
    const end = el?.selectionEnd ?? start;
    let caret = { start, end };
    const plan = await prepareAttachmentUploads(files);
    if (!plan.accepted.length) {
      this.finishUpload();
      this.imageError.set(imageUploadPlanNotice(plan));
      return;
    }
    let stopError = '';
    // 待っている間に別のアイテムへ切り替わった・画面を離れたら、その本文にも文言にも触れない。
    const stillSameItem = () =>
      !this.destroyRef.destroyed &&
      this.itemNumber() === number &&
      this.attachmentField() === field &&
      this.projectId() === projectId;
    await new Promise<void>((resolve) => {
      uploadImagesInOrder({
        files: plan.accepted,
        upload: (file) => this.api.uploadAttachment(number, file, field, projectId),
        onUploaded: (att, file) => {
          if (!stillSameItem()) return 'stop';
          this.reloadAttachments();
          const markup = buildAttachmentMarkupForKind(
            attachmentMarkupKind(att.contentType || file.type),
            number,
            att.id,
            att.originalName || file.name,
          );
          const inserted = this.insertIntoBlock(index, caret.start, caret.end, markup);
          if (!inserted) {
            stopError = this.lengthErrorMessage();
            return 'stop';
          }
          caret = { start: inserted.caret, end: inserted.caret };
          return 'continue';
        },
        onDone: (outcome) => {
          // 忙しい状態は、切り替えの後でも必ず解く。文言は、始めたときのアイテムのままのときだけ出す
          // （失敗のときは onUploaded を通らないので、ここで見直す）。
          this.finishUpload();
          if (stillSameItem()) {
            this.imageError.set(imageUploadDoneMessage(outcome, plan, stopError));
          }
          resolve();
        },
      });
    });
  }

  private finishUpload(): void {
    this.uploadGuard = false;
    this.imageBusy.set(false);
    if (this.destroyRef.destroyed) return;
    // アップロード中に無効になった「添付」からは focusout が届かない。挿入の後のフォーカスが済んでから判定する。
    afterNextRender(() => this.editMode.leaveIfUnfocused(), { injector: this.injector });
  }

  /**
   * ブロックの `start..end` を `markup` に置き換えて通知し、キャレットを直後へ移す。
   * 説明全体が上限を超えるなら何もせず null。
   */
  private insertIntoBlock(
    index: number,
    start: number,
    end: number,
    markup: string,
  ): { caret: number } | null {
    const blocks = this.blocks();
    const at = Math.min(index, blocks.length - 1);
    const block = blocks[at] ?? '';
    const others = descriptionLength(serializeDescriptionBlocks(blocks)) - descriptionLength(block);
    const inserted = insertMarkupAt(block, start, end, markup, DESCRIPTION_MAX_LEN - others);
    if (!inserted) return null;
    this.replaceBlockText(at, inserted.text, inserted.caret);
    return { caret: inserted.caret };
  }

  /** ブロックの本文を差し替えて通知し、キャレットを `caret` へ移す（編集中でない・別の欄へ移っていたら、フォーカスは奪わない）。 */
  private replaceBlockText(index: number, text: string, caret: number): void {
    const next = [...this.blocks()];
    next[index] = text;
    this.blocks.set(normalizeDescriptionBlocks(next));
    this.emitText();
    if (!this.editMode.editing()) return;
    const active = document.activeElement;
    if (!active || active === document.body || this.host.nativeElement.contains(active)) {
      this.focusBlock(index, caret);
    }
  }

  requestDeleteImage(attachmentId: number): void {
    if (this.deleteGuard || this.imageBusy() || this.confirmDeleteId() != null) return;
    this.confirmDeleteId.set(attachmentId);
  }

  cancelDeleteImage(): void {
    this.closeDeleteConfirm();
  }

  private closeDeleteConfirm(): void {
    this.confirmDeleteId.set(null);
    this.resumeEditing();
  }

  confirmDeleteImage(event?: MouseEvent | KeyboardEvent): void {
    if (event instanceof MouseEvent && event.detail > 1) return;
    if (event instanceof KeyboardEvent && event.repeat) return;
    const id = this.confirmDeleteId();
    if (id == null || this.deleteGuard || this.imageBusy()) return;
    const number = this.itemNumber();
    if (number <= 0) return;
    this.deleteGuard = true;
    this.imageBusy.set(true);
    this.api.deleteAttachment(number, id, this.projectId()).subscribe({
      next: () => {
        this.deleteGuard = false;
        this.imageBusy.set(false);
        this.closeDeleteConfirm();
        this.reloadAttachments();
        this.attachmentDeleted.emit();
      },
      error: () => {
        this.deleteGuard = false;
        this.imageBusy.set(false);
        this.imageError.set('添付の削除に失敗しました。');
        this.closeDeleteConfirm();
      },
    });
  }

  private insertEmptyFromMenu(openLink: boolean): void {
    const index = this.insertMenuIndex();
    if (index === null || this.disabled() || this.imageBusy()) return;
    const next = insertEmptyBlockAt(this.blocks(), index);
    this.closeInsertMenu();
    if (!next) {
      this.lengthError.set(this.lengthErrorMessage());
      return;
    }
    this.lengthError.set('');
    this.blocks.set(next);
    this.emitText();
    this.focusedIndex = index;
    if (openLink) {
      this.linkRequest.emit({
        blockIndex: index,
        start: 0,
        end: 0,
        selectedText: '',
      });
    }
    this.focusBlock(index, 0);
  }

  onImageDisplaySize(ev: { attachmentId: number; size: ImageDisplaySize }): void {
    if (!this.imagesEnabled() || this.itemNumber() <= 0) return;
    const next = setAttachmentImageDisplaySize(
      this.value(),
      this.itemNumber(),
      ev.attachmentId,
      ev.size,
    );
    if (next === this.value()) return;
    this.pendingEcho = next;
    this.blocks.set(parseDescriptionBlocks(next));
    this.textChange.emit(next);
  }

  private emitText(): void {
    const text = serializeDescriptionBlocks(this.blocks());
    this.pendingEcho = text;
    this.textChange.emit(text);
  }

  private resize(el: HTMLTextAreaElement): void {
    el.style.height = 'auto';
    el.style.height = `${el.scrollHeight}px`;
  }

  /**
   * Write blocks → textarea DOM only when unfocused or content differs
   * (unless `force`). Avoids [value] rebinding that resets mid-string carets (#243).
   */
  private writeTextareaValuesFromBlocks(opts?: { force?: boolean }): void {
    const force = opts?.force === true;
    const blocks = this.blocks();
    const areas = this.areas();
    for (let i = 0; i < areas.length; i++) {
      const el = areas[i]?.nativeElement;
      if (!el) continue;
      const next = blocks[i] ?? '';
      const focused = document.activeElement === el;
      if (!force && focused && el.value === next) continue;
      if (!force && !focused && el.value === next) {
        this.resize(el);
        continue;
      }
      el.value = next;
      this.resize(el);
    }
  }

  private restorePendingSelection(): void {
    const restore = this.restoreSelection;
    if (!restore) return;
    this.restoreSelection = null;
    const blocks = this.blocks();
    const areas = this.areas();
    const maxIndex = Math.max(0, blocks.length - 1);
    const index = Math.max(0, Math.min(restore.index, maxIndex));
    const el = areas.at(index)?.nativeElement;
    if (!el || !el.isConnected) return;
    const len = el.value.length;
    const start = Math.max(0, Math.min(restore.start, len));
    const end = Math.max(0, Math.min(restore.end, len));
    // Do not steal focus if the user moved elsewhere before sync ran.
    if (document.activeElement !== el) return;
    el.setSelectionRange(start, end);
    this.focusedIndex = index;
  }

  private syncTextareaDom(): void {
    this.writeTextareaValuesFromBlocks();
    this.restorePendingSelection();
  }

  private syncDomSoon(): void {
    // ViewChildren ready → sync now; otherwise wait one render.
    if (this.areas().length > 0) {
      this.syncTextareaDom();
      return;
    }
    afterNextRender(() => this.syncTextareaDom(), { injector: this.injector });
  }
}
