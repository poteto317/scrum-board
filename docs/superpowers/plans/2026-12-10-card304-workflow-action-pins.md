# 実装プラン: #304 coverage-upload ピンと検査走査拡大

設計: `docs/superpowers/specs/2026-12-10-card304-workflow-action-pins-design.md`

## Task 1 — coverage-upload.yml
- [ ] `actions/checkout@v4` → `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1` + `with: persist-credentials: false`
- [ ] `actions/setup-go@v5` → `actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0`（既存 with は維持）

## Task 2 — check-workflow-action-pins.sh 既定走査
- [ ] `DEFAULT_WORKFLOW_PIN_FILES` 固定配列をやめ、`$ROOT/.github/workflows/` の `*.yml` / `*.yaml` を列挙（0 件は fail）
- [ ] 列挙は `nullglob`（または `find`）で行い、未マッチ glob がリテラル文字列として残らないようにする
- [ ] ヘッダコメントを自動走査方針に更新
- [ ] `WORKFLOW_ACTION_PINS_FILE` / `apply_workflow_rules`（secret-scan・dependency-vuln）は維持

## Task 3 — --selftest
- [ ] coverage-upload 相当の正例フィクスチャを追加して `check_file`
- [ ] 既存負例（mutable / persist 欠落 / step 直下 / 2nd checkout）を維持

## Task 4 — 検証
- [ ] `./scripts/check-workflow-action-pins.sh`
- [ ] `./scripts/check-workflow-action-pins.sh --selftest`
- [ ] `WORKFLOW_ACTION_PINS_FILE=.github/workflows/coverage-upload.yml ./scripts/check-workflow-action-pins.sh`

## 対象外
- アップロードロジック変更、他 WF の SHA バンプ
