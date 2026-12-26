import { describe, expect, it } from 'vitest';
import {
  catalogIdsForPageKind,
  catalogLabel,
  emptyWorkspaceHeaderMenu,
  filterMenuIdsForRole,
  isCatalogItemId,
  resolvePageKind,
  visibleMenuItemIds,
} from './header-menu';
import { favoriteMenuLabel } from './item-menu-actions';

describe('header-menu pure helpers', () => {
  it('resolves pageKind from url', () => {
    expect(resolvePageKind('/')).toBe('board');
    expect(resolvePageKind('/backlog')).toBe('backlog');
    expect(resolvePageKind('/trash')).toBe('board');
    expect(resolvePageKind('/archive')).toBe('board');
    expect(resolvePageKind('/users')).toBe('board');
    expect(resolvePageKind('/projects')).toBe('board');
    expect(resolvePageKind('/projects/3/tech')).toBe('board');
    expect(resolvePageKind('/projects/x/tech')).toBeNull();
    expect(resolvePageKind('/recurring')).toBe('board');
    expect(resolvePageKind('/coverage')).toBe('board');
    expect(resolvePageKind('/perf')).toBe('board');
    expect(resolvePageKind('/code-lines')).toBe('board');
    expect(resolvePageKind('/weekly-report')).toBe('board');
    expect(resolvePageKind('/settings')).toBe('board');
    expect(resolvePageKind('/item-templates')).toBe('board');
    expect(resolvePageKind('/login')).toBeNull();
    expect(resolvePageKind('/items/12')).toBe('itemDetail');
    expect(resolvePageKind('/items/12/solution')).toBe('itemDetail');
    expect(resolvePageKind('/items/12/solution?project=1')).toBe('itemDetail');
    expect(resolvePageKind('/unknown')).toBeNull();
    expect(resolvePageKind('/items/foo')).toBeNull();
  });

  it('secondary routes share board catalog visibility (L-060)', () => {
    const boardIds = catalogIdsForPageKind('board');
    const hiddenPrefs = { hiddenIds: ['open_projects'] };
    for (const url of [
      '/trash',
      '/archive',
      '/users',
      '/projects',
      '/recurring',
      '/coverage',
      '/perf',
      '/code-lines',
      '/weekly-report',
      '/roadmap',
      '/settings',
      '/item-templates',
    ]) {
      const kind = resolvePageKind(url);
      expect(kind).toBe('board');
      expect(visibleMenuItemIds(kind!, { hiddenIds: [] })).toEqual(boardIds);
      expect(visibleMenuItemIds(kind!, hiddenPrefs)).toEqual(
        boardIds.filter((id) => id !== 'open_projects'),
      );
    }
    expect(resolvePageKind('/login')).toBeNull();
  });

  it('lists catalog ids per pageKind without cross-kind leakage', () => {
    expect(catalogIdsForPageKind('board')).toEqual([
      'open_projects',
      'open_trash',
      'open_users',
      'open_weekly_report',
      'open_settings',
      'open_item_templates',
    ]);
    expect(catalogIdsForPageKind('itemDetail')).toEqual([
      'open_projects',
      'open_trash',
      'open_users',
      'open_weekly_report',
      'open_settings',
      'open_item_templates',
      'item_history',
      'item_solution',
      'item_favorite',
    ]);
  });

  it('computes visible items as catalog minus hidden', () => {
    const prefs = { hiddenIds: ['open_trash', 'item_history'] };
    expect(visibleMenuItemIds('board', prefs)).toEqual([
      'open_projects',
      'open_users',
      'open_weekly_report',
      'open_settings',
      'open_item_templates',
    ]);
    expect(visibleMenuItemIds('itemDetail', prefs)).toEqual([
      'open_projects',
      'open_users',
      'open_weekly_report',
      'open_settings',
      'open_item_templates',
      'item_solution',
      'item_favorite',
    ]);
  });

  it('no longer lists archive and recurring as catalog items', () => {
    expect(isCatalogItemId('open_archive')).toBe(false);
    expect(isCatalogItemId('open_recurring')).toBe(false);
    expect(isCatalogItemId('open_projects')).toBe(true);
  });

  it('empty workspace has no hidden ids', () => {
    const empty = emptyWorkspaceHeaderMenu();
    expect(visibleMenuItemIds('board', empty.board)).toHaveLength(6);
    expect(visibleMenuItemIds('itemDetail', empty.itemDetail)).toHaveLength(9);
  });

  it('hides open_item_templates for non-admin roles', () => {
    const ids = catalogIdsForPageKind('board');
    expect(filterMenuIdsForRole(ids, true)).toContain('open_item_templates');
    expect(filterMenuIdsForRole(ids, false)).not.toContain('open_item_templates');
  });

  it('builds catalog and favorite labels', () => {
    expect(catalogLabel('open_projects', 'board')).toBe('プロジェクト');
    expect(
      catalogLabel('item_favorite', 'itemDetail', { favoriteDynamic: 'お気に入りから外す' }),
    ).toBe('お気に入りから外す');
    expect(favoriteMenuLabel(true)).toBe('お気に入りから外す');
    expect(favoriteMenuLabel(false)).toBe('お気に入りに追加');
    expect(favoriteMenuLabel(undefined)).toBe('お気に入り');
  });
});
