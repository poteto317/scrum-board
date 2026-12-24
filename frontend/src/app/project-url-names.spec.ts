import { itemAppPath } from './item-link';
import { projectIdUrlValue, projectUrlValue, urlProjects } from './project-url-names';

const list = [
  { id: 1, name: 'scrum-board' },
  { id: 2, name: '同じ' },
  { id: 3, name: '同じ' },
  { id: 4, name: '2026' },
  { id: 5, name: 'A & B #%' },
];

describe('project url names', () => {
  afterEach(() => urlProjects.set([]));

  it('uses a unique, non-numeric name and keeps the id otherwise', () => {
    expect([1, 2, 4, 5, 9].map((id) => projectUrlValue(id, list))).toEqual(['scrum-board', '2', '4', 'A & B #%', '9']);
  });

  it('resolves only usable names back to ids', () => {
    expect(['scrum-board', '同じ', '2026', '1', 'unknown'].map((v) => projectIdUrlValue(v, list))).toEqual([
      '1',
      '同じ',
      '2026',
      '1',
      'unknown',
    ]);
  });

  it('encodes names in item paths, and keeps the id before the list is loaded', () => {
    expect(itemAppPath(3, 5)).toBe('/items/3?project=5');
    urlProjects.set(list);
    expect(itemAppPath(3, 5)).toBe('/items/3?project=A%20%26%20B%20%23%25');
  });
});
