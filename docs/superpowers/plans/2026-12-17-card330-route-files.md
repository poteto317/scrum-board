# #330 経路の登録を機能ごとのファイルに移す（実装プラン）

設計書: `docs/superpowers/specs/2026-12-17-card330-route-files-design.md`。気をつける知見: L-974（`check-openapi-routes.py` と経路の整合）、L-060（配線漏れを固定する）、L-7863（変異で確かめる）。

## タスク 1: 一覧を固定するテストを先に置く（動きは変えない）
- [ ] `handler.go`: `type routeMux struct{ *http.ServeMux; entries []routeEntry }`、`routeEntry{Pattern, Handler string}`、`newRouteMux()`、`(m *routeMux) HandleFunc(pattern string, fn http.HandlerFunc)`（名前を記録して元の `HandleFunc` を呼ぶ）を足す。ハンドラ名はメソッド値の関数名の末尾（`handler.listUsers`）、クロージャは `inline`。
- [ ] `routes(h)` は `mux := newRouteMux()` で始め、`return mux.ServeMux` にする。`buildRoutes(h) *routeMux` を足して `routes` はそれを呼ぶ。登録の本体はまだ動かさない。
- [ ] `routes_test.go`: `buildRoutes(handler{repo: fresh()})` の記録を「`METHOD /path<TAB>handler`」で並べ替え、`testdata/routes.golden.txt` と比べる。`-update` 相当の再生成は環境変数 `UPDATE_ROUTES_GOLDEN=1` で行う。
- [ ] 移す前のコードで golden を生成し（125 行）、テストが通ることを確かめて、コミットする（`test(kanban): 経路の一覧を固定する`）。
- [ ] 変異: 1 本の登録を消す、2 本のハンドラを入れ替える、で失敗することを確かめる。

## タスク 2: 登録を機能ごとのファイルへ移す
- [ ] 設計書の表（25 関数・125 本）のとおり、各ファイルに `registerXxxRoutes(mux *routeMux, h handler)` を作り、`routes` の該当行をそのまま（順序も保って）移す。`routes` は呼ぶだけにする。`coverageHandler` の組み立ては `registerCoverageRoutes` の中へ。衝突の注意書きは `registerCommandTemplateRoutes` に。
- [ ] 数の確認: 移した行数の合計が 125（`handler_routes()` の件数）。`go test -run Routes` が golden と一致。
- [ ] 機能のファイルごとに 1 コミットにはせず、層が同じなので 2 つにする（`refactor(kanban): 経路の登録を機能ごとのファイルに移す`、`refactor(scripts): check-openapi-routes を全ファイルから経路を読むようにする`）。ただし、各コミットの時点でテストが通る順にする（スクリプトの変更を先に入れても、`handler.go` に経路が残っていれば通る）。

## タスク 3: `check-openapi-routes.py`
- [ ] `HANDLER` を `KANBAN_DIR` の `*.go`（`_test.go` を除く）の走査に変える。重複や 0 件のときは失敗させる（0 件なら 2 で終了）。
- [ ] 移す前に 125 で通ること、移したあとも 125 で通ることを確かめる。ある経路を消して `missing:` / `surplus:` が出ることを確かめる。

## タスク 4: 全体の検証
- [ ] `routes` 関数の本体に `HandleFunc` が残らない（`awk` で `func routes` の範囲だけを数える）。
- [ ] `go vet ./...`、`go test ./...`（DSN なしと、`KANBAN_TEST_DSN` あり）。`python3 scripts/check-openapi-routes.py`。
- [ ] 変異: 25 の登録関数それぞれで 1 本消す・別のハンドラに入れ替える変異を一時的に行うスクリプトを `.claude/dev-flow/script-candidates/` に書き、golden のテストがすべて失敗することを確かめる。
- [ ] `.cursor/skills/update-api-doc/SKILL.md`（6・16・23 行）と `README.md`（151 行付近）の「経路は `handler.go`」の記述を、新しい置き場所（機能のファイルの `registerXxxRoutes`）に直す。
