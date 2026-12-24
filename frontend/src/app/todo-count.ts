import { DOCUMENT } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';
import { EMPTY, catchError, fromEvent, interval, map, merge, of, startWith, switchMap } from 'rxjs';
import { AuthSession } from './auth-session';
import { API_WRITE_SUCCESS } from './api-write.interceptor';
import { visibleCounts } from './status-counts';

type CountResponse = { count: number; doing?: number; review?: number };

@Component({
  selector: 'app-todo-count',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (entries(); as counts) {
      @if (counts.length) {
        <span class="scope">全プロジェクト合計</span>
      }
      @for (entry of counts; track entry.label) {
        <span>{{ entry.label }} {{ entry.count }}</span>
      }
    } @else {
      —
    }
  `,
  host: {
    role: 'status',
    '[hidden]': 'entries()?.length === 0',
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
  protected readonly entries = signal<ReturnType<typeof visibleCounts> | null>(null);
  protected readonly label = computed(() => {
    const entries = this.entries();
    if (!entries) return '全プロジェクトの件数 —';
    if (!entries.length) return null;
    return '全プロジェクトの' + entries.map(({ label, count }) => `${label} ${count}件`).join('、');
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
      this.entries.set(null);
      if (this.subject() == null) return;

      const subscription = merge(writes, polling).pipe(
        switchMap(() => http.get<CountResponse>('/api/todo-count').pipe(
          map(({ count, doing = 0, review = 0 }) => visibleCounts({ todo: count, doing, review })),
          catchError(() => of(null)),
        )),
      ).subscribe((count) => this.entries.set(count));
      onCleanup(() => subscription.unsubscribe());
    });
  }
}
