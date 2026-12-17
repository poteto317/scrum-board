# カード 337: Scheduler トークンの強度の検証と、失敗の制限・記録

## 背景

`X-Scheduler-Token` は、Cloud Scheduler が `/api/trash/purge`・`/api/sessions/purge`・`/api/ai-chat-images/purge`・`/api/recurring/run`・`/api/sprints/run-weekly`・`/api/archive/auto-archive` を呼ぶための共有の秘密。セッションを要らずにこのトークンだけで通る（`sessionExempt`）。現状は次のとおり。

- `schedulerTokenOK`（`scheduler_job_auth.go`）は定数時間比較だけをする。失敗の回数制限も監査ログもない。
- サーバーの起動時は、`SCHEDULER_JOB_TOKEN` の長さも形式も見ない（`wiring.go` は空白を除いて渡すだけ。空なら、トークンでの認証は無効で、管理者セッションだけが通る）。
- `ensure-*-scheduler.sh`（ゴミ箱・セッション・AI チャット画像・繰り返し・アーカイブの 5 本。週次スプリントの `/api/sprints/run-weekly` 用のスクリプトは無い）は、`require`（空でない）と、カンマを含まないことしか見ない。トークンは `--headers` に平文で渡り、Cloud Scheduler のジョブ設定に残る。
- `deploy-gcp.sh` は `require`（空でない）しか見ない。トークンは Secret Manager に載せるだけで、`--headers` は使わない。

以下、「スクリプト 6 本」は上の `ensure-*-scheduler.sh` 5 本と `deploy-gcp.sh`、「API 経路 6 本」は `sessionExempt` のジョブ用の 6 パスを指す。

弱いトークンを設定すると、nginx の `api_general`（10r/s、IP 単位）だけで総当たりができる。当たると、ゴミ箱の物理削除や、繰り返しルール・週次スプリントの強制実行を匿名で起こせる。

## 決めたこと

カードの「直し方」は、OIDC に替える案と、替えずに「32 文字以上の必須＋失敗の記録と制限」をする案の 2 つ。後者を選ぶ。理由: OIDC は、Cloud Scheduler 用のサービスアカウント、Cloud Run の呼び出し権限、JWT（`aud`・`email`）の検証コード、デプロイスクリプトの変更が要り、このカードの範囲を超える。後者で「弱いトークンで総当たりできる」の本体を塞げる。OIDC は別カードにする。

1. **起動時の検証。** `SCHEDULER_JOB_TOKEN`（前後の空白を除いたあと。`wiring.go` が渡す値と同じ）が空でなく、32 バイト未満（Go の `len`。文字数ではない）なら、サーバーは起動に失敗する（`run()` の先頭で、DB に触れる前に確かめる。エラーの文言に、トークンの値も長さも入れない）。空は従来どおり「トークンでの認証は無効（管理者セッションだけ）」で、起動を許す。
2. **失敗の制限。** 新しい `schedulerAttempts`（`LoginAttemptLimiter`。既存の `NewMemoryLoginAttemptLimiter` と同じしきい値で、15 分以内に 5 回の失敗で 15 分ロック。カウンターは API キー・ログイン・Basic と別）を `handler` に足す。テスト用のオプション `WithSchedulerAttemptLimiter` も足す（`WithAPIKeyAttemptLimiter` と同じ形）。キーは固定の `scheduler` と、クライアント IP（既存の `clientIP` をそのまま使う。信頼は、`deploy/nginx.conf` の real_ip 設定（`scripts/check-nginx-real-ip.sh` が固定している）に依存する。IPv6 は `rateLimitIPBucket` で /64 にまとまる）。既存の実装は「キー＋IP」と「IP のみ」の 2 つのカウンターを同時に数える。キーが固定なので、2 つは同じ回数になる。
   - 判定の順序: (a) `requireJSONContentType`（不正なら 4xx で返り、トークンの検査に進まない。数えない）→ (b) サーバーにトークンが設定されていない（空）: トークンでの認証は通らず、何も数えない（当てる秘密が無い）→ (c) `X-Scheduler-Token` を前後の空白を除いた値が空: 「無い」ものとして扱い、数えない（管理者セッションの呼び出しを妨げない）→ (d) IP が制限中: 照合をせずにトークンでの認証を通さず、`locked` を記録する → (e) 定数時間で照合し、一致しなければ失敗を 1 回数えて `failure` を記録する。一致すれば、「キー＋IP」の失敗を消す（IP のみのカウンターは、既存と同じく残す。そのため、成功を挟んでも、15 分以内に累計 5 回の失敗で制限される。キーが固定なので、`RecordSuccess` は、外から観測できる違いを生まない。既存のリミッターの使い方にそろえるためだけに呼ぶ）。
   - トークンでの認証が通らなかったら、従来どおり、管理者セッションの判定に進み、それも通らなければ 403（`msgForbidden`。通常の失敗と制限中で同じ応答）。管理者セッションがあれば通る。「制限の有無を外から見分けられない」のは、セッションの無い呼び出しについて。
3. **記録。** 失敗と制限中の拒否を、既存の監査イベント `auth.login` で記録する（`auth_method` は `scheduler_token`、`login_name` は固定の `scheduler`、`client_ip`、outcome は `failure` / `locked`。API キーの経路 `userFromAPIKey` が使っている語と同じ）。成功はリクエストごとには記録しない（API キーと同じ）。トークンの値は、ログにも応答にも出さない。
4. **スクリプト。** スクリプト 6 本は、共通の関数（新規 `scripts/lib/scheduler-token.sh` の `require_scheduler_token_strength`）で、32 バイト未満と、空白文字を含むトークンを、gcloud を呼ぶ前に拒否する。バイト数は、関数の中で `local LC_ALL=C` を設定してから `${#var}` で数える（`LC_ALL=C cmd` の接頭辞の形は、同じシェルの `${#var}` には効かない。macOS の bash 3.2 でも通る書き方にする）。Go と同じ数え方にそろえる（Go は前後の空白（Unicode の空白を含む）を除いてから数える。スクリプトは ASCII の空白文字（スペース・タブ・改行）を含むものを拒否する。U+3000 や U+00A0 のような ASCII 以外の空白が前後に付いて 32 バイト以上に見えるトークンは、スクリプトを通り、サーバー側の起動検査で止まる。最終の砦は Go の検査）。エラーの文言に、トークンの値は入れない。生成のしかた（`openssl rand -hex 32`）は README に書く。
   この関数は、各スクリプトの冒頭の `require` 群の直後（gcloud・docker・Secret Manager への書き込みより前）で呼ぶ。`deploy-gcp.sh` では `require SCHEDULER_JOB_TOKEN`（68 行目付近）の直後。後ろに置くと、弱いトークンが Secret Manager の `latest` に載ってから、新しいリビジョンが起動に失敗する順になる。
5. **検査スクリプト。** 新規 `scripts/check-scheduler-token-strength.sh` が、スクリプト 6 本を、31 バイトのトークンと、呼ばれたら失敗する gcloud のスタブつきで実行し、(a) 非ゼロで終わる、(b) gcloud が呼ばれない、(c) 32 バイトなら強度のエラーが出ない、(d) 空白を含むトークンを拒否する、(e) 文字数は 32 未満でバイト数は 32 以上のトークン（日本語を含む）は強度の検査を通る、を確かめる。(a) は非ゼロだけでは、他の `require` の失敗でも真になるので、強度のエラー文言（トークンの値を含まない固定の語）を探して確かめ、`deploy-gcp.sh` の他の必須の環境変数は、検査スクリプトがすべて設定する。CI の `deploy-guards`（`.github/workflows/secret-scan.yml`）に足す。
6. **文書。** `docs/openapi.yaml`（`components.securitySchemes.schedulerJobToken` の `description`。32 バイト以上必須・失敗の制限・403）、`SECURITY.md` に、Scheduler トークンの項（最小長・失敗の制限と記録・Cloud Scheduler のジョブ設定に平文で残る点とその前提・ローテーションの手順・失敗が続くと同じ送信元のジョブがすべて最大 15 分止まる点）を足す。`README.md` に、生成のしかたと、反映前に Secret Manager の値の長さを確かめる手順を足す。`.env.example` に `SCHEDULER_JOB_TOKEN` の記載があれば、32 バイト以上が必須（未満だと起動に失敗する）とコメントする。ローテーションの手順には、ジョブ 6 本（`ensure-*-scheduler.sh` が無い週次スプリントのジョブは、手動の `gcloud scheduler jobs update http` で）を、同じ作業でまとめて更新し、更新後に 6 本とも 2xx になることを確かめる、を書く。古いトークンのままのジョブが失敗を続けると、同じ送信元（Cloud Scheduler の共有 IP）の更新済みのジョブも最大 15 分止まるため。`docs/verification.md` に確認項目を足す。

## 本番への反映の注意

本番の Secret Manager のトークンが 32 バイト未満だと、この変更を入れた新しいリビジョンは起動に失敗する（旧リビジョンは動き続ける）。`deploy-gcp.sh` は、同じ検査で、デプロイの前に止まる。反映の前に、長さを確かめ、足りなければ新しい版を作ってから、`ensure-*-scheduler.sh` を実行し直す（このカードでは、本番の値に触れない）。

## 既知の制約・範囲外

- トークンは、Cloud Scheduler のジョブ設定（`--headers`）に平文で残る。`cloudscheduler.jobs.get` 権限があれば読める。OIDC への切り替え（別カード）までは、この権限を、デプロイを行う管理者だけに限る運用で受け入れる。SECURITY.md に書く。
- Cloud Scheduler の送信元は共有の IP で、キーは IP 単位なので、(1) ローテーション中に古いトークンのままのジョブ、(2) 第三者が同じ範囲から誤ったトークンを送る、のどちらでも、同じ送信元の正当なジョブが最大 15 分止まる。総当たりを止める代わりの副作用として受け入れ、SECURITY.md に書く。止まっても、15 分の自動の再試行（繰り返し）や、翌日のジョブで回復する。
- 失敗の制限は、プロセスごと（メモリ）。Cloud Run のインスタンスが複数だと、制限は、インスタンスごとになる（既存のログイン・API キーの制限と同じ）。
- 失敗の記録に、IP 以外の情報（ヘッダーの一部など）は載せない。
- 監査イベントへの成功の記録、Cloud Scheduler 側の OIDC、本番のトークンのローテーションは、範囲外。

## テスト

- サーバー起動: 31 バイト・32 バイト・前後に空白つきの 32 バイト・日本語を含み文字数は 32 未満だがバイト数は 32 以上のもの・空・未設定（`cmd/server`）。エラー文言に値が入らない。
- ハンドラー: ヘッダーなし・空白だけは数えない。Content-Type が不正なら数えない。一致しない 5 回で制限し、6 回目は正しいトークンでも 403。別の IP は影響を受けない。成功を挟んでも、IP のカウンターが残るので、累計 5 回で制限される。管理者セッションは、制限中も通る。トークンが空のサーバーは何も数えない。監査イベント（`failure` と `locked`）が出て、トークンの値を含まない。API 経路 6 本すべてで、同じ制限が効く。
- ハンドラーのテストに、同じ /64 の別の IPv6 アドレスで 6 回目が 403 になるケースを足す。
- 検証は `run()` の先頭（`cmd/server`）に置く。`WithSchedulerJobToken` の中には入れない（ハンドラーのテストが使う `HandlerTestSchedulerToken` は 28 バイトで、入れると全テストが落ちる）。
- スクリプト: 検査スクリプト（上記）。
