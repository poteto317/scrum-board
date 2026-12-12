# frontend の api.ts を業務ごとに分け、projectId のクエリの組み立てを 1 か所にする（カード #325）

## 目的

`frontend/src/app/api.ts`（約 1000 行）は、113 のメソッドと型を 1 つのファイルに持つ。
projectId のクエリの組み立てが約 40 か所に書かれていて、扱いを変えるときに直し漏れる。

## 決めたこと

1. 組み立ては新しい `frontend/src/app/api-query.ts` だけに置く。
   - `scopedProjectId(projectId?: number): number | undefined` — 送る価値のある ID（正の数）だけを返す。
   - `projectParams(projectId: number): { projectId: string }` — projectId をクエリに書く唯一の場所。
   - `projectQuery(projectId?: number): { params?: { projectId: string } }` — 正の数のときだけ絞るリクエストの指定。
2. 今の 2 つの扱いは変えない。
   - 省略できる引数のメソッドは `projectQuery`（0 や未指定ならクエリを付けない）。
   - 引数が必須のメソッドは `{ params: projectParams(projectId) }`（0 でもそのまま送る）。
   - `history`・`listComments`・`listArchivedItems` は、ほかのキー（`before`・`limit`）と同じ params に入れる。
     `Object.assign(params, projectQuery(projectId).params)` で合成し、今のキーの順を保つ（`history` は `before` の後、ほかは projectId が先）。
3. `conditional-get.ts` も `projectQuery` を使う。
4. カードが挙げる画面側の箇所（`board.ts`・`item-detail.ts`・`backlog.ts`・`item-solution.ts`）は、クエリそのものではなく「送る ID の決め方」なので、`scopedProjectId` を使う。
   api.ts の外の「`X > 0 ? X : undefined`」（`X && X > 0`、`X != null && X > 0`、`card.projectId`・`current.projectId` の形を含む）は
   `scopedProjectId(X)` に置き換える（`null` になりうる値は `?? undefined` を付けて渡す）。
   対象は `board.ts`・`item-detail.ts`・`backlog.ts`・`item-solution.ts`・`item-commands-session.ts`・`item-comments.ts`・`item-history.ts`。
   次は形が違うので変えない: 落ちる先が `undefined` 以外（`: null`、`: 0`、`: 別の値`）、画面の URL の `project=` パラメータ、`if` の条件。
5. メソッドと型は業務ごとのファイルに分ける。各ファイルは `export function xxxApi(http: HttpClient)` でメソッドの組を返す。
   `this` は使わない。

   | ファイル | メソッド | 型 |
   | --- | --- | --- |
   | `api-auth.ts` | `publicConfig`、`me`、`login`、`firebaseLogin`、`listAPIKeys`、`createAPIKey`、`revokeAPIKey`、`logout`、`logoutAll`、`changePassword`、`listUsers`、`createUser`、`patchUser`、`getSecurityAudit` | `FirebasePublicConfig`、`PublicConfig`、`APIKeyPublic`、`APIKeyCreated` |
   | `api-board.ts` | `board`、`boardConditional`、`boardMeta`、`boardMetaConditional`、`patchBoardSettings`、`listProjects`、`createProject`、`patchProject`、`deleteProject`、`reorderProjects`、`createColumn`、`reorderColumns`、`reorderItems`、`backlog`、`backlogConditional`、`reorderBacklog` | `BoardSettingsPatchResponse` |
   | `api-item.ts` | `itemByNumber`、`itemByNumberConditional`、`history`、`listComments`、`createComment`、`updateComment`、`deleteComment`、`listAttachments`、`attachmentsFromAIChatImages`、`uploadAttachment`、`deleteAttachment`、`prTitles`、`linkPreviews`、`createItem`、`updateItem`、`patchItemAcl`、`updateAssigneeByNumber`、`deleteItem`、`listArchivedItems`、`restoreArchivedItem`、`listTrash`、`restoreItem`、`hardDeleteTrashItem`、`purgeTrash` | `TrashItem`、`ItemAttachment` |
   | `api-ai.ts` | `getLatestProjectAIChat`、`listProjectAIConversations`、`getProjectAIConversation`、`deleteProjectAIConversation`、`updateProjectAIProposal`、`postProjectAIChat`、`postProjectAIChatStream`、`uploadProjectAIChatImage`、`getProjectAIChatImageContent`、`getAIUsage`、`getAICredits`、`putAICredits` | `ProjectAIConversation`、`ProjectAIChatImageRef`、`ProjectAIChatImage`、`ProjectAIMessage`、`ProjectAIProposalKind`、`ProjectAIProposalState`、`ProjectAIProposal`、`ProjectAIProposalUpdate`、`ConversationRef`、`ProjectAIChatView`、`ProjectAIConversationView`、`ProjectAIChatPostResponse`、`AIUsage`、`AICredits` |
   | `api-sprint.ts` | `listSprints`、`createSprint`、`listSprintWeeklyRules`、`disableSprintWeeklyRule`、`getSprint`、`patchSprint`、`deleteSprint`、`replaceSprintItems`、`activateSprint`、`completeSprint` | なし |
   | `api-record.ts` | `getCoverageRecord`、`listCoverageRecords`、`deleteCoverageRecord`、`listPerfRecords`、`getPerfRecord`、`deletePerfRecord` | `CoveragePackageKind`、`CoveragePackage`、`CoverageRecord`、`PerfSample`、`PerfRecord` |
   | `api-template.ts` | `listCommandTemplates`、`createCommandTemplate`、`updateCommandTemplate`、`deleteCommandTemplate`、`listItemTemplates`、`createItemTemplate`、`updateItemTemplate`、`deleteItemTemplate`、`reorderItemTemplates`、`listItemCommandTemplatesByNumber`、`replaceItemCommandTemplatesByNumber`、`listCommandTemplateDefaults`、`replaceCommandTemplateDefaults`、`applyCommandTemplatesToAllItems` | なし |
   | `api-workspace.ts` | `listRecurringRules`、`createRecurringRule`、`patchRecurringRule`、`deleteRecurringRule`、`listFilter`、`putListFilter`、`listLabels`、`createLabel`、`updateLabel`、`deleteLabel`、`headerMenu`、`putHeaderMenu`、`getWeeklyReport`、`putWeeklyReport`、`listWeeklyReportSuggestions`、`getRoadmapEmbed`、`downloadRoadmapExport` | `RecurringRule`、`RecurringRuleInput`、`RecurringRulePatch`、`WeeklyReportFields`、`WeeklyReport`、`WeeklyReportSuggestion` |

6. `Api` クラスは同じ名前と型のまま、各組のメソッドを 1 行ずつ持つ（`readonly listSprints = this.sprintArea.listSprints;`）。
   型は `api.ts` から引き続き import できるように再輸出する。呼び出し側は変えない。
   - メソッドはプロトタイプではなくインスタンスのフィールドになる。`Api.prototype` を使うコードは無い（確認済み）。テストの `spyOn(インスタンス, …)` と `useValue` の差し替えはそのまま使える。
   - 組のフィールドは、それを参照する委譲のフィールドより先に宣言する（フィールドは宣言順に初期化される）。

7. `README.md` の構成一覧に `api-query.ts` と `api-*.ts` を足し、`api.ts` を読む順の案内を分割後の形に直す。

## 作業の順

1. 今のコードに `api-requests.spec.ts` を足して緑にする。
2. `api-query.ts` を足して置き換える。
3. ファイルを分ける。

2 と 3 では期待値を変えない。

## テスト

1. 分ける前に `api-requests.spec.ts` を足す。`Api` の全メソッドを呼び、送るリクエスト（メソッド、クエリを含む URL、本文、`responseType`）を期待値と照合する。
   条件付き GET は etag を渡し、`If-None-Match` も照合する。`postProjectAIChatStream` は `fetch` を使うので、`fetch` を差し替えて URL・メソッド・本文を照合する。
   `projectId` を持つメソッドは値ありと 0 を、省略できるものは未指定も呼ぶ（必須の引数は 0 でもそのまま送る）。分ける前に緑にし、分けた後も期待値を変えずに緑であること。
   呼び忘れを防ぐため、`Api` のメソッド名の一覧と、呼んだ名前の一覧が一致することも確かめる。一覧は、分ける前後で同じになるように、
   プロトタイプの関数（`constructor` を除く）と、インスタンス自身の関数のプロパティの和集合にする。
2. `api-query.spec.ts` で 3 つの関数の境界（正の数、0、負の数、未指定）を確かめる。
3. 既存のテスト（`api.spec.ts` を含む）が通る。

## 受け入れ条件

1. projectId をクエリに書く処理（`String(projectId)` をクエリに入れるコード）が `api-query.ts` にしか無い。
2. `api.spec.ts` を含む `npm test` と `npm run build` が通る。
3. 送るリクエストが変わらない。

## 対象外

- backend の `requireQueryProjectID` との突き合わせの自動化。
- 呼び出し側を業務ごとの組へ直接つなぎ替えること。
