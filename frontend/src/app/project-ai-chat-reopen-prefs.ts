/** localStorage key and helpers for AI chat reopen mode (new vs latest). */

export const AI_CHAT_REOPEN_MODE_KEY = 'scrum-board.projectAiChat.reopenMode';

export type AiChatReopenMode = 'new' | 'latest';

/** In-memory override so Vitest workers that share --localstorage-file stay isolated. */
let readOverride: AiChatReopenMode | null = null;

/** @internal test-only — prefer this over writing localStorage in unit tests. */
export function setAiChatReopenModeReadOverrideForTests(mode: AiChatReopenMode | null) {
  readOverride = mode;
}

export function readAiChatReopenMode(): AiChatReopenMode {
  if (readOverride != null) return readOverride;
  try {
    const raw = localStorage.getItem(AI_CHAT_REOPEN_MODE_KEY);
    return raw === 'latest' ? 'latest' : 'new';
  } catch {
    return 'new';
  }
}

export function writeAiChatReopenMode(mode: AiChatReopenMode) {
  try {
    localStorage.setItem(AI_CHAT_REOPEN_MODE_KEY, mode);
  } catch {
    /* ignore quota / private mode */
  }
  // Settings 保存後は実ストレージを優先（テスト override を落とす）
  readOverride = null;
}