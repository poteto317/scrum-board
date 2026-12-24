import { DOCUMENT } from '@angular/common';
import { Injectable, inject } from '@angular/core';
import {
  Observable,
  catchError,
  exhaustMap,
  filter,
  fromEvent,
  map,
  merge,
  of,
  take,
  timer,
} from 'rxjs';
import { isUnauthorized } from './auth';
import { AuthSession } from './auth-session';

const RECHECK_MS = 60_000;

/** お試しの期限が来たことを、サーバーに確かめてから知らせる */
@Injectable({ providedIn: 'root' })
export class TrialExpiry {
  private readonly auth = inject(AuthSession);
  private readonly document = inject(DOCUMENT);

  /**
   * サーバーが期限切れ（401）と答えたら、1 回だけ流れる。
   * 端末の時計が進んでいる間は 200 が返るので、流さずに確かめ直す（すぐログイン画面へ移ると、ボードへ戻されて繰り返す）。
   */
  ended(endsAt: string): Observable<void> {
    const end = new Date(endsAt).getTime();
    // 端末が眠っている間は時計が進まないので、タブに戻ったときにも確かめる
    const returned = fromEvent(this.document, 'visibilitychange').pipe(
      filter(() => this.document.visibilityState === 'visible' && Date.now() >= end),
    );
    return merge(timer(Math.max(0, end - Date.now()), RECHECK_MS), returned).pipe(
      exhaustMap(() => this.sessionEnded()),
      filter((ended) => ended),
      take(1),
      map(() => undefined),
    );
  }

  private sessionEnded(): Observable<boolean> {
    return this.auth.ensureMe({ force: true }).pipe(
      map(() => false),
      catchError((err) => of(isUnauthorized(err))),
    );
  }
}
