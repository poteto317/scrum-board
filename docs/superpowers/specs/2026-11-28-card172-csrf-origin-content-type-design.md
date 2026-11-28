# カード 172: 状態を変える API に Origin と Content-Type の検証を掛ける（設計）

- カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/172?project=1
- 種別: セキュリティ（中）

## 背景と問題

- Origin の検証（`requireAllowedOrigin`）を呼んでいるのは、ログイン（`auth_handler.go`）と定期ジョブ（`scheduler_job_auth.go` の `requireJobRunnerAuth`）だけ。
- Content-Type の検証は、その 2 か所の `requireJSONContentType`（415、本文 `{message}`）と、AI 系の 4 か所（refined・ai_chat・ai_project_chat_post・ai_credits）の `isJSONRequest`（415、本文 `{code: "unsupported_media_type", message}`）だけにある。
- 共通の `decode`（`http_transport.go`）は Content-Type を見ない。そのため `text/plain` のリクエストも JSON として受け付ける。`text/plain` の POST は、ブラウザがプリフライトなしで他のサイトから送れる「単純リクエスト」になる。
- CSRF の防御は、Cookie の `SameSite=Lax` だけに頼っている。次の 2 つの場合、利用者の作成・権限の変更・削除などを他のサイトから実行される余地がある。
  - 同じサイトの別サブドメイン（独自ドメインへ移したあと）。Lax は同じサイトからの要求に Cookie を付ける。
  - ブラウザが Basic の資格情報を覚えている場合。Basic は SameSite の対象外。

## 完了条件（カードより）

- 他のオリジンからの POST・PATCH・DELETE（PUT を含む）が拒否される。
- JSON 以外の Content-Type での更新が拒否される。
- 画面・MCP・定期ジョブは今までどおり動く。

## 方針

### 1. Origin の検証をミドルウェアで全ルートに掛ける

`handler.go` の `NewHandler` で、`withSessionAuth` の外側（セッションの評価より前）に `withOriginGuard` を挟む。

```text
GET / HEAD / OPTIONS            → そのまま通す
それ以外（POST・PUT・PATCH・DELETE など）:
  Origin ヘッダがある           → originAllowed（既存。PUBLIC_ORIGIN、未設定ならリクエストの origin と一致）でなければ 403
                                  （"null" も一致しないので 403）
  Origin ヘッダが無い           → Sec-Fetch-Site が "cross-site" か "same-site" なら 403
                                  それ以外（ヘッダが無い・"same-origin"・"none"）は通す
```

- 403 の本文は既存の `msgForbiddenOrigin`（「リクエスト元が不正です。」）を使う。
- `originAllowed` は、空でない Origin を引数で受け取り `PUBLIC_ORIGIN`（未設定ならリクエストの origin）と照合するだけの関数にする（SRP リファクタリングで「Origin が空なら許可」の分岐を外した）。Origin が無い場合の判断は、ミドルウェアの側で Sec-Fetch-Site を見て行う。
- Origin が無く Sec-Fetch-Site も無い要求は通す。curl・MCP（Node の `fetch` は Origin を付けない）・Cloud Scheduler が該当する。これらはブラウザではないので CSRF の対象にならない（CSRF は、ブラウザが利用者の資格情報を自動で付けることを悪用する攻撃）。今のブラウザは、状態を変える要求には Origin を付ける。Origin を付けない古いブラウザも、Sec-Fetch-Site を付けていれば同じサイト以外は拒否する。
- Sec-Fetch-Site が `same-site` の場合も拒否する。別サブドメインからの要求を止めるのがカードの主な目的なので。
- 順序: Origin の検証はセッションの評価とすべてのハンドラより前に動く。そのため状態を変える要求では、Origin の 403 がほかのすべての検証（401、415、各オペレーションの 400 など）より先に返る。ログインと定期ジョブの今の「415 → 403」の順は「403 → 415」に変わる（既存のテストは 2 つの条件を別々の要求で確かめているので通る）。

### 2. `decode` で `application/json` を必須にする

`decode` の先頭で `requireJSONContentType` を呼び、`application/json` 以外（`charset` などのパラメータは可。`mime.ParseMediaType` で判定）なら 415 と `msgUnsupportedContentType` を返す。

- `decode` を通るのは JSON の本文を読むハンドラだけなので、本文の無い要求（DELETE、`POST /api/items/{id}/restore`、`POST /api/auth/logout` など）は影響を受けない。これらは 1 の Origin の検証で守る。
- 例外は `POST /api/sprints/{id}/complete` で、`decodeCompleteSprintBody` は `ContentLength == 0` のときだけ本文を読み飛ばす。長さが不明（-1）で Content-Type も無い要求は 415 に変わるが、画面は `{}` を JSON で送り、MCP は本文があるときだけ JSON のヘッダを付けるので、実際には影響しない。
- AI 系の 4 か所の `isJSONRequest` は、`decode` より前で判定するので残す（`code` 付きの 415 のまま）。それ以外の JSON の API の 415 は `{message}` だけになる。
- 添付のアップロード（`attachment_handler.go`、multipart）は `decode` を使わないので影響を受けない。
- ログインと定期ジョブのハンドラ内の Origin の検証（`requireAllowedOrigin`）は削除し、Origin の判定は `withOriginGuard` の 1 か所にまとめる（SRP リファクタリング）。ログインの Content-Type の検証は `decode` に任せる。定期ジョブの 3 ルートは本文を読まず `decode` を通らないので、`requireJobRunnerAuth` の `requireJSONContentType` は残す。

### 3. 画面・MCP・定期ジョブが今までどおり動くこと

- 画面（Angular の HttpClient）: オブジェクトの本文には自動で `Content-Type: application/json` を付ける。添付は `FormData` で、`decode` を通らない。開発用のプロキシ（`frontend/proxy.conf.json`、Compose の `web-dev`）は Host を書き換えないので、Origin とリクエストの origin が一致する。Compose の既定の `web`（`frontend/nginx.conf`）は `proxy_set_header Host $host;` でポートが落ちる（`127.0.0.1:4200` → `127.0.0.1`）ため、`PUBLIC_ORIGIN` 未設定のローカルでは Origin `http://127.0.0.1:4200` と一致せず、画面からの更新がすべて 403 になる（ログインは今も同じ理由で 403 のはず）。`frontend/nginx.conf` を `proxy_set_header Host $http_host;` に変えてポートを残す。本番の `deploy/nginx.conf` も `$host` だが、`PUBLIC_ORIGIN` が必須なので影響しない。
- MCP（`mcp/src/http.ts`）: 本文があるときだけ `Content-Type: application/json` を付け、Origin は付けない。
- 定期ジョブ: Cloud Scheduler は JSON と `X-Scheduler-Token` を送り、Origin は付けない。

### 4. 文書

- `docs/api.md` と `docs/openapi.yaml` の冒頭（info の説明）に、共通の規則を書く。規則は次の 2 つ。
  - GET・HEAD・OPTIONS 以外は、Origin が `PUBLIC_ORIGIN`（未設定ならリクエストの origin）と一致しないと 403 になる。Origin が無く Sec-Fetch-Site が cross-site / same-site の場合も 403 になる。この 403 は、各オペレーションに書いた「エラーの順序」より先に判定する。
  - JSON の本文を受け取る API は、`Content-Type: application/json` でないと 415 になる。本文は `{message}`。AI 系の 4 か所（refined・ai_chat・ai_project_chat_post・ai_credits）だけは `{code: "unsupported_media_type", message}`。
- 各オペレーションの `responses` に 403・415 を足すことは、このカードではしない（64 本のルートすべてに機械的に足すことになる。共通の規則として冒頭に書く。L-974 への対応）。
- `SECURITY.md` の認証の表に、CSRF の防御の行を足す。あわせて、本番は `PUBLIC_ORIGIN` と一致する URL で開く必要があり、Cloud Run の別の形の URL（`*.asia-northeast1.run.app` と `*-an.a.run.app`）で開くとすべての更新が 403 になることを書く（ログインには今も同じ制約がある）。ローカルの Compose（`PUBLIC_ORIGIN` 未設定）では比較の相手が Host から組み立てた origin になり、127.0.0.1 だけで待ち受けて公開しないことが前提であることも書く。

## 影響範囲

- `backend/internal/kanban/csrf_origin.go`: `withOriginGuard` を追加する。
- `backend/internal/kanban/handler.go`: `NewHandler` でミドルウェアを挟む。
- `backend/internal/kanban/http_transport.go`: `decode` で Content-Type を確かめる。
- `backend/internal/kanban/auth_handler.go`・`scheduler_job_auth.go`: ハンドラ内の Origin の検証を外す（ログインは Content-Type の検証も外し、`decode` に任せる）。
- `frontend/nginx.conf`: `/api/` への `Host` を `$http_host` にする（ローカル Compose の `web` でポートを残す）。
- テスト:
  - 新しいテストファイル `csrf_origin_test.go`（既存のものがあれば追記）。
  - JSON の本文を Content-Type なしで送っている既存のテストは、ヘッダを付けるように直す（実装時に `go test` の失敗から洗い出す。実際には 0 件だった）。
  - `auth_handler_test.go` の `TestArchiveAutoArchiveRejectsInvalidContentTypeAndOrigin` は、新しいジョブのテストに含まれるので削除する。
- 文書: `docs/api.md`、`docs/openapi.yaml`、`SECURITY.md`。

## テスト

1. `withOriginGuard`（表形式）
   - GET は Origin が他のオリジンでも通る。
   - POST・PUT・PATCH・DELETE で Origin が他のオリジンなら 403。`"null"` も 403。一致すれば通る。
   - Origin が無く Sec-Fetch-Site が `cross-site` / `same-site` なら 403。`same-origin` / `none` / ヘッダ無しなら通る。
   - `PUBLIC_ORIGIN` を設定した場合は、それと一致する Origin だけが通る。
2. HTTP の層
   - 他のオリジンから `POST /api/users`（admin のセッション付き）を送ると 403 になり、利用者が作られない。
   - 他のオリジンから `DELETE /api/items/{id}` を送ると 403 になり、削除されない。
   - Origin の無い Basic の POST（MCP・curl 相当）は今までどおり通る。
   - 同じオリジンの POST は今までどおり通る。
   - 他のオリジンからの multipart の `POST /api/items/by-number/{n}/attachments` は 403 になり、添付が保存されない。
   - 他のオリジンからの `POST /api/auth/logout` は 403 になり、セッションが消えない。
3. `decode`
   - `Content-Type: text/plain` の JSON 本文で `POST /api/items` を送ると 415 になり、作られない。
   - `application/json; charset=utf-8` は通る。
   - 本文の無い DELETE は Content-Type が無くても通る（既存の `request` 系のヘルパーは必ず `Content-Type: application/json` を付けるので、テストの中でヘッダの無い要求を組み立てる）。
   - 添付のアップロード（multipart）は今までどおり通る（既存のテストで確かめる）。
4. ログインと定期ジョブ（ハンドラ内の Origin の検証を外したあとも同じ応答になること）
   - `TestLoginOriginAndContentTypeViaGuardAndDecode`: 別の Origin、Origin 無しで cross-site、別の Origin で text/plain はどれも 403。同じ Origin で text/plain・Content-Type 無しは 415。拒否したときに Cookie を出さない。正常なログインは 200。
   - `TestJobRunnerOriginAndContentType`: auto-archive・recurring/run・trash/purge で 403 / 415 / 正常、両方の条件が重なると 403 が先。
5. `PUBLIC_ORIGIN` 未設定のとき、自分の origin は通り、別の origin と、Host のポートが違う Origin は拒否する（`TestRequestFromAllowedOrigin`）。`TestStateChangingMethod` で GET・HEAD・OPTIONS が検証の対象外であることを固定する。
6. 既存のテストがすべて通ること。

## 決めたこと

- Origin が無く Sec-Fetch-Site も無い要求（curl・MCP・Cloud Scheduler）は通す。これらはブラウザではないので CSRF の対象外。
- Sec-Fetch-Site が `same-site` の要求も拒否する（別サブドメインからの要求を止めるため）。
- Content-Type の検証は `decode` に入れ、本文の無い要求には掛けない。本文の無い更新は Content-Type を問わず、Origin の検証で守る（カードの「JSON 以外の Content-Type の更新が拒否される」は、本文を JSON として読む更新に対する条件として満たす）。
- 別の形の URL で開いた利用者に出る 403 の文言は、このカードでは変えない（既存の「リクエスト元が不正です。」のまま。SECURITY.md に書く）。
- 各オペレーションの OpenAPI の `responses` には 403・415 を足さず、共通の規則として冒頭に書く。
- 状態を変える要求では、Origin の 403 がほかのすべての検証より先に返る（ログインと定期ジョブは「415 → 403」が「403 → 415」に変わる）。ハンドラ内の既存の呼び出しは、当初は二重の安全網として残す予定だったが、SRP リファクタリングで Origin の判定を `withOriginGuard` の 1 か所にまとめ、`requireAllowedOrigin` を削除した（login の Content-Type も `decode` に任せる。定期ジョブのルートは本文を読まず `decode` を通らないので、`requireJobRunnerAuth` の `requireJSONContentType` は残す）。
- AI 系 4 か所の `isJSONRequest`（`code` 付きの 415）は残す。

## 関連する知見

L-974（新しい拒否理由を OpenAPI に書く）、L-1150（Origin の検証の前提）、L-095（経路ごとに検証の厳しさが違う）、L-213（制限の前提を文書に書く）。
