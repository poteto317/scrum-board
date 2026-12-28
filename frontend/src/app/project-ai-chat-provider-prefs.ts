import type { AIChatModel, AIProvider } from './api-ai';

/** 選んだ AI は、利用者ごとにこのブラウザーに覚える */
export function aiProviderKey(userId: number): string {
  return `scrum-board.projectAiChat.provider.${userId}`;
}

export function readSavedProvider(userId: number | null): AIProvider | null {
  return readSavedChoice(userId)?.provider ?? null;
}

export function readSavedChoice(userId: number | null): AIChatModel | null {
  if (userId == null) return null;
  try {
    const saved = localStorage.getItem(aiProviderKey(userId));
    if (!saved) return null;
    if (saved === 'claude' || saved === 'openai') return { provider: saved, model: '' };
    const { provider, model } = JSON.parse(saved);
    return (provider === 'claude' || provider === 'openai') && typeof model === 'string'
      ? { provider, model } : null;
  } catch {
    return null;
  }
}

export function saveProvider(userId: number | null, provider: AIProvider, model = ''): void {
  if (userId == null) return;
  try {
    localStorage.setItem(aiProviderKey(userId), model ? JSON.stringify({ provider, model }) : provider);
  } catch {
    /* ignore quota / private mode */
  }
}
