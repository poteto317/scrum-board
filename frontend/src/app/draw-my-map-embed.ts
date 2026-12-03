/**
 * Default hosts allowed for draw-my-map iframe embeds.
 * Keep in sync with BE `defaultDrawMyMapEmbedHosts` and CSP `frame-src`
 * (not the runtime env DRAW_MY_MAP_EMBED_HOSTS — update FE + CSP in the same deploy).
 */
export const DEFAULT_DRAW_MY_MAP_EMBED_HOSTS = ['draw-my-map.example'] as const;

/** https + allowlisted host + "/share/" in the path (query/fragment alone do not qualify). */
export function isAllowedDrawMyMapEmbedUrl(raw: string): boolean {
  const s = raw.trim();
  if (!s || s.length > 2048) return false;
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return false;
  }
  const host = u.hostname.toLowerCase();
  const hostOk = (DEFAULT_DRAW_MY_MAP_EMBED_HOSTS as readonly string[]).includes(host);
  return (
    u.protocol === 'https:' &&
    !u.username &&
    !u.password &&
    hostOk &&
    u.pathname.includes('/share/')
  );
}

export function sanitizeDrawMyMapEmbedUrl(raw: string | null | undefined): string | null {
  if (raw == null || !isAllowedDrawMyMapEmbedUrl(raw)) return null;
  return raw;
}
