/** 入力欄で送信になるキーか（Shift+Enter は改行、変換の確定の Enter は送らない） */
export function isSendKey(
  e: Pick<KeyboardEvent, 'key' | 'shiftKey' | 'isComposing' | 'keyCode'>,
): boolean {
  if (e.key !== 'Enter' || e.shiftKey) return false;
  return !(e.isComposing || e.keyCode === 229);
}
