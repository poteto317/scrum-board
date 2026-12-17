# カード #335 AI に聞くからの起票で画像添付が失敗する（設計）

カード: 「AIに聞く からの起票時に画像添付が失敗する問題を修正する」。エラーは「チャット画像の添付にすべて失敗しました。アイテムは作成済みです。」。

## 原因（調査結果）

- 本番の Cloud Run サービス `scrum-board`（プロジェクト `scrum-board-prod`）に、環境変数 `ATTACHMENT_GCS_BUCKET` が無かった。サーバーは添付の保存先を持てず、`UnavailableBlobStorage` が使われる（変数が空のとき。変数があっても GCS クライアントの生成に失敗したときも同じ。この場合は `slog.Error` が出るが、画面の文言は同じ「設定されていません」のまま）。保存と取得は `ErrBlobStorageUnavailable` になり、API は 503（「添付ストレージが設定されていません。」）を返す。AI チャットの画像の複写（`from-ai-chat-images`）は、1 件も添付できていない段階でこのエラーが出たときだけ 503 で、1 件でも成功していれば 200 と `failed` を返す。直接のアップロードは常に 503。
- ログで確認した事実（Cloud Logging を `httpRequest.requestUrl:"from-ai-chat-images"` で絞り、2026-12-17 に過去 7 日分を取得）: 2026-12-13 12:13 の `POST /api/items/by-number/334/attachments/from-ai-chat-images` が 503（71 ms）。この件は、#334 を AI チャットから起票したときのもの（#335 の報告と同じ症状）。`gcloud storage buckets list` で、本番のバケットは SQL 取込用の 1 つだけだった。`gcloud run services describe` の環境変数の名前一覧に `ATTACHMENT_GCS_BUCKET` が無かった（値は表示していない）。
- AI チャットの経路に限らず、アイテムへの画像・ファイルの添付の保存と取得（削除は `UnavailableBlobStorage.Delete` が成功を返すので失敗しない）が、同じ原因で失敗する状態だった。コードの不具合ではなく、デプロイ設定の欠落（カード #173 の設計書は「環境変数を載せる変更は別カード」としていた）。
- 画面が原因を伝えなかった理由: フロントエンドが添付 API のエラーを捨てて、失敗件数だけを数えていた（`attachProposalChatImages` の `catch`）。

## 決めたこと

1. 本番の復旧（運用作業でコードの外。ユーザーの承認を得て 2026-12-18 に実施済み。実施したコマンドは `docs/verification.md` に残す）:
   - バケット `gs://scrum-board-prod-attachments` を asia-northeast1（`deploy-gcp.sh` の `GCP_REGION` の既定値と同じ）に作成（均一アクセス・公開アクセス防止）。
   - 実行 SA `scrum-board-runtime@…` に、そのバケットだけの `roles/storage.objectUser` を付与。
   - Cloud Run に `ATTACHMENT_GCS_BUCKET` を追加（`--update-env-vars`、新リビジョン 00012）。
   - 確認（`gcloud run revisions` の新リビジョンが 100% のトラフィックを受けた後）: 1×1 の PNG を、この作業中のカード #335 に添付 → 201、内容の取得 → 200、削除 → 204（添付は残していない）。
2. 再発防止（コード）:
   - `scripts/deploy-gcp.sh` が、バケット（既定 `${GCP_PROJECT}-attachments`、`ATTACHMENT_GCS_BUCKET` で上書き可）を無ければ作成し、実行 SA にバケット単位で権限を付け、環境変数ファイルに `ATTACHMENT_GCS_BUCKET` を書く。`--env-vars-file` は既存の環境変数を全部置き換えるので、書かないと次のデプロイで消える。
   - 既存のバケットは、公開防止・均一アクセスを満たさなければデプロイを止める。`describe` が「見つからない」以外（権限不足など）で失敗したときも、作成に進まず止める。
   - 上の配線（環境変数の書き出しと 2 つの関数の呼び出し）と、関数の分岐（`gcloud` をスタブにした検査）を確かめる `scripts/check-deploy-attachment-bucket.sh` を足し、CI の `deploy-guards` で実行する。
   - README の環境変数の表を更新する。
   - 前提: デプロイを実行する人に、バケットの作成と、バケットの IAM の設定の権限（`storage.buckets.get`、`storage.buckets.create`、`storage.buckets.setIamPolicy`。たとえば `roles/storage.admin`）が要る。無ければ、デプロイ前にバケットと権限を手で用意し、`ATTACHMENT_GCS_BUCKET` にその名前を渡す（既にあれば作成は飛ばす）。
3. 画面の文言: 添付 API が HTTP エラーを返し、本文に `message` があれば、ステータスを問わず（503 に限らない）、失敗の文言の前に出す。`message` は句点で終わる前提で、半角スペース 1 つで連結する（句点が無くても、そのままつなぐ）。例:「添付ストレージが設定されていません。 チャット画像の添付にすべて失敗しました。アイテムは作成済みです。」。説明が無い（通信エラーなど）ときは従来の文言のまま。一部だけ失敗（200 で `failed` が返る）ときも従来のまま。
4. バックエンドの Go のコードは変えない（503 の文言は既にある）。

## 範囲外

- 既存バケットの設定を直すこと（`deploy-gcp.sh` は、既存のバケットが公開防止・均一アクセスを満たさなければ止まる）。
- 古い添付の削除、孤児オブジェクトの扱い、保存期間、バージョニング（既定のオフのまま）は別カード。アイテムの削除でバケットのオブジェクトが残るかは未確認。
- 過去に失敗した添付の再実行（#334 の起票時のチャット画像は、チャットの履歴に残っているので、必要なら手で貼り直す）。
- バックアップ。
- 添付が全件失敗したときの自動リトライ。
