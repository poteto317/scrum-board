# カード #335 添付ストレージの設定と原因の表示（プラン）

設計: `docs/superpowers/specs/2026-12-18-card335-attachment-bucket-design.md`

設計とプランのレビュー（各 2 周）は `.claude/dev-flow/review-log.md` に記録する。

## Task 1: 本番の復旧（運用作業。コードの外。実施済み）

- [x] バケット作成、実行 SA へのバケット単位の権限付与、Cloud Run の環境変数追加。
- [x] 本番で小さな PNG を添付 → 内容取得 → 削除し、201・200・204 を確認。

## Task 2: 画面にサーバーの説明を出す（テスト先行）

- [x] `project-ai-proposal-chat-images.spec.ts`（新規）に、何も添付しない・一部失敗（理由なし）・HTTP エラーで全件失敗（サーバーの `message` が `reason` に入る）・通信エラーや `message` なしで `reason` なし、を足す。
- [x] `api-error.spec.ts` に `serverErrorMessage`（サーバーの `message`、無い・空・通信エラー・通常の Error は undefined）、`project-ai-proposal-rules.spec.ts` に `attachImagesFailureMessage` の理由つき・理由なしの文言、`project-ai-proposal-card.spec.ts` に 503 の拒否で理由が文言に入ることを足す。実装前に失敗することを確認。
- [x] `api-error.ts` に `serverErrorMessage`、`attachProposalChatImages` が `{ failed, reason? }` を返す、`attachImagesFailureMessage` が理由を受ける、カードが理由を渡す。

## Task 3: デプロイの再発防止

- [x] `deploy-gcp.sh` に `ensure_attachment_bucket`、`ATTACHMENT_GCS_BUCKET` の環境変数ファイルへの書き出しを足す。
- [x] `check-deploy-attachment-bucket.sh` を足す。配線の検査（環境変数の書き出しと 2 つの関数の呼び出し）に加え、`gcloud` をスタブにして、`ensure_attachment_bucket` の分岐（既存で準拠 → 作成しない、既存で非準拠（公開防止だけ・均一アクセスだけ・両方）→ 停止、NOT_FOUND → 作成し引数も確認、権限エラー（文中に 404 を含む場合も）→ 作成せず停止、作成の失敗 → 停止）と `grant_attachment_bucket_access` の対象を確かめる（`set -euo pipefail` の別プロセスで実行し、停止の理由の文言も確認する。作成・権限付与が失敗する経路も含む）。スタブの文言は、本番のバケットと存在しない名前の `describe` の実際の出力に合わせた。書き出し・呼び出し・権限名・NOT_FOUND 判定・公開防止・均一アクセス・location の確認を壊すと失敗することを、変異で確認済み。CI の `deploy-guards` に足す。README の環境変数の表と、デプロイの検査スクリプトの列挙（対象と実行コマンドの両方）を更新する。
- [x] `docs/verification.md` に、添付ストレージの設定、実施した gcloud コマンド（バケット作成・バケット単位の権限付与・`--update-env-vars`）、確認手順（#335）を足す。

## Task 4: 検証

- [x] `cd frontend && npm test -- --watch=false && npm run build` が通る。
- [ ] ルートで `bash -n scripts/deploy-gcp.sh`、`scripts/check-deploy-attachment-bucket.sh`、既存の `scripts/check-deploy-*.sh` が通る。
- 次のデプロイで環境変数が消えないこと: `deploy-gcp.sh` の実行は本番の変更なのでこのカードでは行わない。契約検査（書き出し）と、スタブでの 2 回目相当の分岐（既存で準拠 → 作成を飛ばして権限付与へ）で代える。本番の現状（バケット・権限・環境変数）は、読み取りだけの `gcloud storage buckets describe` と `gcloud run services describe` で `docs/verification.md` に記録する手順にする（Task 1 の根拠）。デプロイ実行者に `storage.buckets.get/create/setIamPolicy` が要ることも、そこに 1 行書く。
