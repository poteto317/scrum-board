import { Router, UrlTree } from '@angular/router';
import { catchError, map, Observable, of } from 'rxjs';
import type { Api } from './api';
import { urlProjects } from './project-url-names';

/**
 * 名前入りの URL を直接開いたときは一覧がまだ無いので、読んでから ID の URL へ移す。
 * 引けないときと取得に失敗したときはそのまま通す（移し直しを繰り返さない）
 */
export function resolveProjectUrl(url: string, api: Api, router: Router): Observable<true | UrlTree> {
  const unresolved = (tree: UrlTree) => {
    const value = tree.queryParams['project'];
    return typeof value === 'string' && value !== '' && !/^\d+$/.test(value);
  };
  if (!unresolved(router.parseUrl(url))) return of(true);
  return api.listProjects().pipe(
    map(({ projects }) => {
      urlProjects.set(projects ?? []);
      const tree = router.parseUrl(url);
      return unresolved(tree) ? true : tree;
    }),
    catchError(() => of(true as const)),
  );
}
