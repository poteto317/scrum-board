import { Location } from '@angular/common';
import { DestroyRef, effect, Signal, untracked } from '@angular/core';
import { Router } from '@angular/router';
import { type UrlProject, urlProjects } from './project-url-names';

const isId = (value: unknown) => /^[1-9]\d*$/.test(String(value));

/**
 * 一覧を URL の変換に写し、今の URL を直す。注入コンテキストで呼ぶ。
 * 遷移中に届いた一覧は、遷移の終了で反映し直す
 */
export function initProjectUrlSync(
  projects: Signal<readonly UrlProject[]>,
  loaded: Signal<boolean>,
  router: Router,
  location: Location,
  destroyRef: DestroyRef,
): void {
  // 遷移のたびに写すと、ガードが取り直した新しい一覧を古い一覧で上書きする
  let applied: readonly UrlProject[] | undefined;
  effect(() => {
    const list = projects();
    // 読み込み前の空の一覧で、名前入り URL を開くときに読んだ一覧を消さない
    if (!loaded() || router.currentNavigation()) return;
    untracked(() => {
      if (list !== applied) {
        applied = list;
        urlProjects.set(list);
      }
      syncProjectUrl(router, location);
    });
  });
  destroyRef.onDestroy(() => urlProjects.set([]));
}

/** 一覧が変わった後に、今の URL の project= を正しい形にする。遷移中と初回の遷移前は何もしない */
export function syncProjectUrl(router: Router, location: Location): void {
  if (!router.navigated || router.currentNavigation()) return;
  const url = router.url;
  const inner = router.routerState.snapshot.root.queryParams['project'];
  const parsed = router.parseUrl(url).queryParams['project'];
  // 画面が引けない名前を持ったままなら、遷移し直して読み直させる
  if (typeof inner === 'string' && !isId(inner) && isId(parsed)) {
    void router.navigateByUrl(router.parseUrl(url), { replaceUrl: true });
    return;
  }
  if (location.path(true) !== url) location.replaceState(url, '', location.getState());
}
