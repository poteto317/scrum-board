import { describe, expect, it } from 'vitest';
import { projectParams, projectQuery, scopedProjectId } from './api-query';

describe('api-query', () => {
  it.each([
    [7, 7],
    [0, undefined],
    [-1, undefined],
    [Number.NaN, undefined],
    [undefined, undefined],
  ])('scopedProjectId(%s) is %s', (input, want) => {
    expect(scopedProjectId(input)).toBe(want);
  });

  it('projectParams writes the id as it is', () => {
    expect(projectParams(0)).toEqual({ projectId: '0' });
    expect(projectParams(7)).toEqual({ projectId: '7' });
  });

  it('projectQuery has no params without a project', () => {
    expect(projectQuery(0)).toEqual({});
    expect(projectQuery(-1)).toEqual({});
    expect(projectQuery()).toEqual({});
    expect(projectQuery(7)).toEqual({ params: { projectId: '7' } });
  });
});
