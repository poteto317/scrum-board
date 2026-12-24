export type Config = { baseUrl: string; apiKey: string | null };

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

  if (apiKey !== null && parsed.protocol === 'http:' && !isLoopbackHostname(parsed.hostname)) {
    throw new Error('insecure_auth_transport');
  }

  return { baseUrl, apiKey };
}
