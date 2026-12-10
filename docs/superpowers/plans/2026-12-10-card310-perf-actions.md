# #310 perf Actions — 実装プラン

設計: `docs/superpowers/specs/2026-12-10-card310-perf-actions-design.md`

## タスク

### 1. measure スクリプト

- [x] `scripts/measure-perf-record.mjs`
  - login（upload-auth）
  - 既定 path: `/api/board/meta` と `/api/board?projectId={id}`（`--paths` 上書き）
  - 各 5 回 GET、全体時間の中央値 → `medianMs` 整数。`ttfbMs` なし
  - body: label `ci weekly perf YYYY-MM-DD`、source `github-actions`、note に workflow/run
  - `--out file.json`（必須に近い）。stdout にも JSON を出してよい
- [x] `medianInt` / `buildPerfRecordBody` を export + `measure-perf-record.test.mjs`

### 2. ワークフロー

- [x] `.github/workflows/perf-upload.yml`
  - cron `0 15 * * 1` + `workflow_dispatch`
  - skip: BASE_URL / LOGIN_NAME / LOGIN_PASSWORD / (PERF\|\|COVERAGE)_PROJECT_ID 空 → exit 0
  - `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1` + `persist-credentials: false`
  - measure → `node scripts/upload-perf-record.mjs --file …`
  - 手順コメント（vars/secrets 名）
- [x] `./scripts/check-workflow-action-pins.sh`

## コミット

1. measure スクリプト + テスト
2. workflow YAML
