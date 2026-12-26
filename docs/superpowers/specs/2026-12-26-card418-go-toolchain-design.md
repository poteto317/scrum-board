# #418 Go の標準ライブラリの脆弱性 設計

## 目的

本番イメージをビルドする Go 1.27.4 と、`backend/go.mod` の toolchain go1.26.11 には、アプリのコードから呼ばれる標準ライブラリの脆弱性がある（6 件と 5 件。`net/http`、`mime/multipart`、`encoding/json`）。どちらも修正版に上げる。

## 決めたこと

- `deploy/Dockerfile` の `golang:1.27-alpine` のダイジェストを、Go 1.27.5 のものに変える。Dependabot の PR #434 と同じダイジェストで、中身が 1.27.5 であることを `go version` で確かめた。この変更がマージされると、PR #434 は不要になる。
- `backend/go.mod` の `toolchain` を、1.26 系の修正版 go1.26.12 に変える。CI の `govulncheck` は、この行を下限に使う。`go 1.26.0`（必要な言語の版）は変えない。
- `backend/Dockerfile`（手元の Docker Compose 用）は、ダイジェストの無い `golang:1.27-alpine` なので変えない。手元に古いイメージが残っていると、古い Go でビルドする。`docker compose build --pull` で新しくなることを README に書く。
- 新しい検査は足さない。`govulncheck` のワークフローが、同じ種類の問題を見つける役目を持つ。

## 範囲の外

- GitHub Actions が無効で `govulncheck` が動いていないことは、#420 で扱う。
- 本番に効くのは、次のデプロイの後である。この変更ではデプロイしない。

## 確かめること

- go1.26.12 と go1.27.5 のそれぞれで、`govulncheck` が 0 件になる。
- `deploy/Dockerfile` の `api-build` の段がビルドでき、できた実行ファイルの Go の版が 1.27.5 である。
- `backend` のテストが、go1.26.12 と go1.27.5 の両方で通る。
