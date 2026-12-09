import { describe, expect, it, vi, afterEach } from 'vitest';
import { signInWithEmailPassword } from './firebase-sign-in';

describe('signInWithEmailPassword', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('returns idToken on success', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        ok: true,
        json: async () => ({ idToken: 'tok-123' }),
      })),
    );
    const tok = await signInWithEmailPassword(
      { apiKey: 'k', authDomain: 'd', projectId: 'p' },
      'a@b.c',
      'secret',
    );
    expect(tok).toBe('tok-123');
    expect(fetch).toHaveBeenCalled();
  });

  it('throws on Firebase error', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        ok: false,
        json: async () => ({ error: { message: 'INVALID_PASSWORD' } }),
      })),
    );
    await expect(
      signInWithEmailPassword({ apiKey: 'k', authDomain: 'd', projectId: 'p' }, 'a@b.c', 'bad'),
    ).rejects.toThrow(/INVALID_PASSWORD/);
  });
});
