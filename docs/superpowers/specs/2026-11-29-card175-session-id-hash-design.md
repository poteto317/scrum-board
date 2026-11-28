# セッション ID のハッシュ保存と期限切れ削除（#175）設計

## 背景

> セキュリティ[低] セッション ID を平文のまま DB に保存し、期限切れの行を消していない

`CreateSession` は生のセッション ID を `sessions.id` に保存し、照合もその値。期限切れ行の削除はログアウト／利用者無効化・パスワード変更時のみ。有効期間は 14 日固定。

**完了条件:**

1. 新規・既存とも `sessions.id` に生のセッション ID（Cookie 値そのもの）が残らない（既存は一掃後、新規は hash のみ）。
2. 期限切れ行は **ログイン成功時の機会削除** と **`POST /api/sessions/purge`（運用で Scheduler を張った環境）** の少なくとも一方で消える。Scheduler 未設定でもログインがあれば機会削除で進む。両方無い環境では行が残りうる（trash purge と同型の運用前提）。「定期的」＝日次ジョブ推奨＋機会削除。

## 決めたこと（推奨を採用）

1. **既存行の移行:** ハッシュ化切替時に **全セッションを削除**し、全員再ログインとする（平文→ハッシュは不可逆。二重照合は採用しない）。
2. **期限切れ削除:** **ログイン時の機会削除** と **Scheduler 向け `POST /api/sessions/purge`** の両方を実装する。ジョブの Cloud Scheduler 登録はデプロイ自動ではなく ensure スクリプト（既存 trash と同型）。
3. **Cookie** には従来どおり生 ID を載せる。DB の `sessions.id` には **SHA-256（hex）だけ**を保存する。
4. **列型:** 現行 `VARCHAR(64)` は SHA-256 hex（64 文字）と一致するため ALTER 不要。

## 方針

### ハッシュ

- `sessionIDHash(raw string) string` = hex(SHA-256(raw))（Trim なし）。
- `CreateSession`: 生 ID を生成 → DB には hash を INSERT → 戻り値 `Session.ID` は **生**（Cookie 用）。
- `UserBySessionID` / `DeleteSession`: 引数（Cookie 値）を hash してから SQL／map 照合。
- `DeleteSessionsForUser`: `user_id` 条件のまま（hash 不要）。パスワード変更時の一括削除（既存）もこの経路。
- memory 実装も同じ規則（map のキーは hash）。テストの手動 seed は hash キー、または `seedSession(raw, …)` ヘルパ。

### 既存平文行の一掃（1 回限り）

- マーカーは **専用テーブル 1 行**に固定する（例: `session_id_hash_v1 (applied_at DATETIME(6) NOT NULL)`。行が 1 件あれば適用済み）。
- 起動時: `InitializeSessions`（CREATE sessions）の **直後**に `EnsureSessionIDsHashed` を呼ぶ（`cmd/server` と `mysql_test` の両方で **InitSessions → Ensure →（他 Init）→ seedHandlerTestAuth** の順。Ensure を seed より後にすると平文 seed が消える／残る）。
- `EnsureSessionIDsHashed`:
  1. マーカー表を `CREATE TABLE IF NOT EXISTS`
  2. トランザクション内でマーカー有無を見る → 無ければ `DELETE FROM sessions` → マーカー INSERT → commit
  3. マーカーありなら何もしない
- 失敗時はエラーを返す（起動失敗）。途中クラッシュでマーカー未書込なら次回再 DELETE（セッションはまだ平文の可能性）でよい。

### 期限切れ purge

- `PurgeExpiredSessions(ctx, now) (int64, error)`: `DELETE FROM sessions WHERE expires_at <= ?`（件数を返す）。**`Repository` interface と `memoryRepo` の両方**に追加（`PurgeExpiredTrash` と同型）。
- **ログイン成功後**（`CreateSession` 成功後）に機会呼び出し。失敗はログのみでログインは成功のまま（本流を落とさない。ログに Cookie／生 ID を出さない）。
- **`POST /api/sessions/purge`**: `trash/purge` と同様に `requireJobRunnerAuth`・`sessionExempt`・Origin／Content-Type ガード対象。`handler.go` に mux 登録。応答 `{ "purged": n }`。
- Cron 既定: **毎日 03:20 Asia/Tokyo**（trash 03:15・archive 03:30 の間）。`scripts/ensure-sessions-purge-scheduler.sh`。`deploy-gcp.sh` では trash と同様に ensure コマンド例を出し、「ログイン機会削除があるため必須ではないが、ログインが稀な環境では推奨」と 1 文で言い分ける。

**定期ジョブ文書の更新対象（現行 3 ルート → 4）:** `docs/openapi.yaml` 冒頭と各 path、`docs/api.md`、`scripts/check-openapi-routes.py` の SCHEDULER_EXEMPT、`csrf_origin_test` のジョブ path 一覧、`auth_middleware.sessionExempt`、`handler.go`、`.env.example`（既存ジョブ案内の並びに sessions を追加）、SECURITY／README。

```mermaid
flowchart LR
  cookie[Cookie raw ID]
  hashFn[SHA-256 hex]
  db[(sessions.id = hash)]
  cookie --> hashFn --> db
  login[login success] --> purgeOpp[PurgeExpiredSessions]
  sched[POST /api/sessions/purge] --> purgeJob[PurgeExpiredSessions]
```

## 非目標

- セッション TTL の変更、Cookie 属性の見直し、リフレッシュトークン。
- 既存平文 ID の二重照合や段階的移行。
- デプロイ時の Scheduler ジョブ自動作成。

## 知見

- パスワード変更後のセッション削除は既存の `DeleteSessionsForUser`（hash 不要の user_id 削除）。本変更で `DeleteSession`（単票）は hash 照合になる。
- ログ・エラーに Cookie 値や生セッション ID を出さない。
- テスト: hash 照合を突く入力は、長さ不足などで手前の別検査に落ちない生 ID を使う（有効な 64 hex の別値など）。

## テスト方針

- Create → Cookie 生 ID → `UserBySessionID` 成功。永続化キーが raw と不一致（hash）であること。
- 誤 raw・DB 上の hash 文字列を Cookie に直打ち → 401。
- Logout / `DeleteSession` が hash 経由で消えること。
- `PurgeExpiredSessions` が期限切れだけ消すこと。
- マーカー適用後の 2 回目 `EnsureSessionIDsHashed` で既存（新形式）行が消えないこと。
- `POST /api/sessions/purge` の認証・件数。機会削除がログイン成功を妨げないこと。

**テスト改修の触達（同一プラン内）:** `HandlerTestSessionID` を使う seed（`handler_test.go` の `fresh()`、`seedHandlerTestAuth`／MySQL、各 handler テストの `repo.sessions[...]` 直書き）は **map／DB キーを hash(`HandlerTestSessionID`)** にし、Cookie 値は raw のまま。共通 `seedSession` ヘルパを推奨。memory 直書きファイルは一括で直す（件数は grep `sessions[` で見積もる）。

## 文書

- OpenAPI: `/api/sessions/purge` 追加。定期ジョブを **4 ルート**に更新。
- SECURITY.md / README: ハッシュ保存・全セッション無効化・ensure スクリプトと cron 既定。マーカー表 `session_id_hash_v1` は `001_schema.sql` と `users_migrate.go` を Keep in sync（greenfield と runtime `CREATE IF NOT EXISTS` の両方）。
