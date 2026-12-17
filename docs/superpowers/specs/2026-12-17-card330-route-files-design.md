# #330 経路の登録を機能ごとのファイルに移す（設計）

## 目的
`backend/internal/kanban/handler.go` の `routes(h)` が、125 本の `mux.HandleFunc` を 1 か所に並べている。新しい API を足すとき、機能のファイルと `handler.go` の両方を編集することになる。経路の登録を、機能ごとのファイルの `registerXxxRoutes` に移す。動きは変えない。

カードは `NewHandler`（約 150 行、`handler.go:190-346`）と書いているが、現在の登録は `routes`（`handler.go:270` 以降、125 本）にある。`NewHandler` は `routes(h)` を呼ぶだけで、この構成は変えない。

## 決めたこと
1. **登録関数の形**: `func registerXxxRoutes(mux *routeMux, h handler)`。引数名は `mux` のままにする（`scripts/check-openapi-routes.py` が `mux.HandleFunc("METHOD /path"` を読むため）。
2. **`routeMux`**: `*http.ServeMux` を埋め込み、`HandleFunc(pattern, fn)` を上書きして、パターンと「ハンドラの名前」を記録してから、元の `ServeMux.HandleFunc` を呼ぶ。`routes(h)` は今までどおり `*http.ServeMux` を返す（`revision_bump_test.go` が使う）。記録を読むテスト用に、`routeMux` を返す `buildRoutes(h)` を足す。
3. **登録関数を置くファイル**（機能の主なファイルに 1 つずつ）:

   | 関数 | ファイル | 経路 |
   | --- | --- | --- |
   | `registerCoreRoutes` | `handler.go` | health、public-config、board、board/meta、board/settings、columns、items（作成・取得・更新・削除・並べ替え・復元）、backlog、status、assignee、acl、refined |
   | `registerAuthRoutes` | `auth_handler.go` | login、firebase、logout、logout-all、change-password、me |
   | `registerAPIKeyRoutes` | `api_keys_handler.go` | users/me/api-keys |
   | `registerUserRoutes` | `users_handler.go` | users |
   | `registerProjectRoutes` | `project_handler.go` | projects、order |
   | `registerProjectAIRoutes` | `ai_project_chat_handler.go` | projects/{id}/ai-chat、ai-chat-images、ai-conversations、ai-proposals |
   | `registerSprintRoutes` | `sprint_handler.go` | sprints、sprint-weekly-rules、run-weekly |
   | `registerCoverageRoutes` | `coverage_handler.go` | coverage-records |
   | `registerPerfRoutes` | `perf_handler.go` | perf-records |
   | `registerArchiveRoutes` | `archive_handler.go` | archive、auto-archive、admin/repair-doubled-text |
   | `registerCommentRoutes` | `comment_handler.go` | items/by-number/{n}/history、comments |
   | `registerItemAIChatRoutes` | `ai_chat_handler.go` | items/by-number/{n}/ai-chat |
   | `registerAICreditRoutes` | `ai_credits_handler.go` | ai/usage、ai/credits |
   | `registerSecurityAuditRoutes` | `security_audit_handler.go` | security-audit |
   | `registerAttachmentRoutes` | `attachment_handler.go` | attachments（from-ai-chat-images を含む） |
   | `registerTrashRoutes` | `trash_handler.go` | trash、trash/purge、sessions/purge、ai-chat-images/purge |
   | `registerRecurringRoutes` | `recurring_handler.go` | recurring-rules、recurring/run |
   | `registerCommandTemplateRoutes` | `command_template_handler.go` | command-templates、command-template-defaults、apply-to-all-items、items/by-number/{n}/command-templates（衝突の注意書きも一緒に移す） |
   | `registerLabelRoutes` | `label_handler.go` | labels |
   | `registerItemTemplateRoutes` | `item_template_handler.go` | item-templates |
   | `registerRoadmapRoutes` | `roadmap_export_handler.go` | roadmap-embed、roadmap-export |
   | `registerLinkRoutes` | `link_preview_handler.go` | pr-titles、link-previews |
   | `registerListFilterRoutes` | `list_filter_handler.go` | list-filter |
   | `registerHeaderMenuRoutes` | `header_menu_handler.go` | header-menu |
   | `registerWeeklyReportRoutes` | `weekly_report_handler.go` | weekly-reports |

   `routes` は `mux := newRouteMux()` のあと、この関数を呼ぶだけにする。`coverageHandler` の組み立ては `registerCoverageRoutes` の中に移す。
4. **順序**: `ServeMux` は登録の順に依存しない。衝突の注意（`GET /api/items/{id}/command-templates` は `by-number` と衝突する）は、該当の経路と同じ登録関数に残す。
5. **経路を比べるテスト（完了条件）**: 「メソッドとパスと、ハンドラの名前」の一覧を `testdata/routes.golden.txt` に置き、`buildRoutes` の記録と一致することを確かめる。一覧は、移す前のコードから生成して先にコミットする（移したあとも同じ内容で通る）。ハンドラの名前は、メソッド値（`handler.listUsers-fm`）の名前から取り、インラインの関数（health）は `inline` にする。パターンが同じでも別のハンドラに繋ぎ替えた場合に、このテストが失敗する。
6. **`scripts/check-openapi-routes.py`**: 読む対象を `handler.go` だけから、`backend/internal/kanban/*.go`（`_test.go` を除く）に広げる。広げずに移すと、移した経路が「見つからない」ため OpenAPI との突き合わせが空振りする。
7. **範囲外**: 経路の追加・削除・名前の変更、ハンドラの移動、`docs/openapi.yaml` の変更、ミドルウェア（`withSessionAuth` など）の変更。

## 完了条件
- 経路の一覧（メソッド・パス・ハンドラ名）が、移す前と一致する（上のテスト）。
- `python3 scripts/check-openapi-routes.py` が通り、数が 125 のまま。
- `routes` に `HandleFunc` が直接残らない（`grep` で確認）。
- `go vet ./...`、`go test ./...` が通る。
- 各登録関数の変異（1 本の登録を消す、別のハンドラに替える）でテストが失敗する。
