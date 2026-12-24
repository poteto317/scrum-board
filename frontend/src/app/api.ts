import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { authApi } from './api-auth';
import { boardApi } from './api-board';
import { itemApi } from './api-item';
import { aiApi } from './api-ai';
import { sprintApi } from './api-sprint';
import { recordApi } from './api-record';
import { templateApi } from './api-template';
import { workspaceApi } from './api-workspace';
import type { ConditionalGetResult } from './conditional-get';
import type { ItemOrderColumn } from './item-order';

export type { ConditionalGetResult };
export type { ItemOrderColumn };
export type * from './api-auth';
export type * from './api-board';
export type * from './api-item';
export type * from './api-ai';
export type * from './api-sprint';
export type * from './api-record';
export type * from './api-template';
export type * from './api-workspace';

/**
 * Every API call, under one injectable. The requests live in the api-*.ts files, one per area;
 * add a method to its area and list it here.
 */
@Injectable({ providedIn: 'root' })
export class Api {
  private readonly http = inject(HttpClient);
  private readonly authArea = authApi(this.http);
  private readonly boardArea = boardApi(this.http);
  private readonly itemArea = itemApi(this.http);
  private readonly aiArea = aiApi(this.http);
  private readonly sprintArea = sprintApi(this.http);
  private readonly recordArea = recordApi(this.http);
  private readonly templateArea = templateApi(this.http);
  private readonly workspaceArea = workspaceApi(this.http);

  readonly publicConfig = this.authArea.publicConfig;
  readonly me = this.authArea.me;
  readonly login = this.authArea.login;
  readonly signUp = this.authArea.signUp;
  readonly startTrial = this.authArea.startTrial;
  readonly googleChallenge = this.authArea.googleChallenge;
  readonly googleLogin = this.authArea.googleLogin;
  readonly googleStatus = this.authArea.googleStatus;
  readonly linkGoogle = this.authArea.linkGoogle;
  readonly oauthStatus = this.authArea.oauthStatus;
  readonly oauthLinkStart = this.authArea.oauthLinkStart;
  readonly firebaseLogin = this.authArea.firebaseLogin;
  readonly listAPIKeys = this.authArea.listAPIKeys;
  readonly createAPIKey = this.authArea.createAPIKey;
  readonly revokeAPIKey = this.authArea.revokeAPIKey;
  readonly logout = this.authArea.logout;
  readonly logoutAll = this.authArea.logoutAll;
  readonly changePassword = this.authArea.changePassword;
  readonly listUsers = this.authArea.listUsers;
  readonly createUser = this.authArea.createUser;
  readonly patchUser = this.authArea.patchUser;
  readonly getSecurityAudit = this.authArea.getSecurityAudit;

  readonly board = this.boardArea.board;
  readonly boardConditional = this.boardArea.boardConditional;
  readonly boardMeta = this.boardArea.boardMeta;
  readonly boardMetaConditional = this.boardArea.boardMetaConditional;
  readonly patchBoardSettings = this.boardArea.patchBoardSettings;
  readonly listProjects = this.boardArea.listProjects;
  readonly createProject = this.boardArea.createProject;
  readonly patchProject = this.boardArea.patchProject;
  readonly deleteProject = this.boardArea.deleteProject;
  readonly reorderProjects = this.boardArea.reorderProjects;
  readonly listProjectMembers = this.boardArea.listProjectMembers;
  readonly addProjectMember = this.boardArea.addProjectMember;
  readonly removeProjectMember = this.boardArea.removeProjectMember;
  readonly createColumn = this.boardArea.createColumn;
  readonly reorderColumns = this.boardArea.reorderColumns;
  readonly reorderItems = this.boardArea.reorderItems;
  readonly backlog = this.boardArea.backlog;
  readonly backlogConditional = this.boardArea.backlogConditional;
  readonly reorderBacklog = this.boardArea.reorderBacklog;

  readonly item = this.itemArea.item;
  readonly itemByNumber = this.itemArea.itemByNumber;
  readonly itemByNumberConditional = this.itemArea.itemByNumberConditional;
  readonly history = this.itemArea.history;
  readonly listComments = this.itemArea.listComments;
  readonly createComment = this.itemArea.createComment;
  readonly updateComment = this.itemArea.updateComment;
  readonly deleteComment = this.itemArea.deleteComment;
  readonly listAttachments = this.itemArea.listAttachments;
  readonly attachmentsFromAIChatImages = this.itemArea.attachmentsFromAIChatImages;
  readonly uploadAttachment = this.itemArea.uploadAttachment;
  readonly deleteAttachment = this.itemArea.deleteAttachment;
  readonly itemTitles = this.itemArea.itemTitles;
  readonly prTitles = this.itemArea.prTitles;
  readonly linkPreviews = this.itemArea.linkPreviews;
  readonly proofreadItem = this.itemArea.proofreadItem;
  readonly createItem = this.itemArea.createItem;
  readonly updateItem = this.itemArea.updateItem;
  readonly patchItemAcl = this.itemArea.patchItemAcl;
  readonly updateAssigneeByNumber = this.itemArea.updateAssigneeByNumber;
  readonly deleteItem = this.itemArea.deleteItem;
  readonly listArchivedItems = this.itemArea.listArchivedItems;
  readonly restoreArchivedItem = this.itemArea.restoreArchivedItem;
  readonly listTrash = this.itemArea.listTrash;
  readonly restoreItem = this.itemArea.restoreItem;
  readonly hardDeleteTrashItem = this.itemArea.hardDeleteTrashItem;
  readonly purgeTrash = this.itemArea.purgeTrash;

  readonly getLatestProjectAIChat = this.aiArea.getLatestProjectAIChat;
  readonly listProjectAIConversations = this.aiArea.listProjectAIConversations;
  readonly getProjectAIConversation = this.aiArea.getProjectAIConversation;
  readonly deleteProjectAIConversation = this.aiArea.deleteProjectAIConversation;
  readonly updateProjectAIProposal = this.aiArea.updateProjectAIProposal;
  readonly postProjectAIChat = this.aiArea.postProjectAIChat;
  readonly postProjectAIChatStream = this.aiArea.postProjectAIChatStream;
  readonly uploadProjectAIChatImage = this.aiArea.uploadProjectAIChatImage;
  readonly getProjectAIChatImageContent = this.aiArea.getProjectAIChatImageContent;
  readonly getAIUsage = this.aiArea.getAIUsage;
  readonly getAICredits = this.aiArea.getAICredits;
  readonly putAICredits = this.aiArea.putAICredits;

  readonly listSprints = this.sprintArea.listSprints;
  readonly createSprint = this.sprintArea.createSprint;
  readonly listSprintWeeklyRules = this.sprintArea.listSprintWeeklyRules;
  readonly disableSprintWeeklyRule = this.sprintArea.disableSprintWeeklyRule;
  readonly getSprint = this.sprintArea.getSprint;
  readonly patchSprint = this.sprintArea.patchSprint;
  readonly deleteSprint = this.sprintArea.deleteSprint;
  readonly replaceSprintItems = this.sprintArea.replaceSprintItems;
  readonly activateSprint = this.sprintArea.activateSprint;
  readonly completeSprint = this.sprintArea.completeSprint;

  readonly getCoverageRecord = this.recordArea.getCoverageRecord;
  readonly listCoverageRecords = this.recordArea.listCoverageRecords;
  readonly deleteCoverageRecord = this.recordArea.deleteCoverageRecord;
  readonly listCodeLineRecords = this.recordArea.listCodeLineRecords;
  readonly deleteCodeLineRecord = this.recordArea.deleteCodeLineRecord;
  readonly listPerfRecords = this.recordArea.listPerfRecords;
  readonly getPerfRecord = this.recordArea.getPerfRecord;
  readonly deletePerfRecord = this.recordArea.deletePerfRecord;

  readonly listCommandTemplates = this.templateArea.listCommandTemplates;
  readonly createCommandTemplate = this.templateArea.createCommandTemplate;
  readonly updateCommandTemplate = this.templateArea.updateCommandTemplate;
  readonly deleteCommandTemplate = this.templateArea.deleteCommandTemplate;
  readonly listItemTemplates = this.templateArea.listItemTemplates;
  readonly createItemTemplate = this.templateArea.createItemTemplate;
  readonly updateItemTemplate = this.templateArea.updateItemTemplate;
  readonly deleteItemTemplate = this.templateArea.deleteItemTemplate;
  readonly reorderItemTemplates = this.templateArea.reorderItemTemplates;
  readonly listItemCommandTemplatesByNumber = this.templateArea.listItemCommandTemplatesByNumber;
  readonly replaceItemCommandTemplatesByNumber =
    this.templateArea.replaceItemCommandTemplatesByNumber;
  readonly listCommandTemplateDefaults = this.templateArea.listCommandTemplateDefaults;
  readonly replaceCommandTemplateDefaults = this.templateArea.replaceCommandTemplateDefaults;
  readonly applyCommandTemplatesToAllItems = this.templateArea.applyCommandTemplatesToAllItems;

  readonly listRecurringRules = this.workspaceArea.listRecurringRules;
  readonly createRecurringRule = this.workspaceArea.createRecurringRule;
  readonly patchRecurringRule = this.workspaceArea.patchRecurringRule;
  readonly deleteRecurringRule = this.workspaceArea.deleteRecurringRule;
  readonly listFilter = this.workspaceArea.listFilter;
  readonly putListFilter = this.workspaceArea.putListFilter;
  readonly listLabels = this.workspaceArea.listLabels;
  readonly createLabel = this.workspaceArea.createLabel;
  readonly updateLabel = this.workspaceArea.updateLabel;
  readonly deleteLabel = this.workspaceArea.deleteLabel;
  readonly headerMenu = this.workspaceArea.headerMenu;
  readonly putHeaderMenu = this.workspaceArea.putHeaderMenu;
  readonly getWeeklyReport = this.workspaceArea.getWeeklyReport;
  readonly putWeeklyReport = this.workspaceArea.putWeeklyReport;
  readonly listWeeklyReportSuggestions = this.workspaceArea.listWeeklyReportSuggestions;
  readonly getRoadmapEmbed = this.workspaceArea.getRoadmapEmbed;
  readonly downloadRoadmapExport = this.workspaceArea.downloadRoadmapExport;
}
