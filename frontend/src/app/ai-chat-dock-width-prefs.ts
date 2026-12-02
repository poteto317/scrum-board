/** localStorage + CSS var sync for resizable AI chat dock width (px). */

export const AI_CHAT_DOCK_WIDTH_PX_KEY = 'scrum-board.ai-chat-dock-width-px';
export const AI_CHAT_DOCK_WIDTH_MIN_PX = 280;
export const AI_CHAT_DOCK_WIDTH_MAX_PX = 960;
export const AI_CHAT_DOCK_WIDTH_MAX_VW = 0.9;
export const AI_CHAT_DOCK_WIDTH_CSS_VAR = '--ai-chat-dock-width';
export const AI_CHAT_DOCK_MOBILE_MEDIA_QUERY = '(max-width: 639px)';

function viewportWidth(win?: Window | null): number {
  if (win && Number.isFinite(win.innerWidth) && win.innerWidth > 0) {
    return win.innerWidth;
  }
  if (typeof window !== 'undefined' && Number.isFinite(window.innerWidth) && window.innerWidth > 0) {
    return window.innerWidth;
  }
  return 1920;
}

export function maxAiChatDockWidthPx(win?: Window | null): number {
  const vw = viewportWidth(win);
  return Math.min(Math.floor(vw * AI_CHAT_DOCK_WIDTH_MAX_VW), AI_CHAT_DOCK_WIDTH_MAX_PX);
}

export function clampAiChatDockWidthPx(px: number, win?: Window | null): number {
  const max = maxAiChatDockWidthPx(win);
  return Math.min(Math.max(Math.round(px), AI_CHAT_DOCK_WIDTH_MIN_PX), max);
}

export function readAiChatDockWidthPx(
  storage: Storage = localStorage,
  win?: Window | null,
): number | null {
  try {
    const raw = storage.getItem(AI_CHAT_DOCK_WIDTH_PX_KEY);
    if (raw == null || raw.trim() === '') return null;
    const n = Number(raw);
    if (!Number.isFinite(n)) return null;
    return clampAiChatDockWidthPx(n, win);
  } catch {
    return null;
  }
}

export function writeAiChatDockWidthPx(
  px: number,
  storage: Storage = localStorage,
  win?: Window | null,
): void {
  try {
    storage.setItem(AI_CHAT_DOCK_WIDTH_PX_KEY, String(clampAiChatDockWidthPx(px, win)));
  } catch {
    /* quota / private mode */
  }
}

export function clearAiChatDockWidthPx(storage: Storage = localStorage): void {
  try {
    storage.removeItem(AI_CHAT_DOCK_WIDTH_PX_KEY);
  } catch {
    /* ignore */
  }
}

export function applyAiChatDockWidthCss(
  px: number,
  root: HTMLElement = document.documentElement,
  win?: Window | null,
): void {
  const view = win ?? root.ownerDocument.defaultView;
  root.style.setProperty(AI_CHAT_DOCK_WIDTH_CSS_VAR, `${clampAiChatDockWidthPx(px, view)}px`);
}

export function clearAiChatDockWidthCssOverride(root: HTMLElement = document.documentElement): void {
  root.style.removeProperty(AI_CHAT_DOCK_WIDTH_CSS_VAR);
}

export function isAiChatDockMobileViewport(win: Window = window): boolean {
  return win.matchMedia?.(AI_CHAT_DOCK_MOBILE_MEDIA_QUERY).matches ?? false;
}

/** Apply saved width on desktop; on mobile drop inline override so CSS media query wins. */
export function syncAiChatDockWidthFromPrefs(doc: Document = document): void {
  const root = doc.documentElement;
  const win = doc.defaultView;
  if (!win) return;
  if (isAiChatDockMobileViewport(win)) {
    clearAiChatDockWidthCssOverride(root);
    return;
  }
  const saved = readAiChatDockWidthPx(undefined, win);
  if (saved != null) applyAiChatDockWidthCss(saved, root, win);
  else clearAiChatDockWidthCssOverride(root);
}

/** Call at app bootstrap; returns cleanup for viewport media + resize listeners. */
export function initAiChatDockWidthSync(doc: Document = document): () => void {
  syncAiChatDockWidthFromPrefs(doc);
  const win = doc.defaultView;
  if (!win) return () => {};
  const onChange = () => syncAiChatDockWidthFromPrefs(doc);
  const mq = win.matchMedia?.(AI_CHAT_DOCK_MOBILE_MEDIA_QUERY);
  mq?.addEventListener('change', onChange);
  win.addEventListener('resize', onChange);
  return () => {
    mq?.removeEventListener('change', onChange);
    win.removeEventListener('resize', onChange);
  };
}