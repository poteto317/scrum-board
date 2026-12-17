import { Injectable } from '@angular/core';
import { Observable, defer, of, switchMap, throwError } from 'rxjs';
import { Api } from './api';
import { ConditionalGetResult, etagFetchKey, resolveBoardConditional } from './conditional-get';
import { BoardData } from './models';

type BoardApi = Pick<Api, 'board' | 'boardConditional'>;

export type FetchedBoard = {
  /** Shared with later 304 answers: callers must only read it. */
  board: Readonly<BoardData>;
  etag: string;
  notModified: boolean;
};

/**
 * GET /api/board with If-None-Match, for callers that only need a small part of the board.
 * Keeps the last ETag and body of each project key as one pair; a 304 answers with the stored body.
 * clear() (logout / subject switch) drops every pair, and a response that started before it is not stored.
 * Key 0 (no projectId) and key N are separate pairs even when they are the same project.
 * A response stored late by an older request is healed by the next conditional GET: the old ETag no
 * longer matches the server revision, so the server answers 200.
 */
@Injectable({ providedIn: 'root' })
export class BoardConditionalFetcher {
  private readonly pairs = new Map<number, { etag: string; board: BoardData }>();
  private epoch = 0;

  clear(): void {
    this.epoch++;
    this.pairs.clear();
  }

  /** The ETag and epoch are read when subscribed, not when fetch() is called. */
  fetch(api: BoardApi, projectId?: number): Observable<FetchedBoard> {
    return defer(() => this.request(api, projectId, true));
  }

  private request(api: BoardApi, projectId: number | undefined, conditional: boolean): Observable<FetchedBoard> {
    const key = etagFetchKey(projectId);
    const epoch = this.epoch;
    const sent = conditional ? this.pairs.get(key)?.etag : undefined;
    return resolveBoardConditional(api, projectId, sent || undefined).pipe(
      switchMap((res: ConditionalGetResult<BoardData>) => {
        if (res.status === 'ok') {
          if (res.etag && epoch === this.epoch) {
            this.pairs.set(key, { etag: res.etag, board: res.body });
          }
          return of({ board: res.body, etag: res.etag, notModified: false });
        }
        if (!sent) {
          // A 304 to a request that carried no If-None-Match is a broken server: stop instead of looping.
          return throwError(() => new Error('unexpected 304 without If-None-Match'));
        }
        // The server matched the ETag we sent; a 304 may carry it in another spelling (W/, a proxy).
        const etag = sent;
        const pair = this.pairs.get(key);
        if (pair && epoch === this.epoch && pair.etag === etag) {
          return of({ board: pair.board, etag, notModified: true });
        }
        // The pair for this ETag is gone (clear() or a newer pair): there is no body to answer with.
        return this.request(api, projectId, false);
      }),
    );
  }
}
