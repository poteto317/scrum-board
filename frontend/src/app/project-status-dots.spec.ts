import { describe, expect, it } from 'vitest';
import { projectStatus } from './project-status-dots';

const cols = [
  { id: 1, name: 'Todo' },
  { id: 2, name: 'Doing' },
  { id: 9, name: 'Review' },
  { id: 3, name: 'Done' },
];

function projectStatusDots(columns: typeof cols, items: { columnId: number }[]) {
  return projectStatus(columns, items).dots;
}

describe('projectStatusDots', () => {
  it('returns doing only', () => {
    expect(projectStatusDots(cols, [{ columnId: 2 }])).toEqual(['doing']);
  });

  it('returns review only', () => {
    expect(projectStatusDots(cols, [{ columnId: 9 }])).toEqual(['review']);
  });

  it('returns doing then review when both present', () => {
    expect(projectStatusDots(cols, [{ columnId: 9 }, { columnId: 2 }])).toEqual([
      'doing',
      'review',
    ]);
  });

  it('falls back to todo when neither doing nor review', () => {
    expect(projectStatusDots(cols, [{ columnId: 1 }, { columnId: 3 }])).toEqual(['todo']);
  });

  it('returns empty when only done/close-like columns have items', () => {
    expect(projectStatusDots(cols, [{ columnId: 3 }])).toEqual([]);
  });

  it('returns empty when columns are empty (L-002)', () => {
    expect(projectStatusDots([], [{ columnId: 1 }])).toEqual([]);
  });

  it('returns empty when column names do not match', () => {
    expect(
      projectStatusDots([{ id: 1, name: 'Backlog' }], [{ columnId: 1 }]),
    ).toEqual([]);
  });
});

describe('projectStatus', () => {
  it('counts active statuses only, in display order', () => {
    const items = [1, 1, 2, 9, 3].map(columnId => ({ columnId }));
    expect(projectStatus(cols, items).counts).toEqual([
      { label: 'Todo', count: 2 },
      { label: 'Doing', count: 1 },
      { label: 'Review', count: 1 },
    ]);
    expect(projectStatus(cols, [{ columnId: 3 }]).counts).toEqual([]);
  });

  it('matches normalized names by position then ID, ignoring duplicate columns', () => {
    const columns = [
      { id: 1, name: 'Doing', position: 4 },
      { id: 3, name: 'Doing', position: 2 },
      { id: 2, name: ' DOING ', position: 2 },
    ];
    const items = [1, 1, 3, 3, 2].map(columnId => ({ columnId }));
    expect(projectStatus(columns, items)).toEqual({
      dots: ['doing'],
      counts: [{ label: 'Doing', count: 1 }],
    });
  });
});
