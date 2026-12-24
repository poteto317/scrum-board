import { Component, computed, DestroyRef, inject, input, OnInit, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { Api } from './api';
import { errorMessage } from './api-error';
import { NAVIGATE_OUT } from './navigate-out';
import { oauthNotice } from './oauth-notice';
import type { OAuthProvider } from './oauth-provider';

@Component({
  selector: 'app-oauth-link',
  host: { '(window:pageshow)': 'busy.set(false)' },
  template: `
    @if (notice(); as result) {
      <p [attr.role]="result.error ? 'alert' : 'status'">{{ result.text }}</p>
    }
    @if (error()) {
      <p role="alert">{{ error() }}</p>
    }
    @if (linked() === true) {
      <p role="status">{{ provider().name }} アカウント連携済み</p>
    } @else if (linked() === false) {
      <p>{{ provider().linkHint }}</p>
      <button type="button" class="secondary" [disabled]="busy()" (click)="link()">
        {{ provider().name }} と連携
      </button>
    } @else if (error()) {
      <button type="button" class="secondary" (click)="load()">再試行</button>
    } @else {
      <p role="status">読み込み中…</p>
    }
  `,
})
export class OAuthLink implements OnInit {
  private readonly api = inject(Api);
  private readonly destroy = inject(DestroyRef);
  private readonly navigate = inject(NAVIGATE_OUT);
  private readonly params = inject(ActivatedRoute).snapshot.queryParamMap;
  readonly provider = input.required<OAuthProvider>();
  readonly notice = computed(() =>
    oauthNotice(this.provider(), this.params.get(this.provider().key), 'settings'),
  );
  /** null until the status is known. */
  readonly linked = signal<boolean | null>(null);
  readonly busy = signal(false);
  readonly error = signal('');

  ngOnInit() {
    this.load();
  }

  load() {
    this.error.set('');
    this.api
      .oauthStatus(this.provider().key)
      .pipe(takeUntilDestroyed(this.destroy))
      .subscribe({
        next: ({ linked }) => this.linked.set(linked),
        error: (err) => this.error.set(errorMessage(err)),
      });
  }

  link() {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    this.api
      .oauthLinkStart(this.provider().key)
      .pipe(takeUntilDestroyed(this.destroy))
      .subscribe({
        next: ({ url }) => this.navigate(url),
        error: (err) => {
          this.busy.set(false);
          this.error.set(errorMessage(err));
        },
      });
  }
}
