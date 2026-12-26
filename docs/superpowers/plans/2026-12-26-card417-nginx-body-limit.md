# カード417 大きい本文を、アップロードの経路だけに限る 実装プラン

**目的:** 未ログインの人が大きい本文を並行して送っても、nginx の一時ファイルで Cloud Run のメモリを使い切れないようにする。

**設計書:** `docs/superpowers/specs/2026-12-26-card417-nginx-body-limit-design.md`

**気をつける知見:** L-1796（正当な最大の本文が手前の上限で断られないようにする）、L-1151（`Content-Length` の無い分割転送でも上限を効かせる）、L-1492（同時の数の上限）

## Task 1: 検査スクリプトを先に作る

**ファイル:** `scripts/check-nginx-body-limit.sh`、`.github/workflows/secret-scan.yml`

- [x] `check-nginx-real-ip.sh` と同じ形（`-h`、`--selftest`、`check_conf <ファイル> <名前>`）で作る。コメントの行を除いてから、設計書の「検査」の項目を確かめる。`limit_conn` は `deploy/nginx.conf` だけに求める。
- [x] `--selftest` は、正しい設定が通ることと、1 か所ずつ壊した設定が落ちることを確かめる: `server` 直下が 27m、`server` 直下の指定が無い、別の `location` に大きい上限がある、正規表現の末尾の `$` が無い、経路が 1 つ欠ける、`limit_conn` が片方無い、`limit_conn` がコメントになっている、数え方の `map` が無い、`POST` だけを数える、分割転送を数えない。
- [x] 今の `deploy/nginx.conf` で落ちることを確かめる。
- [x] `secret-scan.yml` の `bash -n`、本体、`--selftest` の 3 か所に足す。

## Task 2: nginx の設定を直す

**ファイル:** `deploy/nginx.conf`、`frontend/nginx.conf`

- [x] `http` の階層（`limit_req_zone` の並び）に、本文のある要求を数えるキーを置く。空のキーは数えられない。

  ```nginx
  map $http_content_length$http_transfer_encoding $upload_client { default $binary_remote_addr; "" ""; 0 ""; }
  map $http_content_length$http_transfer_encoding $upload_total  { default all; "" ""; 0 ""; }
  limit_conn_zone $upload_client zone=upload_client:10m;
  limit_conn_zone $upload_total zone=upload_total:1m;
  ```

- [x] `server` 直下を `client_max_body_size 2m;` にする。
- [x] `location ~ ^/api/(?:items/by-number/[^/]+/attachments|projects/[^/]+/ai-chat-images)$` を足す。中身は `location /api/` と同じ指定に、`client_max_body_size 27m;`、`limit_conn upload_client 4;`、`limit_conn upload_total 8;`、`limit_conn_status 503;`、`error_page 503 @upload_busy;` を加える。
- [x] `location @upload_busy` で、`default_type "application/json; charset=utf-8";` と `return 503 '{"message":"…"}';` を返す。`add_header` は `location` に書かない（`check-nginx-cache.sh` の決まり）。
- [x] `frontend/nginx.conf` は、`server` 直下を 2m にし、27m の `location` を足す（同時の数の上限は付けない）。
- [x] `check-nginx-*.sh` が本体も `--selftest` もすべて通る。

## Task 3: 本物の nginx で確かめる

- [x] 設計書の「テスト」を、`deploy/Dockerfile` と同じダイジェストの nginx のコンテナと、後ろのサーバー（応答だけを返す Python のサーバー）で確かめる。直す前の設定では、ログインの経路に 26MiB が届くことも確かめる。`X-Forwarded-For` で IP を変えるため、確かめる間だけ `set_real_ip_from` に Docker の網を足す。
- [x] `frontend/nginx.conf` は `nginx -t` と、上限の 2 点（413 と通過）を確かめる。

## Task 4: 文書とコメント

**ファイル:** `backend/internal/kanban/coverage_handler.go`（コメントだけ）、`README.md`、`SECURITY.md`、`docs/verification.md`

- [x] README の「添付の上限とメモリ」を、新しい上限と枠に合わせて直す。検査スクリプトの一覧に `check-nginx-body-limit.sh` と `--selftest` を足す。
- [x] SECURITY.md の添付の上限の節に、nginx の上限と、残る弱点を書く。
- [x] `docs/verification.md` に結果を書く。
