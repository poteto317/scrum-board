# #330 経路の登録を機能ごとのファイルに移す（実装プラン）

設計書: `docs/superpowers/specs/2026-12-17-card330-route-files-design.md`。気をつける知見: L-974（`check-openapi-routes.py` と経路の整合）、L-060（配線漏れを固定する）、L-7863（変異で確かめる）。

## タスク 1: 一覧を固定するテストを先に置く（動きは変えない）
- [ ] `handler.go`: `type routeRegistrar interface{ HandleFunc(string, func(http.ResponseWriter, *http.Request)) }` と `registerAllRoutes(mux routeRegistrar, h handler)` を足し、今の `routes` の本体（`mux := http.NewServeMux()` 以外）をそのまま `registerAllRoutes` に移す。`routes(h)` は `mux := http.NewServeMux(); registerAllRoutes(mux, h); return mux` にする。型は `*http.ServeMux` のまま。
- [ ] `routes_test.go`: テスト側の記録用ラッパー（`type recordingMux struct{ patterns []string }` で `HandleFunc` を実装。フィールドに記録し、共有状態は使わない）に `registerAllRoutes(rec, handler{repo: fresh()})` を通し、「`METHOD /path<TAB>handler`」の行を並べ替えて `testdata/routes.golden.txt` と比べる。ハンドラ名の正規化は設計書のとおり。`UPDATE_ROUTES_GOLDEN=1` で再生成する。
- [ ] 移す前のコードで golden を生成し（125 行）、テストが通ることを確かめて、コミットする（`test(kanban): 経路の一覧を固定する`）。
- [ ] 変異: 1 本の登録を消す、2 本のハンドラを入れ替える、で失敗することを確かめる。

## タスク 2: 登録を機能ごとのファイルへ移す
- [ ] 設計書の表（25 関数・125 本）のとおり、各ファイルに `registerXxxRoutes(mux routeRegistrar, h handler)` を作り、`routes` の該当行をそのまま（順序も保って）移す。`routes` は呼ぶだけにする。`coverageHandler` の組み立ては `registerCoverageRoutes` の中へ。衝突の注意書きは `registerCommandTemplateRoutes` に。
- [ ] 数の確認: 移した行数の合計が 125（`handler_routes()` の件数）。`go test -run Routes` が golden と一致。
- [ ] 機能のファイルごとに 1 コミットにはせず、層が同じなので 2 つにする（`refactor(kanban): 経路の登録を機能ごとのファイルに移す`、`refactor(scripts): check-openapi-routes を全ファイルから経路を読むようにする`）。ただし、各コミットの時点でテストが通る順にする（スクリプトの変更を先に入れても、`handler.go` に経路が残っていれば通る）。

## タスク 3: `check-openapi-routes.py`
- [ ] `HANDLER` を `KANBAN_DIR` の `*.go`（`_test.go` を除く）の走査に変える。重複や 0 件のときは失敗させる（0 件なら 2 で終了）。
- [ ] 移す前に 125 で通ること、移したあとも 125 で通ることを確かめる。ある経路を消して `missing:` / `surplus:` が出ることを確かめる。

## タスク 4: 全体の検証
- [ ] `routes` と `registerAllRoutes` の本体に `HandleFunc` が残らない（`awk` で関数の範囲だけを数える）。
- [ ] `go vet ./...`、`go test ./...`（DSN なしと、`KANBAN_TEST_DSN` あり）。`python3 scripts/check-openapi-routes.py`。
- [ ] 変異: 比べるテストが、1 本の削除、2 本の入れ替え、`registerXxx` の呼び忘れで失敗することを確かめる。25 関数すべてへの変異は、自動化した一時のスクリプトで 1 度流し、結果を PR 本文に載せる。
- [ ] `.cursor/skills/update-api-doc/SKILL.md`（6・16・23 行）と `README.md`（151 行付近）の「経路は `handler.go`」の記述を、新しい置き場所（機能のファイルの `registerXxxRoutes`）に直す。`update-api-doc` には、経路を足したら `UPDATE_ROUTES_GOLDEN=1 go test -run TestRoutes ./internal/kanban` で golden を更新する手順も足す。
