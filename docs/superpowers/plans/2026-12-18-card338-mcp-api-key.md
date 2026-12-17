# カード 338 実装プラン: MCP が API キーで /api を呼べるようにする

設計書: `docs/superpowers/specs/2026-12-18-card338-mcp-api-key-design.md`。気をつける知見: L-017（秘密をエラー・ログに出さない）、L-1325（リダイレクトで資格情報が別ホストへ）、L-1001（エッジの Basic とアプリの資格情報を混ぜない）、L-7883（「付かない」ことのテストは、付く場合と対で書き、呼び出しの引数を直接見る）。

検証コマンド: `cd mcp && npm test`（vitest）、`npm run build`（tsc）。バックエンド・フロントは変更しない。ベースライン: Task 0 で、変更前の `npm test` の結果（件数）を控える。

## Task 0: ベースライン

- [ ] `cd mcp && npm test` を実行し、通ることと件数を控える（変更前）。

## Task 1: テストを先に書く（失敗することを確認する）

- [ ] `mcp/src/config.test.ts`: `keys` 配列に `SCRUM_BOARD_API_KEY` を足し、`beforeEach` でも `keys` を消す（実行するシェルに `SCRUM_BOARD_API_KEY` があっても、既存の Basic のケースが落ちないように）。ケース: (a) キーを設定すると `apiKey` が入り、`authHeader` は `null`（Basic が揃っていても）。(b) 前後の空白（改行を含む）は除かれる。(c) 空文字・空白だけは未設定（`apiKey` が `null`。Basic が揃っていれば Basic が使われる）。空白だけのキー + `http://evil.example` では例外なし（`apiKey` は `null`）。空白だけのキー + Basic + `http:` の非ループバックでは、Basic 由来の `insecure_auth_transport`。(d) 内部に空白（`abc def`）、改行、タブ（`ab\tcd`）、NUL（`ab\x00cd`）、DEL（`ab\x7fcd`）、非 ASCII を含むと `invalid_api_key`。受理するケースとして、境界の `!` と `~` を含むキー（`sbk_!~Az09`）。エラーは `toThrowError(new Error('invalid_api_key'))` のように `message` を完全一致で固定する（`toThrow('…')` は部分一致で、値を付けても通る）。(e) `http:` の非ループバックで、`message` が完全に `insecure_auth_transport`（キーの値を含まない）。`https:` とループバックの `http:`（`127.0.0.1`・`localhost`・`[::1]`）は通る。(f) `invalid_api_key` と `insecure_auth_transport` が同時に成り立つ設定（`abc def` + `http://evil.example`）では `invalid_api_key`。(g) 不正な base URL（`file:///x`）+ 不正なキー（`abc def`）では `invalid_base_url`。(h) キーなしの既存の挙動は変わらない（既存のケースがそのまま通る）。
- [ ] `mcp/src/http.test.ts`: `createHttpClient` の既存の `Config` の組み立て 6 か所に `apiKey: null` を足す（`undefined` が黙って通らないよう、挙動を固定するため）。ケース: (a) `apiKey` があると、ヘッダー全体が `{ 'X-Api-Key': … }` と等しい（`authHeader` が `null` なら `Authorization` は付かない）。(b) `apiKey` が `null` なら、ヘッダーのキーを小文字にした配列に `x-api-key` が含まれない（大文字小文字違いの付け方を見落とさない）。(c) 両方を渡すと両方が付く。(d) fetch の第 2 引数に `redirect: 'manual'` が入る（`fetchMock.mock.calls[0]![1] as RequestInit` から読む）。(e) 3xx（301・302・307・308。`new Response(null, { status: 301, headers: { location: 'https://evil.example/' } })` で作る）が `{ ok: false, status, reason: 'HTTP 30x' }` で返り、本文は返さない。
- [ ] `mcp/src/tools.test.ts`: 461 行目付近の `createHttpClient({ … authHeader: null })` に `apiKey: null` を足す。ケース: `createHttpClient({ baseUrl, authHeader: null, apiKey: 'test-key-value' })` で組んだクライアントで `create_item` を呼ぶと、fetch の 2 回の呼び出し（`/api/board/meta` と `/api/items`）のどちらにも `X-Api-Key: test-key-value` が付き、`Authorization` は付かない（ヘッダーのキーを小文字にした配列に `authorization` が含まれないことで確かめ、`X-Api-Key` 側はヘッダー全体を固定する）。
- [ ] `npm test` を実行し、新しいケースが失敗する（`apiKey` が無い・`redirect` が無い）ことを確認する。

## Task 2: 実装

- [ ] `mcp/src/config.ts`: `Config` に `apiKey: string | null`。`loadConfig` の順序は、base URL の検査 → `env.SCRUM_BOARD_API_KEY?.trim()` → 空なら `null` → `/^[\x21-\x7e]+$/` に合わなければ `invalid_api_key` → キーが非 `null` で `http:` かつ非ループバックなら `insecure_auth_transport` → キーがなければ従来の Basic（キーがあれば `authHeader` は `null`）。Basic の `insecure_auth_transport` の検査は、キーがないときだけ従来どおり。
- [ ] `mcp/src/http.ts`: `config.apiKey` があれば `headers['X-Api-Key'] = config.apiKey`。`fetch` の第 2 引数に `redirect: 'manual'`。他は変えない（3xx は既存の `status < 200 || >= 300` の失敗に入る）。
- [ ] `npm test` と `npm run build` が通る。

## Task 3: 文書

- [ ] `mcp/README.md`: 設計書の「決めたこと」7 のとおり。L30 の「平文 HTTP の制約」は、「ユーザーとパスワードの両方を設定するとき」だけの書き方なので、「キーまたは Basic の資格情報を送るとき」に直し、`insecure_auth_transport` と `invalid_api_key` の両方を書く。環境変数の表に `SCRUM_BOARD_API_KEY`（本番の推奨）を足し、`SCRUM_BOARD_AUTH_*` の説明を実態（本番の `/api` ではエッジの Basic は通らない。アプリの Basic か、nginx が `/api` も守るローカルの構成向け。キーがあれば Basic は送らない）に直す。古い 3 か所を書き換える。設定例の JSON に `SCRUM_BOARD_API_KEY`（ダミー）を足す。`HTTP 401` の切り分け、リダイレクトを追わないこと、キーの作り方（ブラウザの設定画面）、間違いが続くと IP 単位で 15 分ロックされうること。
- [ ] `SECURITY.md`: 認証の表の「User API key」の行に、MCP（`mcp/`）が `SCRUM_BOARD_API_KEY` で `X-Api-Key` を送れること、キーがあれば Basic は送らないこと、MCP はリダイレクトを追わないことを 1 文で足す。
- [ ] `docs/verification.md`: 確認項目（キーあり・なし・Basic のみ、`invalid_api_key`・`insecure_auth_transport`、リダイレクトの扱い、`HTTP 401` の切り分け、本番での実際の挙動は未確認であること）。

## Task 4: 検証

- [ ] `cd mcp && npm test && npm run build`（変更前の件数に、追加したケースの分が増えていること）。
- [ ] 変異で、テストが落ちることを確認する（確認したら戻す）: 判定順序の入れ替え（平文 HTTP の検査を `trim()` より前に移す、`invalid_api_key` と `insecure_auth_transport` の入れ替え、base URL の検査をキーの検査の後ろへ）、ASCII の範囲の緩和（`\x20-\x7e`、`\x21-\x7f`）、`insecure_auth_transport` の文言へのキーの混入、`X-Api-Key` を付ける行の削除、`redirect: 'manual'` の削除、キーがあるのに `authHeader` を作る変更、`insecure_auth_transport` の検査をキーに適用しない変更、`trim()` の削除、ASCII 検査の削除、エラー文言にキーを含める変更。
- [ ] 本物の Node の `fetch` が `redirect: 'manual'` で 3xx をそのまま返すことを、一度だけ確かめる（`node -e` で localhost の 302 サーバーを立て、`fetch(url, { redirect: 'manual' })` の `status` が 302 であることを見る。モックでは確かめられない）。あわせて、同じ `node` の確認で、ローカルの 2 つのサーバー（A が B へ 302、B は受けた要求の数だけ数える）を立て、`npm run build` 後の `dist` の `createHttpClient({ baseUrl: A, authHeader: null, apiKey: 'dummy-key' })` で呼び、結果が `HTTP 302` で、B への要求が 0 件であることを確かめる（出力にキーの値は出さない）。
- [ ] `git diff` に `mcp/dist/` が入っていないこと（`dist` は追跡外か確認する）。
