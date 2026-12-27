import { describe, expect, it } from 'vitest';
import { filterProjectsByQuery, projectsForSelectDisplay } from './project-select-display';

const main = { id: 1, name: 'メイン', position: 0 };
const next = { id: 2, name: '次', position: 1 };
const third = { id: 3, name: '三', position: 2 };
const none = new Set<number>();

describe('projectsForSelectDisplay', () => {
  it('puts the active project first even when it is last by position', () => {
    expect(projectsForSelectDisplay([main, next, third], 3, none).map((p) => p.id)).toEqual([
      3, 1, 2,
    ]);
  });

  it('keeps position order when activeId is null', () => {
    expect(projectsForSelectDisplay([third, main, next], null, none).map((p) => p.id)).toEqual([
      1, 2, 3,
    ]);
  });

  it('keeps position order when activeId is not in the list', () => {
    expect(projectsForSelectDisplay([main, next], 99, none).map((p) => p.id)).toEqual([1, 2]);
  });

  it('leaves out the hidden projects, but never the active one', () => {
    const hidden = new Set([2, 3]);
    expect(projectsForSelectDisplay([main, next, third], 1, hidden).map((p) => p.id)).toEqual([1]);
    expect(projectsForSelectDisplay([main, next, third], 3, hidden).map((p) => p.id)).toEqual([
      3, 1,
    ]);
  });
});

describe('filterProjectsByQuery', () => {
  const alpha = { id: 1, name: 'Scrum Board', position: 0 };
  const beta = { id: 2, name: 'Cloud Manager', position: 1 };
  const gamma = { id: 3, name: '日本語テスト', position: 2 };
  const list = [alpha, beta, gamma];

  it('returns a copy in original order for empty or whitespace query', () => {
    const out = filterProjectsByQuery(list, '   ');
    expect(out).toEqual(list);
    expect(out).not.toBe(list);
  });

  it('filters incrementally by case-insensitive substring and Japanese text', () => {
    expect(filterProjectsByQuery(list, 'c').map((p) => p.id)).toEqual([1, 2]);
    expect(filterProjectsByQuery(list, 'cl').map((p) => p.id)).toEqual([2]);
    expect(filterProjectsByQuery(list, 'BOARD').map((p) => p.id)).toEqual([1]);
    expect(filterProjectsByQuery(list, ' テスト ').map((p) => p.id)).toEqual([3]);
    expect(filterProjectsByQuery(list, 'zzz')).toEqual([]);
  });
});
