import { DestroyRef, Injectable, computed, inject } from '@angular/core';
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
import { withId } from './id-list';
import { ProjectSession } from './project-session';
import { ProjectSettingSync } from './project-setting-sync';

export const HEADER_MENU_LOAD_FAILURE = 'メニュー設定を読み込めませんでした。再試行してください。';
export const HEADER_MENU_SAVE_FAILURE = 'メニュー設定の保存に失敗しました。';

/** The header menu items the user hides, for each project. */
@Injectable({ providedIn: 'root' })
export class HeaderMenuSession {
  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly sync = new ProjectSettingSync<
    PageKind,
    HeaderMenuPagePrefs,
    WorkspaceHeaderMenu,
    WorkspaceHeaderMenu
  >({
    destroyRef: inject(DestroyRef),
    projectId: this.projectSession.shownProjectId,
    subjectCleared$: this.projectSession.subjectCleared$,
    keys: ['board', 'backlog', 'itemDetail'],
    empty: emptyWorkspaceHeaderMenu,
    clone: cloneWorkspaceHeaderMenu,
    clonePart: cloneHeaderMenuPagePrefs,
    partsEqual: pagePrefsEqual,
    fromResponse: cloneWorkspaceHeaderMenu,
    get: (projectId) => this.api.headerMenu(projectId),
    put: (projectId, body) => this.api.putHeaderMenu(projectId, body),
    loadFailure: HEADER_MENU_LOAD_FAILURE,
    saveFailure: HEADER_MENU_SAVE_FAILURE,
  });
  readonly prefs = this.sync.value;
  readonly loadError = this.sync.loadError;
  readonly saveError = this.sync.saveError;
  /** False while no project is known: there is nowhere to save then. */
  readonly editable = computed(() => this.projectSession.shownProjectId() != null);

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
    this.sync.edit((p) => ({
      ...p,
      [pageKind]: { hiddenIds: withId<string>(p[pageKind].hiddenIds, itemId, hidden) },
    }));
  }
}
