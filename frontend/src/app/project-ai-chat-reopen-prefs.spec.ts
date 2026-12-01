import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  AI_CHAT_REOPEN_MODE_KEY,
  readAiChatReopenMode,
  setAiChatReopenModeReadOverrideForTests,
  writeAiChatReopenMode,
} from './project-ai-chat-reopen-prefs';

describe('project-ai-chat-reopen-prefs', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    setAiChatReopenModeReadOverrideForTests(null);
    localStorage.removeItem(AI_CHAT_REOPEN_MODE_KEY);
  });

  it('defaults to new when unset', () => {
    expect(readAiChatReopenMode()).toBe('new');
  });

  it('defaults to new for invalid values', () => {
    localStorage.setItem(AI_CHAT_REOPEN_MODE_KEY, 'nope');
    expect(readAiChatReopenMode()).toBe('new');
  });

  it('round-trips latest and new', () => {
    writeAiChatReopenMode('latest');
    expect(localStorage.getItem(AI_CHAT_REOPEN_MODE_KEY)).toBe('latest');
    expect(readAiChatReopenMode()).toBe('latest');
    writeAiChatReopenMode('new');
    expect(readAiChatReopenMode()).toBe('new');
  });

  it('defaults to new when localStorage throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    expect(readAiChatReopenMode()).toBe('new');
    expect(() => writeAiChatReopenMode('latest')).not.toThrow();
  });

  it('prefers the test read override over localStorage', () => {
    localStorage.setItem(AI_CHAT_REOPEN_MODE_KEY, 'new');
    setAiChatReopenModeReadOverrideForTests('latest');
    expect(readAiChatReopenMode()).toBe('latest');
    writeAiChatReopenMode('latest');
    expect(readAiChatReopenMode()).toBe('latest');
  });
});
