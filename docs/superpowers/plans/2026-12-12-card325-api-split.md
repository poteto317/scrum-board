# api.ts の分割と projectId のクエリの集約（カード #325）実装プラン

設計書: `docs/superpowers/specs/2026-12-12-card325-api-split-design.md`

**目的:** projectId のクエリの組み立てを `api-query.ts` だけにし、`Api` のメソッドと型を業務ごとのファイルに分ける。送るリクエストは変えない。

**気をつける知見:** L-7766（移すものを接頭辞でまとめず、設計書の表の名前で移して漏れを照合する）、L-7520（ソースの行を grep するテストにしない）。

検証は `frontend/` で `npm test` と `npm run build`。変更前は 170 ファイル 2057 件がすべて成功。

## タスク 1: 今のコードの送るリクエストを固定する

ファイル: `frontend/src/app/api-requests.spec.ts`（新規）

- [ ] 次の内容で作り、末尾に `const EXPECTED: Record<string, string[]> = {};` を置く。
- [ ] `it.each` の中を一時的に `const lines = CALLS[name].flatMap(sent); console.log(name, JSON.stringify(lines)); expect(lines).toEqual(EXPECTED[name]);` にして**変更前のコードで**実行し、出力を `EXPECTED` に書き写して、元の形に戻す。
- [ ] 書き出した行を読み、0 と未指定でクエリが付かないこと、必須の引数で `projectId=0` が付くこと、条件付き GET に `If-None-Match` があることを確かめる。
- [ ] 全件が緑であることを確かめてコミットする: `test(frontend): Api の全メソッドが送るリクエストを固定する`

```ts
import { TestBed } from '@angular/core/testing';
import { HttpRequest, provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';

const P = 7;
const file = () => new File(['x'], 'a.png', { type: 'image/png' });
const handlers = { onDelta: () => {}, onDone: () => {}, onError: () => {} };
/** The id set, 0, and omitted: what an optional projectId can be. */
const optional = (call: (api: Api, projectId?: number) => unknown) => [
  (api: Api) => call(api, P),
  (api: Api) => call(api, 0),
  (api: Api) => call(api),
];
/** A required projectId is sent as it is, 0 included. */
const required = (call: (api: Api, projectId: number) => unknown) => [
  (api: Api) => call(api, P),
  (api: Api) => call(api, 0),
];
const one = (call: (api: Api) => unknown) => [call];

const CALLS: Record<string, ((api: Api) => unknown)[]> = {
  publicConfig: one((a) => a.publicConfig()),
  me: one((a) => a.me()),
  login: one((a) => a.login('u', 'pw')),
  firebaseLogin: one((a) => a.firebaseLogin('t')),
  listAPIKeys: one((a) => a.listAPIKeys()),
  createAPIKey: one((a) => a.createAPIKey('k')),
  revokeAPIKey: one((a) => a.revokeAPIKey(12)),
  logout: one((a) => a.logout()),
  logoutAll: one((a) => a.logoutAll()),
  changePassword: one((a) => a.changePassword('old', 'new')),
  listUsers: one((a) => a.listUsers()),
  createUser: one((a) => a.createUser({ loginName: 'u', password: 'pw', displayName: 'U' })),
  patchUser: one((a) => a.patchUser(12, { role: 'member' })),
  getSecurityAudit: [(a) => a.getSecurityAudit(), (a) => a.getSecurityAudit(5)],
  board: optional((a, p) => a.board(p)),
  boardConditional: optional((a, p) => a.boardConditional(p, '"e"')),
  boardMeta: one((a) => a.boardMeta()),
  boardMetaConditional: [(a) => a.boardMetaConditional('"e"'), (a) => a.boardMetaConditional()],
  patchBoardSettings: [
    (a) => a.patchBoardSettings({}),
    (a) =>
      a.patchBoardSettings({
        cardLayout: 'pack',
        mobileBoardColumnId: 1,
        activeProjectId: 2,
        passwordMaxAgeDays: 0,
      }),
  ],
  listProjects: one((a) => a.listProjects()),
  createProject: one((a) => a.createProject('n')),
  patchProject: one((a) => a.patchProject(12, { repositoryUrl: null })),
  deleteProject: one((a) => a.deleteProject(12)),
  reorderProjects: one((a) => a.reorderProjects([2, 1])),
  createColumn: one((a) => a.createColumn('n')),
  reorderColumns: one((a) => a.reorderColumns([2, 1])),
  reorderItems: one((a) => a.reorderItems([{ columnId: 1, itemIds: [2] }])),
  backlog: optional((a, p) => a.backlog(p)),
  backlogConditional: optional((a, p) => a.backlogConditional(p, '"e"')),
  reorderBacklog: one((a) => a.reorderBacklog([2, 1])),
  itemByNumber: optional((a, p) => a.itemByNumber(11, p)),
  itemByNumberConditional: optional((a, p) => a.itemByNumberConditional(11, p, '"e"')),
  history: [...optional((a, p) => a.history(11, 0, p)), ...optional((a, p) => a.history(11, 3, p))],
  listComments: [
    ...optional((a, p) => a.listComments(11, p)),
    ...optional((a, p) => a.listComments(11, p, 3)),
  ],
  createComment: optional((a, p) => a.createComment(11, { body: 'b' }, p)),
  updateComment: optional((a, p) => a.updateComment(11, 12, { body: 'b' }, p)),
  deleteComment: optional((a, p) => a.deleteComment(11, 12, p)),
  listAttachments: optional((a, p) => a.listAttachments(11, p)),
  attachmentsFromAIChatImages: optional((a, p) => a.attachmentsFromAIChatImages(11, [1], p)),
  uploadAttachment: [
    ...optional((a, p) => a.uploadAttachment(11, file(), 'description', p)),
    (a) => a.uploadAttachment(11, file(), 'comment', P, 12),
  ],
  deleteAttachment: optional((a, p) => a.deleteAttachment(11, 12, p)),
  prTitles: one((a) => a.prTitles(['u'])),
  linkPreviews: one((a) => a.linkPreviews(['u'])),
  createItem: one((a) => a.createItem({ columnId: 1, title: 't', description: 'd' })),
  updateItem: one((a) => a.updateItem(12, { title: 't' })),
  patchItemAcl: one((a) =>
    a.patchItemAcl(12, { viewAccess: 'open', editAccess: 'open', viewUserIds: [], editUserIds: [] }),
  ),
  updateAssigneeByNumber: optional((a, p) => a.updateAssigneeByNumber(11, 'x', p)),
  deleteItem: one((a) => a.deleteItem(12)),
  listArchivedItems: [
    ...optional((a, p) => a.listArchivedItems(p)),
    ...optional((a, p) => a.listArchivedItems(p, { limit: 5, before: 3 })),
  ],
  restoreArchivedItem: optional((a, p) => a.restoreArchivedItem(12, p)),
  listTrash: optional((a, p) => a.listTrash(p)),
  restoreItem: optional((a, p) => a.restoreItem(12, p)),
  hardDeleteTrashItem: optional((a, p) => a.hardDeleteTrashItem(12, p)),
  purgeTrash: one((a) => a.purgeTrash()),
  getLatestProjectAIChat: required((a, p) => a.getLatestProjectAIChat(p)),
  listProjectAIConversations: required((a, p) => a.listProjectAIConversations(p)),
  getProjectAIConversation: required((a, p) => a.getProjectAIConversation(p, 12)),
  deleteProjectAIConversation: required((a, p) => a.deleteProjectAIConversation(p, 12)),
  updateProjectAIProposal: required((a, p) =>
    a.updateProjectAIProposal(p, 12, { state: 'applied' }),
  ),
  postProjectAIChat: [
    (a) => a.postProjectAIChat(P, 'm', 'new'),
    (a) => a.postProjectAIChat(0, 'm', 'new'),
    (a) => a.postProjectAIChat(P, 'm', 12, 11, 3, true, [1]),
  ],
  postProjectAIChatStream: [
    (a) => a.postProjectAIChatStream(P, 'm', 'new', handlers),
    (a) => a.postProjectAIChatStream(0, 'm', 'new', handlers),
    (a) => a.postProjectAIChatStream(P, 'm', 12, handlers, 11, 3, true, undefined, [1]),
  ],
  uploadProjectAIChatImage: required((a, p) => a.uploadProjectAIChatImage(p, file())),
  getProjectAIChatImageContent: required((a, p) => a.getProjectAIChatImageContent(p, 12)),
  getAIUsage: one((a) => a.getAIUsage()),
  getAICredits: one((a) => a.getAICredits()),
  putAICredits: one((a) => a.putAICredits({ limitTokens: null })),
  listSprints: optional((a, p) => a.listSprints(p)),
  createSprint: [
    (a) => a.createSprint({ name: 'n', startDate: 's', endDate: 'e', goal: 'g', projectId: P }),
    (a) => a.createSprint({ name: 'n', startDate: 's', endDate: 'e', weekly: true, projectId: 0 }),
    (a) => a.createSprint({ name: 'n', startDate: 's', endDate: null }),
  ],
  listSprintWeeklyRules: required((a, p) => a.listSprintWeeklyRules(p)),
  disableSprintWeeklyRule: required((a, p) => a.disableSprintWeeklyRule(12, p)),
  getSprint: optional((a, p) => a.getSprint(12, p)),
  patchSprint: [
    ...optional((a, p) => a.patchSprint(12, {}, p)),
    (a) =>
      a.patchSprint(12, { name: 'n', goal: 'g', startDate: 's', endDate: 'e', velocity: 0 }, P),
  ],
  deleteSprint: optional((a, p) => a.deleteSprint(12, p)),
  replaceSprintItems: optional((a, p) => a.replaceSprintItems(12, [1], p)),
  activateSprint: optional((a, p) => a.activateSprint(12, p)),
  completeSprint: [
    ...optional((a, p) => a.completeSprint(12, 0, p)),
    (a) => a.completeSprint(12, undefined, P),
  ],
  getCoverageRecord: required((a, p) => a.getCoverageRecord(12, p)),
  listCoverageRecords: required((a, p) => a.listCoverageRecords(p)),
  deleteCoverageRecord: required((a, p) => a.deleteCoverageRecord(12, p)),
  listPerfRecords: required((a, p) => a.listPerfRecords(p)),
  getPerfRecord: required((a, p) => a.getPerfRecord(12, p)),
  deletePerfRecord: required((a, p) => a.deletePerfRecord(12, p)),
  listCommandTemplates: one((a) => a.listCommandTemplates()),
  createCommandTemplate: one((a) => a.createCommandTemplate({ name: 'n', template: 't' })),
  updateCommandTemplate: one((a) => a.updateCommandTemplate(12, { name: 'n' })),
  deleteCommandTemplate: one((a) => a.deleteCommandTemplate(12)),
  listItemTemplates: required((a, p) => a.listItemTemplates(p)),
  createItemTemplate: required((a, p) =>
    a.createItemTemplate(p, { name: 'n', titleTemplate: 't', descriptionTemplate: 'd' }),
  ),
  updateItemTemplate: required((a, p) => a.updateItemTemplate(p, 12, { name: 'n' })),
  deleteItemTemplate: required((a, p) => a.deleteItemTemplate(p, 12)),
  reorderItemTemplates: required((a, p) => a.reorderItemTemplates(p, [2, 1])),
  listItemCommandTemplatesByNumber: optional((a, p) => a.listItemCommandTemplatesByNumber(11, p)),
  replaceItemCommandTemplatesByNumber: optional((a, p) =>
    a.replaceItemCommandTemplatesByNumber(11, [1], p),
  ),
  listCommandTemplateDefaults: one((a) => a.listCommandTemplateDefaults()),
  replaceCommandTemplateDefaults: one((a) => a.replaceCommandTemplateDefaults([1])),
  applyCommandTemplatesToAllItems: one((a) => a.applyCommandTemplatesToAllItems([1])),
  listRecurringRules: one((a) => a.listRecurringRules()),
  createRecurringRule: one((a) =>
    a.createRecurringRule({ name: 'n', title: 't', cron: 'c', columnId: 1 }),
  ),
  patchRecurringRule: one((a) => a.patchRecurringRule(12, { enabled: false })),
  deleteRecurringRule: one((a) => a.deleteRecurringRule(12)),
  listFilter: one((a) => a.listFilter()),
  putListFilter: one((a) => a.putListFilter({ board: { query: '', statusIds: [] }, backlog: { query: '', statusIds: [] } })),
  listLabels: one((a) => a.listLabels()),
  createLabel: one((a) => a.createLabel({ name: 'n', color: 'red' })),
  updateLabel: one((a) => a.updateLabel(12, { name: 'n' })),
  deleteLabel: one((a) => a.deleteLabel(12)),
  headerMenu: one((a) => a.headerMenu()),
  putHeaderMenu: one((a) => a.putHeaderMenu({
      board: { hiddenIds: [] },
      backlog: { hiddenIds: [] },
      itemDetail: { hiddenIds: [] },
    })),
  getWeeklyReport: one((a) => a.getWeeklyReport('2026-01-05')),
  putWeeklyReport: one((a) =>
    a.putWeeklyReport('2026-01-05', { accomplishments: 'a', nextWeek: 'n', blockers: 'b' }),
  ),
  listWeeklyReportSuggestions: one((a) => a.listWeeklyReportSuggestions('2026-01-05')),
  getRoadmapEmbed: required((a, p) => a.getRoadmapEmbed(p)),
  downloadRoadmapExport: required((a, p) => a.downloadRoadmapExport(p)),
};

/** What one request carries, as one line. */
function describeRequest(req: HttpRequest<unknown>): string {
  const body =
    req.body instanceof FormData
      ? [...req.body.entries()]
          .map(([k, v]) => `${k}=${v instanceof File ? v.name : v}`)
          .join('&')
      : req.body === null
        ? ''
        : JSON.stringify(req.body);
  const etag = req.headers.get('If-None-Match');
  return [
    req.method,
    req.urlWithParams,
    body,
    req.responseType === 'json' ? '' : req.responseType,
    etag ? `If-None-Match:${etag}` : '',
  ]
    .filter(Boolean)
    .join(' ');
}

/** Method names of Api, whether they sit on the prototype or on the instance. */
function methodNames(api: Api): string[] {
  const own = Object.entries(api)
    .filter(([, value]) => typeof value === 'function')
    .map(([name]) => name);
  const proto = Object.getOwnPropertyNames(Api.prototype).filter((n) => n !== 'constructor');
  return [...new Set([...own, ...proto])].sort();
}

describe('Api requests', () => {
  let api: Api;
  let http: HttpTestingController;
  let fetched: string[];
  beforeEach(() => {
    fetched = [];
    vi.stubGlobal('fetch', (url: string, init: RequestInit) => {
      fetched.push(`${init.method} ${url} ${init.body}`);
      return Promise.resolve(new Response('{}', { status: 500 }));
    });
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    api = TestBed.inject(Api);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => {
    http.verify();
    vi.unstubAllGlobals();
  });

  function sent(call: (api: Api) => unknown): string[] {
    fetched = [];
    const result = call(api) as { subscribe?: (observer: object) => void };
    result.subscribe?.({});
    return [...http.match(() => true).map((r) => describeRequest(r.request)), ...fetched];
  }

  it('calls every method', () => {
    expect(Object.keys(CALLS).sort()).toEqual(methodNames(api));
  });

  it.each(Object.keys(CALLS))('%s', (name) => {
    expect(CALLS[name].flatMap(sent)).toEqual(EXPECTED[name]);
  });
});
```

## タスク 2: 組み立てを 1 か所にする

ファイル: `api-query.ts`・`api-query.spec.ts`（新規）、`api.ts`、`conditional-get.ts`、画面側の 7 ファイル

- [ ] `api-query.spec.ts` を書き、モジュールが無くて失敗することを確かめる。

```ts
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
```

- [ ] `api-query.ts` を書く。

```ts
/** A project id worth sending: positive, or undefined. */
export function scopedProjectId(projectId?: number): number | undefined {
  return projectId && projectId > 0 ? projectId : undefined;
}

/** The one place that writes a project id into a query. */
export function projectParams(projectId: number): { projectId: string } {
  return { projectId: String(projectId) };
}

/** Request options that scope by project when there is a project to scope by. */
export function projectQuery(projectId?: number): { params?: { projectId: string } } {
  const id = scopedProjectId(projectId);
  return id === undefined ? {} : { params: projectParams(id) };
}
```

- [ ] `api.ts` を置き換える。期待値は変えない。
  - 省略できる引数: `const params = …` を消し、`params ? { params } : {}` を `projectQuery(projectId)` にする。
  - 必須の引数: `params: { projectId: String(projectId) }` を `params: projectParams(projectId)` にする。
  - `history`: `if (projectId && projectId > 0) …` の行を `Object.assign(params, projectQuery(projectId).params);` にする（`before` の後のまま）。
  - `listComments`・`listArchivedItems`: 同じ行を同じ `Object.assign` にする（ほかのキーより前のまま）。
- [ ] `conditional-get.ts` は `const { params } = projectQuery(opts.projectId);` にし、`HttpParams` の import を消す。
- [ ] `board.ts`・`item-detail.ts`・`backlog.ts`・`item-solution.ts`・`item-commands-session.ts`・`item-comments.ts`・`item-history.ts` の「`X > 0 ? X : undefined`」を `scopedProjectId(X)` にする（`X` が `null` になりうるなら `X ?? undefined`）。同じ名前の局所変数 `scopedProjectId` は `scopedId` に変える。形が違うもの（`: null`・`: 0`・`: 別の値`、URL の `project=`、`if` の条件）は変えない。
- [ ] `npm test` と `npm run build` が通ることを確かめ、`String(projectId)` をクエリに入れる箇所が `api-query.ts` だけであることを `grep -rn "projectId: String\|'projectId', String\|\['projectId'\]" src/app` で確かめる（テストにはしない）。
- [ ] コミット: `refactor(frontend): projectId のクエリの組み立てを api-query にまとめる`

## タスク 3: 業務ごとのファイルに分ける

ファイル: `api-auth.ts`・`api-board.ts`・`api-item.ts`・`api-ai.ts`・`api-sprint.ts`・`api-record.ts`・`api-template.ts`・`api-workspace.ts`（新規）、`api.ts`、`README.md`

- [ ] 設計書の表のとおり、メソッドの本体を**変えずに**各ファイルの工場関数へ移し、型も移す。形は次のとおり。

```ts
export function recordApi(http: HttpClient) {
  return {
    listCoverageRecords(projectId: number) {
      return http.get<{ items: CoverageRecord[] }>('/api/coverage-records', {
        params: projectParams(projectId),
      });
    },
  };
}
```

- [ ] `api.ts` は、型の再輸出と委譲だけにする。組のフィールドを委譲より先に宣言する。

```ts
export type * from './api-record';

@Injectable({ providedIn: 'root' })
export class Api {
  private readonly http = inject(HttpClient);
  private readonly record = recordApi(this.http);

  readonly listCoverageRecords = this.record.listCoverageRecords;
}
```

- [ ] 移した後のメソッド名が移す前（113）と一致することは、テスト「calls every method」で確かめる。型名（32）は、分ける前の `grep -ho "^export type [A-Za-z][A-Za-z]*" src/app/api.ts | sort` と、分けた後の 8 ファイルに同じ grep をかけた結果を `diff` し、`api.ts` に 8 ファイル分の `export type * from` があることを確かめる（`ConditionalGetResult`・`ItemOrderColumn` の再輸出は `export type { … }` の形なので対象外で、そのまま残す）。
- [ ] `README.md` の構成一覧に `api-query.ts` と `api-*.ts` を足し、読む順の案内の `api.ts` を `api-item.ts` にする。
- [ ] `npm test` と `npm run build` が通ることを確かめる。`api-requests.spec.ts` の期待値は変えない。
- [ ] コミット: `refactor(frontend): Api のメソッドと型を業務ごとのファイルに分ける`、`docs: README の構成一覧を api の分割に合わせる`
