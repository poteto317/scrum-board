import type { ActivatedRouteSnapshot, Data } from '@angular/router';

/** Route data of the screens that show one project. App replaces them while the user has none. */
export const NEEDS_PROJECT: Data = { needsProject: true };

export function routeNeedsProject(root: ActivatedRouteSnapshot): boolean {
  let route = root;
  while (route.firstChild) route = route.firstChild;
  return route.data['needsProject'] === true;
}
