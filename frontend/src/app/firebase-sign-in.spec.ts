import { describe, expect, it, vi, afterEach } from 'vitest';
import {
  FIREBASE_INVALID_EMAIL,
  FIREBASE_LOGIN_FAILED,
  FIREBASE_TOO_MANY_ATTEMPTS,
  FIREBASE_USER_DISABLED,
  mapFirebaseAuthErrorMessage,
  signInWithEmailPassword,
} from './firebase-sign-in';

describe('mapFirebaseAuthErrorMessage', () => {
  it('maps credential failures to a shared fixed message without raw codes', () => {
    for (const code of [
      'INVALID_PASSWORD',
      'EMAIL_NOT_FOUND',
      'USER_NOT_FOUND',
      'INVALID_LOGIN_CREDENTIALS',
      'INVALID_PASSWORD : Password is invalid',
    ]) {
      expect(mapFirebaseAuthErrorMessage(code)).toBe(FIREBASE_LOGIN_FAILED);
      expect(mapFirebaseAuthErrorMessage(code)).not.toMatch(/INVALID_|EMAIL_NOT|USER_NOT/);
    }
  });

  it('maps known non-credential failures to fixed Japanese copy', () => {
    expect(mapFirebaseAuthErrorMessage('USER_DISABLED')).toBe(FIREBASE_USER_DISABLED);
    expect(mapFirebaseAuthErrorMessage('TOO_MANY_ATTEMPTS_TRY_LATER')).toBe(
      FIREBASE_TOO_MANY_ATTEMPTS,
    );
    expect(mapFirebaseAuthErrorMessage('INVALID_EMAIL')).toBe(FIREBASE_INVALID_EMAIL);
  });

  it('falls back to login-failed for unknown or empty codes', () => {
    expect(mapFirebaseAuthErrorMessage(undefined)).toBe(FIREBASE_LOGIN_FAILED);
    expect(mapFirebaseAuthErrorMessage('')).toBe(FIREBASE_LOGIN_FAILED);
    expect(mapFirebaseAuthErrorMessage('SOME_NEW_CODE')).toBe(FIREBASE_LOGIN_FAILED);
  });
});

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

  it('throws fixed Japanese message on INVALID_PASSWORD without leaking the code', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        ok: false,
        json: async () => ({ error: { message: 'INVALID_PASSWORD' } }),
      })),
    );
    await expect(
      signInWithEmailPassword({ apiKey: 'k', authDomain: 'd', projectId: 'p' }, 'a@b.c', 'bad'),
    ).rejects.toThrow(FIREBASE_LOGIN_FAILED);
    await expect(
      signInWithEmailPassword({ apiKey: 'k', authDomain: 'd', projectId: 'p' }, 'a@b.c', 'bad'),
    ).rejects.not.toThrow(/INVALID_PASSWORD/);
  });

  it('throws fixed Japanese message on EMAIL_NOT_FOUND', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => ({
        ok: false,
        json: async () => ({ error: { message: 'EMAIL_NOT_FOUND' } }),
      })),
    );
    await expect(
      signInWithEmailPassword({ apiKey: 'k', authDomain: 'd', projectId: 'p' }, 'missing@x', 'x'),
    ).rejects.toThrow(FIREBASE_LOGIN_FAILED);
  });
});
