# #346 ステータスの対象設定 実装計画

**Goal** 受付を daily-routine に限定し、ほかの列にも設定できるようにする。
**Architecture** Go/MySQL が許可リストと保存時の整合性を管理する。Angular は全列が必要な設定画面と各プロジェクトの表示を分ける。
**Tech Stack** Go、MySQL、Angular、Vitest。

## 1. 永続化とAPI
- [x] backend/internal/kanban の column_scope.go、model.go、column_order.go、repository.go、card_order.go、recurring.go、project.go と backend/cmd/server のマイグレーションを対象にする。列に projectIds を保存し、空は共通とする。受付は既存の完全一致名称から安全な場合だけ一度初期設定する。管理者の PUT /api/columns/{id}/projects は {projectIds: number[]} を受け、保存した Column を返す。未指定、null、重複、存在しないID、Todoの限定を拒否する。既存利用・プロジェクト削除の競合は409。
- [x] 列ロック下で作成、PATCH、並べ替え、定期ルールを検証。プロジェクト指定のボードは列とモバイル選択を解決する。PUT /api/columns/order は任意の projectId 付きなら対象の全可視列だけ受けて隠れた位置を保持し、可視列だけ返す。省略時は従来通り全列。共通メタと全件ボードは全列を返す。
- [x] 管理権限、初期設定・再起動、競合、対象内外の取得・書込と非表示列の順序をテストする。backend で go test ./... と go vet ./...、リポジトリで python3 scripts/check-openapi-routes.py を実行し、docs/openapi.yaml とルート一覧も更新する。

## 2. プロジェクト別の表示
- [x] frontend/src/app/models.ts の Column に projectIds?: number[] を加える。column-scope.ts の columnsForProject(columns: Column[], projectId: number | null | undefined): Column[] で共通と対象の列を返す。共通、許可、除外、ID未確定をテストしてから実装する。
- [x] board.ts と api-board.ts は対象IDを付けて列順を保存する。backlog.ts、item-detail.ts、recurring.ts は各プロジェクトの列に絞る。キャッシュ・再取得・切替・モバイルの選択やステータス候補を確認する。切替前の応答が遅れても対象外の列が復活せず、保存後に以前のキャッシュを再利用しないことをテストする（L-874、L-1594）。

## 3. 設定
- [x] settings.ts/html に管理者用 column-scope-settings コンポーネントを追加する。api.ts と api-board.ts の setColumnProjects(id: number, projectIds: number[]) を呼ぶ。共通と複数指定、空選択の拒否、失敗表示、保存後の ProjectBoardCache.clear() をテストする。
- [x] frontend で npm test -- --watch=false と npm run build の成功を確認する。各責務のテストは実装と同じコミットに含め、設計・計画は分ける。
