import { map, throwError, timer } from 'rxjs';
import { vi } from 'vitest';
import type { ConditionalGetResult } from '../conditional-get';
import { itemFixture } from './item-fixture';

/** How long each answer takes, so that a test can act between a request and its answer. */
export const ANSWER_MS = 1;

/**
 * The parts of `Api` that the board and the backlog need to follow the active project, with ETags
 * the way the server gives them. Every answer is made when it arrives, not when it was asked for.
 */
export function fakeProjectServer() {
  const later = <T>(answer: () => T) => timer(ANSWER_MS).pipe(map(answer));
  const server = { active: 1, revision: 1, listFails: false };
  const meta = () => ({
    columns: [{ id: 1, name: 'Todo', position: 0 }],
    settings: { cardLayout: 'pack' as const, activeProjectId: server.active },
  });
  const items = () => [
    itemFixture({
      id: server.active,
      projectId: server.active,
      columnId: 1,
      title: `P${server.active}`,
      position: 0,
    }),
  ];
  const conditional = <T>(body: () => T, sent?: string | null) =>
    later((): ConditionalGetResult<T> => {
      const etag = `"${server.active}-${server.revision}"`;
      return sent === etag ? { status: 'notModified', etag } : { status: 'ok', etag, body: body() };
    });
  const filter = { query: '', statusIds: [] };
  const api = {
    boardConditional: vi.fn((_projectId?: number, etag?: string | null) =>
      conditional(() => ({ ...meta(), items: items() }), etag),
    ),
    backlogConditional: vi.fn((_projectId?: number, etag?: string | null) =>
      conditional(() => ({ items: items() }), etag),
    ),
    boardMetaConditional: (etag?: string | null) => conditional(meta, etag),
    boardMeta: () => later(meta),
    listProjects: vi.fn(() =>
      server.listFails
        ? throwError(() => new Error('offline'))
        : later(() => ({
            projects: [1, 2, 3].map((id) => ({ id, name: `P${id}`, position: id })),
          })),
    ),
    patchBoardSettings: (patch: { activeProjectId: number }) =>
      later(() => {
        server.active = patch.activeProjectId;
        return { settings: meta().settings };
      }),
    listCommandTemplates: () => later(() => ({ templates: [] })),
    listItemCommandTemplatesByNumber: () => later(() => ({ templates: [] })),
    listLabels: () => later(() => ({ labels: [] })),
    listFilter: () => later(() => ({ board: filter, backlog: filter })),
  };
  return { server, api };
}
