import { InjectionToken } from '@angular/core';

/** Leaves the app (full page load). */
export const NAVIGATE_OUT = new InjectionToken<(url: string) => void>('navigate-out', {
  providedIn: 'root',
  factory: () => (url: string) => window.location.assign(url),
});
