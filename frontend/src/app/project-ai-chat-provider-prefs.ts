import type { AIProvider } from './api-ai';

/** 選んだ AI は、利用者ごとにこのブラウザーに覚える */
export function aiProviderKey(userId: number): string {
  return `scrum-board.projectAiChat.provider.${userId}`;
}

export function readSavedProvider(userId: number | null): AIProvider | null {
  if (userId == null) return null;
  try {
    const saved = localStorage.getItem(aiProviderKey(userId));
    return saved === 'claude' || saved === 'openai' ? saved : null;
  } catch {
    return null;
  }
}

export function saveProvider(userId: number | null, provider: AIProvider): void {
  if (userId == null) return;
  try {
    localStorage.setItem(aiProviderKey(userId), provider);
  } catch {
    /* ignore quota / private mode */
  }
}
