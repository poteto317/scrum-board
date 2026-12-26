# #418 Go の版を上げる 実装プラン

設計: [2026-12-26-card418-go-toolchain-design.md](../specs/2026-12-26-card418-go-toolchain-design.md)

### Task 1: 版を上げる

- [x] `deploy/Dockerfile` の golang のダイジェストを `8a75a689…` にする
- [x] `backend/go.mod` の `toolchain` を `go1.26.12` にする
- [x] README に、手元のイメージの更新（`docker compose build --pull`）を書く

### Task 2: 確かめる

- [x] `docker run --rm --entrypoint /usr/local/go/bin/go golang:1.27-alpine@sha256:8a75a689… version` が go1.27.5 を返す
- [x] `backend` で `GOTOOLCHAIN=go1.26.12` と `GOTOOLCHAIN=go1.27.5` のそれぞれで、`go run golang.org/x/vuln/cmd/govulncheck@ef4cb2f7cae47fe3e21fc596455f694951867b29 ./...`（CI と同じ版）が 0 件、`go vet ./...` と `go test ./...` が通る
- [x] 使い捨ての MySQL を `KANBAN_TEST_DSN` に指定し、本番と同じ go1.27.5 で `go test ./internal/kanban` が通る（指定しないと、MySQL のテストは飛ばされる）
- [x] `docker build -t card418-api --target api-build -f deploy/Dockerfile .` が通り、`docker run --rm --entrypoint /usr/local/go/bin/go card418-api version /server` が go1.27.5 を返す
- [x] `scripts/check-deploy-image-hardening.sh` が通る
- [x] 結果を `docs/verification.md` に書く
