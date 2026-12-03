# #281 プラン

1. `scripts/parse-go-cover-total.mjs` + `scripts/parse-go-cover-total.test.mjs`: `total: (statements) XX.X%` をパース。不正行は throw。
2. `scripts/upload-coverage-record.mjs`:
   - flags: `--base-url` `--project-id` `--percent` | `--from-go-cover` `--branch` `--commit` `--note` `--login-name` `--password` `--basic-user` `--basic-password`
   - login JSON → cookie → POST coverage（JSON Content-Type）。必須欠落・平文リモート+Basic は非0。
   - `--help`。
3. `.github/workflows/coverage-upload.yml`: setup-go、`cd backend && go test ./internal/kanban/ -coverprofile=coverage.out`、secrets 揃い時のみ upload（`GITHUB_REF_NAME` / `GITHUB_SHA`）。
4. ルート README に「Coverage upload」1 段落（env / secrets 名）。

## 検証
`node --test scripts/parse-go-cover-total.test.mjs`。`node scripts/upload-coverage-record.mjs --help`。
