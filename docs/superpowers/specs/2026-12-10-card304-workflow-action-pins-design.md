# 設計: #304 coverage-upload Action ピンと検査の全 WF 走査

## 背景

`.github/workflows/coverage-upload.yml` が `actions/checkout@v4` / `actions/setup-go@v5` の可変タグのまま、`persist-credentials: false` も無い。ジョブには本番シークレットが渡る。`scripts/check-workflow-action-pins.sh` の既定対象が `secret-scan.yml` と `dependency-vuln.yml` の固定配列のみのため、新規 WF が CI 検証を素通りする。

## 受け入れ条件

1. coverage-upload.yml の全 `uses` が 40 桁 SHA で固定され、checkout に `persist-credentials: false` がある。
2. `./scripts/check-workflow-action-pins.sh` と `--selftest` が coverage-upload を含めて通る。
3. 既定検査が `.github/workflows/*.{yml,yaml}` を自動走査し、新規未ピン WF を検知できる。

## 決めたこと

- ピン SHA は **dependency-vuln.yml と同一**（他 pinned WF と揃える）。
  - `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1` # v7.0.1
  - `actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5` # v7.1.0（dependency-vuln と同 SHA。コメントは実タグに合わせる）
- checkout の `persist-credentials: false` は **そのステップの `with:` 内**（既存 awk 検査と一致）。
- 検査スクリプトの既定は固定配列をやめ、`$ROOT/.github/workflows/` の `*.yml` / `*.yaml` を列挙。0 件なら fail。`WORKFLOW_ACTION_PINS_FILE` 上書きは維持。
- `apply_workflow_rules` の secret-scan / dependency-vuln 固有ルールは維持。coverage-upload 専用の uses 件数ハードコードは入れない（共通の SHA + persist 検査に任せる）。
- `--selftest` に coverage-upload 相当の正例を追加し、既存負例は維持する。

## 対象外

- coverage アップロードロジック・ジョブ構成の変更
- 他 WF のピン SHA のバンプ
- 新規サードパーティ Action の導入
