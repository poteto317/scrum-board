import { describe, expect, it, vi } from 'vitest';
import { stubDialog } from './dialog-stub';

describe('stubDialog', () => {
  const proto = HTMLDialogElement.prototype as { showModal?: () => void; close?: () => void };

  it('opens and closes a dialog without firing the close event', () => {
    const restore = stubDialog();
    try {
      const dialog = document.createElement('dialog');
      const closed = vi.fn();
      dialog.addEventListener('close', closed);
      dialog.showModal();
      expect(dialog.open).toBe(true);
      expect(dialog.hasAttribute('open')).toBe(true);
      dialog.close();
      expect(dialog.open).toBe(false);
      expect(dialog.hasAttribute('open')).toBe(false);
      expect(closed).not.toHaveBeenCalled();
    } finally {
      restore();
    }
  });

  it('puts the previous functions back', () => {
    const { showModal, close } = proto;
    const before = { showModal: () => {}, close: () => {} };
    Object.assign(proto, before);
    try {
      const restore = stubDialog();
      expect(proto.showModal).not.toBe(before.showModal);
      expect(proto.close).not.toBe(before.close);
      restore();
      expect(proto.showModal).toBe(before.showModal);
      expect(proto.close).toBe(before.close);
    } finally {
      proto.showModal = showModal;
      proto.close = close;
    }
  });
});
