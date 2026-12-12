/**
 * Login + optional gateway Basic helpers, used by scrum-board-upload-cli.mjs and by the upload and
 * measure scripts.
 * Does not log secrets.
 */
export const SESSION_COOKIE = 'sb_session';

export function assertSafeBasicTransport(baseUrl, _hasBasic, die) {
  // Always enforce: upload scripts send login password + session cookie (not only Basic).
  let u;
  try {
    u = new URL(baseUrl);
  } catch {
    die(`invalid --base-url: ${baseUrl}`);
  }
  const host = u.hostname;
  const loopback =
    host === 'localhost' || host === '127.0.0.1' || host === '::1' || host === '[::1]';
  if (u.protocol === 'https:') return;
  if (u.protocol === 'http:' && loopback) return;
  die('base URL must be https or loopback http (credentials are always sent)');
}

export function basicHeader(user, pass) {
  return 'Basic ' + Buffer.from(`${user}:${pass}`, 'utf8').toString('base64');
}

export function cookieHeaderFromResponse(res) {
  const list =
    typeof res.headers.getSetCookie === 'function' ? res.headers.getSetCookie() : [];
  for (const raw of list) {
    const first = String(raw).split(';')[0];
    const eq = first.indexOf('=');
    if (eq <= 0) continue;
    if (first.slice(0, eq).trim() === SESSION_COOKIE) return first.trim();
  }
  const legacy = res.headers.get('set-cookie');
  if (!legacy) return '';
  for (const raw of String(legacy).split(/,(?=\s*[^;=]+=[^;]*)/)) {
    const first = raw.split(';')[0].trim();
    if (first.startsWith(SESSION_COOKIE + '=')) return first;
  }
  return '';
}

export async function loginSession({ baseUrl, loginName, password, headers, die }) {
  const loginRes = await fetch(`${baseUrl}/api/auth/login`, {
    method: 'POST',
    headers,
    body: JSON.stringify({ loginName, password }),
    redirect: 'manual',
  });
  if (!loginRes.ok) {
    die(`login failed: ${loginRes.status}`);
  }
  const sessionCookie = cookieHeaderFromResponse(loginRes);
  if (!sessionCookie) die('login ok but sb_session cookie missing');
  return sessionCookie;
}
