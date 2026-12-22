export type GitHubNotice = { error: boolean; text: string };

const limited = {
  error: true,
  text: '試行回数が上限に達しました。しばらくしてから再度お試しください。',
};

const notices: Record<'login' | 'settings', Map<string, GitHubNotice>> = {
  login: new Map([
    [
      'failed',
      {
        error: true,
        text: 'GitHub ログインに失敗しました。未連携の場合は通常の方法でログインし、設定から連携してください。',
      },
    ],
    ['limited', limited],
  ]),
  settings: new Map([
    ['failed', { error: true, text: 'GitHub との連携に失敗しました。もう一度お試しください。' }],
    ['limited', limited],
    ['linked', { error: false, text: 'GitHub アカウントを連携しました。' }],
    ['conflict', { error: true, text: 'すでに連携済みです。連携状態を確認してください。' }],
  ]),
};

/** The message for the `?github=` result the server redirected back with. */
export function githubNotice(code: string | null, page: 'login' | 'settings'): GitHubNotice | null {
  return notices[page].get(code ?? '') ?? null;
}
