# カード #323: カバレッジの Repository を分ける 実装プラン

設計書: `docs/superpowers/specs/2026-12-12-card323-coverage-repository-design.md`

すべて `backend/internal/kanban`。検証は `backend/` で行う。テスト用 DB は `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true'`。

## Task 0: 基準線

- [ ] 本番コードを変える前に、`go test ./... -count=1 -p 1 -timeout 40m` の全ログを保存し、打ち切りが無いことと全パッケージの結果行があることを確かめてから、失敗テスト名を並べ替えて保存する。

## Task 1: インターフェースの分離

- [ ] `coverage.go` に `type CoverageRepository interface { ... 4 メソッド }`。`model.go` の `Repository` から 4 行を消し、`CoverageRepository` を埋め込む。
- [ ] コミット: `refactor(kanban): カバレッジの保存先を CoverageRepository に分ける`。

## Task 2: 突き合わせテストと memoryRepo の修正

- [ ] `coverage_repository_contract_test.go`（新規）: `checkCoverageRepositoryContract(t, repo CoverageRepository, f coverageContractFixture)`（`f` はプロジェクト 2 つと記録の無いプロジェクトの ID、利用者の ID と表示名、存在しないプロジェクトと利用者の ID、改名の関数）。検査の内容は設計書の決めたこと 3 のすべて。`TestCoverageRepositoryContractMemory` と `TestCoverageRepositoryContractMySQL`。
- [ ] 値の照合は `t.Errorf` で続け、差を調べる項目は `t.Run` で分ける。存在しないプロジェクト・利用者への作成の検査は、後ろの件数の検査に影響しない最後に置く。
- [ ] `KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true' go test ./internal/kanban -run CoverageRepositoryContract -count=1 -v` を実行し、memory が失敗する（存在しない利用者、改名後の表示名）こと、MySQL が SKIP ではなく PASS することを確かめる。
- [ ] `coverage_memory_test.go` の `CreateCoverageRecord` を、利用者が無ければ `ErrNotFound` にする。Get と List は作成者名を読むときに `users` から取る。
- [ ] コミット: `test(kanban): カバレッジの保存先の振る舞いを memoryRepo と MySQL で突き合わせる`。

## Task 3: ハンドラの分離

- [ ] `coverage_handler.go`: `type coverageHandler struct { repo CoverageRepository; requireProjectID func(http.ResponseWriter, *http.Request) (int64, bool) }`。4 ハンドラのレシーバを変え、`requireCoverageProjectID` を消す。
- [ ] `handler.go`: `coverage := coverageHandler{repo: h.repo, requireProjectID: h.requireQueryProjectID}` を作り、4 ルートを `coverage.` にする。
- [ ] コミット: `refactor(kanban): カバレッジのハンドラは CoverageRepository だけを受け取る`。

## Task 4: 検証

- [ ] `gofmt -l <変えたファイル>`、`go vet ./...`、全テスト（基準線と名前で比べて新規 0）。
- [ ] 変異（コミット後、1 件ずつ、戻して `git status` を確かめる）: ① memory の利用者の検査を消す（⑤ memory の名前の解決を保存値に戻す ⑥ MySQL の内訳の順を逆にする も行う） ② memory の別プロジェクトの判定を消す ③ MySQL の `DeleteCoverageRecord` の `project_id` 条件を外す ④ 一覧の並びを古い順にする（MySQL）。いずれも突き合わせテストが赤になること。
