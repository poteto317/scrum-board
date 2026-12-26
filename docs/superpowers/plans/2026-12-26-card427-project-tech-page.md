# プロジェクトごとの技術情報のページ 実装プラン（#427）

設計: [2026-12-26-card427-project-tech-page-design.md](../specs/2026-12-26-card427-project-tech-page-design.md)

## 1. 保存先と API

- [x] `backend/internal/kanban/project_tech_doc_test.go`（先に書いて落ちることを見る）
  - メモリと実 MySQL の両方で同じ流れを通す: 未記入の GET、保存、読み直し、古い `version` で 409 と `current`、409 の後に値が変わっていないこと、409 の `version` でもう一度保存、欄の欠け・null・知らない項目・10,001 文字の 400、絵文字 10,000 文字 × 4 欄の 200、参加していない管理者の 200、参加していない人と存在しない id の 404、ログインなしの 401
  - 実 MySQL: 表の形が `001_schema.sql` と起動時の DDL で同じこと、プロジェクトの削除で行が消えること、同じ `version` の同時の保存で 1 つだけ通ること
- [x] `project_tech_doc.go`: `ProjectTechDoc`、`ErrTechDocConflict`、`MySQLRepository.GetProjectTechDoc(ctx, projectID)`、`PutProjectTechDoc(ctx, projectID, doc)`（競合のときは今の内容と `ErrTechDocConflict` を返す）
- [x] `project_tech_doc_handler.go`: `getProjectTechDoc`、`putProjectTechDoc`。`project_handler.go` で経路を登録
- [x] `project_tech_doc_migrate.go`: `InitializeProjectTechDocs`。`cmd/server/migrations.go` と `migrations_test.go` の `InitializeProjects` より後に足す
- [x] `model.go` の `Repository` と、`handler_test.go` の `memoryRepo`
- [x] 台帳: `001_schema.sql`、`mysql_test.go` と、表を消して作り直す既存のテストの削除リスト、`testdata/routes.golden.txt`、`route_access_test.go`、`trial_gate_test.go`、`project_outsider_routes_test.go`、`revision_bump.go`、`trial_purge_integration_test.go`
- [x] `docs/openapi.yaml`、`docs/api.md`、`README.md`（復元の前に消す補助表の一覧）

## 2. 画面

- [x] `project-tech.spec.ts`（先に書く）
  - 表示: 見出しとプロジェクトの名前（`ProjectSession` の一覧から取る）、Markdown の書式とリンク、`#12` が表示中のプロジェクトのアイテムへのリンクになること、未記入の欄
  - 編集: 保存と、書いてはいけない情報の注意。絵文字 10,000 文字は保存でき、10,001 文字は送らずに知らせる
  - 未保存: 変えていれば、表示が出て、キャンセル・ほかの画面への移動・タブを閉じる操作（`beforeunload`）で確認する。変えていない、または値を戻したときは、どれも出さない
  - 失敗: 保存の失敗で入力が残る。409 で、変えていない欄は相手の値に替わり、変えた欄は入力が残って相手の内容が見え、もう一度の保存で両方が残る。読み込みの失敗と再試行。不正な id
  - 別のプロジェクトへの移動: 名前と内容が替わり、前の編集が残らず、前の応答が遅れて届いても使わない。本物のルーターで未保存の確認が出る
- [x] `api-board.ts` に `projectTechDoc(id)` と `saveProjectTechDoc(id, body)`、`models.ts` に `ProjectTechDoc`、`api.ts` で公開
- [x] `project-tech.ts` / `.html` / `.css`、`app.routes.ts` の `projects/:id/tech`（`authGuard` と `canDeactivate`）
- [x] `projects.html` の各行に「技術情報」のリンク（名前は「<プロジェクト名> の技術情報」）。テストは、選択中でない行の行き先と、選択中のプロジェクトが変わらないこと
- [x] `recent-pages.ts`、`header-menu.ts` とテスト

## 3. 確認

- [x] Go の全テスト、実 MySQL の結合テスト、`check-openapi-routes.py`、フロントエンドの全テストと本番のビルド
- [x] 使い捨ての DB で起動し、画面で作成・編集・競合・離脱の確認・375px の幅を見る

main に入れる前に、すべてコミットしてから `git fetch origin && git rebase origin/main` を実行し、`./scripts/security-checks.sh` を通す。検査の後にコミットを足すか、main が進んだら、やり直す。
