import { FirebasePublicConfig } from './api';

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
    throw new Error(body.error?.message || 'Firebase ログインに失敗しました。');
  }
  return body.idToken;
}
