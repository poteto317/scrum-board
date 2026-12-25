import { DOCUMENT } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';
import { EMPTY, catchError, fromEvent, interval, map, merge, of, startWith, switchMap } from 'rxjs';
import { AuthSession } from './auth-session';
import { API_WRITE_SUCCESS } from './api-write.interceptor';

type CountResponse = { count: number };

@Component({
  selector: 'app-todo-count',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (count(); as todo) {
      <span class="scope">全プロジェクト</span>
      <span>Todo {{ todo }}</span>
    } @else if (count() === null) {
      —
    }
  `,
  host: {
    role: 'status',
    '[hidden]': 'count() === 0',
    '[attr.aria-label]': 'label()',
    '[attr.title]': 'label()',
  },
  styles: `
    :host(:not([hidden])) {
      display: flex;
      gap: 10px;
      white-space: nowrap;
      font-variant-numeric: tabular-nums;
    }
    .scope {
      font-size: 11px;
      align-self: center;
    }
    @media (max-width: 1400px) {
      :host(:not([hidden])) {
        flex-direction: column;
        gap: 0;
        line-height: 14px;
        border-radius: 12px;
      }
    }
  `,
})
export class TodoCount {
  private readonly auth = inject(AuthSession);
  private readonly subject = computed(() =>
    this.auth.status() === 'authenticated' ? this.auth.user()?.id : null,
  );
  /** null while loading or after a failed read, which must not look like zero. */
  protected readonly count = signal<number | null>(null);
  protected readonly label = computed(() => {
    const count = this.count();
    if (count === null) return '全プロジェクトのTodo件数 —';
    return count === 0 ? null : `全プロジェクトのTodo ${count}件`;
  });

  constructor() {
    const http = inject(HttpClient);
    const doc = inject(DOCUMENT);
    const writes = inject(API_WRITE_SUCCESS);
    const polling = fromEvent(doc, 'visibilitychange').pipe(
      startWith(null),
      switchMap(() => doc.hidden ? EMPTY : interval(30000).pipe(startWith(0))),
    );

    effect((onCleanup) => {
      this.count.set(null);
      if (this.subject() == null) return;

      const subscription = merge(writes, polling).pipe(
        switchMap(() => http.get<CountResponse>('/api/todo-count').pipe(
          map(({ count }) => count),
          catchError(() => of(null)),
        )),
      ).subscribe((count) => this.count.set(count));
      onCleanup(() => subscription.unsubscribe());
    });
  }
}
