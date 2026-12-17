# カード 338 設計: MCP が API キーで /api を呼べるようにする

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/338?project=1（セキュリティ[低]）

## 問題

MCP（`mcp/`）は `Authorization: Basic` だけを送る（`mcp/src/config.ts`、`http.ts`）。`X-Api-Key` や `Bearer sbk_…` を送る実装がない。`mcp/README.md` は `SCRUM_BOARD_AUTH_*` を「nginx のゲートウェイ Basic」と説明しているが、本番の `/api/` は、アプリの Cookie・API キー・アプリの Basic のどれかだけが有効で、エッジの Basic は通らない（SECURITY.md、L-1001）。

- README どおりにエッジの資格情報を設定した MCP は、本番の `/api` で 401 になり、Basic の失敗カウンター（5 回で IP ごとに 15 分ロック）を消費する。
- 動かすには、非推奨のアプリ Basic にユーザーの実パスワードを MCP の設定に置くことになり、失効できる API キー（#336 で、パスワード変更や無効化と一緒に失効する）が使えない。

## 決めたこと

1. **`SCRUM_BOARD_API_KEY` を足す。** 設定されていれば、MCP は全リクエストに `X-Api-Key: <キー>` を付ける（サーバーは `X-Api-Key` を優先して読む。`backend/internal/kanban/auth_middleware.go`）。`Authorization: Bearer` は使わない（ヘッダーが 1 つで済み、サーバー側で `sbk_` 接頭辞の有無に左右されない）。
2. **キーがあれば、`loadConfig` は Basic を作らない。** `SCRUM_BOARD_API_KEY` が設定されているとき、`SCRUM_BOARD_AUTH_USER` / `SCRUM_BOARD_AUTH_PASSWORD` が揃っていても `Authorization` は送らない。実パスワードを送らず、Basic の失敗カウンターを消費しないため（サーバーの認証順は Cookie → API キー → アプリ Basic で、キーが無効だと Basic に落ちる）。間違ったキーは、API キー用の別カウンター（キーの先頭と IP ごと。5 回で 15 分）を消費し、`auth.login`（`api_key`）として監査に載る。キーを打ち間違えたまま再起動を繰り返すと、その IP は一時的にロックされうる。README に 1 行書く。どちらを使っているかは README に書く。キーが空文字・空白だけなら、未設定として扱う（前後の空白は除く）。
3. **キーの形の検査。** 判定の順序は、base URL の検査（`invalid_base_url`）→ キーを `String.prototype.trim()` で整える → 空なら未設定（空文字・空白だけ）→ 表示できる ASCII（0x21〜0x7e）だけか（違えば `invalid_api_key`）→ 平文 HTTP の検査（`insecure_auth_transport`）。先頭と末尾の空白は除かれ、内部の空白・改行・制御文字・非 ASCII（`abc def` など）が入っていたら、起動時に `invalid_api_key` で止まる。`trim()` は NBSP なども除くが、残りが ASCII だけでなければ止まるので、サーバーの `strings.TrimSpace` との差は問題にならない。ヘッダーに載せられない値で、`fetch` が `network_error` に化けるのを防ぐ。エラーにキーの値を入れない（固定の文言）。接頭辞（`sbk_`）は要求しない（サーバーが決める形に依存しない）。副作用: 形が違うキーは起動時には止まらず、サーバーで `HTTP 401` になる（README に書く）。
4. **平文 HTTP の制約を、キーにも適用する。** キーが設定され、`SCRUM_BOARD_BASE_URL` が `http:` かつループバック以外なら、起動時に `insecure_auth_transport` で止まる（Basic と同じ。#107）。
5. **設定の形。** `Config` に `apiKey: string | null` を足す。`authHeader`（Basic）は残すが、キーがあるときは `null`（どちらか 1 つだけが送られることを、`loadConfig` で決める）。`http.ts` は、`authHeader` があれば `Authorization`、`apiKey` があれば `X-Api-Key` を付けるだけにする（`Config` を直接組み立てて両方を渡したときは、両方のヘッダーを送る。`loadConfig` はその組み合わせを作らない。`http.test.ts` に、この挙動を固定するケースを足す）。
6. **リダイレクトを追わない。** `http.ts` の `fetch` に `redirect: 'manual'` を付ける。3xx は、既存の失敗の形（`HTTP 3xx`、本文は返さない）で返る。Node の `fetch` は、別オリジンへのリダイレクトで `Authorization` は外すが、`X-Api-Key` のような独自ヘッダーは外さないので、キーを `X-Api-Key` で送る以上、`SCRUM_BOARD_BASE_URL` の先が 3xx を返す構成（設定ミス・乗っ取り）で、キーが別のホストへ送られる。Basic（`Authorization`）にも効く変更。`http.test.ts` に、fetch に `redirect: 'manual'` が渡ること、3xx が `HTTP 3xx` の失敗として返ることを固定する。README に「リダイレクトは追わない。`SCRUM_BOARD_BASE_URL` には最終の URL を書く」と書く。
7. **文書。** `mcp/README.md` の環境変数の表と本文を、実装に合わせる。次の 3 か所は、本番ではエッジの Basic が `/api` を通らないことと矛盾するので書き換える: 「ローカル受け入れは認証なしで足ります。本番 nginx 向けにだけ上記を設定してください。」、「`SCRUM_BOARD_AUTH_*` は nginx のゲートウェイ Basic … アプリの admin ログイン用パスワードとは別です。」、「Basic Auth が必要な場合は `env` に … を足します。」。内容: `SCRUM_BOARD_API_KEY`（本番の推奨）、`SCRUM_BOARD_AUTH_*` は「nginx のゲートウェイ Basic が `/api` も守る構成（ローカルの Compose など）か、アプリの Basic のとき」であり、本番の `/api` ではエッジの Basic は通らないこと、キーがあれば Basic は送らないこと、キーの作り方（キーはブラウザの設定画面で発行する。平文は発行時に 1 度だけ表示される。MCP からは発行も失効もできない）、設定例（`env` に `SCRUM_BOARD_API_KEY` を足す。値はダミー。設定ファイルをコミットしない旨を 1 行）、`HTTP 401` の切り分け（キーの誤り、失効（パスワード変更・無効化・全端末ログアウトで失効する、#336）、連続 5 回の失敗による 15 分のロックのいずれか。設定画面で新しいキーを発行して差し替える）、リダイレクトを追わないこと。`SECURITY.md` の認証の表（User API key の行）に、MCP がこのキーを使えることを足す。`docs/verification.md` に確認項目を足す。

## テスト（先に書く）

- `config.test.ts`: 後始末の配列 `keys` に `SCRUM_BOARD_API_KEY` を足す（足さないと、キーを設定したテストが後続のテストへ漏れる）。キーが設定されると `apiKey` が入り、`authHeader` は `null`（Basic が揃っていても）。前後の空白は除かれる。空・空白だけは未設定。空白・改行・非 ASCII を含むと `invalid_api_key`（エラーにキーの値が入らない）。`http:` の非ループバックで `insecure_auth_transport`、`https:` とループバックの `http:` は通る。`invalid_api_key` と `insecure_auth_transport` が同時に成り立つ設定では、`invalid_api_key` が先。キーなしの既存の挙動（Basic、`insecure_auth_transport`）は変わらない。
- `http.test.ts`: `apiKey` があると `X-Api-Key` が付き、`authHeader` が `null` なら `Authorization` は付かない。`apiKey` が `null` なら `X-Api-Key` は付かない。両方を渡すと、両方のヘッダーが付く。
- `tools.test.ts`（461 行目付近の fetch モックの形）に、`createHttpClient({ …, apiKey })` で組んだクライアントでツールを呼ぶと、fetch に `X-Api-Key` が渡り `Authorization` は渡らないことを固定するケースを 1 つ足す。`stdio-tools.test.ts` は、記録がヘッダーを持たないので使わない。
- 既存のテストで `Config` を直接組み立てている箇所（`http.test.ts` の 6 か所と `tools.test.ts` 461 行目）に `apiKey: null` を足す。型検査はテストに掛からない（tsconfig が `*.test.ts` を除外し、vitest は型を見ない）ので、足す理由は型ではなく、`undefined` が黙って通らないよう、挙動を固定するため。

## 範囲外

- `scripts/upload-coverage-record.mjs`（冒頭のコメント 9〜10 行目と、ルートの README の「カバレッジ」の節にある `SCRUM_BOARD_AUTH_*`）。別のクライアントで、別の資格情報（`SCRUM_BOARD_LOGIN_*`）を使う。必要なら別カード。
- MCP が `Authorization: Bearer sbk_…` を送る選択肢、キーのローテーションの自動化、サーバー側の変更。
- 本番での実際の挙動の確認（カードの「未確認の点」）。ここでは、ヘッダーが付くことと、サーバーが `X-Api-Key` を受け付けること（既存のバックエンドのテスト）を根拠にする。
