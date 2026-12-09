import { FirebasePublicConfig } from './api';

/** Fixed Japanese copy for Identity Toolkit failures (never leak raw codes). */
export const FIREBASE_LOGIN_FAILED = 'ログインに失敗しました。';
export const FIREBASE_USER_DISABLED = 'このアカウントは無効です。';
export const FIREBASE_TOO_MANY_ATTEMPTS =
  '試行回数が上限に達しました。しばらくしてから再度お試しください。';
export const FIREBASE_INVALID_EMAIL = 'メールアドレスの形式が正しくありません。';

/**
 * Maps Identity Toolkit error.message codes to fixed Japanese UI text.
 * Wrong-password / user-not-found share one message to avoid account enumeration.
 */
export function mapFirebaseAuthErrorMessage(raw: string | undefined): string {
  const code = (raw ?? '').trim().split(/[\s:]/)[0]?.toUpperCase() ?? '';
  switch (code) {
    case 'INVALID_PASSWORD':
    case 'EMAIL_NOT_FOUND':
    case 'USER_NOT_FOUND':
    case 'INVALID_LOGIN_CREDENTIALS':
      return FIREBASE_LOGIN_FAILED;
    case 'USER_DISABLED':
      return FIREBASE_USER_DISABLED;
    case 'TOO_MANY_ATTEMPTS_TRY_LATER':
      return FIREBASE_TOO_MANY_ATTEMPTS;
    case 'INVALID_EMAIL':
      return FIREBASE_INVALID_EMAIL;
    default:
      return FIREBASE_LOGIN_FAILED;
  }
}

/** Firebase Identity Toolkit email/password sign-in (no Admin SDK / client SDK dependency). */
export async function signInWithEmailPassword(
  cfg: FirebasePublicConfig,
  email: string,
  password: string,
): Promise<string> {
  const url = `https://identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=${encodeURIComponent(cfg.apiKey)}`;
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password, returnSecureToken: true }),
  });
  const body = (await res.json().catch(() => ({}))) as {
    idToken?: string;
    error?: { message?: string };
  };
  if (!res.ok || !body.idToken) {
    throw new Error(mapFirebaseAuthErrorMessage(body.error?.message));
  }
  return body.idToken;
}
