export type PageKind = 'board' | 'backlog' | 'itemDetail';

export type HeaderMenuItemId =
  | 'open_projects'
  | 'open_trash'
  | 'open_archive'
  | 'open_users'
  | 'open_recurring'
  | 'open_weekly_report'
  | 'open_settings'
  | 'open_item_templates'
  | 'item_history'
  | 'item_solution'
  | 'item_favorite';

export type HeaderMenuPagePrefs = { hiddenIds: string[] };

export type WorkspaceHeaderMenu = {
  board: HeaderMenuPagePrefs;
  backlog: HeaderMenuPagePrefs;
  itemDetail: HeaderMenuPagePrefs;
};

export type MenuCatalogEntry = {
  id: HeaderMenuItemId;
  label: string;
  pageKinds: readonly PageKind[];
};

export const HEADER_MENU_CATALOG: readonly MenuCatalogEntry[] = [
  { id: 'open_projects', label: 'プロジェクト', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'open_trash', label: 'ゴミ箱', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'open_archive', label: 'アーカイブ', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'open_users', label: 'ユーザー', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'open_recurring', label: '繰り返し', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'open_weekly_report', label: '週報', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'open_settings', label: '設定', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'open_item_templates', label: 'テンプレート管理', pageKinds: ['board', 'backlog', 'itemDetail'] },
  { id: 'item_history', label: '更新履歴', pageKinds: ['itemDetail'] },
  { id: 'item_solution', label: 'ソリューション', pageKinds: ['itemDetail'] },
  { id: 'item_favorite', label: 'お気に入り', pageKinds: ['itemDetail'] },
] as const;

const CATALOG_IDS = new Set(HEADER_MENU_CATALOG.map((c) => c.id));

export function emptyHeaderMenuPagePrefs(): HeaderMenuPagePrefs {
  return { hiddenIds: [] };
}

export function emptyWorkspaceHeaderMenu(): WorkspaceHeaderMenu {
  return {
    board: emptyHeaderMenuPagePrefs(),
    backlog: emptyHeaderMenuPagePrefs(),
    itemDetail: emptyHeaderMenuPagePrefs(),
  };
}

export function resolvePageKind(url: string): PageKind | null {
  const path = url.split('?')[0].split('#')[0];
  const normalized =
    path.length > 1 && path.endsWith('/') ? path.slice(0, -1) : path === '' ? '/' : path;
  if (normalized === '/' || normalized === '') return 'board';
  if (normalized === '/backlog') return 'backlog';
  // Secondary shell pages share the board open_* catalog + board.hiddenIds (card142).
  if (
    normalized === '/trash' ||
    normalized === '/archive' ||
    normalized === '/users' ||
    normalized === '/projects' ||
    normalized === '/recurring' ||
    normalized === '/weekly-report' ||
    normalized === '/roadmap' ||
    normalized === '/settings' ||
    normalized === '/item-templates'
  ) {
    return 'board';
  }
  if (normalized === '/login') {
    return null;
  }
  if (/^\/items\/\d+$/.test(normalized)) return 'itemDetail';
  if (/^\/items\/\d+\/solution$/.test(normalized)) return 'itemDetail';
  return null;
}

export function catalogForPageKind(pageKind: PageKind): MenuCatalogEntry[] {
  return HEADER_MENU_CATALOG.filter((e) => e.pageKinds.includes(pageKind));
}

export function catalogIdsForPageKind(pageKind: PageKind): HeaderMenuItemId[] {
  return catalogForPageKind(pageKind).map((e) => e.id);
}

export function visibleMenuItemIds(
  pageKind: PageKind,
  prefs: HeaderMenuPagePrefs,
): HeaderMenuItemId[] {
  const hidden = new Set(prefs.hiddenIds);
  return catalogIdsForPageKind(pageKind).filter((id) => !hidden.has(id));
}

/** Admin-only catalog ids (hamburger actions / settings candidates). */
export function filterMenuIdsForRole(
  ids: readonly HeaderMenuItemId[],
  isAdmin: boolean,
): HeaderMenuItemId[] {
  if (isAdmin) return [...ids];
  return ids.filter((id) => id !== 'open_item_templates');
}

export function isCatalogItemId(id: string): id is HeaderMenuItemId {
  return CATALOG_IDS.has(id as HeaderMenuItemId);
}

export function isItemVisible(prefs: HeaderMenuPagePrefs, itemId: HeaderMenuItemId): boolean {
  return !prefs.hiddenIds.includes(itemId);
}

export function cloneHeaderMenuPagePrefs(
  p: HeaderMenuPagePrefs | null | undefined,
): HeaderMenuPagePrefs {
  return { hiddenIds: [...(p?.hiddenIds ?? [])] };
}

export function cloneWorkspaceHeaderMenu(
  m: WorkspaceHeaderMenu | null | undefined,
): WorkspaceHeaderMenu {
  return {
    board: cloneHeaderMenuPagePrefs(m?.board),
    backlog: cloneHeaderMenuPagePrefs(m?.backlog),
    itemDetail: cloneHeaderMenuPagePrefs(m?.itemDetail),
  };
}

export function pagePrefsEqual(a: HeaderMenuPagePrefs, b: HeaderMenuPagePrefs): boolean {
  if (a.hiddenIds.length !== b.hiddenIds.length) return false;
  return a.hiddenIds.every((id, i) => id === b.hiddenIds[i]);
}

export function catalogLabel(
  id: HeaderMenuItemId,
  pageKind: PageKind | null,
  options?: { favoriteDynamic?: string },
): string {
  if (id === 'item_favorite') {
    return options?.favoriteDynamic ?? 'お気に入り';
  }
  const kind = pageKind ?? 'board';
  return catalogForPageKind(kind).find((e) => e.id === id)?.label ?? id;
}
