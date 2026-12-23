import { DestroyRef, Injectable, inject } from '@angular/core';
import { Api } from './api';
import {
  HeaderMenuItemId,
  HeaderMenuPagePrefs,
  PageKind,
  WorkspaceHeaderMenu,
  cloneHeaderMenuPagePrefs,
  cloneWorkspaceHeaderMenu,
  emptyWorkspaceHeaderMenu,
  isCatalogItemId,
  pagePrefsEqual,
} from './header-menu';
import { WorkspaceSettingSync } from './workspace-setting-sync';

export const HEADER_MENU_LOAD_FAILURE = 'メニュー設定を読み込めませんでした。再試行してください。';
export const HEADER_MENU_SAVE_FAILURE = 'メニュー設定の保存に失敗しました。';

@Injectable({ providedIn: 'root' })
export class HeaderMenuSession {
  private readonly api = inject(Api);
  private readonly destroyRef = inject(DestroyRef);
  private readonly sync = new WorkspaceSettingSync<
    PageKind,
    HeaderMenuPagePrefs,
    WorkspaceHeaderMenu,
    WorkspaceHeaderMenu
  >({
    destroyRef: this.destroyRef,
    keys: ['board', 'backlog', 'itemDetail'],
    empty: emptyWorkspaceHeaderMenu,
    clone: cloneWorkspaceHeaderMenu,
    clonePart: cloneHeaderMenuPagePrefs,
    partsEqual: pagePrefsEqual,
    fromResponse: cloneWorkspaceHeaderMenu,
    get: () => this.api.headerMenu(),
    put: (body) => this.api.putHeaderMenu(body),
    loadFailure: HEADER_MENU_LOAD_FAILURE,
    saveFailure: HEADER_MENU_SAVE_FAILURE,
  });
  readonly prefs = this.sync.value;
  readonly loadError = this.sync.loadError;
  readonly saveError = this.sync.saveError;

  pagePrefs(pageKind: PageKind) {
    return this.prefs()[pageKind];
  }

  load(options?: { force?: boolean }) {
    this.sync.load(options);
  }

  retryLoad() {
    this.load({ force: true });
  }

  setHidden(pageKind: PageKind, itemId: HeaderMenuItemId, hidden: boolean) {
    if (!isCatalogItemId(itemId)) return;
    this.prefs.update((p) => {
      const cur = p[pageKind];
      const has = cur.hiddenIds.includes(itemId);
      let hiddenIds = cur.hiddenIds;
      if (hidden && !has) {
        hiddenIds = [...cur.hiddenIds, itemId];
      } else if (!hidden && has) {
        hiddenIds = cur.hiddenIds.filter((id) => id !== itemId);
      }
      return { ...p, [pageKind]: { hiddenIds } };
    });
    this.sync.edited();
  }
}
