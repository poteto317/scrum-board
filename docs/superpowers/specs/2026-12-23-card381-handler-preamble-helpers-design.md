# ハンドラの前処理（パスの ID の解釈・ログイン必須の確認）を 1 つにまとめる 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/381?project=1

## 目的

`backend/internal/kanban` のハンドラには、同じ前処理が機能ごとに手書きされている。

- パスの値を `strconv.ParseInt` で読み、失敗か 0 以下なら 400 を返す処理。`(int64, bool)` を返す関数が 15 個（カードの列挙する 14 個と、名前を受け取る `pathPositiveInt64`）と、インラインが 3 か所ある。
- `CurrentUser(r.Context())` が無ければ 401 を返す処理。32 か所ある。うち 4 か所は続けて管理者も確かめていて、`requireAdmin` と同じ処理の手書きである。

これを `pathID` と `requireUser` の 2 つにまとめる。振る舞いは変えない。

### カードの記述との違い

| カード | 実コード |
| --- | --- |
| ID の関数は 13 個 | カードの列挙は 14 個（`http_transport.go` の 2 個と、ほかの 12 ファイル）。ほかに `pathPositiveInt64` がある（呼び出しは 1 か所）。 |
| 401 の手書きは 26 か所 | 32 か所（`requireAdmin` 自身、`requireCookieUser`、ミドルウェア、形の違う箇所は除く）。 |
| 401 のあるファイル | カードに無い `ai_project_chat_handler.go`、`attachment_from_ai_chat.go`、`link_preview_handler.go` にもある。 |

## 変えないこと

- HTTP のステータス。
- エラーの JSON の形（`{"message": ...}`）と文言。ID の文言は箇所ごとに違うので、引数で渡す。
- 確認の順序。ログイン確認、ID の解釈、プロジェクトの確認、本文の解釈、対象の読み込みの順は箇所ごとに違う。ヘルパーの呼び出しは、今の手書きがある行にそのまま置く。
- 読むパスの名前（`id` / `number` / `cid` / `pid` / `iid` / `projectId`）。
- 応答のヘッダー（どれも `reply` が書く `Content-Type` だけ）。どの箇所もログは出さない。
- 既存の関数名（`id`、`taskNumber`、`coveragePathID` など）。呼び出し側は変えない。

## 変わること（決めたこと）

振る舞いの変更は無い。コードの形は次のとおり。

1. `pathPositiveInt64` は消し、文言を引数に取る `pathID` に置き換える。呼び出し 1 か所は `"IDが不正です。"` を渡す。
2. 14 個の ID の関数は、名前を残して中身を `pathID` の呼び出し 1 行にする。
3. インラインの 3 か所は `pathID` を直接呼ぶ。関数は新しく作らない。
4. `requireAdmin` のログイン確認は `requireUser` を使う。
5. 管理者の手書き 4 か所は `requireAdmin` に置き換える。4 か所とも、未ログインは 401 と `msgLoginRequired`、管理者でなければ 403 と `msgForbidden`、順序はログインから権限で、`requireAdmin` と完全に同じである。

## 新しい関数

新しい本番のファイルは作らない。

`http_transport.go`（`pathPositiveInt64` のあった場所）:

```go
// pathID reads the path value name as a positive id. It answers 400 with message itself.
func pathID(w http.ResponseWriter, r *http.Request, name, message string) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || n <= 0 {
		invalid(w, message)
		return 0, false
	}
	return n, true
}
```

`auth_middleware.go`（`requireAdmin` の直前）:

```go
// requireUser returns the logged in user. It answers 401 itself.
func requireUser(w http.ResponseWriter, r *http.Request) (User, bool) {
	user, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return User{}, false
	}
	return user, true
}
```

`http.StatusUnauthorized` を使っている箇所も値は 401 で同じ。

## 置き換える場所

すべて `backend/internal/kanban`。

### `pathID`（関数の中身を置き換える 14 個）

| ファイル | 関数 | パス名 | 文言 |
| --- | --- | --- | --- |
| `http_transport.go` | `id` | `id` | `アイテムIDが不正です。` |
| `http_transport.go` | `taskNumber` | `number` | `タスク番号が不正です。` |
| `ai_project_conversation_handler.go` | `projectAIConversationPathID` | `cid` | `msgProjectAIConversationInvalidID` |
| `attachment_handler.go` | `attachmentPathID` | `id` | `添付IDが不正です。` |
| `command_template_handler.go` | `commandTemplateID` | `id` | `テンプレートIDが不正です。` |
| `comment_handler.go` | `commentPathID` | `id` | `コメントIDが不正です。` |
| `coverage_handler.go` | `coveragePathID` | `id` | `カバレッジ記録IDが不正です。` |
| `item_template_handler.go` | `itemTemplatePathID` | `id` | `テンプレートIDが不正です。` |
| `label_handler.go` | `labelPathID` | `id` | `ラベルIDが不正です。` |
| `perf_handler.go` | `perfPathID` | `id` | `計測記録IDが不正です。` |
| `project_handler.go` | `projectPathID` | `id` | `プロジェクトIDが不正です。` |
| `recurring_handler.go` | `recurringPathID` | `id` | `繰り返しルールIDが不正です。` |
| `sprint_handler.go` | `sprintPathID` | `id` | `スプリントIDが不正です。` |
| `sprint_weekly_handler.go` | `sprintWeeklyRulePathID` | `id` | `週次ルールIDが不正です。` |

### `pathID`（呼び出しを置き換える 4 か所）

| ファイル | 関数 | パス名 | 文言 |
| --- | --- | --- | --- |
| `ai_project_chat_image_handler.go` | `getProjectAIChatImageContent`（`pathPositiveInt64` の呼び出し） | `iid` | `IDが不正です。` |
| `code_lines_handler.go` | `deleteCodeLineRecord` | `id` | `コード行数の記録IDが不正です。` |
| `ai_project_proposal_handler.go` | `updateProjectAIProposal` | `pid` | `msgProjectAIProposalInvalidID` |
| `api_keys_handler.go` | `createProjectAPIKey` | `projectId` | `プロジェクトIDが不正です。` |

`strconv` を使わなくなるファイルは import を消す（コンパイルエラーで分かる）。

### `requireUser`（28 か所と `requireAdmin`）

| ファイル | 関数 |
| --- | --- |
| `ai_chat_handler.go` | `getAIUsage` |
| `ai_credits_handler.go` | `getAICredits` |
| `ai_project_chat_handler.go` | `projectChatScope` |
| `attachment_from_ai_chat.go` | `createAttachmentsFromAIChatImages` |
| `auth_handler.go` | `me` |
| `auth_middleware.go` | `requireAdmin` |
| `code_lines_handler.go` | `listCodeLineRecords`、`createCodeLineRecord`、`deleteCodeLineRecord` |
| `comment_handler.go` | `createComment`、`requireCommentModifyACL` |
| `coverage_handler.go` | `listCoverageRecords`、`getCoverageRecord`、`createCoverageRecord`、`deleteCoverageRecord` |
| `handler.go` | `batchPRTitles` |
| `item_acl_handler.go` | `requireManage` |
| `item_search.go` | `searchItems` |
| `link_preview_handler.go` | `batchLinkPreviews` |
| `perf_handler.go` | `listPerfRecords`、`getPerfRecord`、`createPerfRecord`、`deletePerfRecord` |
| `roadmap_access.go` | `allowRoadmapView`、`requireRoadmapEdit` |
| `users_handler.go` | `listUsers` |
| `weekly_report_handler.go` | `getWeeklyReport`、`putWeeklyReport`、`listWeeklyReportSuggestions` |

`requireManage` は `*User` を返すので、`user, ok := requireUser(w, r)` の後は今と同じく `&user` を返す。`attachment_from_ai_chat.go` の変数名 `u` は変えない。

### `requireAdmin`（手書き 4 か所）

| ファイル | 関数 | 順序 |
| --- | --- | --- |
| `users_handler.go` | `createUser` | 管理者の確認、本文の解釈 |
| `users_handler.go` | `patchUser` | 管理者の確認、ID の解釈、本文の解釈 |
| `ai_credits_handler.go` | `putAICredits` | 管理者の確認、Content-Type の確認（415）、本文の解釈 |
| `handler.go` | `updateBoardSettings` | 本文の解釈、項目の有無の確認、`passwordMaxAgeDays` があるときだけ管理者の確認、値の確認 |

`updateBoardSettings` は `if in.PasswordMaxAgeDays != nil` の中に置いたままにし、`actor` を使わないので `if _, ok := requireAdmin(w, r); !ok {` にする。

## 触らない場所と理由

| 場所 | 理由 |
| --- | --- |
| `handler.go` の `setColumnProjects` の ID の解釈 | 失敗したときの応答が `fail(w, ErrColumn)` で、文言の出どころがエラーの対応表にある。`pathID` に載せると文言を二重に持つことになる。 |
| `api_keys_handler.go` の `revokeMyAPIKey` | 不正な ID は 400 ではなく 404。 |
| `item_acl_handler.go` の `requireView`、`replyIfCannotEdit` | 401 は閲覧できないときだけ返し、ログインしていれば 403 になる。公開のアイテムは未ログインでも通る。 |
| `item_acl_handler.go` の `requireEditOnRelatedPeerDiff` | `requestUserPtr` で取った `*User` を後で使う。確認の前にキーの範囲の 403 があり、この 1 か所のためにポインタ版は作らない。 |
| `todo_count.go` の `todoCount` | キーが `message` ではなく `error`、文言も `認証が必要です。` で違う。 |
| `auth_middleware.go` の `requireCookieUser`、`withSessionAuth` | コンテキストの利用者ではなく、Cookie や API キーを確かめる。 |
| `requestUserPtr` を使う任意ログインの箇所、`ai_rate_limit.go`、`createItem`、`createRefinedItem` | ログインを必須にしていない。 |
| `requireAdmin` を既に呼んでいる箇所 | 変える必要が無い。 |
| `ai_project_chat_post.go` の `conversationId` の確認 | パスではなく本文の値。 |

## テスト

### 既存のテストで分かること

作業ツリーの写しで、対象の 1 か所ずつステータスを 418 に、または文言を別の値に変えて、`internal/kanban` のテストを実行した（`KANBAN_TEST_DSN` なし。実 MySQL のテストは動いていない）。テストが落ちれば、その箇所は確かめられている。

| 対象 | ステータスを変えて落ちる | 文言を変えて落ちる |
| --- | --- | --- |
| 401（手書き 32 か所） | 0 か所 | 0 か所 |
| 管理者の 403（手書き 4 か所） | `createUser`、`patchUser`、`putAICredits` の 3 か所（`updateBoardSettings` は落ちない） | 0 か所 |
| ID の 400（18 か所） | `id`、`taskNumber`、`projectAIConversationPathID`、`commandTemplateID`、`commentPathID`、`labelPathID`、`projectPathID`、`sprintPathID`、`updateProjectAIProposal`、`createProjectAPIKey`、`deleteCodeLineRecord` の 11 か所 | `id`、`projectAIConversationPathID`、`commandTemplateID`、`projectPathID` の 4 か所 |

401 が 1 か所も落ちないのは、ルーターを通る要求では `withSessionAuth` が先に同じ 401 を返し、ハンドラ側の確認まで届かないためである。そのため、ハンドラのメソッドを直接呼ぶテストが要る。

### 足すテスト `handler_preamble_test.go`

**置き換える前に** 書き、置き換える前のコードで通ることを確かめる。置き換えの後も変えずに通す。応答はステータス、本文の全体（`{"message":"..."}`。末尾の改行は除く）、`Content-Type` を比べる。期待する文言は、定数ではなく文字列で書く。

1. **ログイン必須（表）。** コンテキストに利用者を入れずに、ハンドラのメソッドを直接呼ぶ。401 と `ログインが必要です。` を確かめる。どの要求にも不正なパスの値と壊れた本文を付けるので、ログイン確認より前に ID や本文を読むようになると 400 になって落ちる。
   - リポジトリなしで呼べるもの（`handler{}`、`coverageHandler{}`、`codeLineHandler{}`。ログイン確認が先にあるので何も読まない）: `getAIUsage`、`getAICredits`、`projectChatScope`、`me`、コード行数の 3 つ、カバレッジの 4 つ、性能の 4 つ、週次報告の 3 つ、`batchPRTitles`、`batchLinkPreviews`、`searchItems`、`listUsers`、`requireCommentModifyACL`、`allowRoadmapView`（メンバー限定のプロジェクト）。コード行数とカバレッジの `requireProjectID` には、呼ばれたら 418 と本文を書く関数を入れる（先に応答が書かれているとステータスは変わらないので、本文の比較で落とす）。
   - 戻り値で呼び出し元を止める `projectChatScope`、`requireCommentModifyACL`、`allowRoadmapView`、`requireRoadmapEdit`、`requireManage` は、401 に加えて、戻り値が「続けてよい」でないことも確かめる。
   - リポジトリが要るもの（`fresh()`）: `requireRoadmapEdit`（公開のロードマップ。閲覧の確認を通った後の 401）、`requireManage`（公開のアイテム）。
   - `projectChatScope` の後でパスの値を読む `updateProjectAIProposal` と `getProjectAIChatImageContent` も表に入れる。不正な `pid` / `iid` を付けた未ログインの要求が 401 になることで、ID の解釈がログイン確認より前に移っていないことを確かめる。
2. **管理者必須（表）。** `createUser`、`patchUser`、`putAICredits`、`updateBoardSettings` を直接呼ぶ。未ログインは 401、メンバーは 403 と `権限がありません。`。`createUser` と `patchUser` には壊れた本文、`patchUser` には不正な ID も、`putAICredits` には `text/plain`、`updateBoardSettings` には `{"passwordMaxAgeDays":-1}` を付け、順序が変わると 400 や 415 になるようにする。`updateBoardSettings` は、`passwordMaxAgeDays` の無い本文では管理者を求めないことも 1 件確かめる（`cardLayout` に不正な値を送り、400 が返る）。
3. **ID の関数（表）。** 14 個の関数を直接呼ぶ。期待するパス名だけに値を入れ、`5` なら `(5, true)` で何も書かないこと、`""`、`x`、`0`、`-1`、`9223372036854775808` なら 400 と文言になることを確かめる。`pathPositiveInt64` は置き換えで消えるので直接は呼ばず、呼び出し側の `getProjectAIChatImageContent` を通して確かめる（利用者あり、`fresh()`、`iid` に不正な値）。
4. **インラインの 3 か所。** `deleteCodeLineRecord`、`updateProjectAIProposal`、`createProjectAPIKey` を直接呼び、400 と文言を確かめる。`createProjectAPIKey` は Cookie なしで呼ぶ（ID の解釈がログイン確認より先であることも確かめられる）。`deleteCodeLineRecord` は利用者ありで `requireProjectID` が呼ばれないこと、`updateProjectAIProposal` は壊れた本文でも ID の文言が返ることを確かめる。

`createComment` と `createAttachmentsFromAIChatImages` の 401 は、直前の `commentParentItem(w, r, true)` が未ログインを必ず 401 か 403 で止めるので届かず、テストで確かめられない。置き換えは同じ 401 と文言を返す形であることをレビューで確かめる。

足したテストは、実装を壊すと落ちることを確かめる（`requireUser` のステータスを変える、ID の関数 1 つの文言とパス名を変える、`patchUser` の管理者確認を ID の解釈の後に移す、`createUser` の管理者確認を本文の解釈の後に移す、401 や ID の 400 の後の `return` を消す、戻り値のある確認が 401 を書いたまま「続けてよい」を返す）。

検証は `cd backend && go build ./... && go vet ./... && go test -count=1 ./...`。最後に 1 回、`KANBAN_TEST_DSN` を付けて実 MySQL の全件も実行する。

## 気をつける知見

- L-296（リファクタリングで検証が抜ける）: 文言とパス名を 1 件ずつ書き写すので、置き換える前にテストを書き、壊すと落ちることを確かめる。
- L-7721（拒否の順を不正な入力で固定していない）: 未ログインや権限の無い要求に、不正な ID や本文も付けて、返るステータスを確かめる。
- L-309（共通化しない判断は根拠ごと記録する）、L-7600（変更の理由が違う経路を 1 つのヘルパーに載せない）: 応答や条件の違う箇所は載せず、「触らない場所と理由」に書いた。

## 範囲外

- ルーターを通る要求では、ログイン必須の経路の未ログインは `withSessionAuth` が先に 401 を返す。ハンドラ側の確認が重なっていることの整理。
- `createComment` と `createAttachmentsFromAIChatImages` の、届かないログイン確認を消すこと。
- `requireView` などの `*User` を使う確認の共通化、`todo-count` の応答の形をそろえること。
- `setColumnProjects` と `revokeMyAPIKey` の応答をほかの ID の確認にそろえること。
- プロジェクトの確認（`requireQueryProjectID` など）の整理。
