import { HttpClient, HttpErrorResponse, HttpHeaders } from '@angular/common/http';
import { Observable, catchError, map, of, throwError } from 'rxjs';
import type { BoardMeta } from './models';
import { projectQuery } from './api-query';

export type ConditionalGetResult<T> =
  | { status: 'ok'; etag: string; body: T }
  | { status: 'notModified'; etag: string };

/** Maps optional projectId query to ETag map key (unset / all → 0). */
export function etagFetchKey(projectId?: number): number {
  return projectId && projectId > 0 ? projectId : 0;
}

/** Map key for item-by-number conditional GETs (route number + project scope). */
export function itemByNumberEtagKey(number: number, projectId?: number): string {
  return `${number}:${etagFetchKey(projectId)}`;
}

/** Per-screen store for item-by-number poll ETags (cleared on route change). */
export class ItemByNumberEtagStore {
  private readonly etags = new Map<string, string>();

  get(number: number, projectId?: number): string | null {
    return this.etags.get(itemByNumberEtagKey(number, projectId)) ?? null;
  }

  remember(number: number, projectId: number | undefined, etag: string | null | undefined): void {
    if (!etag) return;
    this.etags.set(itemByNumberEtagKey(number, projectId), etag);
  }

  clear(): void {
    this.etags.clear();
  }
}

export function getJSONConditional<T>(
  http: HttpClient,
  url: string,
  opts: { projectId?: number; etag?: string | null },
): Observable<ConditionalGetResult<T>> {
  let headers = new HttpHeaders();
  if (opts.etag) {
    headers = headers.set('If-None-Match', opts.etag);
  }
  const { params } = projectQuery(opts.projectId);
  return http.get<T>(url, { headers, params, observe: 'response' }).pipe(
    map((res) => ({
      status: 'ok' as const,
      etag: res.headers.get('ETag') ?? '',
      body: res.body as T,
    })),
    catchError((err: HttpErrorResponse) => {
      if (err.status === 304) {
        return of({
          status: 'notModified' as const,
          etag: err.headers.get('ETag') ?? opts.etag ?? '',
        });
      }
      return throwError(() => err);
    }),
  );
}

/** Prefer *Conditional on Api mocks; fall back to plain GET → ok (partial test doubles). */
export function resolveBoardConditional<T>(
  api: {
    board: (projectId?: number) => Observable<T>;
    boardConditional?: (
      projectId?: number,
      etag?: string | null,
    ) => Observable<ConditionalGetResult<T>>;
  },
  projectId?: number,
  etag?: string | null,
): Observable<ConditionalGetResult<T>> {
  if (typeof api.boardConditional === 'function') {
    return api.boardConditional(projectId, etag);
  }
  return api.board(projectId).pipe(map((body) => ({ status: 'ok' as const, etag: '', body })));
}

export function resolveBacklogConditional<T>(
  api: {
    backlog: (projectId?: number) => Observable<T>;
    backlogConditional?: (
      projectId?: number,
      etag?: string | null,
    ) => Observable<ConditionalGetResult<T>>;
  },
  projectId?: number,
  etag?: string | null,
): Observable<ConditionalGetResult<T>> {
  if (typeof api.backlogConditional === 'function') {
    return api.backlogConditional(projectId, etag);
  }
  return api.backlog(projectId).pipe(map((body) => ({ status: 'ok' as const, etag: '', body })));
}

/**
 * Conditional GET /api/board/meta. Partial test doubles that only have board()
 * fall back to board() and keep just the columns and settings.
 */
export function resolveBoardMetaConditional(
  api: {
    board: (projectId?: number) => Observable<BoardMetaSource>;
    boardMetaConditional?: (
      projectId?: number,
      etag?: string | null,
    ) => Observable<ConditionalGetResult<BoardMeta>>;
  },
  projectId?: number,
  etag?: string | null,
): Observable<ConditionalGetResult<BoardMeta>> {
  if (typeof api.boardMetaConditional === 'function') {
    return api.boardMetaConditional(projectId, etag);
  }
  return api.board(projectId).pipe(
    map((body) => ({ status: 'ok' as const, etag: '', body: pickBoardMeta(body) })),
  );
}

/**
 * Plain GET /api/board/meta. Partial test doubles that only have board()
 * fall back to board() and keep just the columns and settings.
 */
export function fetchBoardMeta(
  api: {
    board: (projectId?: number) => Observable<BoardMetaSource>;
    boardMeta?: (projectId?: number) => Observable<BoardMeta>;
  },
  projectId?: number,
): Observable<BoardMeta> {
  if (typeof api.boardMeta === 'function') {
    return api.boardMeta(projectId);
  }
  return api.board(projectId).pipe(map(pickBoardMeta));
}

/** A board() response may carry items; the meta helpers only keep columns and settings. */
type BoardMetaSource = BoardMeta & { items?: unknown };

function pickBoardMeta(body: BoardMetaSource): BoardMeta {
  return { columns: body.columns, settings: body.settings };
}
