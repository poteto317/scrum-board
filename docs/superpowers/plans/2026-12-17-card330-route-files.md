# #330 経路の登録を機能ごとのファイルに移す（実装プラン）

設計書: `docs/superpowers/specs/2026-12-17-card330-route-files-design.md`。気をつける知見: L-974（`check-openapi-routes.py` と経路の整合）、L-060（配線漏れを固定する）、L-7863（変異で確かめる）。

**コミットの順**: タスク 1 → タスク 2（script）→ タスク 3（移動）の順に固定する。script を先に広げると、`handler.go` に全経路が残る間も、移したあとも 125 で通る。移動を先にすると、script が 20 本しか読めず失敗する。

**各コミットの直前の確認**（DSN なしで走る。golden のテストは in-memory の `fresh()` で完結する）:
```sh
test -z "$(gofmt -l backend/internal/kanban/handler.go backend/internal/kanban/routes_test.go)" && cd backend && go build ./... && go vet ./... && go test ./internal/kanban -run 'Routes|RevisionBump' && cd .. && python3 scripts/check-openapi-routes.py
```

## タスク 1: 一覧を固定するテストを先に置く（動きは変えない）
- [ ] `handler.go`: `type routeRegistrar interface{ HandleFunc(string, func(http.ResponseWriter, *http.Request)) }` と `registerAllRoutes(mux routeRegistrar, h handler)` を足し、今の `routes` の本体（`mux := http.NewServeMux()` 以外）をそのまま `registerAllRoutes` に移す。`routes(h)` は `mux := http.NewServeMux(); registerAllRoutes(mux, h); return mux` にする。型は `*http.ServeMux` のまま。
- [ ] `routes_test.go` の `TestRoutes`（タスク 4 で `update-api-doc` の SKILL.md に書く手順 `go test -run TestRoutes` と同じ名前）: テスト側の記録用ラッパー（`type recordingMux struct{ lines []string }` で `HandleFunc` を実装。フィールドに記録し、共有状態は使わない）に `registerAllRoutes(rec, handler{repo: fresh()})` を通し、「`METHOD /path<TAB>handler`」の行を並べ替えて `testdata/routes.golden.txt` と比べる。ハンドラ名の正規化: `runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()` の最後の `/` 以降を取り、先頭の `kanban.` を除き、末尾が `-fm` ならそれを除く（`handler.listUsers`）。`-fm` が無ければ `inline`。`UPDATE_ROUTES_GOLDEN=1` で golden を再生成する。
- [ ] 移す前のコードで golden を生成し、`wc -l` が 125 であること、`TestRoutes` が（更新モードなしで）通ることを確かめて、コミットする（`test(kanban): 経路の一覧を固定する`）。
- [ ] 変異: 1 本の登録を消す、2 本のハンドラを入れ替える、で失敗することを確かめる。

## タスク 2: `check-openapi-routes.py`（移動の前に行う）
- [ ] `HANDLER` を `KANBAN_DIR` の `*.go`（`_test.go` を除く、ファイル名順）の走査に変える。変更箇所は `HANDLER` 定数、`handler_routes()`、冒頭の docstring。読めるファイルが 0 件なら終了コード 2 で失敗させる。
- [ ] `handler.go` に全経路が残る状態で `ok: 125` になることを確かめ、コミットする（`refactor(scripts): check-openapi-routes を全ファイルから経路を読むようにする`）。
- [ ] 一時的に経路を 1 本消す・足して `missing:` / `surplus:` が出ることを確かめる（コミットしない）。

## タスク 3: 登録を機能ごとのファイルへ移す
- [ ] 設計書の表（25 関数・125 本）のとおり、各ファイルに `registerXxxRoutes(mux routeRegistrar, h handler)` を作り、`registerAllRoutes` の該当行をそのまま（順序も保って）移す。`registerAllRoutes` は 25 関数を呼ぶだけにする。`coverageHandler` の組み立ては、式を変えずに `registerCoverageRoutes` の中へ。衝突の注意書きは `registerCommandTemplateRoutes` に。
- [ ] `routes` の doc コメントを「`registerAllRoutes` で全経路を登録した `ServeMux` を返す。`NewHandler` と分けているのは、テストが実ルーターに問い合わせるため」に直し、`registerAllRoutes` と各 `registerXxxRoutes` に 1 行ずつ doc コメントを付ける。
- [ ] 確認: gofmt は移したファイルすべてを対象にする（`git diff --name-only | xargs gofmt -l` が空）。直前の確認のコマンドに加えて、`git diff --exit-code backend/internal/kanban/testdata/routes.golden.txt`（golden が変わっていない）、`python3 scripts/check-openapi-routes.py` が `ok: 125`。
- [ ] 1 コミット（`refactor(kanban): 経路の登録を機能ごとのファイルに移す`）にする（25 関数は同じ種類の機械的な移動で、途中の状態では経路が重複・欠落し得るため分けない）。

## タスク 4: 全体の検証と文書
- [ ] `awk '/^func (routes|registerAllRoutes)\(/,/^}/' backend/internal/kanban/handler.go | grep -c HandleFunc` が 0。
- [ ] `go vet ./...`、`go test ./...`（DSN なしと、`KANBAN_TEST_DSN` あり）、`python3 scripts/check-openapi-routes.py`。
- [ ] `coverageHandler` の組み立て: `git diff -M` で、`coverage := coverageHandler{repo: h.repo, requireProjectID: h.requireQueryProjectID}` が同じ式のまま `registerCoverageRoutes` に移ったことを確かめる。`requireProjectID` を外す変異を 1 回入れ、`coverage_handler_test.go` が落ちることを確かめる（コミットしない）。
- [ ] 変異: 比べるテストが、1 本の削除、2 本の入れ替え、`registerXxx` の呼び忘れで失敗することを確かめる。25 関数すべてへの変異は、自動化した一時のスクリプトで 1 度流し、結果を PR 本文に載せる（コミットしない）。
- [ ] `.cursor/skills/update-api-doc/SKILL.md`（6・16・23 行）の「経路は `handler.go`」の記述を、機能のファイルの `registerXxxRoutes` に直す。`README.md` の 151 行（`handler.go  各エンドポイントの処理`）は、経路の登録を機能のファイルに移したことを反映して「ミドルウェアの組み立てと全経路の入口（`registerAllRoutes`）、基本の項目の経路」のように 1 行直す。`update-api-doc` には、経路を足したら `UPDATE_ROUTES_GOLDEN=1 go test -run TestRoutes ./internal/kanban`（`backend` で実行）で golden を更新する手順も足す。コミット: `docs: 経路の置き場所と golden の更新手順を直す`。
