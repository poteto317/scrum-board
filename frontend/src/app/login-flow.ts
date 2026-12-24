// /login と /signup が共に使う、ログインの前後の処理
import { inject } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { safeReturnUrl } from './auth';
import { HeaderMenuSession } from './header-menu-session';
import { ProjectSession } from './project-session';

/**
 * ログインした直後の処理（利用者のデータを読み、元の画面へ移る）を返す。
 * 項目の初期化で呼び、返った関数を後で使う（通信の後では inject() を使えない）。
 */
export function injectAfterLogin(): () => void {
  const projects = inject(ProjectSession);
  const headerMenu = inject(HeaderMenuSession);
  const route = inject(ActivatedRoute);
  const router = inject(Router);
  return () => {
    projects.load();
    headerMenu.load({ force: true });
    const dest = safeReturnUrl(route.snapshot.queryParamMap.get('returnUrl')) ?? '/';
    void router.navigateByUrl(dest);
  };
}

/** ログインと会員登録の画面の間のリンクで引き継ぐクエリ */
export function injectReturnUrlParams(): { returnUrl?: string } {
  const returnUrl = safeReturnUrl(inject(ActivatedRoute).snapshot.queryParamMap.get('returnUrl'));
  return returnUrl ? { returnUrl } : {};
}
