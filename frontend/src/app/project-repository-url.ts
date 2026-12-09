/** Keep in sync with BE validateRepositoryURL / isAllowedRepositoryURL. */
export const MAX_REPOSITORY_URL_LEN = 2048;

export function isAllowedRepositoryUrl(raw: string): boolean {
  const s = raw.trim();
  if (!s || [...s].length > MAX_REPOSITORY_URL_LEN) return false;
  // Require a literal https:// prefix so WHATWG URL normalization cannot
  // accept https:/host or https:///host that Go net/url rejects (empty Host).
  if (!s.startsWith('https://')) return false;
  const afterScheme = s.slice('https://'.length);
  const authority = afterScheme.split('/')[0] ?? '';
  if (!authority || authority.includes('@')) return false;
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return false;
  }
  if (u.protocol !== 'https:' || !u.host) return false;
  // Match Go net/url: any userinfo (including empty user `https://@host`) is rejected.
  if (u.username || u.password) return false;
  return true;
}

/** Empty → clear (''). Invalid non-empty → null. */
export function normalizeRepositoryUrlInput(raw: string): string | null {
  const s = raw.trim();
  if (!s) return '';
  return isAllowedRepositoryUrl(s) ? s : null;
}
