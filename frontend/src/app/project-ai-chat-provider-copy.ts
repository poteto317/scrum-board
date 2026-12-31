import type { AIChatModel, AIProvider } from './api-ai';

const NAMES: Record<AIProvider, string> = { claude: 'Claude', openai: 'OpenAI' };

export const OPENAI_DESTINATION_NOTICE =
  '質問とこの会話のやりとり、添付した画像、答えるために読んだアイテムの内容を OpenAI へ送ります。';

export function chatModelLabel({ provider, model }: AIChatModel): string {
  const name = NAMES[provider] ?? provider;
  return model ? `${name}（${model}）` : name;
}

export const OPENAI_TODO_DESTINATION_NOTICE = '下書きを OpenAI へ送ります。';

/** 送り先の案内。知らせることが無ければ空文字。Todo の作成では、校正で下書きだけを送る */
export function providerNotice(
  resolved: { provider: AIProvider | null; unavailable: AIProvider | null },
  purpose: 'chat' | 'todo' = 'chat',
): string {
  const { provider, unavailable } = resolved;
  const replaced =
    provider && unavailable
      ? `前に選んだ ${NAMES[unavailable]} は今は使えないため、${NAMES[provider] ?? provider} を使います。`
      : '';
  const destination =
    purpose === 'todo' ? OPENAI_TODO_DESTINATION_NOTICE : OPENAI_DESTINATION_NOTICE;
  return replaced + (provider === 'openai' ? destination : '');
}
