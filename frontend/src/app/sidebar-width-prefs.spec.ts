import { afterEach, describe, expect, it } from 'vitest';
import {
  SIDEBAR_WIDTH_CSS_VAR,
  SIDEBAR_WIDTH_DEFAULT_PX,
  SIDEBAR_WIDTH_MAX_PX,
  SIDEBAR_WIDTH_MIN_PX,
  SIDEBAR_WIDTH_PX_KEY,
  applySavedSidebarWidthCss,
  applySidebarWidthCss,
  clampSidebarWidthPx,
  readSidebarWidthPx,
  writeSidebarWidthPx,
} from './sidebar-width-prefs';

describe('sidebar-width-prefs', () => {
  afterEach(() => {
    localStorage.removeItem(SIDEBAR_WIDTH_PX_KEY);
    document.documentElement.style.removeProperty(SIDEBAR_WIDTH_CSS_VAR);
  });

  it('clamps to min/max', () => {
    expect(clampSidebarWidthPx(10)).toBe(SIDEBAR_WIDTH_MIN_PX);
    expect(clampSidebarWidthPx(9999)).toBe(SIDEBAR_WIDTH_MAX_PX);
  });

  it('reads default then persisted value', () => {
    expect(readSidebarWidthPx()).toBe(SIDEBAR_WIDTH_DEFAULT_PX);
    writeSidebarWidthPx(300);
    expect(readSidebarWidthPx()).toBe(300);
  });

  it('treats non-numeric saved values as unset and clamps finite out-of-range', () => {
    localStorage.setItem(SIDEBAR_WIDTH_PX_KEY, 'nope');
    expect(readSidebarWidthPx()).toBe(SIDEBAR_WIDTH_DEFAULT_PX);
    applySavedSidebarWidthCss();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('');
    localStorage.setItem(SIDEBAR_WIDTH_PX_KEY, '9999');
    expect(readSidebarWidthPx()).toBe(SIDEBAR_WIDTH_MAX_PX);
    applySavedSidebarWidthCss();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe(
      `${SIDEBAR_WIDTH_MAX_PX}px`,
    );
  });

  it('applies clamped px to the CSS variable', () => {
    applySidebarWidthCss(12);
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe(
      `${SIDEBAR_WIDTH_MIN_PX}px`,
    );
  });

  it('applySaved leaves CSS fallback when unset and applies when saved', () => {
    applySavedSidebarWidthCss();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('');
    writeSidebarWidthPx(280);
    applySavedSidebarWidthCss();
    expect(document.documentElement.style.getPropertyValue(SIDEBAR_WIDTH_CSS_VAR)).toBe('280px');
  });
});
