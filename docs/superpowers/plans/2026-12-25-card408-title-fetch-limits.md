# #408 題名を取りに行く回数の上限 Implementation Plan

> **For agentic workers:** 1 つのセッションで順に進める。コミットは最後の工程でまとめて分ける。

**Goal:** 管理者以外が、リンクの題名と PR のタイトルを外部へ取りに行く回数を、1 人 1 時間に各 60 回、PR は合計 1,000 回までにする。

**Architecture:** 題名の覚え方と取得の管理を `title_cache.go` にまとめる。回数は `title_fetch_limit.go` が持ち、要求ごとに「1 回取りに行ってよいか」を答える関数を作って、2 つの `Resolve` に渡す。取りに行くかどうかを決めるのは今までどおり取得の側で、決めた所で 1 回だけ聞く。

**Tech Stack:** Go 1.26（標準ライブラリだけ）

## Global Constraints

- 設計書: `docs/superpowers/specs/2026-12-25-card408-title-fetch-limits-design.md`。
- `slidingLimiter` のロックは、取得の側の `mu` の中で取る。逆の順では取らない。
- 外部へつなぐテストを書かない。DNS と `RoundTripper` は偽物を渡す。
- gofmt は、触ったファイルだけにかける。

### Task 1: 覚え方・相乗り・空き待ちを 1 つにまとめる

**Files:** Create `title_cache.go`、`title_cache_test.go`。Modify `pr_title.go`、`link_preview.go` と、それぞれのテスト

- [ ] `titleCache`（`resolve`、`startLocked`、`run`、`storeLocked`）と、次に何を覚えるかを決める純関数 `nextTitleEntry`、古さの判定 `outdated`。PR とリンクの両方が埋め込む。
- [ ] `resolve` は、取ってある題名を見てから取得を登録するまでを、1 つの `mu` の区間で行う。`allow` もその中で聞き、断られたら登録しない。
- [ ] `run` は、空きを待ちきれなかったら `refund` を呼び、何も覚えない。`refund` は、待っている人を起こす前に呼ぶ。
- [ ] リンクは、`ensureLinkPreviewHostPublic` を取得の関数の先頭で呼ぶ。最初の取得と裏の取り直しが同じ関数を通る。
- [ ] 変わる既存のテスト: 1 時間を過ぎた最初の 1 回は、古いタイトルではなく番号になる。覚えた答えを見てから登録するまでに隙間が無くなるので、その隙間のテストは消す。
- [ ] テスト: 時計は偽物を使い、進める前に取得の終わりを待つ。境目は、直前とちょうどの両方を見る。1 分ごとに 1 時間聞かれたときの回数は、一致で見る。`allow` は、呼ばれた回数を数える偽物と、断る偽物を渡す。

### Task 2: 上限

**Files:** Create `title_fetch_limit.go`、`title_fetch_limit_test.go`。Modify `trial_gate.go`、`handler.go`、`link_preview_handler.go`

- [ ] `titleFetchLimit`（`person`・`shared`・`warned`）と `allowFor(ctx, now)`。`refund` は、数えたときの時刻で戻す（`slidingLimiter.Release` は時刻の一致で消す）。`warned` の全員の分の番号は、利用者の番号と重ならない -1 にする。
- [ ] `prTitlesFor(r)` と `linkPreviewsFor(r)` は、取得の側と `allow` の組（`prTitleSource`、`linkPreviewSource`）を返す。お試しでは、取得の側を空にする。
- [ ] テスト: 60 と 1,000 の実際の値。管理者は、合計が埋まった後も断られず、合計を減らさない。合計で断られた分が、1 人の分を減らさない。時計を進めてから戻しても、両方が戻る。ログの回数と中身。同時の要求。HTTP では、外部への回数と本文まで見る。
- [ ] リンクのテスト: 先頭の人が取り消した後も取得が続く（取り消しを見る偽の `RoundTripper` を使う）。裏の取り直しで公開でない IP に変わったら、取りに行かない。

### Task 3: 文書

- [ ] `docs/api.md`、`docs/openapi.yaml`、`README.md`、`SECURITY.md`、`docs/verification.md`。`SECURITY.md` の「a title seen while it was public can stay…」は、新しい覚え方に合わせる。
- [ ] 全テスト（`-race` は題名の分だけ）、`go vet`、`scripts/check-*`、主な分岐の変異。
