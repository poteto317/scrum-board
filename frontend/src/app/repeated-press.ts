/** ダブルクリックの 2 回目以降か。行が消えると、次の行のボタンが同じ位置に来る */
export function isRepeatedClick(event: MouseEvent): boolean {
  return event.detail > 1;
}

/** キーを押し続けて、次の行のボタンまで押すのを止める */
export function ignoreRepeatedKey(event: KeyboardEvent): void {
  if (event.repeat && (event.key === 'Enter' || event.key === ' ')) event.preventDefault();
}
