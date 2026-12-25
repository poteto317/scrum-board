import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { catchError, map, of, switchMap } from 'rxjs';
import { Api } from './api';
import { resolveProjectUrl } from './project-url-resolve';
import { AuthSession } from './auth-session';
import { isUnauthorized, safeReturnUrl } from './auth';
import { Trial } from './trial';

export const authGuard: CanActivateFn = (_route, state) => {
  const auth = inject(AuthSession);
  const router = inject(Router);
  const api = inject(Api);
  const onTrial = inject(Trial).active(); // a 401 empties the user
  return auth.ensureMe().pipe(
    switchMap((user) => {
      if (user?.passwordExpired && !state.url.startsWith('/settings')) {
        return of(router.createUrlTree(['/settings']));
      }
      return resolveProjectUrl(state.url, api, router);
    }),
    catchError((err) => {
      if (isUnauthorized(err)) {
        if (onTrial)
          return of(router.createUrlTree(['/login'], { queryParams: { trial: 'ended' } }));
        const returnUrl = safeReturnUrl(state.url);
        return of(
          router.createUrlTree(
            ['/login'],
            returnUrl ? { queryParams: { returnUrl } } : undefined,
          ),
        );
      }
      // 5xx / network: do not treat as logged-out redirect
      return of(false);
    }),
  );
};

export const guestGuard: CanActivateFn = (route) => {
  const auth = inject(AuthSession);
  const router = inject(Router);
  // Always re-hit /me so a dead cookie cannot trap the user off /login.
  return auth.ensureMe({ force: true }).pipe(
    map(() => {
      const raw = route.queryParamMap.get('returnUrl');
      const dest = safeReturnUrl(raw) ?? '/';
      return router.parseUrl(dest);
    }),
    catchError(() => of(true)),
  );
};
