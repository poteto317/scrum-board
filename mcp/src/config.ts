// authHeader is Basic; apiKey is sent as X-Api-Key. loadConfig sets at most one of them.
export type Config = { baseUrl: string; authHeader: string | null; apiKey: string | null };

// Printable ASCII without space: the key becomes a header value, so anything else would make fetch throw
// (surfacing as a misleading network_error) or allow header injection.
const API_KEY_PATTERN = /^[\x21-\x7e]+$/;

function isLoopbackHostname(hostname: string): boolean {
  const h = hostname.toLowerCase();
  return h === 'localhost' || h === '127.0.0.1' || h === '::1' || h === '[::1]';
}

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
  const raw = env.SCRUM_BOARD_BASE_URL?.trim() || 'http://127.0.0.1:4200';
  const baseUrl = raw.replace(/\/+$/, '');
  let parsed: URL;
  try {
    parsed = new URL(baseUrl);
  } catch {
    throw new Error('invalid_base_url');
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    throw new Error('invalid_base_url');
  }
  const apiKey = env.SCRUM_BOARD_API_KEY?.trim() || null;
  // Fixed messages only: the key must never appear in an error.
  if (apiKey !== null && !API_KEY_PATTERN.test(apiKey)) {
    throw new Error('invalid_api_key');
  }

  const user = env.SCRUM_BOARD_AUTH_USER;
  const pass = env.SCRUM_BOARD_AUTH_PASSWORD;
  const hasAuthCreds =
    user !== undefined && user !== '' && pass !== undefined && pass !== '';

  // One rule for every credential: never send it over plain http to a non-loopback host.
  const sendsCredential = apiKey !== null || hasAuthCreds;
  if (sendsCredential && parsed.protocol === 'http:' && !isLoopbackHostname(parsed.hostname)) {
    throw new Error('insecure_auth_transport');
  }

  // With a key, Basic is not sent: no real password on the wire and no Basic failure counter spent.
  if (apiKey !== null) {
    return { baseUrl, authHeader: null, apiKey };
  }
  const authHeader = hasAuthCreds
    ? `Basic ${Buffer.from(`${user}:${pass}`, 'utf8').toString('base64')}`
    : null;
  return { baseUrl, authHeader, apiKey: null };
}
