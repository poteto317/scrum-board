import {
  appliedListFilter,
  columnItemFilterActive,
  emptyListFilter,
  itemMatchesFilter,
  listFilterActive,
  normalizeStatusIds,
  shownStatusIds,
  visibleBoardColumns,
  withStatusShown,
} from './list-filter';

describe('appliedListFilter / listFilterActive', () => {
  it('normalizes status ids against known columns and keeps labelIds until knownLabelIds loads', () => {
    expect(appliedListFilter({ query: 'x', statusIds: [1, 9], labelIds: [5, 5, 6] }, [1, 2])).toEqual({
      query: 'x',
      statusIds: [1],
      labelIds: [5, 6],
    });
    expect(appliedListFilter({ query: 'x', statusIds: [1], labelIds: [5, 9] }, [1, 2], [5])).toEqual({
      query: 'x',
      statusIds: [1],
      labelIds: [5],
    });
  });
  it('detects active filter including labelIds', () => {
    expect(listFilterActive(emptyListFilter(), [1, 2])).toBe(false);
    expect(listFilterActive({ query: 'a', statusIds: [], labelIds: [] }, [1, 2])).toBe(true);
    expect(listFilterActive({ query: '', statusIds: [1], labelIds: [] }, [1, 2])).toBe(true);
    expect(listFilterActive({ query: '', statusIds: [1, 2], labelIds: [] }, [1, 2])).toBe(false);
    expect(listFilterActive({ query: '', statusIds: [1, 2], labelIds: [10] }, [1, 2])).toBe(true);
    expect(listFilterActive({ query: '', statusIds: [1, 2], labelIds: [999] }, [1, 2], [10])).toBe(false);
  });
  it('detects filters that hide items inside a visible column', () => {
    expect(columnItemFilterActive(emptyListFilter(), [10])).toBe(false);
    expect(columnItemFilterActive({ query: '', statusIds: [1], labelIds: [] }, [10])).toBe(false);
    expect(columnItemFilterActive({ query: '  ', statusIds: [1], labelIds: [] }, [10])).toBe(false);
    expect(columnItemFilterActive({ query: 'a', statusIds: [], labelIds: [] }, [10])).toBe(true);
    expect(columnItemFilterActive({ query: '', statusIds: [], labelIds: [10] }, [10])).toBe(true);
    expect(columnItemFilterActive({ query: '', statusIds: [], labelIds: [999] }, [10])).toBe(false);
    expect(columnItemFilterActive({ query: '', statusIds: [], labelIds: [10] }, null)).toBe(true);
  });
});

describe('shownStatusIds / withStatusShown', () => {
  it.each([
    ['none chosen', [], [1, 2, 3]],
    ['one chosen', [2], [2]],
    ['all chosen', [1, 2, 3], [1, 2, 3]],
    ['only an unknown one', [99], [1, 2, 3]],
    ['an unknown one and a known one', [99, 2], [2]],
  ])('shows the columns: %s', (_, statusIds, expected) => {
    expect(shownStatusIds(statusIds, [1, 2, 3])).toEqual(expected);
  });

  it.each<[string, number[], number, boolean, number[]]>([
    ['unticks one of all', [], 2, false, [1, 3]],
    ['unticks one of all listed', [1, 2, 3], 2, false, [1, 3]],
    ['ticks a second one', [1], 3, true, [1, 3]],
    ['ticks the last missing one', [1, 3], 2, true, []],
    ['unticks the last one', [1], 1, false, []],
    ['ticks one that is ticked', [], 2, true, []],
    ['keeps an unknown id when ticking', [99, 1], 2, true, [99, 1, 2]],
    ['keeps an unknown id when unticking the last one', [99, 1], 1, false, [99]],
    ['keeps an unknown id when all become ticked', [99, 1, 3], 2, true, [99]],
    ['keeps an unknown id when unticking one of all', [99], 1, false, [99, 2, 3]],
  ])('%s', (_, statusIds, columnId, on, expected) => {
    expect(withStatusShown(statusIds, [1, 2, 3], columnId, on)).toEqual(expected);
  });
});

describe('visibleBoardColumns', () => {
  it.each([
    ['none chosen', [], [1, 2, 3]],
    ['one chosen', [2], [2]],
    ['chosen in another order', [3, 1], [1, 3]],
    ['all chosen', [1, 2, 3], [1, 2, 3]],
    ['only an unknown one', [99], [1, 2, 3]],
  ])('draws the columns: %s', (_, statusIds, expected) => {
    const columns = [{ id: 1 }, { id: 2 }, { id: 3 }];
    expect(visibleBoardColumns(columns, statusIds).map((c) => c.id)).toEqual(expected);
  });
});

describe('normalizeStatusIds', () => {
  it('keeps known ids, drops unknown and duplicates', () => {
    expect(normalizeStatusIds([1, 99, 2, 1], [1, 2, 3])).toEqual([1, 2]);
  });
  it('returns empty when all unknown', () => {
    expect(normalizeStatusIds([9, 8], [1, 2])).toEqual([]);
  });
});

describe('itemMatchesFilter', () => {
  const item = {
    title: 'Hello World',
    description: 'Fix Bug',
    columnId: 2,
    labels: [
      { id: 10, name: 'bug', color: '#ef4444' },
      { id: 20, name: 'api', color: '#3b82f6' },
    ],
  };

  it('matches title case-insensitively', () => {
    expect(itemMatchesFilter(item, { query: 'hello', statusIds: [], labelIds: [] })).toBe(true);
  });
  it('matches description', () => {
    expect(itemMatchesFilter(item, { query: 'bug', statusIds: [], labelIds: [] })).toBe(true);
  });
  it('rejects when neither title nor description hits', () => {
    expect(itemMatchesFilter(item, { query: 'zzz', statusIds: [], labelIds: [] })).toBe(false);
  });
  it('empty query is no text constraint', () => {
    expect(itemMatchesFilter(item, emptyListFilter())).toBe(true);
  });
  it('statusIds filters by columnId; empty means all', () => {
    expect(itemMatchesFilter(item, { query: '', statusIds: [2], labelIds: [] })).toBe(true);
    expect(itemMatchesFilter(item, { query: '', statusIds: [1], labelIds: [] })).toBe(false);
    expect(itemMatchesFilter(item, { query: '', statusIds: [], labelIds: [] })).toBe(true);
  });
  it('AND of text, status, and multiple labels', () => {
    expect(itemMatchesFilter(item, { query: 'hello', statusIds: [2], labelIds: [10, 20] })).toBe(true);
    expect(itemMatchesFilter(item, { query: 'hello', statusIds: [2], labelIds: [10, 30] })).toBe(false);
    expect(itemMatchesFilter(item, { query: 'hello', statusIds: [1], labelIds: [10] })).toBe(false);
    expect(itemMatchesFilter(item, { query: 'zzz', statusIds: [2], labelIds: [10] })).toBe(false);
  });
});
