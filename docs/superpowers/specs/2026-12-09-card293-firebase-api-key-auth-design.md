# #293 パスワード認証を Basic から Firebase + API キーへ

## 背景

現状は次の 2 層が並立する。

1. **Edge Basic**（nginx `AUTH_USER` / `AUTH_PASSWORD`）— HTML 入口の共有ゲート
2. **App Basic**（`Authorization: Basic` → `users.login_name` + bcrypt）— Cookie 無しの MCP / agent / curl

ブラウザ本線は既に `POST /api/auth/login` → `sb_session` Cookie。カード要件は (a) ユーザー ID・パスワード入力（Firebase Auth）(b) API はユーザーごとの API キー。

## 決めたこと（MVP）

| 項目 | 決定 |
| --- | --- |
| スコープ | **並行稼働 MVP**。Edge Basic は残す。App Basic は非推奨だが当面受理。最終削除は別カード |
| ブラウザログイン | Firebase Authentication（Email/Password）。FE で ID トークン取得 → `POST /api/auth/firebase` で自前 `sb_session` 発行 |
| 既存 login | `POST /api/auth/login`（loginName/password）は MVP 期間残す（移行・緊急用）。ログイン UI の主経路は Firebase（email + password） |
| API 機械アクセス | ユーザーごと API キー。ヘッダは下記「受理順」 |
| キー保管 | DB はハッシュのみ（平文は発行時 1 回表示）。プレフィックスで一覧識別 |
| 権限 | キーは紐づく `users` 行のロール・disabled を継承。スコープ細分化はしない |
| COOKIE_ONLY | セッション再発行相当・`logout-all`・`change-password`・**api-keys CRUD** は Cookie 必須（API キー不可）。既存 Basic と同方針 |
| ジョブ | `SCHEDULER_JOB_TOKEN` は対象外 |
| 設定 | 下記「環境変数」。未設定時 Firebase 交換は 503、`public-config` は `firebase` キー省略、既存テストは緑 |

## 知見（実装時に参照）

- L-029: API キーはハッシュのみ保存、平文は発行時のみ
- L-1001: Edge Basic と App Basic / ユーザー資格情報を混ぜない
- L-1452: api-keys / change-password / logout-all は COOKIE_ONLY
- L-974: OpenAPI・`check-openapi-routes` を同じ差分で更新
- L-085 / L-095: 認証失敗の対称・無効キーの sessionOptional 扱い
- L-213: 認証並立の前提を SECURITY.md に書く

## 非スコープ（別カード）

- Edge Basic / `AUTH_*` / htpasswd の削除
- App Basic の完全削除と OpenAPI `basicAuth` 除去
- `users.password_hash` の廃止と Firebase のみ管理
- OIDC / ソーシャルログイン
- API キーの細粒度スコープ
- オープン自己登録（未紐付け Firebase ユーザーの自動作成）
- 管理画面の `firebaseUid` 入力 UI（本カードは PATCH API + 運用 seed / curl。画面は別カード）

## ユーザー解決（Firebase）

1. ID トークンを Admin 検証（`FIREBASE_PROJECT_ID`）
2. `users.firebase_uid = token.UID` で照合
3. 未ヒット時は **401**（自動作成しない）。管理者は既存ユーザー管理画面で `firebase_uid` を紐付けるか、初回は運用で seed する（実装は PATCH users に `firebaseUid` を足す）
4. `disabled` なら 401
5. 成功時はフォーム login と同型: `CreateSession` → `Set-Cookie: sb_session` → 200 `UserPublic`。監査 success（`auth_method=firebase`）

管理者による紐付けは `PATCH /api/users/{id}` の `firebaseUid`（本カード）。管理画面のフォーム追加は非スコープ。

## データ

### `user_api_keys`

| 列 | 型 | 備考 |
| --- | --- | --- |
| id | BIGINT PK | |
| user_id | BIGINT FK users | |
| name | VARCHAR(80) | 表示名 |
| key_prefix | VARCHAR(16) | 一覧用（例: `sbk_ab12cd`） |
| key_hash | CHAR(64) | SHA-256 hex（**平文全体**をハッシュ） |
| created_at | DATETIME(3) | |
| last_used_at | DATETIME(3) NULL | |
| revoked_at | DATETIME(3) NULL | 失効済み。一覧には出さない |

### `users` 追記

- `firebase_uid` VARCHAR(128) NULL UNIQUE

## 受理順（`withSessionAuth`）

1. 有効な `sb_session` Cookie
2. API キー（下記）
3. App Basic（過渡）
4. `sessionOptional` なら匿名続行、否则 401

併送時は **先勝ち**（後続ヘッダは無視）。衝突 400 にはしない。

### API キーの取り方

- `X-Api-Key: <plaintext>` があればそれを使う
- なければ `Authorization: Bearer <token>` かつ token が `sbk_` で始まるときだけ API キー経路
- それ以外の Bearer は API キーとみなさず次（Basic）へ
- 無効・失効・disabled ユーザー: 必須認証経路は 401。`sessionOptional` では Basic と同様に匿名続行（無効キーで止めない）

### キー生成

- `crypto/rand` 32 bytes → `sbk_` + lowercase hex（合計 4+64 文字）
- `key_prefix` = 先頭 12 文字（`sbk_` + 8 hex）
- ハッシュ対象はプレフィックス込みの平文全体

## API（追加）

| メソッド | パス | 認証 | 内容 |
| --- | --- | --- | --- |
| POST | `/api/auth/firebase` | sessionExempt + Origin ガード | body `{ "idToken": "..." }`（`application/json`）。成功 200 `UserPublic` + Set-Cookie。`FIREBASE_PROJECT_ID` 未設定は 503 |
| GET | `/api/users/me/api-keys` | Cookie only | `[{id,name,keyPrefix,createdAt,lastUsedAt}]`（revoked 除外） |
| POST | `/api/users/me/api-keys` | Cookie only | body `{name}`（1〜80）。応答 `{id,name,keyPrefix,apiKey,createdAt}`（`apiKey` は平文・このレスポンスのみ） |
| DELETE | `/api/users/me/api-keys/{id}` | Cookie only | 自分のキーを失効。204。他人・不明は 404 |
| PATCH | `/api/users/{id}` | admin | 既存に加え任意 `firebaseUid`（string \| null） |

既存 operation の認可（admin / member / ACL）は変えない。ミドルウェアの**受理手段**に API キーを追加するだけ。

## 環境変数 / public-config

| 変数 | 用途 |
| --- | --- |
| `FIREBASE_PROJECT_ID` | サーバ ID トークン検証。未設定 → 交換 API 503 |
| `FIREBASE_API_KEY` | クライアント用（公開可） |
| `FIREBASE_AUTH_DOMAIN` | クライアント用 |

`GET /api/public-config`: 3 つ揃っているときだけ `"firebase": { apiKey, authDomain, projectId }` を載せる。欠けるときはキー省略。FE は欠落時 Firebase UI を出さず既存 login のみ。

## FE

- ログイン: email + password → Firebase `signInWithEmailAndPassword` → ID トークンを交換 API へ。`public-config.firebase` が無いときは従来の loginName フォームのみ
- 設定またはユーザーメニュー: API キーの発行・一覧・失効（Cookie 必須）

## セキュリティ・監査・レート制限

- Firebase: フォーム login と同型。success（CreateSession 後）+ failure/locked。`auth_method=firebase`
- API キー: Basic と同型。**失敗・ロックのみ**監査（成功は毎リクエスト出さない）。`auth_method=api_key`
- レート制限閾値は既存 login/Basic と同じ（5 失敗 / 15 分）
  - Firebase: 検証前失敗は IP のみ。検証後は email（または uid）+ IP
  - API キー失敗: IP + 任意で `key_prefix`（平文全体はキーにしない）

## 受け入れ

1. Firebase 設定ありで、紐付け済みユーザーが email/password ログイン後にボードを開ける（Cookie）
2. 未紐付け Firebase UID は 401。disabled ユーザーは 401
3. 発行した API キーで Cookie 無し `GET /api/board` が 200
4. 失効キー・未知キーは必須経路で 401。失効キーは一覧に出ない
5. api-keys CRUD は Cookie 無し / API キーのみでは 401
6. Edge Basic と既存 password login は壊れない
7. OpenAPI: firebase 交換（401/429/503）・api-keys（COOKIE_ONLY = `cookieAuth` のみ）・一般 API の security に `apiKeyAuth` を併記・users PATCH `firebaseUid`。`scripts/check-openapi-routes.py` を同じ差分で更新
8. `SECURITY.md`（と必要なら `.env.example`）に並立モデル・COOKIE_ONLY・キーはハッシュのみ・Firebase 未設定時を追記
9. `FIREBASE_PROJECT_ID` 未設定でも既存テスト緑（Firebase 経路はモックまたは 503 固定）

## 実装の進め方

1 カード・1 プランでよい。プラン内は責務分割（DB → middleware → Firebase 交換 → api-keys → FE → OpenAPI/checker → SECURITY）。
