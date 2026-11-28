# Cloud Run 専用ランタイム SA（#173）実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `deploy-gcp.sh` が専用ランタイム SA を用意し、`--service-account` で Cloud Run に載せ、既定 Compute SA を使わない。

**Architecture:** `resolve_runtime_sa` を置き換え、`ensure_runtime_sa` で作成＋ `cloudsql.client` 付与＋**マウント対象シークレットへの `secretAccessor` 付与（ループを ensure 内に移す）**。deploy に `--service-account` を追加。GCS IAM・actAs 自動付与はしない。

**Tech Stack:** bash, gcloud

**Design:** `docs/superpowers/specs/2026-11-29-card173-cloud-run-runtime-sa-design.md`

**Lessons:** 秘密の値をログに出さない / 必須 IAM 失敗は exit 1 / 付与は 1 関数に集約

---

### Task 1: ランタイム SA の解決・確保・権限付与

**Files:**
- Modify: `scripts/deploy-gcp.sh`（`resolve_runtime_sa` 付近〜シークレット accessor 付与）

- [x] **Step 1:** `RUNTIME_SERVICE_ACCOUNT`（任意）をドキュメント化するコメントをスクリプト先頭または関数上に追加

- [x] **Step 2:** `resolve_runtime_sa` を書き換え
  - 上書きがあれば `@` 検証のうえそのメール（作成しない）
  - なければ `${SERVICE_NAME}-runtime@${GCP_PROJECT}.iam.gserviceaccount.com`
  - account-id（`@` 前）が 6〜30 文字でなければ exit 1し、stderr に `RUNTIME_SERVICE_ACCOUNT` で既存 SA メールを渡す案内を出す（秘密の値は出さない）
  - Compute 既定へのフォールバックと、describe 優先の分岐を削除

- [x] **Step 3:** `ensure_runtime_sa <email> <allow_create>` を追加（**返り値なし**。メールを返すのは `resolve_runtime_sa` のみ。cloudsql.client と secretAccessor の付与をこの関数に集約）
  - シークレット ID 一覧は **グローバル**（既存の `REQ_SECRET_ID` / `OPT_SECRET_ID`）を参照する。第2引数は `allow_create`（0|1）のみ（シークレット配列は渡さない）
  - `gcloud iam service-accounts describe` 失敗（不存在以外のエラー含む）→ exit 1。上書き SA で不存在 → exit 1
  - 既定パスで不存在 → `create`（display-name: `Scrum Board Cloud Run runtime`）。create 失敗 → exit 1
  - `gcloud projects add-iam-policy-binding` で `roles/cloudsql.client`。非ゼロなら exit 1
  - 既存のシークレット accessor ループを **ensure 内へ移す**。bash 3.2 + `set -u` のため、空の `OPT_SECRET_ID` は現行 L270–274 と同様に `ACCESSOR_SECRETS=("${REQ_SECRET_ID[@]}")` してから条件付き append。各 binding 非ゼロ → exit 1
  - stderr／echo にシークレット **値**を出さない（ID・SA メールは可）
  - メイン側の accessor ループと `==> Granting secretAccessor…` 行は削除または ensure 内の 1 行に移す（二重ログ禁止）

- [x] **Step 4:** メイン流れで `RUNTIME_SA="$(resolve_runtime_sa)"` の直後に `ensure_runtime_sa "$RUNTIME_SA"`（シークレット ensure_secret の **後**、deploy の **前**）

---

### Task 2: deploy に `--service-account` を渡す

**Files:**
- Modify: `scripts/deploy-gcp.sh`（`gcloud run deploy`）

- [x] **Step 1:** `gcloud run deploy` に `--service-account="$RUNTIME_SA"` を追加

- [x] **Step 2:** actAs 不足時は gcloud の失敗に任せ、stderr に手動付与の短い例をコメントまたは失敗時メッセージで案内（値は出さない）

---

### Task 3: README と検証

**Files:**
- Modify: `README.md`（デプロイ／GCP 節があれば短く追記。無ければスクリプト先頭コメントで足りるなら README は最小）

- [x] **Step 1:** 専用 SA 名・`RUNTIME_SERVICE_ACCOUNT`・**account-id 6〜30**・必要ロール（cloudsql.client / secretAccessor）・actAs は手動、を短く記載

- [x] **Step 2:** README またはスクリプトコメントに、**デプロイ後検証**のコマンド例を追記（本番デプロイは必須ではない）
  - `gcloud run services describe … --format='value(spec.template.spec.serviceAccountName)'`
  - プロジェクト IAM で当該 SA の `roles/cloudsql.client`
  - 各シークレットの IAM で `secretAccessor`

- [x] **Step 3:** `bash -n scripts/deploy-gcp.sh` を実行して通す

- [x] **Step 4:** 設計の受け入れ 1–4 を目視でチェックリスト確認

---

## やらない（設計どおり）

- GCS バケット IAM、Compute 既定からの権限剥奪、actAs 自動付与、IAM 出力パース、本番必須デプロイ
