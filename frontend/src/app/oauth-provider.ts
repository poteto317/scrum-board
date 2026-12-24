import type { PublicConfig } from './api-auth';

/** A provider whose login the server handles by redirects. Google signs in on the page instead. */
export type OAuthProvider = {
  /** In API paths and in the result parameter the server redirects back with. */
  key: 'github' | 'apple' | 'x';
  name: string;
  /** The public config flag that is true while the server has this provider configured. */
  configKey: 'githubLogin' | 'appleLogin' | 'xLogin';
  loginLabel: string;
  linkHint: string;
};

export const github: OAuthProvider = {
  key: 'github',
  name: 'GitHub',
  configKey: 'githubLogin',
  loginLabel: 'GitHub でログイン',
  linkHint:
    '未連携の場合は、下のボタンからご本人の GitHub アカウントを選択してください。連携後は変更できません。',
};

export const apple: OAuthProvider = {
  key: 'apple',
  name: 'Apple',
  configKey: 'appleLogin',
  // Apple's own wording, unlike the ログイン used everywhere else.
  loginLabel: 'Appleでサインイン',
  // Apple cannot be asked to let people choose an account.
  linkHint:
    'Apple の画面に出るアカウントが、ご本人のものか確かめてください。連携後は変更できません。',
};

export const x: OAuthProvider = {
  key: 'x',
  name: 'X',
  configKey: 'xLogin',
  loginLabel: 'X でログイン',
  // X documents no way to let people choose an account, and its screen asks for access to posts.
  linkHint:
    'X の画面に出るアカウントが、ご本人のものか確かめてください。違うときは許可せず、X でアカウントを切り替えてからやり直してください。ポストを見る権限も求められますが、読み取りません。連携後は変更できません。',
};

/** In the order they are shown. */
export const oauthProviders: readonly OAuthProvider[] = [github, apple, x];

export function enabledOAuthProviders(config: PublicConfig): OAuthProvider[] {
  return oauthProviders.filter((provider) => config[provider.configKey] === true);
}
