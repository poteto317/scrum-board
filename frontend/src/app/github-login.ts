import { safeReturnUrl } from './auth';

export function githubLoginUrl(returnUrl: string | null): string {
  const safe = safeReturnUrl(returnUrl);
  const start = '/api/auth/github/start';
  return safe ? `${start}?returnUrl=${encodeURIComponent(safe)}` : start;
}
