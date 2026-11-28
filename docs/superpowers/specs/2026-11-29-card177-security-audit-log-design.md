# セキュリティ監査ログ（#177）設計

## 背景

> セキュリティ[低] ログインや権限の操作が記録されず、不正があっても調べられない

ログインの成功・失敗・ロック、利用者の作成・ロール変更・無効化・パスワード変更、アイテム ACL 変更、AI クレジット上限変更にアプリログが出ない。Cloud Logging で 5xx・AI/添付失敗以外を追えない。

**完了条件:**

1. 下記「イベント一覧」の操作が Cloud Logging で `event` キーで検索できる（認証は試行の成否・ロック、権限系は**成功した変更**）。
2. ログにパスワード・リクエスト本文・秘密が含まれない。

## 決めたこと（推奨を採用）

1. **出力:** 既存 `slog`（stdout → Cloud Run → Cloud Logging）。DB 監査テーブルは作らない。
2. **形:** 固定 `event` + `outcome` + `actor_user_id`（分かるとき）+ `client_ip` + 対象 ID。`msg` は短い固定文言。`login_name` は小文字で出す。
3. **ログイン:** フォーム `POST /api/auth/login` とアプリ HTTP Basic の**失敗・ロック**は共通。**成功はフォームログインでセッション発行後のみ**（Basic 成功を毎リクエスト出さない）。
4. **スコープ:** ログイン試行、利用者の作成／ロール／無効化／パスワード変更、アイテム ACL、AI クレジット上限。ログアウト・displayName のみ更新・一般 CRUD は対象外。
5. **レベル:** `auth.login` の失敗・ロックは `Warn`、それ以外の成功イベントは `Info`。
6. **スコープ外（別 Todo 候補・今回やらない）:** 永続監査テーブル、全 API アクセスログ、添付・ゴミ箱、ログアウトログ。起票は任意。

## 方針

### 共通ヘルパ

- `securityAudit(level, msg, event, outcome string, attrs...)` を `kanban` に置く。常に `event` と `outcome` を付け、呼び出し側は attrs に秘密を渡さない。
- `msg` はイベント固定: `security audit`（全イベント共通でよい。識別は `event`/`outcome`）。
- 単体テストで slog バッファを読み、イベント有無と「パスワード文字列がログに無い」を固定（L-017 / L-029。L-027 は監査イベント発生経路に限定）。

### イベント一覧

| event | outcome | レベル | 主な attrs |
| --- | --- | --- | --- |
| `auth.login` | `success` | Info | `auth_method=login`, `login_name`, `client_ip`, `actor_user_id`（**CreateSession 成功後のみ**） |
| `auth.login` | `failure` / `locked` | Warn | `auth_method`=`login`\|`basic`, `login_name`（空入力はキー省略可）, `client_ip`。user_id は出さない |
| `user.create` | `success` | Info | `actor_user_id`, `client_ip`, `target_user_id`, `login_name`, `role` |
| `user.update` | `success` | Info | 権限系フィールド（`role` / `disabled` / `password`）が**実際に変わったときだけ**。1 PATCH で複数が変わっても **1 行**（複合フラグ）。`actor_user_id`, `client_ip`, `target_user_id`, `role_changed`, `disabled_changed`, `password_changed`、変更後の `role` / `disabled`（パスワード値は出さない） |
| `item.acl.update` | `success` | Info | `actor_user_id`, `client_ip`, `item_id`, `view_access`, `edit_access`, `view_user_count`, `edit_user_count`（ユーザ ID 配列は出さない） |
| `ai.credits.update` | `success` | Info | `actor_user_id`, `client_ip`, `unlimited`, `limit_tokens`（設定後） |

パスワード変更の現パス失敗・429（loginAttempts 共有でも **`auth.login` には載せない**）、利用者更新・ACL・クレジットの HTTP 失敗は監査イベントを出さない。認証ブルートフォースはフォーム／Basic の `auth.login` failure/locked で追う。

**`user.update` の差分:** ハンドラが PATCH 適用前に対象ユーザーを読み、リクエストで触った権限系フィールドの新旧を比較する。同一値の再送はイベントなし。`password` 指定があれば常に `password_changed=true`（再ハッシュでも「変更操作」とみなす）。`changeOwnPasswordAndReissue` 成功は常に `password_changed=true`。

### 配線（呼び出し元を限定）

実装は 2 段階でよい（1 プラン内の Task 分割）。

**Task A（認証）**

1. **`verifyCredentials(r, limiter, loginName, password, authMethod, now)`:** `failure` / `locked` のみ（関数内で `auth_method` 属性）。成功ではログしない。`login` と `userFromBasicAuth` がそれぞれ `"login"` / `"basic"` を渡す。
2. **`login` ハンドラ:** 空 loginName/password の即 401 → `failure`（`auth_method=login`）。`CreateSession` **成功後**のみ `success`。CreateSession 失敗時は success/failure どちらも出さない（セッション未確立）。
3. **Basic:** `verifyCredentials(..., "basic")` の failure/locked のみ。空 Authorization／空 userinfo は verify 未呼び出しのため**監査対象外**（一行で固定）。成功はログなし。

**Task B（権限変更）**

4. **`createUser`:** 201 後に `user.create`。
5. **`patchUser` / `changeOwnPasswordAndReissue`:** 上記差分規則で `user.update`（POST change-password・自己 PATCH・他人 password リセットを含む）。
6. **`patchItemACL`:** 成功後。
7. **`putAICredits`:** 成功後。

### 文書

- `SECURITY.md` に「セキュリティ監査ログ」節: イベント名、`client_ip` はレート制限と同じ `clientIP`、Basic 成功は出さない・失敗/ロックのみ、フォーム成功はセッション発行後のみ、秘密を出さないこと。Cloud Logging 例は `jsonPayload.event="auth.login"` に加え `user.create` / `user.update` / `item.acl.update` / `ai.credits.update`。既存 login/Basic limiter（#170/#176）への参照。

## 非目標

- DB 監査行、OpenAPI へのログ契約、ログアウトログ。

## テスト方針

- slog 差し替え: login success（session 後）/ failure（空・誤り）/ locked、CreateSession 失敗 stub で auth.login 非出力、basic failure **と basic locked**（basic 成功で auth.login が増えない）、user/acl/credits success、displayName のみ・同一 role 再送で `user.update` 無し、`login_name` 小文字。
- L-027 / L-029: **監査イベントを出す経路**でパスワード平文が attrs/msg に出ないこと。イベントを出さない失敗経路まで網羅しない。

## 知見

L-017 / L-027（監査発生経路に限定）/ L-029 / L-095（failure/locked の login・Basic 共有）/ L-213（SECURITY に監査の前提を書く）。
