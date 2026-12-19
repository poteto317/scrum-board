import { EMPTY, type Observable, switchMap, take } from 'rxjs';
import type { Api } from './api';
import type { Item } from './models';
import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';

/** The validated draft is preserved in full even if its first line exceeds the title limit. */
export function createChatTodo(
  api: Pick<Api, 'boardMeta' | 'createItem'>,
  projectId: number,
  text: string,
  isCurrent: () => boolean,
): Observable<Item> {
  const firstLine = text.split(/[\r\n]/, 1)[0].trim();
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
