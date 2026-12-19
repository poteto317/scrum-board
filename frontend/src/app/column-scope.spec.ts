import { describe, expect, it } from 'vitest';
import { columnsForProject } from './column-scope';

describe('columnsForProject', () => {
  const columns = [
    { id: 1, name: 'Todo', position: 0 },
    { id: 12, name: '受付', position: 1, projectIds: [8, 10] },
    { id: 3, name: 'Done', position: 2, projectIds: [] },
  ];

  it('preserves the relative order of shared and selected columns', () => {
    expect(columnsForProject(columns, 8)).toEqual(columns);
    expect(columnsForProject(columns, 10)).toEqual(columns);
  });

  it.each([1, null, undefined])('only shows shared columns for project %s', (id) => {
    expect(columnsForProject(columns, id)).toEqual([columns[0], columns[2]]);
  });
});
