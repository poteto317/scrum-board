import { catchError, EMPTY, map, type Observable, of, switchMap, take } from 'rxjs';
import type { Api } from './api';
import type { Item } from './models';
import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';

/** The validated draft is preserved in full even if its first line exceeds the title limit. */
export function createChatTodo(
  api: Pick<Api, 'boardMeta' | 'createItem'>,
  projectId: number,
  text: string,
  isCurrent: () => boolean,
  imageOnlyTitle = '',
): Observable<Item> {
  const firstLine = text.split(/[\r\n]/, 1)[0].trim() || imageOnlyTitle;
  const title = Array.from(firstLine).slice(0, 200).join('').trimEnd();
  return api.boardMeta().pipe(
    take(1),
    switchMap(({ columns }) => {
      if (!isCurrent()) return EMPTY;
      const columnId = todoColumnId(columns);
      if (columnId == null) throw new Error(TODO_COLUMN_MISSING);
      return api.createItem({ projectId, columnId, title, description: text });
    }),
  );
}

/** Once the item exists, a copy error must not invite a second creation. */
export function createChatTodoWithImages(
  api: Pick<Api, 'boardMeta' | 'createItem' | 'attachmentsFromAIChatImages'>,
  projectId: number,
  text: string,
  imageIds: number[],
  isCurrent: () => boolean,
): Observable<{ item: Item; failed: number }> {
  const fallback = imageIds.length ? '画像付きTodo' : '';
  return createChatTodo(api, projectId, text, isCurrent, fallback).pipe(
    switchMap((item) => {
      if (!isCurrent()) return EMPTY;
      if (!imageIds.length) return of({ item, failed: 0 });
      return api.attachmentsFromAIChatImages(item.number, imageIds, projectId).pipe(
        map(({ failed }) => ({ item, failed })),
        catchError(() => of({ item, failed: imageIds.length })),
      );
    }),
  );
}
