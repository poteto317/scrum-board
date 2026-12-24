// /login と /signup が共に使う、ログインの前後の処理
import { inject } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { safeReturnUrl } from './auth';
import { HeaderMenuSession } from './header-menu-session';
import { ProjectSession } from './project-session';

/** 文の無い 429（nginx が断ったとき）に出す文 */
export const TOO_MANY_REQUESTS = '混み合っています。少し待ってから、もう一度お試しください。';

/**
 * ログインした直後の処理（利用者のデータを読み、元の画面へ移る）を返す。
 * 項目の初期化で呼び、返った関数を後で使う（通信の後では inject() を使えない）。
 * destination があれば、元の画面（returnUrl）の代わりにそこへ移る。
 */
export function injectAfterLogin(destination?: string): () => void {
  const projects = inject(ProjectSession);
  const headerMenu = inject(HeaderMenuSession);
  const route = inject(ActivatedRoute);
  const router = inject(Router);
  return () => {
    projects.load();
    headerMenu.load({ force: true });
    const dest = destination ?? safeReturnUrl(route.snapshot.queryParamMap.get('returnUrl')) ?? '/';
    void router.navigateByUrl(dest);
  };
}

/** ログインと会員登録の画面の間のリンクで引き継ぐクエリ */
export function injectReturnUrlParams(): { returnUrl?: string } {
  const returnUrl = safeReturnUrl(inject(ActivatedRoute).snapshot.queryParamMap.get('returnUrl'));
  return returnUrl ? { returnUrl } : {};
}
