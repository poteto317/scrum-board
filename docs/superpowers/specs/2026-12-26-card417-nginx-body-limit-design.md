# カード417 大きい本文を、アップロードの経路だけに限る

## 目的

nginx の `client_max_body_size 27m` は、すべての `/api/` にかかっている。nginx は本文を受け終えてから Go へ渡すので、Go の認証、本文の上限、添付の同時 4 枠は、本文が nginx の一時ファイルにたまった後にしか効かない。Cloud Run のファイルシステムはメモリ上にあるため、未ログインの人が大きい本文を並行して送ると、メモリ（1Gi）を使い切れる。Cloud Run の同時リクエストの既定は 1 台 80 件で、27MiB × 80 件は約 2.1GiB になる。

ためられる量を、メモリに収まる大きさまで下げる。

## 決めたこと

- `server` の `client_max_body_size` を 2m にする。JSON の経路で最も大きい上限は、カバレッジの記録の 2MiB（`coverageCreateMaxBodyBytes`）。nginx の 2m も 2MiB で、ちょうど 2MiB の本文まで通すので、Go が受け付ける JSON はすべて通る。
- 27m は、ファイルを受け取る次の 2 つの経路だけにする。1 つの正規表現の `location` にまとめる。
  - `/api/items/by-number/{number}/attachments`
  - `/api/projects/{id}/ai-chat-images`
- その `location` に、同時に受けるアップロードの数の上限を付ける。1 つの IP から 4 件、全体で 8 件。
  - 1 つの IP の 4 件は、Go の同時 4 枠（`attachment.go` の `attachmentMaxConcurrent`）と同じ数。4 件を超えて送っても、Go が 503 で断る。
  - 数えるのは、本文のある要求すべて。メソッドでは分けない（`PUT` や、本文の付いた `GET` でも、nginx は本文をためるため）。本文の有無は `Content-Length` と `Transfer-Encoding` で決める。同じ URL の、本文の無い `GET`（添付の一覧）は数えない。
- 上限を超えたら 503 と JSON の `message` を返す。文は、Go が枠の空きが無いときに返すものと同じにする（「添付処理が混雑しています。しばらくしてから再度お試しください。」）。Go が返す 503 は、今までどおりそのまま通す。
- `/api/` の回数の制限（`api_general`、10r/s、burst 20）と `proxy_*` の指定は、アップロードの `location` にもすべて同じものを付ける。
- `coverageCreateMaxBodyBytes` のコメントは「プロキシは 6MB まで通す」と書いている。2m に直し、上げるときは両方を上げることを書く。値は変えない。

ためられる量の最大は、2MiB × 80 件 + 27MiB × 8 件で、約 376MiB になる。

## 手元の開発用の設定

`frontend/nginx.conf` は `127.0.0.1` だけで使うので、同時の数の上限は付けない。本文の上限は本番とそろえる。大きい JSON を送る変更をしたときに、手元で気づけるようにするため。

## 検査

`scripts/check-nginx-body-limit.sh` を足す。ほかの検査と同じ形で、`--selftest` を持ち、`secret-scan.yml` の `deploy-guards` と README の一覧に入れる。次のどれかが崩れたら失敗する。

- `client_max_body_size` は、`server` 直下の 2m と、アップロードの `location` の 27m の 2 つだけ。
- アップロードの `location` の正規表現が、上の 2 つの経路だけを指す。
- `deploy/nginx.conf` の、同時の数の上限に関わる行（`map`、`limit_conn_zone`、`limit_conn`）が、決めたとおりのものだけである。例外や `limit_conn_dry_run` を足しても失敗する。
- ほかのファイルを `include` しない。アップロードの `location` より先に選ばれる `/api` の `location` が無い。

## 変えないもの

- Go の本文の上限と、添付の枠。
- Cloud Run のメモリ、台数、同時リクエストの数。

## 残る弱点

- 未ログインの人が、アップロードの 8 件の枠をふさぎ続けられる。2 つの IP があればできる。その間、ほかの人は添付できない（503）。ボードの閲覧や編集はできる。今は同じ操作でサーバーごと落ちるので、影響は小さくなる。
- 枠はサーバーの台ごとに数える。

## テスト

本番と同じ nginx のイメージで `deploy/nginx.conf` を動かし、後ろに応答だけを返すサーバーを置いて確かめる。

- ログイン、`/api/items`、`/api/` のそのほかの経路に 2MiB を超える本文を送ると、413 になり、後ろのサーバーに届かない。`Content-Length` の無い分割転送でも同じ。
- ちょうど 2MiB の本文は、`/api/coverage-records` に届く。
- 26MiB の本文は、2 つのアップロードの経路に届く。似た別の経路（`/attachments/from-ai-chat-images`、`/attachments/1/content`、`/ai-chat-images/1/content`）では 413 になる。
- 1 つの IP から遅いアップロードを 4 件つないだまま、5 件目を送ると 503 と JSON の文が返る。`PUT` と、分割転送の要求も同じように数える。その間も、同じ URL の、本文の無い `GET` は通る。別の IP を合わせて 8 件つなぐと、9 件目が 503 になる。1 件が終わると、次が通る。
- 後ろのサーバーが返した 503 の本文は、そのまま届く。
- 既存の検査スクリプトがすべて通る。
