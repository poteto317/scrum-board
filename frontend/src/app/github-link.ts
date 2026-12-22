import { Component, DestroyRef, inject, OnInit, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute } from '@angular/router';
import { Api } from './api';
import { errorMessage } from './api-error';
import { githubNotice } from './github-notice';
import { NAVIGATE_OUT } from './navigate-out';

@Component({
  selector: 'app-github-link',
  host: { '(window:pageshow)': 'busy.set(false)' },
  template: `
    @if (notice; as result) {
      <p [attr.role]="result.error ? 'alert' : 'status'">{{ result.text }}</p>
    }
    @if (error()) {
      <p role="alert">{{ error() }}</p>
    }
    @if (linked() === true) {
      <p role="status">GitHub アカウント連携済み</p>
    } @else if (linked() === false) {
      <p>
        未連携の場合は、下のボタンからご本人の GitHub
        アカウントを選択してください。連携後は変更できません。
      </p>
      <button type="button" class="secondary" [disabled]="busy()" (click)="link()">
        GitHub と連携
      </button>
    } @else if (error()) {
      <button type="button" class="secondary" (click)="load()">再試行</button>
    } @else {
      <p role="status">読み込み中…</p>
    }
  `,
})
export class GitHubLink implements OnInit {
  private readonly api = inject(Api);
  private readonly destroy = inject(DestroyRef);
  private readonly navigate = inject(NAVIGATE_OUT);
  readonly notice = githubNotice(
    inject(ActivatedRoute).snapshot.queryParamMap.get('github'),
    'settings',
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
      .githubStatus()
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
      .githubLinkStart()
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
