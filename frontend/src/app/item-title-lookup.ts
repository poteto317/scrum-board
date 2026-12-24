import { Injectable, Injector, inject } from '@angular/core';
import { Observable, Subscriber, catchError, forkJoin, map, of } from 'rxjs';
import { Api } from './api';

const WAIT_MS = 300;
const BATCH = 100; // server limit of GET /api/item-titles

type Waiter = { numbers: number[]; subscriber: Subscriber<ReadonlyMap<number, string>> };

/** Gathers the title requests of one screen into one call per project. Nothing is cached. */
@Injectable({ providedIn: 'root' })
export class ItemTitleLookup {
  // Api is resolved on the first request, so a view without references needs no HTTP client.
  private readonly injector = inject(Injector);
  private readonly pending = new Map<number, Set<Waiter>>();

  titles(projectId: number, numbers: number[]): Observable<ReadonlyMap<number, string>> {
    if (!numbers.length) return of(new Map());
    return new Observable((subscriber) => {
      let waiters = this.pending.get(projectId);
      if (!waiters) {
        waiters = new Set();
        this.pending.set(projectId, waiters);
        setTimeout(() => this.send(projectId), WAIT_MS);
      }
      const waiter = { numbers, subscriber };
      waiters.add(waiter);
      return () => waiters.delete(waiter);
    });
  }

  private send(projectId: number): void {
    const waiters = [...(this.pending.get(projectId) ?? [])];
    this.pending.delete(projectId);
    if (!waiters.length) return;
    const api = this.injector.get(Api);
    const numbers = [...new Set(waiters.flatMap((w) => w.numbers))].sort((a, b) => a - b);
    const requests = [];
    for (let i = 0; i < numbers.length; i += BATCH) {
      requests.push(
        api
          .itemTitles(projectId, numbers.slice(i, i + BATCH))
          .pipe(catchError(() => of({ items: [] }))),
      );
    }
    forkJoin(requests)
      .pipe(map((pages) => new Map(pages.flatMap((p) => p.items).map((i) => [i.number, i.title]))))
      .subscribe((titles) => {
        for (const { numbers: wanted, subscriber } of waiters) {
          const found = new Map<number, string>();
          for (const n of wanted) {
            const title = titles.get(n);
            if (title !== undefined) found.set(n, title);
          }
          subscriber.next(found);
          subscriber.complete();
        }
      });
  }
}
