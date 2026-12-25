import { isGuestPage } from './guest-page';

export type UserRole = 'admin' | 'member';

export type UserPublic = {
  id: number;
  loginName: string;
  displayName: string;
  /** 管理者以外には、自分以外の人の role は届かない */
  role?: UserRole;
  disabled: boolean;
  passwordExpired?: boolean;
  /** お試しの一時アカウントが消える時刻（RFC 3339）。お試しの人だけに届く */
  trialEndsAt?: string;
};

/** Same-origin relative path only; rejects protocol-relative and absolute URLs. */
export function safeReturnUrl(raw: string | null | undefined): string | null {
  if (raw == null) return null;
  const value = raw.trim();
  if (!value.startsWith('/') || value.startsWith('//')) return null;
  if (value.includes('://')) return null;
  if (isGuestPage(value)) return null;
  return value;
}

export function isUnauthorized(error: unknown): boolean {
  return (
    typeof error === 'object' &&
    error != null &&
    'status' in error &&
    (error as { status: number }).status === 401
  );
}
