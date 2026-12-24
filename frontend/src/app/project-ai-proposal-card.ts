import {
  Component,
  computed,
  DestroyRef,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  ChangeDetectionStrategy,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api, ProjectAIProposal, ProjectAIProposalUpdate, type RecurringRule } from './api';
import { conflictBody, errorMessage, isNotFound } from './api-error';
import { AuthSession } from './auth-session';
import { ItemTemplateCreatePanel } from './item-template-create-panel';
import { ItemTemplatesCreateSession } from './item-templates-create-session';
import type { Item } from './models';
import { sameChatScope, type ChatScope } from './project-ai-chat-rules';
import { diffLines } from './project-ai-proposal-diff';
import {
  applyLabel,
  attachImagesFailureMessage,
  checkBlockReason,
  createdRecurringSuffix,
  createdRecurringUnrecordedMessage,
  createdUnrecordedMessage,
  createdSuffix,
  diffBase,
  dismissLabel,
  ItemCheck,
  loadFailureMessage,
  proposalAppliesRecurring,
  proposalCopy,
  proposalHeading,
  proposalItemRequest,
  proposalPrecheck,
  proposalRecurringRequest,
  proposalTargetsItem,
  recurringActiveBlockReason,
  recurringSetEnabledStale,
  resolveItemCreateFields,
} from './project-ai-proposal-rules';
import { attachProposalChatImages } from './project-ai-proposal-chat-images';
import {
  ProposalUndoSlot,
  snapshotAfterCreate,
  snapshotAfterRecurringCreate,
  snapshotBeforeClaim,
  snapshotBeforeRecurringSetEnabled,
} from './project-ai-proposal-undo';
import { ProjectSession } from './project-session';

/** 要求を出したときの、プロジェクト・ユーザー・世代（L-571）。比べ方はチャットと同じ */
type CardScope = ChatScope;

/** 進め方の途中で止まった（プロジェクト・ユーザー・提案が変わった） */
class Stopped extends Error {}

/**
 * AI の提案 1 件。適用は、提案の確保（pending → applied）→ 既存のアイテムの API → 結果、の順。
 * 既存の API が失敗したら、確保を戻す（release）。本体の変更は利用者自身の権限で行う。
 */
@Component({
  selector: 'app-project-ai-proposal-card',
  imports: [RouterLink, ItemTemplateCreatePanel],
  providers: [ItemTemplatesCreateSession],
  templateUrl: './project-ai-proposal-card.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './project-ai-proposal-card.css',
})
export class ProjectAiProposalCard {
  readonly proposal = input.required<ProjectAIProposal>();
  readonly projectId = input.required<number>();
  /** 即時適用成功時に共有する Undo スロット（親が渡す。無ければ Undo なし） */
  readonly undoSlot = input<ProposalUndoSlot | null>(null);
  /** 提案の状態が変わった（サーバーが返した提案） */
  readonly changed = output<ProjectAIProposal>();
  /** 適用でアイテムが変わった（3 種類とも、本体の API が成功したとき） */
  readonly itemsChanged = output<void>();

  private readonly api = inject(Api);
  private readonly auth = inject(AuthSession);
  private readonly projectSession = inject(ProjectSession);
  readonly itemTemplates = inject(ItemTemplatesCreateSession);
  private generation = 0;
  /** 破棄された後は、応答が来ても何もしない（出力も出さない） */
  private destroyed = false;

  readonly check = signal<ItemCheck>({ kind: 'none' });
  /** 適用の直前に読んで、説明が変わっていたと分かった（以後は適用できない） */
  readonly stale = signal(false);
  readonly busy = signal(false);
  /** panel の WritableSignal 契約用（適用中も立てる） */
  readonly saving = this.busy;
  readonly status = signal('');
  readonly failure = signal('');
  readonly draftTitle = signal('');
  readonly draftDescription = signal('');

  readonly heading = computed(() => {
    const p = this.proposal();
    if (p.kind === 'item_create' && this.pending()) {
      const t = this.draftTitle();
      return t ? `アイテム作成: ${t}` : proposalHeading(p);
    }
    return proposalHeading(p);
  });
  readonly applyLabel = computed(() => applyLabel(this.proposal()));
  readonly dismissLabel = computed(() => dismissLabel(this.proposal()));
  readonly pending = computed(() => this.proposal().state === 'pending');
  readonly blockReason = computed(() => {
    if (!this.pending()) return null;
    const p = this.proposal();
    if (proposalAppliesRecurring(p)) {
      const activeReason = recurringActiveBlockReason(
        this.projectId(),
        this.projectSession.activeId(),
      );
      if (activeReason) return activeReason;
    }
    return checkBlockReason(p, this.check());
  });
  readonly diff = computed(() => {
    const p = this.proposal();
    if (p.kind !== 'description_edit') return [];
    // 適用済み・破棄は、提案のときの説明との差分を出す（今の説明は関係ない）
    const base = this.pending() ? diffBase(p, this.check()) : (p.baseDescription ?? '');
    return diffLines(base, p.description ?? '');
  });
  readonly resultMessage = computed(() => {
    const p = this.proposal();
    if (p.state === 'dismissed') return proposalCopy.dismissed;
    if (p.state !== 'applied') return '';
    // 作成した番号は、テンプレートがリンクにして前に置く
    if (p.kind === 'item_create' && p.createdItemNumber != null) return createdSuffix;
    if (p.kind === 'recurring_create' && p.createdRecurringRuleId != null) {
      return createdRecurringSuffix;
    }
    if (p.kind === 'column_create') return proposalCopy.columnCreated;
    return proposalCopy.applied;
  });

  /** 対象（提案・プロジェクト・ユーザー）が変わったときだけ変わる */
  private readonly targetKey = computed(
    () => `${this.proposal().id}:${this.projectId()}:${this.auth.user()?.id ?? ''}`,
  );

  /** item_create のときだけ targetKey（state は含めない）。それ以外は空で session を捨てる */
  private readonly itemCreateSessionKey = computed(() =>
    this.proposal().kind === 'item_create' ? this.targetKey() : '',
  );

  constructor() {
    inject(DestroyRef).onDestroy(() => (this.destroyed = true));
    // 表示した（または対象・プロジェクト・ユーザーが変わった）ときに、対象のアイテムを読む
    // 状態の変化（確保・解放）では読み直さない: 読み直すと世代が変わり、進行中の適用が止まる
    effect(() => {
      this.targetKey();
      untracked(() => this.loadTarget(this.proposal(), this.projectId()));
    });
    // 提案 id・プロジェクト・ユーザーが変わったときだけテンプレ初期化（pending↔applied では消さない）
    effect(() => {
      const key = this.itemCreateSessionKey();
      untracked(() => {
        if (!key) {
          this.draftTitle.set('');
          this.draftDescription.set('');
          this.itemTemplates.resetSelection();
          return;
        }
        const p = this.proposal();
        const projectId = this.projectId();
        if (p.kind !== 'item_create') return;
        const next = resolveItemCreateFields(p, null, [], { title: '', description: '' });
        this.draftTitle.set(next.title);
        this.draftDescription.set(next.description);
        this.itemTemplates.resetSelection();
        this.itemTemplates.load(projectId);
      });
    });
    // selectedId / list を読んで、選択解除（削除含む）や一覧変化で draft を同期する
    effect(() => {
      if (!this.itemCreateSessionKey()) return;
      this.itemTemplates.selectedId();
      this.itemTemplates.list();
      untracked(() => this.syncCreateDraftFromSession());
    });
  }

  /** panel の (applied)。board と違い「なし」は空にせず提案原文へ戻すため session から再解決する */
  onItemTemplateApplied(_fields: { title: string; description: string }) {
    this.syncCreateDraftFromSession();
  }

  private syncCreateDraftFromSession() {
    if (this.proposal().kind !== 'item_create') return;
    const next = this.resolveCreateFields(this.itemTemplates.appliedFields());
    this.draftTitle.set(next.title);
    this.draftDescription.set(next.description);
  }

  private resolveCreateFields(candidate: { title: string; description: string }) {
    return resolveItemCreateFields(
      this.proposal(),
      this.itemTemplates.selectedId(),
      this.itemTemplates.list().map((t) => t.id),
      candidate,
    );
  }

  private scope(): CardScope {
    return {
      generation: this.generation,
      projectId: this.projectId(),
      userId: this.auth.user()?.id ?? null,
    };
  }

  /** 進めてよいか（判断は純粋な sameChatScope）。違えば Stopped で以降の要求を出さない */
  private ensureCurrent(scope: CardScope) {
    if (!this.sameScope(scope)) throw new Stopped();
  }

  private loadTarget(p: ProjectAIProposal, projectId: number) {
    this.generation++;
    this.stale.set(false);
    this.busy.set(false);
    this.status.set('');
    this.failure.set('');
    if (p.state !== 'pending' || !proposalTargetsItem(p)) {
      this.check.set({ kind: 'none' });
      return;
    }
    const scope = this.scope();
    this.check.set({ kind: 'loading' });
    this.api.itemByNumber(p.itemNumber!, projectId).subscribe({
      next: (item) => {
        if (this.sameScope(scope)) this.check.set({ kind: 'loaded', item });
      },
      error: (err) => {
        if (this.sameScope(scope))
          this.check.set({ kind: 'failed', message: loadFailureMessage(err) });
      },
    });
  }

  private sameScope(scope: CardScope): boolean {
    return !this.destroyed && sameChatScope(scope, this.scope());
  }

  async apply() {
    await this.runApply({ proposalFieldsOnly: false });
  }

  /** 親（onDone）からの即時適用。テンプレ／draft を無視して提案フィールドで create する */
  async applyFromAuto(): Promise<boolean> {
    return this.runApply({ proposalFieldsOnly: true });
  }

  private async runApply(opts: { proposalFieldsOnly: boolean }): Promise<boolean> {
    if (this.busy() || !this.pending() || this.blockReason() || this.stale()) return false;
    const p = this.proposal();
    const scope = this.scope();
    this.busy.set(true);
    this.failure.set('');
    this.status.set(proposalCopy.applying);
    let ok = false;
    try {
      ok = await this.applyProposal(p, scope, opts);
    } catch (err) {
      if (err instanceof Stopped) return false;
      throw err;
    } finally {
      if (this.sameScope(scope)) {
        this.busy.set(false);
        if (this.status() === proposalCopy.applying) this.status.set('');
      }
    }
    return ok;
  }

  private async applyProposal(
    p: ProjectAIProposal,
    scope: CardScope,
    opts: { proposalFieldsOnly: boolean },
  ): Promise<boolean> {
    if (proposalAppliesRecurring(p)) {
      return this.applyRecurringProposal(p, scope, opts);
    }
    if (p.kind === 'column_create') return this.applyColumnProposal(p, scope);
    // 1. 対象を読み直して確かめる（作成は対象が無い）。表示時に読んだ item は使わない（L-018）
    let item: Item | null = null;
    if (proposalTargetsItem(p)) {
      try {
        item = await firstValueFrom(this.api.itemByNumber(p.itemNumber!, scope.projectId));
      } catch (err) {
        this.ensureCurrent(scope);
        this.failure.set(loadFailureMessage(err));
        return false;
      }
      this.ensureCurrent(scope);
      this.check.set({ kind: 'loaded', item });
      const pre = proposalPrecheck(p, item);
      if (pre.kind === 'stale') {
        this.stale.set(true);
        this.failure.set(pre.message);
        return false;
      }
      if (pre.kind === 'blocked') {
        this.failure.set(pre.message);
        return false;
      }
    }
    // Undo 理由は即時適用（auto）のみ。手動 apply では snap 計算もスロットも触らない。
    const recordUndo = opts.proposalFieldsOnly;
    const undoSlot = recordUndo ? this.undoSlot() : undefined;
    const undoEpoch = undoSlot?.epoch();
    const beforeSnap =
      recordUndo && undoSlot && proposalTargetsItem(p)
        ? snapshotBeforeClaim(p, item, scope.projectId)
        : null;
    // 2. 確保（pending → applied）。409 は、ほかで処理済み
    if (!(await this.updateState(p, scope, { state: 'applied' }))) return false;
    // 3. 本体（既存の API を利用者の権限で）
    let created: Item | null = null;
    try {
      created = await this.applyToItem(p, item, scope.projectId, opts.proposalFieldsOnly);
    } catch (err) {
      this.ensureCurrent(scope);
      await this.release(p, scope, errorMessage(err));
      return false;
    }
    // 変更は済んでいる。カードが破棄されても取り消せるよう、中断の確認より先に記録する
    if (undoSlot && undoSlot.epoch() === undoEpoch) {
      if (p.kind === 'item_create' && created) {
        undoSlot.set(snapshotAfterCreate(scope.projectId, created));
      } else if (beforeSnap) {
        undoSlot.set(beforeSnap);
      }
    }
    this.ensureCurrent(scope);
    // 3b. item_create: attach chat images after create, before recording createdItemNumber.
    if (p.kind === 'item_create' && created) {
      const total = p.sourceImageIds?.length ?? 0;
      if (total > 0) {
        const { failed, reason } = await attachProposalChatImages(
          this.api,
          scope.projectId,
          created.number,
          p.sourceImageIds,
        );
        const attachMsg = attachImagesFailureMessage(failed, total, reason);
        if (attachMsg) this.failure.set(attachMsg);
        this.ensureCurrent(scope);
      }
    }
    this.itemsChanged.emit();
    // 4. 作成は結果を記録する。失敗しても release しない（もう一度作らない）
    if (p.kind === 'item_create' && created) {
      try {
        const recorded = await firstValueFrom(
          this.api.updateProjectAIProposal(scope.projectId, p.id, {
            state: 'applied',
            createdItemNumber: created.number,
          }),
        );
        this.ensureCurrent(scope);
        this.changed.emit(recorded);
      } catch {
        this.ensureCurrent(scope);
        this.status.set(createdUnrecordedMessage(created.number));
      }
    }
    return true;
  }

  /** 列の追加。読み直す対象は無い。同じ名前の列があれば、列の API が 409 を返す */
  private async applyColumnProposal(p: ProjectAIProposal, scope: CardScope): Promise<boolean> {
    if (!(await this.updateState(p, scope, { state: 'applied' }))) return false;
    try {
      await firstValueFrom(this.api.createColumn(p.columnName ?? '', scope.projectId));
    } catch (err) {
      this.ensureCurrent(scope);
      await this.release(p, scope, errorMessage(err));
      return false;
    }
    this.ensureCurrent(scope);
    this.itemsChanged.emit();
    return true;
  }

  private async applyRecurringProposal(
    p: ProjectAIProposal,
    scope: CardScope,
    opts: { proposalFieldsOnly: boolean },
  ): Promise<boolean> {
    const request = proposalRecurringRequest(p, scope.projectId);
    if (!request) {
      this.failure.set(proposalCopy.notFound);
      return false;
    }
    let rules: RecurringRule[] | null = null;
    if (p.kind === 'recurring_set_enabled') {
      try {
        const res = await firstValueFrom(this.api.listRecurringRules());
        rules = res.rules;
      } catch (err) {
        this.ensureCurrent(scope);
        this.failure.set(isNotFound(err) ? proposalCopy.recurringRuleNotFound : proposalCopy.recurringListFailed);
        return false;
      }
      this.ensureCurrent(scope);
      if (recurringSetEnabledStale(p, rules)) {
        this.stale.set(true);
        this.failure.set(proposalCopy.recurringEnabledStale);
        return false;
      }
    }
    const recordUndo = opts.proposalFieldsOnly;
    const undoSlot = recordUndo ? this.undoSlot() : undefined;
    const beforeRecurringSnap =
      recordUndo && undoSlot && p.kind === 'recurring_set_enabled'
        ? snapshotBeforeRecurringSetEnabled(p)
        : null;
    if (!(await this.updateState(p, scope, { state: 'applied' }))) return false;
    const activeRace = recurringActiveBlockReason(scope.projectId, this.projectSession.activeId());
    if (activeRace) {
      await this.release(p, scope, activeRace);
      return false;
    }
    let createdRule: RecurringRule | null = null;
    try {
      createdRule = (await this.applyRecurringEffect(request)) ?? null;
    } catch (err) {
      this.ensureCurrent(scope);
      await this.release(p, scope, errorMessage(err));
      return false;
    }
    this.ensureCurrent(scope);
    if (undoSlot) {
      if (p.kind === 'recurring_create' && createdRule) {
        undoSlot.set(snapshotAfterRecurringCreate(createdRule.id));
      } else if (beforeRecurringSnap) {
        undoSlot.set(beforeRecurringSnap);
      }
    }
    if (p.kind === 'recurring_create' && createdRule) {
      try {
        const recorded = await firstValueFrom(
          this.api.updateProjectAIProposal(scope.projectId, p.id, {
            state: 'applied',
            createdRecurringRuleId: createdRule.id,
          }),
        );
        this.ensureCurrent(scope);
        this.changed.emit(recorded);
      } catch {
        this.ensureCurrent(scope);
        this.status.set(createdRecurringUnrecordedMessage(createdRule.id));
      }
    }
    return true;
  }

  private applyRecurringEffect(
    request: NonNullable<ReturnType<typeof proposalRecurringRequest>>,
  ): Promise<RecurringRule | void> {
    switch (request.kind) {
      case 'create':
        return firstValueFrom(this.api.createRecurringRule(request.input));
      case 'patch':
        return firstValueFrom(this.api.patchRecurringRule(request.ruleId, request.patch));
      case 'delete':
        return firstValueFrom(this.api.deleteRecurringRule(request.ruleId)).then(() => undefined);
    }
  }

  /** 状態を変える。409 はサーバーの提案に置き換え、false を返す */
  private async updateState(
    p: ProjectAIProposal,
    scope: CardScope,
    body: ProjectAIProposalUpdate,
  ): Promise<boolean> {
    try {
      const updated = await firstValueFrom(
        this.api.updateProjectAIProposal(scope.projectId, p.id, body),
      );
      this.ensureCurrent(scope);
      this.changed.emit(updated);
      return true;
    } catch (err) {
      this.ensureCurrent(scope);
      const current = conflictBody<{ proposal?: ProjectAIProposal }>(err)?.proposal;
      if (current) {
        this.changed.emit(current);
        this.failure.set(proposalCopy.alreadyHandled);
      } else {
        this.failure.set(errorMessage(err));
      }
      return false;
    }
  }

  private applyToItem(
    p: ProjectAIProposal,
    item: Item | null,
    projectId: number,
    proposalFieldsOnly: boolean,
  ): Promise<Item> {
    const request = proposalItemRequest(p, item, projectId);
    if (!request) return Promise.reject(new Error(proposalCopy.notFound));
    if (request.kind === 'create' && p.kind === 'item_create') {
      if (proposalFieldsOnly) {
        request.input = {
          ...request.input,
          title: p.title ?? '',
          description: p.description ?? '',
        };
      } else {
        const fields = this.resolveCreateFields({
          title: this.draftTitle(),
          description: this.draftDescription(),
        });
        this.draftTitle.set(fields.title);
        this.draftDescription.set(fields.description);
        request.input = { ...request.input, ...fields };
      }
    }
    return firstValueFrom(
      request.kind === 'create'
        ? this.api.createItem(request.input)
        : this.api.updateItem(request.itemId, request.patch),
    );
  }

  /** 本体が失敗したので確保を戻す。戻せなければ、その旨を理由に足す */
  private async release(p: ProjectAIProposal, scope: CardScope, reason: string) {
    try {
      const released = await firstValueFrom(
        this.api.updateProjectAIProposal(scope.projectId, p.id, { state: 'pending' }),
      );
      this.ensureCurrent(scope);
      this.changed.emit(released);
      this.failure.set(reason);
    } catch {
      this.ensureCurrent(scope);
      this.failure.set(`${reason}${proposalCopy.releaseFailed}`);
    }
  }

  async dismiss() {
    if (this.busy() || !this.pending()) return;
    const scope = this.scope();
    this.busy.set(true);
    this.failure.set('');
    try {
      await this.updateState(this.proposal(), scope, { state: 'dismissed' });
    } catch (err) {
      if (!(err instanceof Stopped)) throw err;
    } finally {
      if (this.sameScope(scope)) this.busy.set(false);
    }
  }
}
