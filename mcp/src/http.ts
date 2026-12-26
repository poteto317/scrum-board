import type { Config } from './config.js';

export type ApiOk<T> = { ok: true; status: number; data: T };
export type ApiErr = { ok: false; status: number | null; reason: string };

export type HttpClient = {
  request<T>(method: string, path: string, body?: unknown): Promise<ApiOk<T> | ApiErr>;
};

/** The one server code an agent can act on. Any other body stays out of the result. */
export const ASSIGNEE_REQUIRED = 'assignee_required';

async function failureReason(response: Response): Promise<string> {
  if (response.status === 400) {
    try {
      const body = (await response.json()) as { code?: unknown } | null;
      if (body?.code === ASSIGNEE_REQUIRED) return ASSIGNEE_REQUIRED;
    } catch {
      // Not JSON: the status is all there is to tell.
    }
  }
  return `HTTP ${response.status}`;
}

export function createHttpClient(config: Config): HttpClient {
  return {
    async request<T>(method: string, path: string, body?: unknown): Promise<ApiOk<T> | ApiErr> {
      const headers: Record<string, string> = {};
      if (config.apiKey) {
        headers['X-Api-Key'] = config.apiKey;
      }
      if (body !== undefined) {
        headers['Content-Type'] = 'application/json';
      }

      let response: Response;
      try {
        response = await fetch(`${config.baseUrl}${path}`, {
          method,
          headers,
          // Never follow redirects: fetch drops Authorization on a cross-origin redirect but keeps custom
          // headers such as X-Api-Key, so a 3xx from the configured host could send the key elsewhere.
          // A 3xx is returned as a plain HTTP failure instead.
          redirect: 'manual',
          body: body !== undefined ? JSON.stringify(body) : undefined,
        });
      } catch {
        return { ok: false, status: null, reason: 'network_error' };
      }

      if (response.status < 200 || response.status >= 300) {
        return { ok: false, status: response.status, reason: await failureReason(response) };
      }

      try {
        const data = (await response.json()) as T;
        return { ok: true, status: response.status, data };
      } catch {
        return { ok: false, status: response.status, reason: 'invalid_json' };
      }
    },
  };
}
