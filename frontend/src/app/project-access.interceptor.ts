import { HttpErrorResponse, HttpInterceptorFn, HttpRequest } from '@angular/common/http';
import { Injector, inject } from '@angular/core';
import { tap } from 'rxjs';
import { ProjectSession } from './project-session';

/** The project a request names in its path or its query, or null. */
export function requestedProjectId(req: HttpRequest<unknown>): number | null {
  // Not req.params: some callers write the query into the URL.
  const { pathname, searchParams } = new URL(req.urlWithParams, 'http://localhost');
  const id = /^\/api\/projects\/(\d+)(?:\/|$)/.exec(pathname)?.[1] ?? searchParams.get('projectId');
  return id == null ? null : Number(id);
}

/** Tells the session about refused requests. The answer itself reaches the screen unchanged. */
export const projectAccessInterceptor: HttpInterceptorFn = (req, next) => {
  const injector = inject(Injector);
  return next(req).pipe(
    tap({
      error: (e) => {
        if (!(e instanceof HttpErrorResponse)) return;
        // Not injected up front: ProjectSession needs HttpClient itself.
        injector.get(ProjectSession).recheckIfRefused(requestedProjectId(req), e.status);
      },
    }),
  );
};
