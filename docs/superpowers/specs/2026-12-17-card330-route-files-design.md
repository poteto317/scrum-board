# #330 経路の登録を機能ごとのファイルに移す（設計）

## 目的
`backend/internal/kanban/handler.go` の `routes(h)` が、125 本の `mux.HandleFunc` を 1 か所に並べている。新しい API を足すとき、機能のファイルと `handler.go` の両方を編集することになる。経路の登録を、機能ごとのファイルの `registerXxxRoutes` に移す。動きは変えない。

カードは `NewHandler`（約 150 行、`handler.go:190-346`）と書いているが、記述が古い。現在の登録は `routes`（`handler.go:270-395`、125 本）にある。`NewHandler` は `routes(h)` を呼ぶだけで、この構成は変えない。

## 決めたこと
1. **登録関数の形**: `func registerXxxRoutes(mux routeRegistrar, h handler)`。`routeRegistrar` は `interface{ HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) }` で、本番は `*http.ServeMux` をそのまま渡す（本番のコードに記録用の型は入れない）。引数名は `mux` のままにする（`scripts/check-openapi-routes.py` が `mux.HandleFunc("METHOD /path"` を読むため）。
2. **全登録の入口**: `registerAllRoutes(mux routeRegistrar, h handler)` が 25 関数を呼ぶ。`routes(h)` は `mux := http.NewServeMux()` に `registerAllRoutes` を呼んで返すだけにし、戻り値の型（`*http.ServeMux`）と呼び出し元（`NewHandler`、`revision_bump_test.go`）は変えない。記録用のラッパーは `_test.go` にだけ置き、記録先は各インスタンスのフィールドにする（パッケージ変数・共有状態は使わない。並列のテストを壊さないため）。
3. **登録関数と経路の割り当て**: 登録だけを集約する。ハンドラのメソッドは今のファイルのまま動かさない（範囲外）。登録関数は機能の代表ファイルに置くので、ハンドラが別のファイルにあっても構わない（例: `getRoadmapEmbed` は `roadmap_embed_handler.go`、登録は `roadmap_export_handler.go`）。割り当ては次の表のとおりで、25 関数・125 本。`PATCH /items/{id}/acl`、`status`、`assignee`、`refined` は `registerCoreRoutes` に残し、`POST /items/{id}/unarchive` は `registerArchiveRoutes` に置く。`registerCoverageRoutes` は `coverageHandler` の組み立ても受け持つ。

| 関数 | 置くファイル | 本数 | 経路 |
| --- | --- | --- | --- |
| `registerCoreRoutes` | `handler.go` | 20 | `GET /health`、`GET /public-config`、`GET /board`、`GET /board/meta`、`PATCH /board/settings`、`GET /backlog`、`PUT /backlog/order`、`POST /columns`、`PUT /columns/order`、`PUT /items/order`、`POST /items`、`POST /items/refined`、`GET /items/{id}`、`GET /items/by-number/{number}`、`PATCH /items/{id}`、`PATCH /items/{id}/acl`、`PATCH /items/by-number/{number}/status`、`PATCH /items/by-number/{number}/assignee`、`DELETE /items/{id}`、`POST /items/{id}/restore` |
| `registerAuthRoutes` | `auth_handler.go` | 6 | `POST /auth/login`、`POST /auth/firebase`、`POST /auth/logout`、`POST /auth/logout-all`、`POST /auth/change-password`、`GET /auth/me` |
| `registerAPIKeyRoutes` | `api_keys_handler.go` | 3 | `GET /users/me/api-keys`、`POST /users/me/api-keys`、`DELETE /users/me/api-keys/{id}` |
| `registerUserRoutes` | `users_handler.go` | 3 | `GET /users`、`POST /users`、`PATCH /users/{id}` |
| `registerProjectAIRoutes` | `ai_project_chat_handler.go` | 9 | `GET /projects/{id}/ai-chat`、`POST /projects/{id}/ai-chat`、`DELETE /projects/{id}/ai-chat`、`POST /projects/{id}/ai-chat-images`、`GET /projects/{id}/ai-chat-images/{iid}/content`、`GET /projects/{id}/ai-conversations`、`GET /projects/{id}/ai-conversations/{cid}`、`DELETE /projects/{id}/ai-conversations/{cid}`、`PATCH /projects/{id}/ai-proposals/{pid}` |
| `registerProjectRoutes` | `project_handler.go` | 5 | `GET /projects`、`POST /projects`、`PATCH /projects/{id}`、`DELETE /projects/{id}`、`PUT /projects/order` |
| `registerSprintRoutes` | `sprint_handler.go` | 11 | `GET /sprints`、`POST /sprints`、`GET /sprints/{id}`、`PATCH /sprints/{id}`、`DELETE /sprints/{id}`、`PUT /sprints/{id}/items`、`POST /sprints/{id}/activate`、`POST /sprints/{id}/complete`、`GET /sprint-weekly-rules`、`PATCH /sprint-weekly-rules/{id}`、`POST /sprints/run-weekly` |
| `registerCoverageRoutes` | `coverage_handler.go` | 4 | `GET /coverage-records`、`POST /coverage-records`、`GET /coverage-records/{id}`、`DELETE /coverage-records/{id}` |
| `registerPerfRoutes` | `perf_handler.go` | 4 | `GET /perf-records`、`POST /perf-records`、`GET /perf-records/{id}`、`DELETE /perf-records/{id}` |
| `registerArchiveRoutes` | `archive_handler.go` | 4 | `GET /archive`、`POST /archive/auto-archive`、`POST /admin/repair-doubled-text`、`POST /items/{id}/unarchive` |
| `registerCommentRoutes` | `comment_handler.go` | 5 | `GET /items/by-number/{number}/history`、`GET /items/by-number/{number}/comments`、`POST /items/by-number/{number}/comments`、`PATCH /items/by-number/{number}/comments/{id}`、`DELETE /items/by-number/{number}/comments/{id}` |
| `registerItemAIChatRoutes` | `ai_chat_handler.go` | 3 | `GET /items/by-number/{number}/ai-chat`、`POST /items/by-number/{number}/ai-chat`、`DELETE /items/by-number/{number}/ai-chat` |
| `registerAICreditRoutes` | `ai_credits_handler.go` | 3 | `GET /ai/usage`、`GET /ai/credits`、`PUT /ai/credits` |
| `registerSecurityAuditRoutes` | `security_audit_handler.go` | 1 | `GET /security-audit` |
| `registerAttachmentRoutes` | `attachment_handler.go` | 5 | `GET /items/by-number/{number}/attachments`、`POST /items/by-number/{number}/attachments`、`POST /items/by-number/{number}/attachments/from-ai-chat-images`、`GET /items/by-number/{number}/attachments/{id}/content`、`DELETE /items/by-number/{number}/attachments/{id}` |
| `registerTrashRoutes` | `trash_handler.go` | 5 | `GET /trash`、`DELETE /trash/{id}`、`POST /trash/purge`、`POST /sessions/purge`、`POST /ai-chat-images/purge` |
| `registerRecurringRoutes` | `recurring_handler.go` | 5 | `GET /recurring-rules`、`POST /recurring-rules`、`PATCH /recurring-rules/{id}`、`DELETE /recurring-rules/{id}`、`POST /recurring/run` |
| `registerCommandTemplateRoutes` | `command_template_handler.go` | 9 | `GET /command-templates`、`POST /command-templates`、`PATCH /command-templates/{id}`、`DELETE /command-templates/{id}`、`POST /command-templates/apply-to-all-items`、`GET /command-template-defaults`、`PUT /command-template-defaults`、`GET /items/by-number/{number}/command-templates`、`PUT /items/by-number/{number}/command-templates` |
| `registerLabelRoutes` | `label_handler.go` | 4 | `GET /labels`、`POST /labels`、`PATCH /labels/{id}`、`DELETE /labels/{id}` |
| `registerItemTemplateRoutes` | `item_template_handler.go` | 5 | `GET /item-templates`、`POST /item-templates`、`PUT /item-templates/order`、`PATCH /item-templates/{id}`、`DELETE /item-templates/{id}` |
| `registerRoadmapRoutes` | `roadmap_export_handler.go` | 2 | `GET /roadmap-embed`、`GET /roadmap-export` |
| `registerLinkRoutes` | `link_preview_handler.go` | 2 | `POST /pr-titles`、`POST /link-previews` |
| `registerListFilterRoutes` | `list_filter_handler.go` | 2 | `GET /list-filter`、`PUT /list-filter` |
| `registerHeaderMenuRoutes` | `header_menu_handler.go` | 2 | `GET /header-menu`、`PUT /header-menu` |
| `registerWeeklyReportRoutes` | `weekly_report_handler.go` | 3 | `GET /weekly-reports/suggestions`、`GET /weekly-reports`、`PUT /weekly-reports` |
| 合計 | | 125 | |

`registerAllRoutes` は、この 25 関数を呼ぶだけにする。
4. **順序**: `ServeMux` は登録の順に依存しない。衝突の注意（`GET /api/items/{id}/command-templates` は `by-number` と衝突する）は、該当の経路と同じ登録関数に残す。
5. **経路を比べるテスト（カードの完了条件）**: 「メソッドとパスと、ハンドラのメソッド名」の一覧を `backend/internal/kanban/testdata/routes.golden.txt`（新規作成）に置き、テスト側の記録用ラッパーに `registerAllRoutes` を通した結果と一致することを確かめる。一覧は、移す前のコードから生成して先にコミットする（移したあとも同じ内容で通る）。ハンドラ名は `runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()` から取り、`-fm` で終わるメソッド値は「型.メソッド」（`handler.listUsers`、`coverageHandler.listCoverageRecords`）に、それ以外のクロージャ（health）は `inline` に正規化する。
   - **保証の範囲**: 経路の追加・欠落・重複・繋ぎ替え（メソッド名の単位）を検出する。`coverageHandler` の組み立て（`repo`、`requireProjectID` の配線）と、health のクロージャの中身の取り違えは検出しない。前者は、移す前の式をそのまま `registerCoverageRoutes` に移すことと、既存の coverage のハンドラのテストで確かめる。
   - **新しい API を足すときの手順**: 経路の一覧が変わるので、`UPDATE_ROUTES_GOLDEN=1 go test -run TestRoutes ./internal/kanban` で golden を更新する。この手順は `.cursor/skills/update-api-doc/SKILL.md` に書く。件数は固定しない（golden の内容そのものが一覧）。配線漏れ（L-060）を、`openapi.yaml` との突き合わせとは別に、ハンドラの繋ぎ先まで固定するための恒久のテストとして残す。
6. **`scripts/check-openapi-routes.py`**: 変更箇所は、`HANDLER` 定数、`handler_routes()`、冒頭の docstring。読む対象を `handler.go` だけから `backend/internal/kanban/*.go`（`_test.go` を除く、ファイル名順）に広げる。読めるファイルが 0 件なら終了コード 2 で失敗させる。「125」の確認は `handler_routes()` の件数を指す。広げずに移すと、移した経路が見つからず突き合わせが空振りする。`.cursor/skills/update-api-doc/SKILL.md` の「`handler.go` に足す」という記述と、`README.md` の `handler.go` の説明（151 行）も、新しい置き場所に合わせて直す。テストの関数名は `TestRoutes`。
7. **範囲外**: 経路の追加・削除・名前の変更、ハンドラの移動、`docs/openapi.yaml` の変更、ミドルウェア（`withSessionAuth` など）の変更。

## 完了条件
- 経路の一覧（メソッド・パス・ハンドラ名）が、移す前と一致する（上のテスト）。
- `python3 scripts/check-openapi-routes.py` が通り、数が 125 のまま。
- `routes` と `registerAllRoutes` の本体に `HandleFunc` が直接残らない（各 `registerXxxRoutes` には残る）。
- `go vet ./...`、`go test ./...` が通る。
- 比べるテストが、変異（1 本の削除、2 本のハンドラの入れ替え、`registerXxx` の呼び忘れ）で失敗する。25 関数すべてへの変異は、一時のスクリプトで自動化して 1 度流し、結果を PR 本文に載せる（スクリプトはコミットしない）。
- `coverageHandler` の組み立てが移す前と同じ式である（差分で確認）。

## 実装中に変えたこと（SRP リファクタリング第 1 周）

登録関数を、ハンドラの所在と変更理由に揃えて 25 から 32 に分けた。経路は 125 本のまま、golden も変わらない。

- `registerCoreRoutes` を `registerSystemRoutes`（health・public-config）、`registerBoardRoutes`（board・backlog・columns）、`registerItemRoutes`（items）に分けた。
- `POST /api/sessions/purge` は `registerSessionRoutes`（`sessions_handler.go`）へ、`POST /api/ai-chat-images/purge` は `registerProjectAIImageRoutes`（`ai_project_chat_image_handler.go`）へ移した。
- `registerProjectAIRoutes` を `registerProjectAIChatRoutes`、`registerProjectAIImageRoutes`、`registerProjectAIConversationRoutes`、`registerProjectAIProposalRoutes` に分け、それぞれのハンドラのファイルに置いた。
- `POST .../attachments/from-ai-chat-images` は `registerAttachmentFromAIChatRoutes`（`attachment_from_ai_chat.go`）へ移した。
