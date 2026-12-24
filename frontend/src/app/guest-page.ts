/** ログイン前の画面（/login と /signup）の URL か。クエリ、フラグメント、末尾のスラッシュは見ない。 */
export function isGuestPage(url: string): boolean {
  const path = url.split(/[?#]/)[0].replace(/\/$/, '');
  return path === '/login' || path === '/signup';
}
