import { describe, expect, it } from 'vitest';
import { itemFixture } from './item-fixture';

const required = { id: 7, title: 'T', columnId: 2, position: 5 };

describe('itemFixture', () => {
  it('fills the other required fields of Item', () => {
    expect(itemFixture(required)).toStrictEqual({
      id: 7,
      number: 7,
      projectId: 1,
      columnId: 2,
      title: 'T',
      description: '',
      solution: '',
      position: 5,
      backlogPosition: 0,
      offsetY: 0,
      prUrls: [],
      relatedItems: [],
      assignee: '',
      closeReason: '',
      favorite: false,
      dueAt: null,
      createdAt: '',
      updatedAt: '',
    });
  });

  it('lets the given fields win and keeps the optional ones', () => {
    const item = itemFixture({ ...required, number: 9, projectId: 4, canEdit: false, labels: [] });
    expect(item.number).toBe(9);
    expect(item.projectId).toBe(4);
    expect(item.canEdit).toBe(false);
    expect(item.labels).toEqual([]);
  });

  it('makes new arrays on every call', () => {
    const first = itemFixture(required);
    const second = itemFixture(required);
    expect(first.prUrls).not.toBe(second.prUrls);
    expect(first.relatedItems).not.toBe(second.relatedItems);
  });
});
