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
  signUp: one((a) => a.signUp({ loginName: 'u', password: 'pw', displayName: 'U' })),
  startTrial: one((a) => a.startTrial()),
  googleChallenge: one((a) => a.googleChallenge()),
  googleLogin: one((a) => a.googleLogin('t')),
  googleStatus: one((a) => a.googleStatus()),
  linkGoogle: one((a) => a.linkGoogle('t')),
  oauthStatus: [
    (a) => a.oauthStatus('github'),
    (a) => a.oauthStatus('apple'),
    (a) => a.oauthStatus('x'),
  ],
  oauthLinkStart: [
    (a) => a.oauthLinkStart('github'),
    (a) => a.oauthLinkStart('apple'),
    (a) => a.oauthLinkStart('x'),
  ],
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
  boardMeta: optional((a, p) => a.boardMeta(p)),
  boardMetaConditional: [
    ...optional((a, p) => a.boardMetaConditional(p, '"e"')),
    (a) => a.boardMetaConditional(),
  ],
  patchBoardSettings: [
    (a) => a.patchBoardSettings({}),
    (a) =>
      a.patchBoardSettings({
        cardLayout: 'pack',
        activeProjectId: 2,
        passwordMaxAgeDays: 0,
      }),
    ...optional((a, p) => a.patchBoardSettings({ cardLayout: 'free' }, p)),
  ],
  listProjects: one((a) => a.listProjects()),
  setProjectHidden: one((a) => a.setProjectHidden(2, true)),
  createProject: one((a) => a.createProject('n')),
  patchProject: one((a) => a.patchProject(12, { repositoryUrl: null })),
  deleteProject: one((a) => a.deleteProject(12)),
  reorderProjects: one((a) => a.reorderProjects([2, 1])),
  projectTechDoc: one((a) => a.projectTechDoc(3)),
  saveProjectTechDoc: one((a) =>
    a.saveProjectTechDoc(3, {
      techStack: 't',
      infrastructure: '',
      environments: '',
      notes: '',
      version: 0,
    }),
  ),
  listProjectMembers: one((a) => a.listProjectMembers(12)),
  addProjectMember: one((a) => a.addProjectMember(12, 'n')),
  removeProjectMember: one((a) => a.removeProjectMember(12, 8)),
  listProjectInvitations: one((a) => a.listProjectInvitations(12)),
  inviteToProject: one((a) => a.inviteToProject(12, 'n')),
  cancelProjectInvitation: one((a) => a.cancelProjectInvitation(12, 8)),
  listReceivedInvitations: one((a) => a.listReceivedInvitations()),
  acceptInvitation: one((a) => a.acceptInvitation(8)),
  declineInvitation: one((a) => a.declineInvitation(8)),
  createColumn: optional((a, p) => a.createColumn('n', p)),
  reorderColumns: one((a) => a.reorderColumns([2, 1])),
  reorderItems: one((a) => a.reorderItems([{ columnId: 1, itemIds: [2] }])),
  backlog: optional((a, p) => a.backlog(p)),
  backlogConditional: optional((a, p) => a.backlogConditional(p, '"e"')),
  reorderBacklog: one((a) => a.reorderBacklog([2, 1])),
  item: one((a) => a.item(12)),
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
  itemTitles: one((a) => a.itemTitles(7, [1, 2])),
  prTitles: one((a) => a.prTitles(['u'])),
  linkPreviews: one((a) => a.linkPreviews(['u'])),
  proofreadItem: one((a) => a.proofreadItem({ title: 't', description: 'd' })),
  createItem: one((a) => a.createItem({ columnId: 1, title: 't', description: 'd' })),
  updateItem: one((a) => a.updateItem(12, { title: 't' })),
  patchItemAcl: one((a) =>
    a.patchItemAcl(12, {
      viewAccess: 'open',
      editAccess: 'open',
      viewUserIds: [],
      editUserIds: [],
    }),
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
  saveChatModels: one((a) => a.saveChatModels(1, [{ provider: 'claude', model: 'c1', visible: true }])),
  getAIKeyStatus: one((a) => a.getAIKeyStatus('claude')),
  saveAIKey: one((a) => a.saveAIKey('openai', 'example')),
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
  listCodeLineRecords: required((a, p) => a.listCodeLineRecords(p)),
  deleteCodeLineRecord: required((a, p) => a.deleteCodeLineRecord(12, p)),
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
  listFilter: required((a, p) => a.listFilter(p)),
  putListFilter: required((a, p) =>
    a.putListFilter(p, {
      board: { query: '', statusIds: [] },
      backlog: { query: '', statusIds: [] },
    }),
  ),
  listLabels: required((a, p) => a.listLabels(p)),
  createLabel: required((a, p) => a.createLabel(p, { name: 'n', color: 'red' })),
  updateLabel: one((a) => a.updateLabel(12, { name: 'n' })),
  deleteLabel: one((a) => a.deleteLabel(12)),
  headerMenu: required((a, p) => a.headerMenu(p)),
  putHeaderMenu: required((a, p) =>
    a.putHeaderMenu(p, {
      board: { hiddenIds: [] },
      backlog: { hiddenIds: [] },
      itemDetail: { hiddenIds: [] },
    }),
  ),
  getWeeklyReport: one((a) => a.getWeeklyReport('2026-01-05')),
  putWeeklyReport: one((a) =>
    a.putWeeklyReport('2026-01-05', { accomplishments: 'a', nextWeek: 'n', blockers: 'b' }),
  ),
  listWeeklyReportSuggestions: one((a) => a.listWeeklyReportSuggestions('2026-01-05')),
  getRoadmapEmbed: required((a, p) => a.getRoadmapEmbed(p)),
  downloadRoadmapExport: required((a, p) => a.downloadRoadmapExport(p)),
};

/** Guards and field picking: values that are left out of the request. */
const EDGES: [string, (api: Api) => unknown, string][] = [
  ['history without before', (a) => a.history(11), 'GET /api/items/by-number/11/history'],
  [
    'listComments before 0',
    (a) => a.listComments(11, P, 0),
    'GET /api/items/by-number/11/comments?projectId=7',
  ],
  [
    'listArchivedItems limit and before 0',
    (a) => a.listArchivedItems(P, { limit: 0, before: 0 }),
    'GET /api/archive?projectId=7',
  ],
  [
    'uploadAttachment commentId 0',
    (a) => a.uploadAttachment(11, file(), 'comment', P, 0),
    'POST /api/items/by-number/11/attachments?projectId=7 file=a.png&field=comment',
  ],
  [
    'updateComment extra key',
    (a) => a.updateComment(11, 12, { body: 'b', extra: 1 } as { body: string }),
    'PATCH /api/items/by-number/11/comments/12 {"body":"b"}',
  ],
  [
    'patchSprint extra key',
    (a) => a.patchSprint(12, { name: 'n', extra: 1 } as { name: string }),
    'PATCH /api/sprints/12 {"name":"n"}',
  ],
  [
    'patchBoardSettings extra key',
    (a) => a.patchBoardSettings({ extra: 1 } as object),
    'PATCH /api/board/settings {}',
  ],
];

/** What one request carries, as one line. */
function describeRequest(req: HttpRequest<unknown>): string {
  const body =
    req.body instanceof FormData
      ? [...req.body.entries()].map(([k, v]) => `${k}=${v instanceof File ? v.name : v}`).join('&')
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

  it.each(EDGES)('%s', (_, call, expected) => {
    expect(sent(call)).toEqual([expected]);
  });

  it('postProjectAIChatStream passes the abort signal to fetch', () => {
    const fetchSpy = vi.fn(() => Promise.resolve(new Response('{}', { status: 500 })));
    vi.stubGlobal('fetch', fetchSpy);
    const { signal } = new AbortController();
    void api.postProjectAIChatStream(P, 'm', 'new', handlers, undefined, undefined, false, signal);
    expect(fetchSpy).toHaveBeenCalledWith(expect.any(String), expect.objectContaining({ signal }));
  });

  it.each(Object.keys(CALLS))('%s', (name) => {
    expect(CALLS[name].flatMap(sent)).toEqual(EXPECTED[name]);
  });
});

/** What each method sent before api.ts was split (recorded from that code). */
const EXPECTED: Record<string, string[]> = {
  publicConfig: ['GET /api/public-config'],
  me: ['GET /api/auth/me'],
  login: ['POST /api/auth/login {"loginName":"u","password":"pw"}'],
  signUp: ['POST /api/auth/signup {"loginName":"u","password":"pw","displayName":"U"}'],
  startTrial: ['POST /api/auth/trial {}'],
  googleChallenge: ['GET /api/auth/google/challenge'],
  googleLogin: ['POST /api/auth/google {"idToken":"t"}'],
  googleStatus: ['GET /api/users/me/google'],
  linkGoogle: ['POST /api/users/me/google {"idToken":"t"}'],
  oauthStatus: ['GET /api/users/me/github', 'GET /api/users/me/apple', 'GET /api/users/me/x'],
  oauthLinkStart: [
    'POST /api/users/me/github/start {}',
    'POST /api/users/me/apple/start {}',
    'POST /api/users/me/x/start {}',
  ],
  firebaseLogin: ['POST /api/auth/firebase {"idToken":"t"}'],
  listAPIKeys: ['GET /api/users/me/api-keys'],
  createAPIKey: ['POST /api/users/me/api-keys {"name":"k"}'],
  revokeAPIKey: ['DELETE /api/users/me/api-keys/12 text'],
  logout: ['POST /api/auth/logout {} text'],
  logoutAll: ['POST /api/auth/logout-all {} text'],
  changePassword: ['POST /api/auth/change-password {"currentPassword":"old","newPassword":"new"}'],
  listUsers: ['GET /api/users'],
  createUser: ['POST /api/users {"loginName":"u","password":"pw","displayName":"U"}'],
  patchUser: ['PATCH /api/users/12 {"role":"member"}'],
  getSecurityAudit: ['GET /api/security-audit?limit=50', 'GET /api/security-audit?limit=5'],
  board: ['GET /api/board?projectId=7', 'GET /api/board', 'GET /api/board'],
  boardConditional: [
    'GET /api/board?projectId=7 If-None-Match:"e"',
    'GET /api/board If-None-Match:"e"',
    'GET /api/board If-None-Match:"e"',
  ],
  boardMeta: ['GET /api/board/meta?projectId=7', 'GET /api/board/meta', 'GET /api/board/meta'],
  boardMetaConditional: [
    'GET /api/board/meta?projectId=7 If-None-Match:"e"',
    'GET /api/board/meta If-None-Match:"e"',
    'GET /api/board/meta If-None-Match:"e"',
    'GET /api/board/meta',
  ],
  patchBoardSettings: [
    'PATCH /api/board/settings {}',
    'PATCH /api/board/settings {"cardLayout":"pack","activeProjectId":2,"passwordMaxAgeDays":0}',
    'PATCH /api/board/settings?projectId=7 {"cardLayout":"free"}',
    'PATCH /api/board/settings {"cardLayout":"free"}',
    'PATCH /api/board/settings {"cardLayout":"free"}',
  ],
  listProjects: ['GET /api/projects'],
  setProjectHidden: ['PUT /api/projects/2/hidden {"hidden":true}'],
  createProject: ['POST /api/projects {"name":"n"}'],
  patchProject: ['PATCH /api/projects/12 {"repositoryUrl":null}'],
  deleteProject: ['DELETE /api/projects/12'],
  reorderProjects: ['PUT /api/projects/order {"projectIds":[2,1]}'],
  projectTechDoc: ['GET /api/projects/3/tech-doc'],
  saveProjectTechDoc: [
    'PUT /api/projects/3/tech-doc {"techStack":"t","infrastructure":"","environments":"","notes":"","version":0}',
  ],
  listProjectMembers: ['GET /api/projects/12/members'],
  addProjectMember: ['POST /api/projects/12/members {"loginName":"n"}'],
  removeProjectMember: ['DELETE /api/projects/12/members/8'],
  listProjectInvitations: ['GET /api/projects/12/invitations'],
  inviteToProject: ['POST /api/projects/12/invitations {"loginName":"n"}'],
  cancelProjectInvitation: ['DELETE /api/projects/12/invitations/8'],
  listReceivedInvitations: ['GET /api/invitations'],
  acceptInvitation: ['POST /api/invitations/8/accept {}'],
  declineInvitation: ['POST /api/invitations/8/decline {}'],
  createColumn: [
    'POST /api/columns?projectId=7 {"name":"n"}',
    'POST /api/columns {"name":"n"}',
    'POST /api/columns {"name":"n"}',
  ],
  reorderColumns: ['PUT /api/columns/order {"columnIds":[2,1]}'],
  reorderItems: ['PUT /api/items/order {"columns":[{"columnId":1,"itemIds":[2]}]}'],
  backlog: ['GET /api/backlog?projectId=7', 'GET /api/backlog', 'GET /api/backlog'],
  backlogConditional: [
    'GET /api/backlog?projectId=7 If-None-Match:"e"',
    'GET /api/backlog If-None-Match:"e"',
    'GET /api/backlog If-None-Match:"e"',
  ],
  reorderBacklog: ['PUT /api/backlog/order {"itemIds":[2,1]}'],
  item: ['GET /api/items/12'],
  itemByNumber: [
    'GET /api/items/by-number/11?projectId=7',
    'GET /api/items/by-number/11',
    'GET /api/items/by-number/11',
  ],
  itemByNumberConditional: [
    'GET /api/items/by-number/11?projectId=7 If-None-Match:"e"',
    'GET /api/items/by-number/11 If-None-Match:"e"',
    'GET /api/items/by-number/11 If-None-Match:"e"',
  ],
  history: [
    'GET /api/items/by-number/11/history?projectId=7',
    'GET /api/items/by-number/11/history',
    'GET /api/items/by-number/11/history',
    'GET /api/items/by-number/11/history?before=3&projectId=7',
    'GET /api/items/by-number/11/history?before=3',
    'GET /api/items/by-number/11/history?before=3',
  ],
  listComments: [
    'GET /api/items/by-number/11/comments?projectId=7',
    'GET /api/items/by-number/11/comments',
    'GET /api/items/by-number/11/comments',
    'GET /api/items/by-number/11/comments?projectId=7&before=3',
    'GET /api/items/by-number/11/comments?before=3',
    'GET /api/items/by-number/11/comments?before=3',
  ],
  createComment: [
    'POST /api/items/by-number/11/comments?projectId=7 {"body":"b"}',
    'POST /api/items/by-number/11/comments {"body":"b"}',
    'POST /api/items/by-number/11/comments {"body":"b"}',
  ],
  updateComment: [
    'PATCH /api/items/by-number/11/comments/12?projectId=7 {"body":"b"}',
    'PATCH /api/items/by-number/11/comments/12 {"body":"b"}',
    'PATCH /api/items/by-number/11/comments/12 {"body":"b"}',
  ],
  deleteComment: [
    'DELETE /api/items/by-number/11/comments/12?projectId=7',
    'DELETE /api/items/by-number/11/comments/12',
    'DELETE /api/items/by-number/11/comments/12',
  ],
  listAttachments: [
    'GET /api/items/by-number/11/attachments?projectId=7',
    'GET /api/items/by-number/11/attachments',
    'GET /api/items/by-number/11/attachments',
  ],
  attachmentsFromAIChatImages: [
    'POST /api/items/by-number/11/attachments/from-ai-chat-images?projectId=7 {"imageIds":[1]}',
    'POST /api/items/by-number/11/attachments/from-ai-chat-images {"imageIds":[1]}',
    'POST /api/items/by-number/11/attachments/from-ai-chat-images {"imageIds":[1]}',
  ],
  uploadAttachment: [
    'POST /api/items/by-number/11/attachments?projectId=7 file=a.png&field=description',
    'POST /api/items/by-number/11/attachments file=a.png&field=description',
    'POST /api/items/by-number/11/attachments file=a.png&field=description',
    'POST /api/items/by-number/11/attachments?projectId=7 file=a.png&field=comment&commentId=12',
  ],
  deleteAttachment: [
    'DELETE /api/items/by-number/11/attachments/12?projectId=7',
    'DELETE /api/items/by-number/11/attachments/12',
    'DELETE /api/items/by-number/11/attachments/12',
  ],
  itemTitles: ['GET /api/item-titles?projectId=7&numbers=1,2'],
  prTitles: ['POST /api/pr-titles {"urls":["u"]}'],
  linkPreviews: ['POST /api/link-previews {"urls":["u"]}'],
  proofreadItem: ['POST /api/items/proofread {"title":"t","description":"d"}'],
  createItem: ['POST /api/items {"columnId":1,"title":"t","description":"d"}'],
  updateItem: ['PATCH /api/items/12 {"title":"t"}'],
  patchItemAcl: [
    'PATCH /api/items/12/acl {"viewAccess":"open","editAccess":"open","viewUserIds":[],"editUserIds":[]}',
  ],
  updateAssigneeByNumber: [
    'PATCH /api/items/by-number/11/assignee?projectId=7 {"assignee":"x"}',
    'PATCH /api/items/by-number/11/assignee {"assignee":"x"}',
    'PATCH /api/items/by-number/11/assignee {"assignee":"x"}',
  ],
  deleteItem: ['DELETE /api/items/12'],
  listArchivedItems: [
    'GET /api/archive?projectId=7',
    'GET /api/archive',
    'GET /api/archive',
    'GET /api/archive?projectId=7&limit=5&before=3',
    'GET /api/archive?limit=5&before=3',
    'GET /api/archive?limit=5&before=3',
  ],
  restoreArchivedItem: [
    'POST /api/items/12/unarchive?projectId=7 {}',
    'POST /api/items/12/unarchive {}',
    'POST /api/items/12/unarchive {}',
  ],
  listTrash: ['GET /api/trash?projectId=7', 'GET /api/trash', 'GET /api/trash'],
  restoreItem: [
    'POST /api/items/12/restore?projectId=7 {}',
    'POST /api/items/12/restore {}',
    'POST /api/items/12/restore {}',
  ],
  hardDeleteTrashItem: [
    'DELETE /api/trash/12?projectId=7',
    'DELETE /api/trash/12',
    'DELETE /api/trash/12',
  ],
  purgeTrash: ['POST /api/trash/purge {}'],
  getLatestProjectAIChat: ['GET /api/projects/7/ai-chat', 'GET /api/projects/0/ai-chat'],
  listProjectAIConversations: [
    'GET /api/projects/7/ai-conversations',
    'GET /api/projects/0/ai-conversations',
  ],
  getProjectAIConversation: [
    'GET /api/projects/7/ai-conversations/12',
    'GET /api/projects/0/ai-conversations/12',
  ],
  deleteProjectAIConversation: [
    'DELETE /api/projects/7/ai-conversations/12',
    'DELETE /api/projects/0/ai-conversations/12',
  ],
  updateProjectAIProposal: [
    'PATCH /api/projects/7/ai-proposals/12 {"state":"applied"}',
    'PATCH /api/projects/0/ai-proposals/12 {"state":"applied"}',
  ],
  postProjectAIChat: [
    'POST /api/projects/7/ai-chat {"message":"m","crossProjectSearch":false,"newConversation":true}',
    'POST /api/projects/0/ai-chat {"message":"m","crossProjectSearch":false,"newConversation":true}',
    'POST /api/projects/7/ai-chat {"message":"m","crossProjectSearch":true,"focusItemNumber":11,"conversationId":12,"replaceFromMessageId":3,"imageIds":[1]}',
  ],
  postProjectAIChatStream: [
    'POST /api/projects/7/ai-chat?stream=1 {"message":"m","crossProjectSearch":false,"newConversation":true}',
    'POST /api/projects/0/ai-chat?stream=1 {"message":"m","crossProjectSearch":false,"newConversation":true}',
    'POST /api/projects/7/ai-chat?stream=1 {"message":"m","crossProjectSearch":true,"focusItemNumber":11,"conversationId":12,"replaceFromMessageId":3,"imageIds":[1]}',
  ],
  uploadProjectAIChatImage: [
    'POST /api/projects/7/ai-chat-images file=a.png',
    'POST /api/projects/0/ai-chat-images file=a.png',
  ],
  getProjectAIChatImageContent: [
    'GET /api/projects/7/ai-chat-images/12/content blob',
    'GET /api/projects/0/ai-chat-images/12/content blob',
  ],
  getAIUsage: ['GET /api/ai/usage'],
  saveChatModels: ['PUT /api/ai/chat-models {"expectedUserId":1,"models":[{"provider":"claude","model":"c1","visible":true}]}'],
  getAIKeyStatus: ['GET /api/ai/claude-key'],
  saveAIKey: ['PUT /api/ai/openai-key {"key":"example"}'],
  getAICredits: ['GET /api/ai/credits'],
  putAICredits: ['PUT /api/ai/credits {"limitTokens":null}'],
  listSprints: ['GET /api/sprints?projectId=7', 'GET /api/sprints', 'GET /api/sprints'],
  createSprint: [
    'POST /api/sprints {"name":"n","startDate":"s","endDate":"e","goal":"g","projectId":7}',
    'POST /api/sprints {"name":"n","startDate":"s","weekly":true}',
    'POST /api/sprints {"name":"n","startDate":"s"}',
  ],
  listSprintWeeklyRules: [
    'GET /api/sprint-weekly-rules?projectId=7',
    'GET /api/sprint-weekly-rules?projectId=0',
  ],
  disableSprintWeeklyRule: [
    'PATCH /api/sprint-weekly-rules/12?projectId=7 {"enabled":false}',
    'PATCH /api/sprint-weekly-rules/12?projectId=0 {"enabled":false}',
  ],
  getSprint: ['GET /api/sprints/12?projectId=7', 'GET /api/sprints/12', 'GET /api/sprints/12'],
  patchSprint: [
    'PATCH /api/sprints/12?projectId=7 {}',
    'PATCH /api/sprints/12 {}',
    'PATCH /api/sprints/12 {}',
    'PATCH /api/sprints/12?projectId=7 {"name":"n","goal":"g","startDate":"s","endDate":"e","velocity":0}',
  ],
  deleteSprint: [
    'DELETE /api/sprints/12?projectId=7',
    'DELETE /api/sprints/12',
    'DELETE /api/sprints/12',
  ],
  replaceSprintItems: [
    'PUT /api/sprints/12/items?projectId=7 {"itemIds":[1]}',
    'PUT /api/sprints/12/items {"itemIds":[1]}',
    'PUT /api/sprints/12/items {"itemIds":[1]}',
  ],
  activateSprint: [
    'POST /api/sprints/12/activate?projectId=7 {}',
    'POST /api/sprints/12/activate {}',
    'POST /api/sprints/12/activate {}',
  ],
  completeSprint: [
    'POST /api/sprints/12/complete?projectId=7 {"velocity":0}',
    'POST /api/sprints/12/complete {"velocity":0}',
    'POST /api/sprints/12/complete {"velocity":0}',
    'POST /api/sprints/12/complete?projectId=7 {}',
  ],
  getCoverageRecord: [
    'GET /api/coverage-records/12?projectId=7',
    'GET /api/coverage-records/12?projectId=0',
  ],
  listCoverageRecords: [
    'GET /api/coverage-records?projectId=7',
    'GET /api/coverage-records?projectId=0',
  ],
  deleteCoverageRecord: [
    'DELETE /api/coverage-records/12?projectId=7',
    'DELETE /api/coverage-records/12?projectId=0',
  ],
  listCodeLineRecords: [
    'GET /api/code-line-records?projectId=7',
    'GET /api/code-line-records?projectId=0',
  ],
  deleteCodeLineRecord: [
    'DELETE /api/code-line-records/12?projectId=7',
    'DELETE /api/code-line-records/12?projectId=0',
  ],
  listPerfRecords: ['GET /api/perf-records?projectId=7', 'GET /api/perf-records?projectId=0'],
  getPerfRecord: ['GET /api/perf-records/12?projectId=7', 'GET /api/perf-records/12?projectId=0'],
  deletePerfRecord: [
    'DELETE /api/perf-records/12?projectId=7',
    'DELETE /api/perf-records/12?projectId=0',
  ],
  listCommandTemplates: ['GET /api/command-templates'],
  createCommandTemplate: ['POST /api/command-templates {"name":"n","template":"t"}'],
  updateCommandTemplate: ['PATCH /api/command-templates/12 {"name":"n"}'],
  deleteCommandTemplate: ['DELETE /api/command-templates/12'],
  listItemTemplates: ['GET /api/item-templates?projectId=7', 'GET /api/item-templates?projectId=0'],
  createItemTemplate: [
    'POST /api/item-templates?projectId=7 {"name":"n","titleTemplate":"t","descriptionTemplate":"d"}',
    'POST /api/item-templates?projectId=0 {"name":"n","titleTemplate":"t","descriptionTemplate":"d"}',
  ],
  updateItemTemplate: [
    'PATCH /api/item-templates/12?projectId=7 {"name":"n"}',
    'PATCH /api/item-templates/12?projectId=0 {"name":"n"}',
  ],
  deleteItemTemplate: [
    'DELETE /api/item-templates/12?projectId=7',
    'DELETE /api/item-templates/12?projectId=0',
  ],
  reorderItemTemplates: [
    'PUT /api/item-templates/order?projectId=7 {"templateIds":[2,1]}',
    'PUT /api/item-templates/order?projectId=0 {"templateIds":[2,1]}',
  ],
  listItemCommandTemplatesByNumber: [
    'GET /api/items/by-number/11/command-templates?projectId=7',
    'GET /api/items/by-number/11/command-templates',
    'GET /api/items/by-number/11/command-templates',
  ],
  replaceItemCommandTemplatesByNumber: [
    'PUT /api/items/by-number/11/command-templates?projectId=7 {"templateIds":[1]}',
    'PUT /api/items/by-number/11/command-templates {"templateIds":[1]}',
    'PUT /api/items/by-number/11/command-templates {"templateIds":[1]}',
  ],
  listCommandTemplateDefaults: ['GET /api/command-template-defaults'],
  replaceCommandTemplateDefaults: ['PUT /api/command-template-defaults {"templateIds":[1]}'],
  applyCommandTemplatesToAllItems: [
    'POST /api/command-templates/apply-to-all-items {"templateIds":[1]}',
  ],
  listRecurringRules: ['GET /api/recurring-rules'],
  createRecurringRule: [
    'POST /api/recurring-rules {"name":"n","title":"t","cron":"c","columnId":1}',
  ],
  patchRecurringRule: ['PATCH /api/recurring-rules/12 {"enabled":false}'],
  deleteRecurringRule: ['DELETE /api/recurring-rules/12'],
  listFilter: ['GET /api/list-filter?projectId=7', 'GET /api/list-filter?projectId=0'],
  putListFilter: [
    'PUT /api/list-filter?projectId=7 {"board":{"query":"","statusIds":[]},"backlog":{"query":"","statusIds":[]}}',
    'PUT /api/list-filter?projectId=0 {"board":{"query":"","statusIds":[]},"backlog":{"query":"","statusIds":[]}}',
  ],
  listLabels: ['GET /api/labels?projectId=7', 'GET /api/labels?projectId=0'],
  createLabel: [
    'POST /api/labels?projectId=7 {"name":"n","color":"red"}',
    'POST /api/labels?projectId=0 {"name":"n","color":"red"}',
  ],
  updateLabel: ['PATCH /api/labels/12 {"name":"n"}'],
  deleteLabel: ['DELETE /api/labels/12'],
  headerMenu: ['GET /api/header-menu?projectId=7', 'GET /api/header-menu?projectId=0'],
  putHeaderMenu: [
    'PUT /api/header-menu?projectId=7 {"board":{"hiddenIds":[]},"backlog":{"hiddenIds":[]},"itemDetail":{"hiddenIds":[]}}',
    'PUT /api/header-menu?projectId=0 {"board":{"hiddenIds":[]},"backlog":{"hiddenIds":[]},"itemDetail":{"hiddenIds":[]}}',
  ],
  getWeeklyReport: ['GET /api/weekly-reports?weekStart=2026-01-05'],
  putWeeklyReport: [
    'PUT /api/weekly-reports?weekStart=2026-01-05 {"fields":{"accomplishments":"a","nextWeek":"n","blockers":"b"}}',
  ],
  listWeeklyReportSuggestions: ['GET /api/weekly-reports/suggestions?weekStart=2026-01-05'],
  getRoadmapEmbed: ['GET /api/roadmap-embed?projectId=7', 'GET /api/roadmap-embed?projectId=0'],
  downloadRoadmapExport: [
    'GET /api/roadmap-export?projectId=7 blob',
    'GET /api/roadmap-export?projectId=0 blob',
  ],
};
