import { DestroyRef, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Observable } from 'rxjs';
import { APIKeyCreated, APIKeyPublic } from './api';
import { errorMessage } from './api-error';

/** Narrow API surface used by the settings API-keys section. */
export type ApiKeysSettingsApi = {
  listAPIKeys: () => Observable<APIKeyPublic[]>;
  createAPIKey: (name: string) => Observable<APIKeyCreated>;
  revokeAPIKey: (id: number) => Observable<unknown>;
};

/**
 * API-key list / mint / revoke state for SettingsPage.
 * Kept as a plain helper (not a standalone component) to match other settings splits.
 */
export function createApiKeysSettings(api: ApiKeysSettingsApi, destroyRef: DestroyRef) {
  const apiKeysLoading = signal(true);
  const apiKeysError = signal('');
  const apiKeys = signal<APIKeyPublic[]>([]);
  const apiKeyName = signal('');
  const apiKeyCreating = signal(false);
  const apiKeyCreateError = signal('');
  const mintedKey = signal<APIKeyCreated | null>(null);
  const apiKeyRevokingId = signal<number | null>(null);
  let apiKeysGeneration = 0;

  function reloadAPIKeys() {
    const generation = ++apiKeysGeneration;
    apiKeysLoading.set(true);
    apiKeysError.set('');
    api
      .listAPIKeys()
      .pipe(takeUntilDestroyed(destroyRef))
      .subscribe({
        next: (keys) => {
          if (generation !== apiKeysGeneration) return;
          apiKeys.set(keys);
          apiKeysLoading.set(false);
        },
        error: (err) => {
          if (generation !== apiKeysGeneration) return;
          apiKeysError.set(errorMessage(err));
          apiKeysLoading.set(false);
        },
      });
  }

  function createAPIKey() {
    if (apiKeyCreating()) return;
    const name = apiKeyName().trim();
    if (!name) {
      apiKeyCreateError.set('名前を入力してください。');
      return;
    }
    apiKeyCreateError.set('');
    mintedKey.set(null);
    apiKeyCreating.set(true);
    api
      .createAPIKey(name)
      .pipe(takeUntilDestroyed(destroyRef))
      .subscribe({
        next: (created) => {
          apiKeyCreating.set(false);
          apiKeyName.set('');
          mintedKey.set(created);
          reloadAPIKeys();
        },
        error: (err) => {
          apiKeyCreating.set(false);
          apiKeyCreateError.set(errorMessage(err));
        },
      });
  }

  function revokeAPIKey(id: number) {
    if (apiKeyRevokingId() != null) return;
    apiKeyRevokingId.set(id);
    api
      .revokeAPIKey(id)
      .pipe(takeUntilDestroyed(destroyRef))
      .subscribe({
        next: () => {
          apiKeyRevokingId.set(null);
          reloadAPIKeys();
        },
        error: (err) => {
          apiKeyRevokingId.set(null);
          apiKeysError.set(errorMessage(err));
        },
      });
  }

  function dismissMintedKey() {
    mintedKey.set(null);
  }

  return {
    apiKeysLoading,
    apiKeysError,
    apiKeys,
    apiKeyName,
    apiKeyCreating,
    apiKeyCreateError,
    mintedKey,
    apiKeyRevokingId,
    reloadAPIKeys,
    createAPIKey,
    revokeAPIKey,
    dismissMintedKey,
  };
}

export type ApiKeysSettings = ReturnType<typeof createApiKeysSettings>;
