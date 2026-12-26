import { describe, expect, it } from 'vitest';
import { isSendKey } from './send-key';

describe('isSendKey', () => {
  const enter = { key: 'Enter', shiftKey: false, isComposing: false, keyCode: 13 };

  it('sends on a plain Enter', () => {
    expect(isSendKey(enter)).toBe(true);
  });

  it('keeps Shift+Enter for a line break', () => {
    expect(isSendKey({ ...enter, shiftKey: true })).toBe(false);
  });

  it('does not send while an IME composition is confirmed', () => {
    expect(isSendKey({ ...enter, isComposing: true })).toBe(false);
    expect(isSendKey({ ...enter, keyCode: 229 })).toBe(false);
  });

  it('ignores other keys', () => {
    expect(isSendKey({ ...enter, key: 'a', keyCode: 65 })).toBe(false);
  });
});
