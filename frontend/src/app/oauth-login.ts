import { safeReturnUrl } from './auth';
import type { OAuthProvider } from './oauth-provider';

export function oauthLoginUrl(provider: OAuthProvider, returnUrl: string | null): string {
  const safe = safeReturnUrl(returnUrl);
  const start = `/api/auth/${provider.key}/start`;
  return safe ? `${start}?returnUrl=${encodeURIComponent(safe)}` : start;
}
