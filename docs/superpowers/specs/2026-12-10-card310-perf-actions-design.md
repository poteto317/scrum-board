# #310 パフォーマンス計測の GitHub Actions 定期投稿

- 親: #299 スコープ外
- 日付: 2026-12-10

## 背景

`/api/perf-records` と upload スクリプトはあるが、週次速度計測を Actions から自動投稿する WF が無い。

## 決めたこと

| 項目 | 決定 |
| --- | --- |
| 成果物 | (1) `scripts/measure-perf-record.mjs` がログイン済み GET を繰り返し、`record.json` 形を stdout/ファイルへ出す (2) `.github/workflows/perf-upload.yml` が計測→`upload-perf-record.mjs` |
| トリガ | `schedule` 週次（`0 15 * * 1` = 月曜 15:00 UTC）+ `workflow_dispatch` |
| 対象 URL | `SCRUM_BOARD_BASE_URL`（本番／ホステッド）。ローカル専用にしない |
| 計測パス | 既定: `/api/board/meta` と `/api/board?projectId={id}`（GET）。`--paths` で上書き可 |
| 試行 | 各 path **5 回**。`medianMs` = 中央値（整数 ms）。`ttfbMs` は出さない（fetch 全体時間のみ） |
| 認証 | coverage-upload と同型 env（login + 任意 Basic） |
| skip | **BASE_URL / LOGIN_NAME / LOGIN_PASSWORD / (PERF_PROJECT_ID\|\|COVERAGE_PROJECT_ID)** のいずれか空なら **exit 0**（coverage-upload.yml と同型。secrets だけ見ない） |
| プロジェクト | `PERF_PROJECT_ID` または `COVERAGE_PROJECT_ID`（vars） |
| label | `ci weekly perf {YYYY-MM-DD}`（UTC 日付） |
| source | `github-actions` |
| note | `workflow ${GITHUB_WORKFLOW} run ${GITHUB_RUN_ID}` |
| Action pin | `actions/checkout@3d3c42e5… # v7.0.1`、`persist-credentials: false` |
| テスト | measure の中央値・JSON 形の node:test。pin 検査が新 WF を通す |

## 非目標

- ブラウザ実測・Lighthouse
- p95 / bytes / gzip の計測
- 複数プロジェクト一括
- 失敗時の Issue 起票

## 受け入れ

- WF が schedule + dispatch を持つ
- BASE_URL / LOGIN_NAME / LOGIN_PASSWORD / project id（PERF または COVERAGE）欠落なら skip exit 0
- 設定済みなら measure → upload まで動く手順が WF コメントにある
- `check-workflow-action-pins.sh` が緑
