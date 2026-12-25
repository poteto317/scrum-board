import type { AIChatModel, AIProvider } from './api-ai';

/**
 * 送る provider（選べるものが無ければ null で、付けずに送る）と、覚えていたが今は選べないもの。
 * 一覧が分からないときは、覚えた選択か、無ければ claude を送る。送り先をサーバーに任せると、
 * 案内を出さないまま OpenAI へ送ることがあるため。使えなければサーバーが断る。
 */
export function resolveProvider(
  models: readonly AIChatModel[] | undefined,
  saved: AIProvider | null,
): { provider: AIProvider | null; unavailable: AIProvider | null } {
  if (!models) return { provider: saved ?? 'claude', unavailable: null };
  if (models.some((m) => m.provider === saved)) return { provider: saved, unavailable: null };
  const provider = models[0]?.provider ?? null;
  return { provider, unavailable: provider && saved };
}
