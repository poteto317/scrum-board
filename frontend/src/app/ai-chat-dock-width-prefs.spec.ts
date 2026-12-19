import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  AI_CHAT_DOCK_WIDTH_CSS_VAR,
  AI_CHAT_DOCK_WIDTH_MAX_PX,
  AI_CHAT_DOCK_WIDTH_MIN_PX,
  AI_CHAT_DOCK_WIDTH_PX_KEY,
  clampAiChatDockWidthPx,
  clearAiChatDockWidthPx,
  initAiChatDockWidthSync,
  maxAiChatDockWidthPx,
  readAiChatDockWidthPx,
  syncAiChatDockWidthFromPrefs,
  writeAiChatDockWidthPx,
} from './ai-chat-dock-width-prefs';

describe('ai-chat-dock-width-prefs', () => {
  afterEach(() => {
    clearAiChatDockWidthPx();
    document.documentElement.style.removeProperty(AI_CHAT_DOCK_WIDTH_CSS_VAR);
    vi.restoreAllMocks();
    // Tests run in shared workers (isolate: false); a matchMedia stub left as mobile turns later board specs mobile.
    vi.unstubAllGlobals();
  });

  it('clamps to min, max vw, and absolute max', () => {
    const win = { innerWidth: 1200 } as Window;
    expect(maxAiChatDockWidthPx(win)).toBe(Math.min(1080, AI_CHAT_DOCK_WIDTH_MAX_PX));
    expect(clampAiChatDockWidthPx(100, win)).toBe(AI_CHAT_DOCK_WIDTH_MIN_PX);
    expect(clampAiChatDockWidthPx(2000, win)).toBe(maxAiChatDockWidthPx(win));
    expect(clampAiChatDockWidthPx(400.4, win)).toBe(400);
  });

  it('returns null for missing or invalid storage values', () => {
    expect(readAiChatDockWidthPx()).toBeNull();
    localStorage.setItem(AI_CHAT_DOCK_WIDTH_PX_KEY, 'nope');
    expect(readAiChatDockWidthPx()).toBeNull();
    localStorage.setItem(AI_CHAT_DOCK_WIDTH_PX_KEY, '');
    expect(readAiChatDockWidthPx()).toBeNull();
  });

  it('round-trips clamped width', () => {
    writeAiChatDockWidthPx(350);
    expect(localStorage.getItem(AI_CHAT_DOCK_WIDTH_PX_KEY)).toBe('350');
    expect(readAiChatDockWidthPx()).toBe(350);
    writeAiChatDockWidthPx(50);
    expect(readAiChatDockWidthPx()).toBe(AI_CHAT_DOCK_WIDTH_MIN_PX);
  });

  it('applies saved width on desktop sync and clears override on mobile', () => {
    writeAiChatDockWidthPx(420);
    let desktop = true;
    vi.stubGlobal(
      'matchMedia',
      vi.fn(() => ({
        matches: !desktop,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      })),
    );
    syncAiChatDockWidthFromPrefs(document);
    expect(document.documentElement.style.getPropertyValue(AI_CHAT_DOCK_WIDTH_CSS_VAR).trim()).toBe(
      '420px',
    );
    desktop = false;
    syncAiChatDockWidthFromPrefs(document);
    expect(document.documentElement.style.getPropertyValue(AI_CHAT_DOCK_WIDTH_CSS_VAR)).toBe('');
  });

  it('init registers media listener and re-syncs', () => {
    let listener: (() => void) | undefined;
    const addEventListener = vi.fn((_ev: string, fn: () => void) => {
      listener = fn;
    });
    const removeEventListener = vi.fn();
    let mobile = false;
    vi.stubGlobal(
      'matchMedia',
      vi.fn(() => ({
        get matches() {
          return mobile;
        },
        addEventListener,
        removeEventListener,
      })),
    );
    const resizeAdd = vi.spyOn(window, 'addEventListener');
    const resizeRemove = vi.spyOn(window, 'removeEventListener');
    writeAiChatDockWidthPx(500);
    const stop = initAiChatDockWidthSync(document);
    expect(document.documentElement.style.getPropertyValue(AI_CHAT_DOCK_WIDTH_CSS_VAR).trim()).toBe(
      '500px',
    );
    expect(resizeAdd).toHaveBeenCalledWith('resize', expect.any(Function));
    mobile = true;
    listener?.();
    expect(document.documentElement.style.getPropertyValue(AI_CHAT_DOCK_WIDTH_CSS_VAR)).toBe('');
    stop();
    expect(removeEventListener).toHaveBeenCalled();
    expect(resizeRemove).toHaveBeenCalledWith('resize', expect.any(Function));
  });
});