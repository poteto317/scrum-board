import { HttpInterceptorFn, HttpResponse } from '@angular/common/http';
import { InjectionToken, inject } from '@angular/core';
import { Subject, tap } from 'rxjs';

export const API_WRITE_SUCCESS = new InjectionToken<Subject<void>>('API write success', {
  factory: () => new Subject<void>(),
});

export const apiWriteInterceptor: HttpInterceptorFn = (req, next) => {
  if (!req.url.startsWith('/api/') || !['POST', 'PUT', 'PATCH', 'DELETE'].includes(req.method)) {
    return next(req);
  }
  const writes = inject(API_WRITE_SUCCESS);
  return next(req).pipe(
    tap((event) => {
      if (event instanceof HttpResponse && event.ok) writes.next();
    }),
  );
};
