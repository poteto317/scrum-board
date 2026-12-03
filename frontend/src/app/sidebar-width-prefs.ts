/** localStorage + CSS var for resizable left sidebar width (px). */

export const SIDEBAR_WIDTH_PX_KEY = 'scrum-board.sidebar-width-px';
export const SIDEBAR_WIDTH_MIN_PX = 160;
export const SIDEBAR_WIDTH_MAX_PX = 400;
export const SIDEBAR_WIDTH_DEFAULT_PX = 220;
export const SIDEBAR_WIDTH_CSS_VAR = '--app-sidebar-width';

export function clampSidebarWidthPx(px: number): number {
  return Math.min(Math.max(Math.round(px), SIDEBAR_WIDTH_MIN_PX), SIDEBAR_WIDTH_MAX_PX);
}

/** Returns null when unset / unreadable so callers can keep the CSS fallback (L-1611). */
export function readSavedSidebarWidthPx(storage: Storage = localStorage): number | null {
  try {
    const raw = storage.getItem(SIDEBAR_WIDTH_PX_KEY);
    if (raw == null || raw.trim() === '') return null;
    const n = Number(raw);
    if (!Number.isFinite(n)) return null;
    return clampSidebarWidthPx(n);
  } catch {
    return null;
  }
}

export function readSidebarWidthPx(storage: Storage = localStorage): number {
  return readSavedSidebarWidthPx(storage) ?? SIDEBAR_WIDTH_DEFAULT_PX;
}

export function writeSidebarWidthPx(px: number, storage: Storage = localStorage): void {
  try {
    storage.setItem(SIDEBAR_WIDTH_PX_KEY, String(clampSidebarWidthPx(px)));
  } catch {
    /* quota / private mode */
  }
}

export function applySidebarWidthCss(
  px: number,
  root: HTMLElement = document.documentElement,
): void {
  root.style.setProperty(SIDEBAR_WIDTH_CSS_VAR, `${clampSidebarWidthPx(px)}px`);
}

/** Apply saved width only; leave CSS fallback when the key is absent. */
export function applySavedSidebarWidthCss(
  storage: Storage = localStorage,
  root: HTMLElement = document.documentElement,
): void {
  const saved = readSavedSidebarWidthPx(storage);
  if (saved == null) {
    root.style.removeProperty(SIDEBAR_WIDTH_CSS_VAR);
    return;
  }
  applySidebarWidthCss(saved, root);
}
