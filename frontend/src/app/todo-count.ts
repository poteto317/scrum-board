import { DOCUMENT } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';
import { EMPTY, catchError, fromEvent, interval, map, merge, of, startWith, switchMap } from 'rxjs';
import { AuthSession } from './auth-session';
import { API_WRITE_SUCCESS } from './api-write.interceptor';

@Component({
  selector: 'app-todo-count',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: 'Todo {{ count() ?? "—" }}',
  host: {
    role: 'status',
    '[attr.aria-label]': 'label()',
    '[attr.title]': 'label()',
  },
  styles: ':host { white-space: nowrap; font-variant-numeric: tabular-nums; }',
})
export class TodoCount {
  private readonly auth = inject(AuthSession);
  private readonly subject = computed(() =>
    this.auth.status() === 'authenticated' ? this.auth.user()?.id : null,
  );
  protected readonly count = signal<number | null>(null);
  protected readonly label = computed(() =>
    '全プロジェクトのTodo ' + (this.count() === null ? '—' : this.count() + '件'),
  );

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
        switchMap(() => http.get<{ count: number }>('/api/todo-count').pipe(
          map(({ count }) => count),
          catchError(() => of(null)),
        )),
      ).subscribe((count) => this.count.set(count));
      onCleanup(() => subscription.unsubscribe());
    });
  }
}
