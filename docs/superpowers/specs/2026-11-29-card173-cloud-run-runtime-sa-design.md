# Cloud Run 専用ランタイムサービスアカウント（#173）設計

## 背景

カード #173:

> セキュリティ[中] Cloud Run が、専用ではない既定の Compute サービスアカウントで動いている
>
> `scripts/deploy-gcp.sh` の `gcloud run deploy` に `--service-account` の指定がない。実行時のサービスアカウントを指定しないと、プロジェクト番号-compute@developer.gserviceaccount.com を使い、それにシークレットの読み取りを付与している。
>
> **完了条件:** Cloud Run のサービスが専用のサービスアカウントで動き、そのアカウントに必要最小限のロールしか付いていない。

現状の `resolve_runtime_sa` は、サービス未作成・SA 未設定時に **既定の Compute SA** を返し、その SA に `secretAccessor` を付与する。`gcloud run deploy` 自体は `--service-account` を渡さないため、ランタイムは既定 Compute のままになりやすい。

## 決めたこと

`/feature` の設計確認は推奨案を自動採用（2026-11-29）。feature-spec 第 1・2 周の指摘を反映済み。

### スコープ

| 項目 | 決定 |
|--|--|
| 対象 | `scripts/deploy-gcp.sh`（ランタイム SA の確保・権限付与・deploy 時の指定）と、README への短い前提記載 |
| SA の識別子 | 既定メール: `${SERVICE_NAME}-runtime@${GCP_PROJECT}.iam.gserviceaccount.com`。account-id は `${SERVICE_NAME}-runtime` で、**6〜30 文字**（GCP 制約）。超過時はスクリプトがエラー終了し、`RUNTIME_SERVICE_ACCOUNT` で既存 SA メールを渡すよう案内する |
| 上書き | 環境変数 `RUNTIME_SERVICE_ACCOUNT`（メール全文、`@` 必須）。指定時は **作成しない**（describe で存在確認のみ。無ければ exit 1）。ロール付与は行う |
| 既定作成 | 上書き無しのときだけ `gcloud iam service-accounts create`（表示名: `Scrum Board Cloud Run runtime`） |
| deploy | **必ず** `gcloud run deploy ... --service-account="$RUNTIME_SA"` |
| 既定 Compute | **フォールバックしない** |
| 既存サービス | 次回デプロイで専用 SA に切り替わる。Compute 既定からの権限剥奪は **今回やらない** |
| 本番デプロイ | スクリプト変更が成果物。本番適用は検証手順として文書化するが、この PR で必須ではない |

### ランタイム SA に付ける権限（最小）

| 権限 | 付け方 | 必須 | 理由 |
|--|--|--|--|
| `roles/cloudsql.client` | プロジェクト IAM | 常に | Cloud SQL ソケット |
| `roles/secretmanager.secretAccessor` | 各シークレット IAM（既存ループ） | 常に（マウント対象すべて） | Secret Manager マウント |

GCS（`roles/storage.objectUser` 等）は **本カードでは付けない**（`ATTACHMENT_GCS_BUCKET` を Cloud Run に載せる変更とセットの別カード）。

**IAM の成否**

- 上記付与が非ゼロ終了したら **exit 1**（デプロイに進まない）
- 冪等は gcloud の既定挙動に任せ、メッセージ文字列の独自パースはしない

### actAs（デプロイ実行者）

`--service-account` デプロイに actAs は必要だが、**スクリプトは付与しない**（カード完了条件はランタイム SA 側の最小権限）。

1. デプロイ直前に必要なら、ドキュメント／stderr で `roles/iam.serviceAccountUser` の手動付与例を出す
2. actAs 不足で `gcloud run deploy` が失敗したら、その非ゼロで終了（追加の事前チェックは任意で、必須ではない）

### `resolve_runtime_sa` / `ensure_runtime_sa`

1. `RUNTIME_SERVICE_ACCOUNT` があれば検証して採用（作成スキップ）
2. なければ既定メールを組み立て、account-id 長を検証
3. `ensure_runtime_sa`: 存在確認 →（既定パスのみ）作成 → cloudsql.client → secretAccessor ループ
4. メールを返す。**Compute 既定は返さない**。既存サービスの describe で「今の SA」を優先する挙動はやめる

付与リストは `ensure_runtime_sa`（または隣接する 1 関数）に集約し、deploy 本体に散らさない。

### 検証（完了条件）

**デプロイ成功後**に限る:

1. `spec.template.spec.serviceAccountName` が専用 SA と一致
2. その SA にプロジェクト IAM で `roles/cloudsql.client`
3. マウント対象シークレットに `secretAccessor`

本プランの自動検証は **`bash -n scripts/deploy-gcp.sh` のみ**（追加のシェルユニットは別カード）。

### ログ

失敗メッセージや gcloud 出力の転送で、シークレットの **値**・`AUTH_PASSWORD` 等を stderr／stdout に出さない（既存どおり）。シークレット **ID**（名前）の表示は可。

### やらないこと

- 既定 Compute SA からの権限剥奪
- Terraform への全面移行
- Artifact Registry push 用 SA の分離
- GCS バケット IAM 付与、`ATTACHMENT_GCS_BUCKET` を Cloud Run env に載せる変更
- デプロイ実行者への actAs の自動付与
- IAM 冪等のための gcloud 出力パース
- `--no-allow-unauthenticated` など別セキュリティ項目

## 受け入れ条件

1. `deploy-gcp.sh` が専用ランタイム SA を用意（既定パスでは無ければ作成）し、最小ロールを付与する
2. `gcloud run deploy` に `--service-account` でその SA を渡す
3. サービス未作成・SA 未設定でも既定 Compute SA を使わない
4. README またはスクリプト先頭コメントに、SA 名・必要ロール・actAs・`RUNTIME_SERVICE_ACCOUNT` / account-id 制約を短く記載する

## 知見（手順 4）

- 秘密をログに出さない（既存どおり）
- 必須 IAM 失敗は exit 1
- 付与対象の一覧は 1 関数に集約（散在する「台帳」の足し忘れ防止。DB の L-1213 と同型の注意）
