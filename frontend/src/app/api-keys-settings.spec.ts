import { DestroyRef } from '@angular/core';
import { of, Subject } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { APIKeyCreated, APIKeyPublic } from './api';
import { createApiKeysSettings } from './api-keys-settings';

function mockDestroyRef(): DestroyRef {
  return {
    onDestroy: (fn: () => void) => fn,
  } as DestroyRef;
}

function minted(partial: Partial<APIKeyCreated> = {}): APIKeyCreated {
  return {
    id: 1,
    name: 'cli',
    keyPrefix: 'sbk_abcd1234',
    apiKey: 'sbk_' + 'ab'.repeat(32),
    createdAt: '2026-01-01T00:00:00Z',
    lastUsedAt: null,
    ...partial,
  };
}

function listed(partial: Partial<APIKeyPublic> = {}): APIKeyPublic {
  return {
    id: 1,
    name: 'cli',
    keyPrefix: 'sbk_abcd1234',
    createdAt: '2026-01-01T00:00:00Z',
    lastUsedAt: null,
    ...partial,
  };
}

describe('createApiKeysSettings', () => {
  it('blocks issuance during loading and failure, then issues only for the selected project', () => {
    const pending = new Subject<{ projects: [] }>();
    const createAPIKey = vi.fn(() => of(minted({ projectId: 7 })));
    const settings = createApiKeysSettings(
      {
        listProjects: vi
          .fn()
          .mockReturnValueOnce(pending)
          .mockReturnValue(
            of({
              projects: [{ id: 7, name: 'App', position: 1 }],
            }),
          ),
        listAPIKeys: () => of([]),
        revokeAPIKey: () => of(''),
        createAPIKey,
      },
      mockDestroyRef(),
    );
    settings.apiKeyName.set('cli');
    settings.createAPIKey();
    pending.error(new Error());
    settings.createAPIKey();
    expect(createAPIKey).not.toHaveBeenCalled();
    settings.loadProjects();
    settings.projectId.set(7);
    settings.createAPIKey();
    expect(createAPIKey).toHaveBeenCalledWith('cli', 7);
    expect(settings.scopeLabel(settings.mintedKey()?.projectId)).toBe('App (#7)');
    expect(settings.scopeLabel(99)).toBe('プロジェクト (#99)');
    expect(settings.scopeLabel()).toBe('全プロジェクト');
  });

  it('rejects empty name without calling createAPIKey', () => {
    const createAPIKey = vi.fn(() => of(minted()));
    const settings = createApiKeysSettings(
      {
        listProjects: () => of({ projects: [] }),
        listAPIKeys: vi.fn(() => of([])),
        createAPIKey,
        revokeAPIKey: vi.fn(() => of('')),
      },
      mockDestroyRef(),
    );
    settings.apiKeyName.set('   ');
    settings.createAPIKey();
    expect(createAPIKey).not.toHaveBeenCalled();
    expect(settings.apiKeyCreateError()).toBe('名前を入力してください。');
  });

  it('createAPIKey calls API and stores minted key', () => {
    const created = minted({ name: 'deploy' });
    const createAPIKey = vi.fn(() => of(created));
    const listAPIKeys = vi.fn(() => of([listed({ name: 'deploy' })]));
    const settings = createApiKeysSettings(
      {
        listProjects: () => of({ projects: [] }),
        listAPIKeys,
        createAPIKey,
        revokeAPIKey: vi.fn(() => of('')),
      },
      mockDestroyRef(),
    );
    settings.apiKeyName.set('deploy');
    settings.createAPIKey();
    expect(createAPIKey).toHaveBeenCalledWith('deploy');
    expect(settings.mintedKey()).toEqual(created);
    expect(settings.apiKeyName()).toBe('');
    expect(settings.apiKeyCreating()).toBe(false);
    expect(listAPIKeys).toHaveBeenCalled();
  });

  it('revokeAPIKey calls API and reloads', () => {
    const revokeAPIKey = vi.fn(() => of(''));
    const listAPIKeys = vi.fn(() => of([]));
    const settings = createApiKeysSettings(
      {
        listProjects: () => of({ projects: [] }),
        listAPIKeys,
        createAPIKey: vi.fn(() => of(minted())),
        revokeAPIKey,
      },
      mockDestroyRef(),
    );
    settings.revokeAPIKey(7);
    expect(revokeAPIKey).toHaveBeenCalledWith(7);
    expect(settings.apiKeyRevokingId()).toBeNull();
    expect(listAPIKeys).toHaveBeenCalled();
  });

  it('discards stale list responses after a newer reload', () => {
    const first = new Subject<APIKeyPublic[]>();
    const second = new Subject<APIKeyPublic[]>();
    const listAPIKeys = vi
      .fn()
      .mockReturnValueOnce(first)
      .mockReturnValueOnce(second);
    const settings = createApiKeysSettings(
      {
        listProjects: () => of({ projects: [] }),
        listAPIKeys,
        createAPIKey: vi.fn(() => of(minted())),
        revokeAPIKey: vi.fn(() => of('')),
      },
      mockDestroyRef(),
    );
    settings.reloadAPIKeys();
    settings.reloadAPIKeys();
    second.next([listed({ id: 2, name: 'newer' })]);
    second.complete();
    expect(settings.apiKeys()).toEqual([listed({ id: 2, name: 'newer' })]);
    first.next([listed({ id: 1, name: 'stale' })]);
    first.complete();
    expect(settings.apiKeys()).toEqual([listed({ id: 2, name: 'newer' })]);
    expect(settings.apiKeysLoading()).toBe(false);
  });

  it('discards stale list errors after a newer reload', () => {
    const first = new Subject<APIKeyPublic[]>();
    const second = new Subject<APIKeyPublic[]>();
    const listAPIKeys = vi
      .fn()
      .mockReturnValueOnce(first)
      .mockReturnValueOnce(second);
    const settings = createApiKeysSettings(
      {
        listProjects: () => of({ projects: [] }),
        listAPIKeys,
        createAPIKey: vi.fn(() => of(minted())),
        revokeAPIKey: vi.fn(() => of('')),
      },
      mockDestroyRef(),
    );
    settings.reloadAPIKeys();
    settings.reloadAPIKeys();
    second.next([listed({ id: 3, name: 'ok' })]);
    second.complete();
    first.error({ status: 500, error: { message: 'stale failure' } });
    expect(settings.apiKeys()).toEqual([listed({ id: 3, name: 'ok' })]);
    expect(settings.apiKeysError()).toBe('');
  });
});
