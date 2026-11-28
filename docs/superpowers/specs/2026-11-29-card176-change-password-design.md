# 本人パスワード変更と他端末セッション無効化（#176）設計

## 背景

> セキュリティ[低] 本人が自分のパスワードを変更できず、他の端末のセッションも切れない

パスワード変更は `PATCH /api/users/{id}` のみで管理者限定。現在のパスワード確認がない。ログアウトは Cookie 1 件だけ削除する。`UpdateUser` でパスワードを変えたときは既に当該ユーザーの全セッションを削除している。

**完了条件:**

1. メンバー（および管理者本人）が、現在のパスワードを示して自分のパスワードを変更できる。
2. 変更後、他の端末のセッションでは API が使えなくなる（この端末は新セッションで継続してよい）。本人変更の正本は `POST /api/auth/change-password`。admin が自分へ `PATCH` で password を送る経路も同じ再認証・再発行規則に揃える。

## 決めたこと（推奨を採用）

1. **本人用 API:** `POST /api/auth/change-password`（要セッション Cookie。HTTP Basic のみの要求は不可＝Cookie セッション必須）。本文 `{ "currentPassword", "newPassword" }`。
2. **成功時:** ハッシュ更新 → 当該ユーザーの全セッション削除 → **新しいセッションを発行して Cookie をセット**（他端末は無効、この端末は継続）。`newPassword` が現パスワードと同一でも許可する。
3. **admin `PATCH /api/users/{id}` の password:**
   - 対象が他人: 従来どおり（`currentPassword` 不要＝管理者リセット）。既存どおり全セッション削除（対象の Cookie は再発行しない。L-896 の「当端末再発行」は**本人経路のみ**）。
   - 対象が自分: `currentPassword` 必須。成功時は **POST と同じく** 全セッション削除のあと **新セッション Cookie をセット**（当端末継続）。欠落・現パス誤りは POST と同じ HTTP と文言。
4. **UI:** `/settings` に全ロール向け「パスワード変更」フォーム（POST を呼ぶ）。`/users` の admin リセットは他人向けのまま。自己行の誘導は任意。
5. **スコープ外（別 Todo #212–#214）:** 全端末ログアウト専用 API、強制定期変更、変更監査ログ。
6. **前提:** #175 マージ後の main（`sessions.id` は SHA-256 hex、`CreateSession` は Cookie 生／DB hash）。本機能のセッション操作はその契約に従う。

## 方針

### エラー契約（現パス）

- 現パスワード不一致・（自己 PATCH で）`currentPassword` 欠落: **HTTP 401**、固定文言 `現在のパスワードが正しくありません。`。値は出さない。
- POST で `currentPassword` / `newPassword` が空・欠落、AUTH_PASSWORD 同値・長さ不足: **HTTP 400** + 既存入力文言（自己 PATCH の欠落 401 と区別）。
- `newPassword` が現パスワードと**同一**でも許可する（再ハッシュのみ。拒否はしない）。

### レート制限

- 現パス検証の失敗は、既存ログイン用 `LoginAttemptLimiter` を **ログインと同じキー規則（login-name + client IP ペア等）で共有**する（成功時は RecordSuccess）。ロック中はログインと同じ **429**（L-213: 共有の旨を SECURITY に書く）。専用キーは作らない。

### 永続化

- 専用 `ChangeOwnPassword(ctx, userID, currentPassword, newPassword, now) (User, Session, error)` を Repository に置く（本人 POST と自己 PATCH の共通本体）。TX 内でハッシュ更新 + `DELETE FROM sessions WHERE user_id=?`、commit 後に `CreateSession`。
- 現パス照合は `verifyCredentials` と同様、**短絡せず** bcrypt を常に 1 回走らせる（L-085。ユーザー欠落は本 API では起きないが、比較失敗パスでタイミング差を出さない）。
- 他人向け admin リセットは既存 `UpdateUser` の password 分岐のまま（セッション削除のみ・再発行なし）。

### `POST /api/auth/change-password`

- 認可: **セッション Cookie** で `CurrentUser` が取れること。Basic のみでは 401（login 誘導）。
- CSRF / Origin / Content-Type: 既存の状態変更ミドルウェアを継承（新ミドルウェアは作らない）。
- 入力: `currentPassword`・`newPassword` は空不可。`newPassword` は `validatePasswordAssignment`。パスワードは Trim しない（空白有意）。
- 手順: CurrentUser → limiter Allow → `ChangeOwnPassword` → `setSessionCookie` → 200 `user.Public()`。

### admin PATCH の自己変更

- `id == actor.ID` かつ `password` あり → `currentPassword` 必須 → `ChangeOwnPassword` → Cookie 再セット → 200。
- 他人への password では `currentPassword` を無視。

### フロント

- `/settings` にセクション「パスワード」: 現在 / 新規 / 確認（確認は FE のみ）。成功後はメッセージ（再ログイン不要）。
- API の `message` を表示。

### OpenAPI / 文書

- `POST /api/auth/change-password` 追加。Cookie 必須、401/400/429 を記載（L-974）。
- `PATCH /api/users/{id}`: 自己 password 時 `currentPassword` 必須・成功時 Set-Cookie。
- SECURITY.md: 本人変更・セッション無効化・limiter をログインと共有する旨（L-213）。

```mermaid
flowchart TD
  req[POST change-password Cookie]
  cur[verify currentPassword]
  upd[update hash + delete all sessions]
  new[CreateSession + set Cookie]
  req --> cur --> upd --> new
```

## 非目標

- 全端末ログアウト専用エンドポイント（#212）。
- パスワード有効期限・強制変更（#213）。
- 変更履歴の監査テーブル／画面（#214）。
- logout を「全セッション削除」に変えること（単票のまま）。
- Basic のみでのパスワード変更。

## 知見

- L-896: パスワード変更後は既存セッションを残さない。本人経路は全削除＋当端末のみ新発行。他人への admin リセットは全削除のみ（再発行なし）。
- L-1001 / AUTH_PASSWORD 同値拒否は `validatePasswordAssignment` を再利用。
- L-017 / L-085: エラー・ログにパスワードや Cookie 生値を出さない。現パス比較は短絡しない。
- L-213: change-password 失敗がログイン 429 と連動することを文書化。
- L-974: OpenAPI に status を落とさない。

## テスト方針

- 本人 POST: 正しい現パス → 200・新 Cookie・旧 Cookie 401・他ユーザーセッション無影響。
- 現パス誤り → 401・ハッシュ未変更・既存セッション残存。
- ロック（共有 limiter）→ 429。
- `newPassword` が AUTH_PASSWORD 同値 → 400。現パスと同一 → 200 可。
- Basic のみで POST → 401。
- member が `PATCH /api/users/{self}` で password → 依然 403。
- admin 自己 PATCH password で `currentPassword` 無し → 401。有り → 200・新 Cookie・旧無効。
- admin 他人 password → `currentPassword` 不要・対象セッション全削除・応答に新 Cookie なし。
- FE: 設定フォームが member でも表示。
