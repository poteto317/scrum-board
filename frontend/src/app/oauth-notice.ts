import type { OAuthProvider } from './oauth-provider';

export type OAuthNotice = { error: boolean; text: string };

type Page = 'login' | 'settings';

const limited = {
  error: true,
  text: '試行回数が上限に達しました。しばらくしてから再度お試しください。',
};

function notices(name: string): Record<Page, Map<string, OAuthNotice>> {
  return {
    login: new Map([
      [
        'failed',
        {
          error: true,
          text: `${name} ログインに失敗しました。未連携の場合は通常の方法でログインし、設定から連携してください。`,
        },
      ],
      ['limited', limited],
    ]),
    settings: new Map([
      ['failed', { error: true, text: `${name} との連携に失敗しました。もう一度お試しください。` }],
      ['limited', limited],
      ['linked', { error: false, text: `${name} アカウントを連携しました。` }],
      ['conflict', { error: true, text: 'すでに連携済みです。連携状態を確認してください。' }],
    ]),
  };
}

/** The message for the result the server redirected back with, such as `?github=failed`. */
export function oauthNotice(
  provider: OAuthProvider,
  code: string | null,
  page: Page,
): OAuthNotice | null {
  return notices(provider.name)[page].get(code ?? '') ?? null;
}
