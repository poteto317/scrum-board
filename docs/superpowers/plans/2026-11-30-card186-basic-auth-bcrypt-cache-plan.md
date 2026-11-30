# プラン: Basic 成功 bcrypt キャッシュ（#186）

設計: `docs/superpowers/specs/2026-11-30-card186-basic-auth-bcrypt-cache-design.md`

## タスク

### 1. 成功キャッシュ型

- 新ファイル: `backend/internal/kanban/credential_success_cache.go`
- `credentialSuccessCache`: map + mutex、TTL 5m、上限 1024
- API: `get(loginKey, password, currentHash, now) bool` / `put(loginKey, password, hash, now)`（内部で SHA-256）
- キーは loginKey + hex(SHA-256(password))。値は hash + expiresAt + 挿入順（追い出し用）
- 超過時: **期限切れ優先**、足りなければ **挿入順が古いもの**から捨てる
- テストで TTL を差し替えられるよう `ttl` フィールド

### 2. handler 配線

- `handler` に `credSuccessCache *credentialSuccessCache`（`NewHandler` で初期化。nil ならキャッシュ無し＝常に compare）
- `verifyCredentials`: Allow → lookup → cache get（有効ユーザーかつ hash 一致）→ ヒットなら RecordSuccess して return / ミスなら既存 compare → **ミス経路で成功したときだけ** put
- 既存テストの `handler{repo, checkPassword:…}` 直組みは、`NewHandler` + `withPasswordChecker`（または同等の cache 初期化）へ寄せる

### 3. テスト

- `credential_success_cache_test.go`: TTL・上限（追い出し）・hash 不一致
- Basic / `verifyCredentials` 系（`withPasswordChecker`）:
  - 同一資格 2 回目 compare 0（専用テストまたは Outcomes の別 subtest。表1行では不可）
  - 拒否系（missing/disabled/wrong/lookup err）は cache 温まり後も compare 1
  - hash 変更後 compare 再実行
  - Disabled 後拒否
  - lookup 失敗（削除相当）後も拒否
  - ロック中は lookup/compare 0（cache 済みでも）
- `TestVerifyCredentialsOutcomes` の success 行は **初回 wantHashes:1 を維持**。再訪 0 と温まり後拒否は上記の専用ケースで担当

### 4. 文書

- `verifyCredentials` の godoc を「拒否・初回成功は compare 1、成功キャッシュヒット時は 0」に更新
- `SECURITY.md` に Basic 成功キャッシュ（TTL・hash/Disabled で即無効）を短く追記
- OpenAPI 変更なし、**MCP クライアント（`mcp/src`）も変更しない**

### 5. 検証コマンド

```bash
cd backend && go test ./internal/kanban/ -count=1 -run 'CredentialSuccess|VerifyCredentials|BasicAuth'
cd backend && go test ./internal/kanban/ -count=1
```
