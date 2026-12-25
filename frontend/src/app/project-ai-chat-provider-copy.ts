import type { AIChatModel, AIProvider } from './api-ai';

const NAMES: Record<AIProvider, string> = { claude: 'Claude', openai: 'OpenAI' };

export const OPENAI_DESTINATION_NOTICE =
  '質問とこの会話のやりとり、添付した画像、答えるために読んだアイテムの内容を OpenAI へ送ります。';

export function chatModelLabel({ provider, model }: AIChatModel): string {
  const name = NAMES[provider] ?? provider;
  return model ? `${name}（${model}）` : name;
}

/** 送り先の案内。知らせることが無ければ空文字 */
export function providerNotice(resolved: {
  provider: AIProvider | null;
  unavailable: AIProvider | null;
}): string {
  const { provider, unavailable } = resolved;
  const replaced =
    provider && unavailable
      ? `前に選んだ ${NAMES[unavailable]} は今は使えないため、${NAMES[provider] ?? provider} を使います。`
      : '';
  return replaced + (provider === 'openai' ? OPENAI_DESTINATION_NOTICE : '');
}
