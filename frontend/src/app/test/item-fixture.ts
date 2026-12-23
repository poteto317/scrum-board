import { Item } from '../models';

/** A complete Item: number defaults to id, projectId to 1, the rest to empty values. Pass what the test checks. */
export function itemFixture(
  fields: Partial<Item> & Pick<Item, 'id' | 'title' | 'columnId' | 'position'>,
): Item {
  return {
    number: fields.id,
    projectId: 1,
    description: '',
    solution: '',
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
    ...fields,
  };
}
