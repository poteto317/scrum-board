import { OpenAIKeySettings } from './openai-key-settings';
import { GoogleButton } from './google-button';
import { OAuthLink } from './oauth-link';
import { enabledOAuthProviders, type OAuthProvider } from './oauth-provider';
import { NgTemplateOutlet } from '@angular/common';
import {
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { Api, AICredits, AIUsage } from './api';
import type { SecurityAuditEvent } from './models';
import { errorMessage } from './api-error';
import { RecentPages } from './recent-pages';
import { AuthSession } from './auth-session';
import { blockedReason, isLowRemaining } from './ai-credits-state';
import { dailyQuotaSummary } from './ai-daily-quota';
import { displayLimit, displayPeriod, displayRemaining } from './ai-credits-display';
import { parseLimitTokens } from './ai-credits-limit-parse';
import {
  AI_CREDITS_APPROXIMATE_NOTE,
  AI_CREDITS_EXHAUSTED_ADMIN,
  AI_CREDITS_LIMIT_INVALID,
  SELF_SIGNUP_DAILY_LABEL,
  selfSignUpDailyNotice,
} from './ai-credits-settings-copy';
import { AI_EXHAUSTED_MEMBER_MESSAGE, AI_LOW_REMAINING_MESSAGE } from './ai-unavailable-copy';
import {
  type AiChatReopenMode,
  readAiChatReopenMode,
  writeAiChatReopenMode,
} from './project-ai-chat-reopen-prefs';
import { createApiKeysSettings } from './api-keys-settings';
import { Trial } from './trial';

import type { AIChatModel } from './api-ai';
import { ChatModelSettings } from './chat-model-settings';

@Component({
  selector: 'app-settings',
  imports: [ChatModelSettings, OpenAIKeySettings, GoogleButton, OAuthLink, RouterLink, NgTemplateOutlet],
  templateUrl: './settings.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './settings.css',
})
export class SettingsPage implements OnInit {
  private readonly api = inject(Api);
  readonly recentPages = inject(RecentPages);
  readonly auth = inject(AuthSession);
  protected readonly trial = inject(Trial);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);

  private usageGeneration = 0;
  private creditsGeneration = 0;
  private saveGeneration = 0;

  readonly loading = signal(true);
  readonly error = signal('');
  readonly usage = signal<AIUsage | null>(null);

  readonly creditsLoading = signal(true);
  readonly creditsError = signal('');
  readonly credits = signal<AICredits | null>(null);

  readonly draftUnlimited = signal(false);
  readonly draftLimit = signal('');
  readonly saving = signal(false);
  readonly saveError = signal('');
  readonly clientError = signal('');

  readonly currentPassword = signal('');
  readonly newPassword = signal('');
  readonly confirmPassword = signal('');
  readonly passwordSaving = signal(false);
  readonly passwordError = signal('');
  readonly passwordOk = signal('');
  readonly logoutSaving = signal(false);
  readonly logoutAllSaving = signal(false);
  readonly logoutAllError = signal('');
  /** True while either logout action is in flight; both buttons and handlers share it. */
  readonly logoutBusy = computed(() => this.logoutSaving() || this.logoutAllSaving());
  private passwordGeneration = 0;
  private logoutAllGeneration = 0;

  readonly lowRemainingMessage = AI_LOW_REMAINING_MESSAGE;
  readonly approximateNote = AI_CREDITS_APPROXIMATE_NOTE;
  readonly exhaustedAdminMessage = AI_CREDITS_EXHAUSTED_ADMIN;
  readonly exhaustedMemberMessage = AI_EXHAUSTED_MEMBER_MESSAGE;

  readonly displayRemaining = displayRemaining;
  readonly displayLimit = displayLimit;
  readonly displayPeriod = displayPeriod;

  readonly lowRemaining = computed(() => isLowRemaining(this.credits()));
  readonly creditBlockReason = computed(() => blockedReason(this.credits()));
  /** 管理者以外に見せる、自分の今日の残り。使えない理由を別に出しているときは空 */
  readonly ownDaily = computed(() => {
    const credits = this.credits();
    return credits && !this.creditBlockReason() ? dailyQuotaSummary(credits) : [];
  });
  readonly selfSignUpDailyLabel = SELF_SIGNUP_DAILY_LABEL;
  readonly selfSignUpDailyNotice = computed(() =>
    selfSignUpDailyNotice(this.credits()?.selfSignUpDaily),
  );

  readonly aiChatReopenMode = signal<AiChatReopenMode>(readAiChatReopenMode());

  readonly passwordMaxAgeDraft = signal('90');
  readonly passwordMaxAgeSaving = signal(false);
  readonly passwordMaxAgeError = signal('');
  readonly passwordMaxAgeOk = signal('');
  private passwordMaxAgeGeneration = 0;

  readonly securityAuditLoading = signal(false);
  readonly securityAuditError = signal('');
  readonly securityAuditEvents = signal<SecurityAuditEvent[]>([]);
  private securityAuditGeneration = 0;

  readonly apiKeysState = createApiKeysSettings(this.api, this.destroyRef);
  readonly apiKeysLoading = this.apiKeysState.apiKeysLoading;
  readonly apiKeysError = this.apiKeysState.apiKeysError;
  readonly apiKeys = this.apiKeysState.apiKeys;
  readonly apiKeyName = this.apiKeysState.apiKeyName;
  readonly apiKeyCreating = this.apiKeysState.apiKeyCreating;
  readonly apiKeyCreateError = this.apiKeysState.apiKeyCreateError;
  readonly mintedKey = this.apiKeysState.mintedKey;
  readonly apiKeyRevokingId = this.apiKeysState.apiKeyRevokingId;

  get isAdmin() {
    return this.auth.isAdmin();
  }

  readonly googleClientId = signal('');

  readonly oauthLinks = signal<OAuthProvider[]>([]);

  ngOnInit() {
    // お試しで使えない欄は出さないので、読まない
    if (this.trial.active()) return;
    this.api.publicConfig().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: cfg => {
        this.googleClientId.set(cfg.googleClientId?.trim() ?? '');
        this.oauthLinks.set(enabledOAuthProviders(cfg));
      },
      error: () => this.googleClientId.set(''),
    });
    this.reload();
    this.reloadAPIKeys();
    if (this.isAdmin) {
      this.reloadPasswordMaxAge();
      this.reloadSecurityAudit();
    }
  }

  reload() {
    // 全体の使用量は、管理者だけが読める
    if (this.isAdmin) this.reloadUsage();
    this.reloadCredits();
  }

  reloadUsage() {
    const generation = ++this.usageGeneration;
    this.loading.set(true);
    this.error.set('');
    this.api
      .getAIUsage()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (usage) => {
          if (generation !== this.usageGeneration) return;
          this.usage.set(usage);
          this.loading.set(false);
        },
        error: (err) => {
          if (generation !== this.usageGeneration) return;
          this.error.set(errorMessage(err));
          this.loading.set(false);
        },
      });
  }

  chatModelsSaved(chatModels: AIChatModel[]) {
    this.credits.update((c) => c && { ...c, chatModels });
    this.reloadCredits({ keepDraft: true });
  }

  openAIKeySaved() {
    this.reloadCredits({ keepDraft: true });
    this.reloadUsage();
  }

  readonly hasOpenAI = computed(() => {
    const credits = this.credits();
    return (credits?.availableChatModels ?? credits?.chatModels)?.some((m) => m.provider === 'openai');
  });

  reloadCredits({ keepDraft = false } = {}) {
    const generation = ++this.creditsGeneration;
    this.creditsLoading.set(true);
    this.creditsError.set('');
    this.api
      .getAICredits()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (credits) => {
          if (generation !== this.creditsGeneration) return;
          this.credits.set(credits);
          if (!keepDraft) this.syncDraft(credits);
          this.creditsLoading.set(false);
        },
        error: (err) => {
          if (generation !== this.creditsGeneration) return;
          this.creditsError.set(errorMessage(err));
          this.creditsLoading.set(false);
        },
      });
  }

  onUnlimitedChange(checked: boolean) {
    this.draftUnlimited.set(checked);
    this.clientError.set('');
    if (checked) {
      this.draftLimit.set('');
      return;
    }
    const c = this.credits();
    this.draftLimit.set(c?.limitTokens == null ? '' : String(c.limitTokens));
  }

  onLimitInput(value: string) {
    this.draftLimit.set(value);
    this.clientError.set('');
  }

  saveCredits() {
    if (!this.isAdmin || this.saving()) return;
    this.clientError.set('');
    this.saveError.set('');

    let body: { limitTokens: number | null };
    if (this.draftUnlimited()) {
      body = { limitTokens: null };
    } else {
      const n = parseLimitTokens(this.draftLimit());
      if (n == null) {
        this.clientError.set(AI_CREDITS_LIMIT_INVALID);
        return;
      }
      body = { limitTokens: n };
    }

    const generation = ++this.saveGeneration;
    const creditsGeneration = this.creditsGeneration;
    this.saving.set(true);
    this.api
      .putAICredits(body)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (res) => {
          if (generation !== this.saveGeneration) return;
          // A key or model save may have refreshed the catalog while the limit was saving.
          if (creditsGeneration === this.creditsGeneration) {
            this.credits.set(res);
          } else {
            this.reloadCredits({ keepDraft: true });
          }
          this.syncDraft(res);
          this.saveError.set('');
          this.saving.set(false);
        },
        error: (err) => {
          if (generation !== this.saveGeneration) return;
          this.saveError.set(errorMessage(err));
          this.saving.set(false);
        },
      });
  }

  private syncDraft(c: AICredits) {
    if (c.unlimited) {
      this.draftUnlimited.set(true);
      this.draftLimit.set('');
    } else {
      this.draftUnlimited.set(false);
      this.draftLimit.set(c.limitTokens == null ? '' : String(c.limitTokens));
    }
  }

  setAiChatReopenMode(mode: AiChatReopenMode) {
    writeAiChatReopenMode(mode);
    this.aiChatReopenMode.set(mode);
  }

  reloadPasswordMaxAge() {
    const generation = ++this.passwordMaxAgeGeneration;
    this.passwordMaxAgeError.set('');
    this.api
      .boardMeta()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (meta) => {
          if (generation !== this.passwordMaxAgeGeneration) return;
          const days = meta.settings?.passwordMaxAgeDays;
          this.passwordMaxAgeDraft.set(days == null ? '90' : String(days));
        },
        error: (err) => {
          if (generation !== this.passwordMaxAgeGeneration) return;
          this.passwordMaxAgeError.set(errorMessage(err));
        },
      });
  }

  reloadSecurityAudit() {
    const generation = ++this.securityAuditGeneration;
    this.securityAuditLoading.set(true);
    this.securityAuditError.set('');
    this.api
      .getSecurityAudit()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (res) => {
          if (generation !== this.securityAuditGeneration) return;
          this.securityAuditEvents.set(res.events ?? []);
          this.securityAuditLoading.set(false);
        },
        error: (err) => {
          if (generation !== this.securityAuditGeneration) return;
          this.securityAuditError.set(errorMessage(err));
          this.securityAuditLoading.set(false);
        },
      });
  }

  formatAuditActor(ev: SecurityAuditEvent): string {
    return ev.actorLoginName?.trim() || `ユーザー #${ev.actorUserId}`;
  }

  formatAuditTarget(ev: SecurityAuditEvent): string {
    return ev.targetLoginName?.trim() || `ユーザー #${ev.targetUserId}`;
  }

  savePasswordMaxAge() {
    if (!this.isAdmin || this.passwordMaxAgeSaving()) return;
    this.passwordMaxAgeError.set('');
    this.passwordMaxAgeOk.set('');
    const n = Number(this.passwordMaxAgeDraft().trim());
    if (!Number.isInteger(n) || n < 0) {
      this.passwordMaxAgeError.set('0 以上の整数を入力してください（0 で無効）。');
      return;
    }
    const generation = ++this.passwordMaxAgeGeneration;
    this.passwordMaxAgeSaving.set(true);
    this.api
      .patchBoardSettings({ passwordMaxAgeDays: n })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (res) => {
          if (generation !== this.passwordMaxAgeGeneration) return;
          this.passwordMaxAgeSaving.set(false);
          const days = res.settings?.passwordMaxAgeDays;
          this.passwordMaxAgeDraft.set(days == null ? String(n) : String(days));
          this.passwordMaxAgeOk.set('パスワード有効期限の設定を保存しました。');
        },
        error: (err) => {
          if (generation !== this.passwordMaxAgeGeneration) return;
          this.passwordMaxAgeSaving.set(false);
          this.passwordMaxAgeError.set(errorMessage(err));
        },
      });
  }

  submitPasswordChange() {
    this.passwordError.set('');
    this.passwordOk.set('');
    const current = this.currentPassword();
    const next = this.newPassword();
    const confirm = this.confirmPassword();
    if (!current || !next) {
      this.passwordError.set('現在のパスワードと新しいパスワードを入力してください。');
      return;
    }
    if (next !== confirm) {
      this.passwordError.set('新しいパスワード（確認）が一致しません。');
      return;
    }
    const generation = ++this.passwordGeneration;
    this.passwordSaving.set(true);
    this.api
      .changePassword(current, next)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (user) => {
          if (generation !== this.passwordGeneration) return;
          this.auth.user.set(user);
          this.passwordSaving.set(false);
          this.currentPassword.set('');
          this.newPassword.set('');
          this.confirmPassword.set('');
          this.passwordOk.set(
            'パスワードを変更しました。他の端末のセッションと API キーは無効です。',
          );
          // The server revokes every API key of this user on a password change; refresh the list.
          // The key shown once right after creation is revoked too, so its banner must not stay on screen.
          this.apiKeysState.dismissMintedKey();
          this.apiKeysState.reloadAPIKeys();
        },
        error: (err) => {
          if (generation !== this.passwordGeneration) return;
          this.passwordSaving.set(false);
          this.passwordError.set(errorMessage(err));
        },
      });
  }

  /** Logs out this device only. Navigates to /login even on failure (local session is cleared). */
  logout() {
    if (this.logoutBusy() || !this.trial.confirmLogout()) return;
    this.logoutSaving.set(true);
    const done = () => {
      this.logoutSaving.set(false);
      void this.router.navigateByUrl('/login');
    };
    // No takeUntilDestroyed: leaving the page must not abort the request or skip clearSubject().
    this.auth.logout().subscribe({ next: done, error: done });
  }

  logoutAllDevices() {
    if (this.logoutBusy() || !this.trial.confirmLogout()) return;
    this.logoutAllError.set('');
    const generation = ++this.logoutAllGeneration;
    this.logoutAllSaving.set(true);
    this.auth
      .logoutAll()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          if (generation !== this.logoutAllGeneration) return;
          this.logoutAllSaving.set(false);
          void this.router.navigateByUrl('/login');
        },
        error: (err) => {
          if (generation !== this.logoutAllGeneration) return;
          this.logoutAllSaving.set(false);
          this.logoutAllError.set(errorMessage(err));
        },
      });
  }

  reloadAPIKeys() {
    this.apiKeysState.reloadAPIKeys();
  }

  createAPIKey() {
    this.apiKeysState.createAPIKey();
  }

  revokeAPIKey(id: number) {
    this.apiKeysState.revokeAPIKey(id);
  }

  dismissMintedKey() {
    this.apiKeysState.dismissMintedKey();
  }
}
