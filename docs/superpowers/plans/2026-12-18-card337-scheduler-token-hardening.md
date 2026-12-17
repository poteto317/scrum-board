# カード 337 実装プラン: Scheduler トークンの強度の検証と、失敗の制限・記録

設計書: `docs/superpowers/specs/2026-12-18-card337-scheduler-token-hardening-design.md`。気をつける知見: L-017（秘密をログ・エラーに出さない）、L-1354（経路ごとにカウンターを分ける）、L-1383（IP の信頼元）、L-1172（macOS の bash 3.2）、L-811（ロック順序。今回は該当なし）。

テストの実行: バックエンドは `cd backend && go vet ./... && KANBAN_TEST_DSN='scrum:scrum_dev@tcp(127.0.0.1:3399)/scrumboard_numbering_test?parseTime=true' go test ./... -count=1 -p 1`（使い捨ての MySQL `scrum-queue-mysql`。DB 名は `scrumboard_numbering_test` のみ）。フロントは変更しない。

## Task 0: ベースライン

- [ ] 実装前の失敗は、MySQL 環境に由来する 33 件（`/private/tmp/claude-501/s/520311658620/scratchpad/c336/base.names`。#336 の実装前に保存済み。#343 のマージのあとの `main` でも同じ 33 件であることは、#336 の最終回帰で確認済み）。最後の回帰は、この一覧と比べる。新しい失敗が 0 件であること。

## Task 1: Go のテストを先に書く（失敗する、またはコンパイルできないことを確認する）

- [ ] 新規 `backend/internal/kanban/scheduler_job_auth_test.go`。ヘルパー: `postJob(h, path, token, ip, cookie string)`（`Content-Type: application/json`、`X-Scheduler-Token`（token が空文字ならヘッダーなし）、`X-Real-IP`（ip が空なら付けない。IPv6 もそのまま入れる）、cookie が空でなければ Cookie）。既存の `requestScheduler` は固定のトークンだけなので使わない。ハンドラーは `NewHandler(fresh(), WithSchedulerAttemptLimiter(NewMemoryLoginAttemptLimiter()))`（`WithSchedulerAttemptLimiter` は Task 2 で足すので、この時点ではコンパイルできない）。正しいトークンは `HandlerTestSchedulerToken`。経路は `/api/trash/purge`。
  - 一致しない 5 回で制限され、6 回目は正しいトークンでも 403。同じ経路の別の IP は 200。
  - ヘッダーなし・空白だけのヘッダーは何回送っても数えない（そのあと正しいトークンが 200）。Content-Type が不正な呼び出しは数えない（偽のリミッターで `Allow` も 0 回）。制限後のヘッダーなしの呼び出しは、`locked` の件数を増やさない（(c) が (d) より先であることの固定）。
  - サーバーのトークンが空のハンドラー（`WithSchedulerJobToken("")`）に、誤ったトークンのヘッダーつきで 6 回以上送っても 403 のまま。「数えない」ことは、`WithSchedulerAttemptLimiter` に、`Allow`・`RecordFailure`・`RecordSuccess` の呼び出し回数を記録する偽のリミッターを渡し、すべて 0 回であること、かつ `withAuditLog` で `auth.login` が 0 件であることで直接確かめる（管理者セッションが 200 になるかどうかでは確かめない。セッションは制限中でも通るため）。同じ偽のリミッターで、ヘッダーなし・空白だけのヘッダーでも `RecordFailure` が 0 回であることを確かめる。
  - 成功を挟んでも累計: 失敗 3 回 → 成功 → 失敗 2 回 → 次は正しいトークンでも 403（IP のカウンターが残る）。
  - 制限中でも、管理者セッションの Cookie つき（誤ったトークンのヘッダーつきでも）は 200。
  - API 経路 6 本（`/api/trash/purge`・`/api/sessions/purge`・`/api/ai-chat-images/purge`・`/api/recurring/run`・`/api/sprints/run-weekly`・`/api/archive/auto-archive`）のそれぞれで、新しいハンドラーを作り、5 回の失敗のあと、正しいトークンが 403。
  - ログインの制限とは別のカウンター: スケジューラーのトークンを 5 回失敗させても、同じ IP のパスワードでのログイン（`/api/auth/login`）が制限されない。
  - IPv6: `2001:db8::1` で誤ったトークンを 5 回送る → 同じ /64 の `2001:db8::2` に、正しいトークンを送ると 403（誤ったトークンでは空振りになるので、必ず正しいトークンで確かめる）。別の /64（`2001:db8:0:1::1`）に正しいトークンを送ると 200。
  - 監査: `withAuditLog(t)` で、失敗 5 回で `auth.login` / `failure` が 5 件、`auth_method` が `scheduler_token`、`login_name` が `scheduler`、制限中の拒否で `locked` が 1 件以上。制限後に誤ったトークンを送ると、`failure` の件数は 5 のまま、`locked` が増える（(d) が (e) より先であることの固定）。ログ全体に、試したトークンの値も `HandlerTestSchedulerToken` も含まれない。
- [ ] `backend/cmd/server/wiring_test.go` に `checkSchedulerJobToken` のテスト: 未設定・空・空白だけは通る（トークンでの認証は無効）。31 バイトは失敗し、エラー文言にトークンの値が入らない。32 バイトは通る。前後に空白つきの 32 バイトは通る（空白を除いて 32）。前後に空白つきの 31 バイト（空白を除くと 31）は失敗。日本語を含み、文字数は 32 未満でバイト数は 32 以上のもの（例: `"あ"` を 11 個で 33 バイト・11 文字）は通る。
- [ ] 同じファイルに、`main.go` の `run()` が、`if err := checkSchedulerJobToken(os.Getenv); err != nil {` で始まることを確かめるテスト（`os.ReadFile("main.go")` で読み、`func run() error {\n\tif err := checkSchedulerJobToken(os.Getenv); err != nil {` が続くことを `strings.Contains` で確かめる。`go test` の作業ディレクトリはパッケージのディレクトリ。DB に触れる前に落とす順序を固定する）。環境変数のテスト用の `getenvFrom(map)` は `wiring_test.go` にある。
- [ ] ここまでを実行し、失敗する（コンパイルできない）ことを確認する。

## Task 2: Go の実装

- [ ] `handler.go`: フィールド `schedulerAttempts LoginAttemptLimiter`、オプション `WithSchedulerAttemptLimiter`（`WithAPIKeyAttemptLimiter` と同じ形。nil は無視）、`NewHandler` の既定の `NewMemoryLoginAttemptLimiter()`。
- [ ] `scheduler_job_auth.go`: `schedulerTokenOK(r)` を、設計書の判定の順序で書き直す: (b) サーバーのトークンが空 → false → (c) 前後の空白を除いたヘッダーが空 → false → (d) `schedulerAttempts.Allow("scheduler", ip, now)` が false → `auditAuthLoginWarn("locked", "scheduler_token", "scheduler", ip)` で false → (e) 定数時間の照合。不一致は `RecordFailure` と `auditAuthLoginWarn("failure", …)`、一致は `RecordSuccess`。照合そのものは小さな関数に分ける。`requireJobRunnerAuth` の Content-Type 検査（a）と、管理者セッションへの進み方は変えない。
- [ ] `cmd/server/wiring.go`: `checkSchedulerJobToken(getenv func(string) string) error`（前後の空白を除き、空なら nil。`len` が 32 未満ならエラー。文言は固定で、値も長さも入れない）。`main.go` の `run()` の最初の文として `if err := checkSchedulerJobToken(os.Getenv); err != nil { return err }` と書く。`wiring.go` の `WithSchedulerJobToken(strings.TrimSpace(...))` はそのまま。
- [ ] Task 1 のテストが通る。

## Task 3: スクリプト・検査・CI（検査スクリプトを先に書く）

- [ ] 新規 `scripts/check-scheduler-token-strength.sh`（`check-deploy-attachment-bucket.sh` の書き方にならう。`set -euo pipefail`）。一時ディレクトリに、呼ばれたら記録して失敗する `gcloud`・`docker`・`openssl` のスタブを置き、`PATH` の先頭にする。スクリプト 6 本（`ensure-*-scheduler.sh` 5 本と `deploy-gcp.sh`）のそれぞれを、必須の環境変数をすべて設定して実行する（`deploy-gcp.sh` は `GCP_PROJECT`・`GCP_REGION`・`AR_REPO`・`SERVICE_NAME`・`CLOUDSQL_INSTANCE`・`DB_USER`・`DB_PASSWORD`・`DB_NAME`・`AUTH_USER`・`AUTH_PASSWORD`・`ADMIN_INITIAL_PASSWORD` を、ダミーで設定）。確認: (a) 31 バイトのトークンで、非ゼロで終わり、標準エラーに固定の文言 `SCHEDULER_JOB_TOKEN must be at least 32` が出て、トークンの値は出ない。(b) スタブが一度も呼ばれない。(c) 32 バイトの ASCII では、その文言が出ない（そのあとは、スタブが失敗するなどで止まってよい）。(d) 空白を含むトークンを、固定の文言で拒否する。(e) 日本語を含み、文字数は 32 未満でバイト数は 32 以上のトークンは、強度の文言で拒否されない。ロケールは `LC_ALL=en_US.UTF-8`（なければ `C.UTF-8`）で実行し、文字数で数える実装を見逃さない。スクリプトの冒頭で、選んだロケールで `x=あ; [ "${#x}" -eq 1 ]` が成り立つことを確かめ、成り立たなければ、(e) を黙って通さず、明示的に失敗にする（UTF-8 ロケールが無い環境では、手動で `locale -a` を確かめる旨を出す）。`deploy-gcp.sh` の検査では、`ADMIN_INITIAL_PASSWORD` を `AUTH_PASSWORD` と別の値にする（同値の検査が先に落ちるため）。作業ツリーが dirty で別の検査に止まるのは、(c)(e) では許す。
- [ ] 検査スクリプトの書き方（`set -euo pipefail` と被検査スクリプトの非ゼロ終了を両立する）: 呼び出しは `rc=0; bash "$script" >"$out" 2>"$err" || rc=$?` の形にし、標準エラーはファイルに退避してから `grep -F` で確かめる。ロケールの前提確認は `if` の中に置く。被検査側の `require_scheduler_token_strength` は素の呼び出し（`if`・`||` の中に置かない。置くと `set -e` が効かない）で、失敗は `exit 1` を明示する。`check-deploy-attachment-bucket.sh` の `run_bash` にならう。
- [ ] 実行して、(a) の文言が出ずに失敗することを確認する。
- [ ] 新規 `scripts/lib/scheduler-token.sh`: `require_scheduler_token_strength`（引数なし。`SCHEDULER_JOB_TOKEN` を読む。関数の中で `local LC_ALL=C` を設定し、`${#SCHEDULER_JOB_TOKEN}` が 32 未満、または空白文字（スペース・タブ・改行）を含むとき、固定の文言で標準エラーに出して `exit 1`。値は出さない。bash 3.2 でも通る）。
- [ ] `ensure-*-scheduler.sh` の 5 本: `require SCHEDULER_JOB_TOKEN` の直後（`gcloud services enable` より前）で、`SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"`、`source "$SCRIPT_DIR/lib/scheduler-token.sh"`、`require_scheduler_token_strength`（相対パスで起動しても、`cd` のあとでも壊れない）。ヘッダーのコメントに「32 バイト以上、`openssl rand -hex 32` で作る」を足す。`deploy-gcp.sh` は `require SCHEDULER_JOB_TOKEN` の直後（68 行目付近。docker・Secret Manager より前）。こちらは冒頭で `cd "$ROOT"` するので、`source "$ROOT/scripts/lib/scheduler-token.sh"`（`BASH_SOURCE` の相対パスは使わない）。検査スクリプトには、スクリプト 6 本のすべてについて、一時ディレクトリへ `cd` してから、相対パスで起動するケースも 1 つずつ足す（強度の文言が出る = `source` に失敗しない）。
- [ ] 検査スクリプトが通る。新規スクリプトに `chmod +x scripts/check-scheduler-token-strength.sh`（CI が `./scripts/…` で呼ぶ）。`lib/scheduler-token.sh` は `source` するだけなので不要。`.github/workflows/secret-scan.yml` の `deploy-guards` に、`bash -n scripts/check-scheduler-token-strength.sh` と `./scripts/check-scheduler-token-strength.sh` を足す。`bash -n` を、変更した 6 本と `lib` にも通す。

## Task 4: 文書

- [ ] `SECURITY.md`: Scheduler トークンの項（最小長 32 バイト・起動の失敗・失敗の制限と記録・空ならトークンでの認証は無効・Cloud Scheduler のジョブ設定に平文で残る点と `cloudscheduler.jobs.get` の運用・ローテーションの手順（Secret Manager に新しい版 → ジョブ 6 本をまとめて更新（週次は手動）→ 2xx を確認。失敗が続くと同じ送信元のジョブが最大 15 分止まる））。
- [ ] `README.md`: 生成（`openssl rand -hex 32`）と、反映前に値の長さだけを確かめる手順（`gcloud secrets versions access latest --secret=scrum-board-scheduler-job-token --project="$GCP_PROJECT" | tr -d '\n' | wc -c`（末尾の改行を数えない）。値は表示しない。32 より小さければ新しい版を作る）。`.env.example` の `# SCHEDULER_JOB_TOKEN=`（コメントアウトされた行）の直前に、32 バイト以上が必須（未満だと起動に失敗する）というコメントを 1 行足す。
- [ ] `docs/openapi.yaml`: `components.securitySchemes` の Scheduler トークン（5665 行目付近の `schedulerJobToken`）の `description` に、「32 バイト以上必須（未満だと起動に失敗）。誤ったトークンの失敗は IP 単位で数え、5 回で 15 分、トークンでの認証を通さない（管理者セッションは通る）。応答は 403」と足す。6 経路の説明には足さない（一括の説明のほうが、差分も確認も楽）。スキーマは変えない。`scripts/check-openapi-routes.py` が通ること（description は検査しない）。
- [ ] `docs/verification.md`: 確認項目（起動の失敗、制限と回復、監査の項目、ローテーションの確認、本番に反映する前の長さの確認、既知の制約）。

## Task 5: 検証

- [ ] `cd backend && go vet ./...` と、DSN つきの `go test ./... -count=1 -p 1`。失敗名を Task 0 の一覧と比べ、新しい失敗が 0 件。
- [ ] `./scripts/check-scheduler-token-strength.sh`、既存の `check-deploy-*.sh`、`check-no-gcp-project-fallback.sh`、`python3 scripts/check-openapi-routes.py`、`bash -n`（変更したスクリプトすべて）。
- [ ] 変異で、テストが落ちることを確認する: 判定の順序の入れ替え（(c) と (d)、(d) と (e)、(a) の Content-Type 検査を後ろへ）、`X-Real-IP` を使わず固定のキーにする、ヘッダーの `TrimSpace` の削除、`WithSchedulerAttemptLimiter` の nil の無視の削除、`ensure-*` の `SCRIPT_DIR` を `./lib` に変える、長さのしきい値（32 → 31）、`run()` の呼び出しの削除、`RecordFailure` の削除、`Allow` の判定の削除、監査の削除、ログへのトークン値の混入、検査スクリプトの呼び出し位置を `gcloud` の後ろへ移す、`local LC_ALL=C` の削除（UTF-8 ロケールの環境で、検査スクリプトの (e) が落ちること）。
