import { catchError, EMPTY, map, type Observable, of, switchMap, take, throwError } from 'rxjs';
import type { Api } from './api';
import type { Item } from './models';
import { isDailyLimitError } from './ai-daily-quota';
import { TODO_COLUMN_MISSING, todoColumnId } from './todo-column';

export type CreatedTodo = {
  item: Item;
  proofreadFailed: boolean;
  /** Proofreading failed because the user has no uses left today. */
  proofreadLimited: boolean;
};

/**
 * The validated draft is preserved in full even if its first line exceeds the title limit.
 * Pass proofread = false when the server cannot proofread: the draft is then used as it is.
 */
export function createChatTodo(
  api: Pick<Api, 'boardMeta' | 'proofreadItem' | 'createItem'>,
  projectId: number,
  text: string,
  isCurrent: () => boolean,
  imageOnlyTitle = '',
  proofread = true,
): Observable<CreatedTodo> {
  const firstLine = text.split(/[\r\n]/, 1)[0].trim() || imageOnlyTitle;
  const title = Array.from(firstLine).slice(0, 200).join('').trimEnd();
  return api.boardMeta(projectId).pipe(
    take(1),
    switchMap(({ columns }) => {
      if (!isCurrent()) return EMPTY;
      const columnId = todoColumnId(columns);
      if (columnId == null) throw new Error(TODO_COLUMN_MISSING);
      const draft = { title, description: text };
      const prepared = text && proofread
        ? api.proofreadItem(draft).pipe(
            take(1),
            map(({ title, description }) => ({
              title,
              description,
              proofreadFailed: false,
              proofreadLimited: false,
            })),
            catchError((err) => {
              if (err?.status === 401 || err?.status === 403) return throwError(() => err);
              return of({
                ...draft,
                proofreadFailed: true,
                proofreadLimited: isDailyLimitError(err),
              });
            }),
          )
        : of({ ...draft, proofreadFailed: false, proofreadLimited: false });

      // Keep creation outside the proofreading fallback to avoid duplicate tickets.
      return prepared.pipe(
        switchMap(({ title, description, proofreadFailed, proofreadLimited }) => {
          if (!isCurrent()) return EMPTY;
          return api.createItem({ projectId, columnId, title, description }).pipe(
            map((item) => ({ item, proofreadFailed, proofreadLimited })),
          );
        }),
      );
    }),
  );
}

/** Once the item exists, a copy error must not invite a second creation. */
export function createChatTodoWithImages(
  api: Pick<Api, 'boardMeta' | 'proofreadItem' | 'createItem' | 'attachmentsFromAIChatImages'>,
  projectId: number,
  text: string,
  imageIds: number[],
  isCurrent: () => boolean,
  proofread = true,
): Observable<CreatedTodo & { failed: number }> {
  const fallback = imageIds.length ? '画像付きTodo' : '';
  return createChatTodo(api, projectId, text, isCurrent, fallback, proofread).pipe(
    switchMap((created) => {
      if (!isCurrent()) return EMPTY;
      if (!imageIds.length) return of({ ...created, failed: 0 });
      return api.attachmentsFromAIChatImages(created.item.number, imageIds, projectId).pipe(
        map(({ failed }) => ({ ...created, failed })),
        catchError(() => of({ ...created, failed: imageIds.length })),
      );
    }),
  );
}
