import { describe, expect, it } from 'vitest';
import { projectStatusAriaLabel, projectStatusDots, projectTodoCount } from './project-status-dots';

const cols = [
  { id: 1, name: 'Todo' },
  { id: 2, name: 'Doing' },
  { id: 9, name: 'Review' },
  { id: 3, name: 'Done' },
];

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

describe('projectStatusAriaLabel', () => {
  it('name only when no dots', () => {
    expect(projectStatusAriaLabel('Alpha', [])).toBe('Alpha');
  });

  it('single status labels', () => {
    expect(projectStatusAriaLabel('Alpha', ['doing'])).toBe('Alpha, Doing');
    expect(projectStatusAriaLabel('Alpha', ['review'])).toBe('Alpha, Review');
    expect(projectStatusAriaLabel('Alpha', ['todo'])).toBe('Alpha, Todo');
  });

  it('doing and review together', () => {
    expect(projectStatusAriaLabel('Alpha', ['doing', 'review'])).toBe(
      'Alpha, Doing と Review',
    );
  });
});

describe('projectTodoCount', () => {
  it('counts only the Todo column', () => {
    const items = [{ columnId: 1 }, { columnId: 1 }, { columnId: 2 }, { columnId: 9 }, { columnId: 3 }];
    expect(projectTodoCount(cols, items)).toBe(2);
  });

  it('returns 0 when the Todo column has no items', () => {
    expect(projectTodoCount(cols, [{ columnId: 2 }, { columnId: 3 }])).toBe(0);
    expect(projectTodoCount(cols, [])).toBe(0);
  });

  it('returns 0 when there is no Todo column', () => {
    const noTodo = [{ id: 2, name: 'Doing' }];
    expect(projectTodoCount(noTodo, [{ columnId: 2 }, { columnId: 1 }])).toBe(0);
  });
});

describe('projectStatusAriaLabel with a Todo count', () => {
  it('adds the count when there are no dots', () => {
    expect(projectStatusAriaLabel('Alpha', [], 3)).toBe('Alpha, Todo 3 件');
    expect(projectStatusAriaLabel('Alpha', [], 0)).toBe('Alpha, Todo 0 件');
  });

  it('does not repeat Todo for the todo dot', () => {
    expect(projectStatusAriaLabel('Alpha', ['todo'], 2)).toBe('Alpha, Todo 2 件');
    expect(projectStatusAriaLabel('Alpha', ['todo'], 0)).toBe('Alpha, Todo 0 件');
  });

  it('appends the count after Doing and Review', () => {
    expect(projectStatusAriaLabel('Alpha', ['doing'], 4)).toBe('Alpha, Doing, Todo 4 件');
    expect(projectStatusAriaLabel('Alpha', ['doing'], 0)).toBe('Alpha, Doing, Todo 0 件');
    expect(projectStatusAriaLabel('Alpha', ['review'], 1)).toBe('Alpha, Review, Todo 1 件');
    expect(projectStatusAriaLabel('Alpha', ['doing', 'review'], 5)).toBe(
      'Alpha, Doing と Review, Todo 5 件',
    );
  });

  it('keeps the old wording when no count is passed', () => {
    expect(projectStatusAriaLabel('Alpha', ['todo'])).toBe('Alpha, Todo');
    expect(projectStatusAriaLabel('Alpha', [])).toBe('Alpha');
  });
});
