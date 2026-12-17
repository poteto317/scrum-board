# カード 339 実装プラン: SECURITY.md の監査ログの記述を実装に合わせる

設計書: `docs/superpowers/specs/2026-12-18-card339-security-audit-doc-design.md`。コードは変えない。気をつける知見: 文書と実装のずれ（コードの場所を並べず、名前と数値をコードと照合する）、個人情報の保持（client_ip・ログイン名の保存期間を書く）、監査ログに秘密を入れない。

検証: 文書の変更だけなので、コードのテストは追加しない。書いた事実をコードと機械的に照合し（Task 2）、既存の `SecurityAudit` テスト（`go test ./internal/kanban -run SecurityAudit`）を実行して、固定している範囲と確かめられなかった範囲を verification.md に書く。

## Task 1: SECURITY.md の「Security audit logging」節を直す

- [ ] 節冒頭の「There is no DB audit table」を、「`auth.password_change` だけが DB の `security_audit_events` にも保存される。それ以外のイベントは `slog`（Cloud Logging）だけ」に直す。「Search Cloud Logging …」の案内は slog のイベント（`auth.login` など、`auth.password_change` を除く）に限る。
- [ ] 表に 1 行だけ足す: `security_audit.persist` / `failure`（WARN。DB への書き込みに失敗したとき。パスワード変更は成功のまま。再試行しない。欠落に気づく手がかり）。`auth.password_change` は DB にだけ書かれ slog に出ないので、この表（slog イベントの表）には入れない。「Search Cloud Logging …」の列挙には `security_audit.persist`（WARN）を足す。節末の「Failures on user/ACL/credits HTTP paths do not emit audit events …」の近くに、`security_audit.persist` は DB への書き込みの失敗の警告で、HTTP の失敗の監査ではないと 1 文添える。
- [ ] 小節 `#### Persisted audit events (DB)` を足す。位置は、表と `client_ip uses … Logs must never include …` の段落の後、`### Scheduler job token` の直前（既存の段落を新しい小節の中へ押し込まない）。内容: 列（`id`・`created_at`・`event`・`outcome`・`actor_user_id`・`target_user_id`・`client_ip`・`detail`）、`detail` に秘密を入れないこと、`users` への外部キー（`ON DELETE RESTRICT`。ユーザー削除 API はなく、直接 SQL でも監査行が残っていれば失敗する）、`GET /api/security-audit`（admin のみ、新しい順、`limit` 既定 50。数値でない・1 未満・複数指定は 400。200 を超える値は 400 ではなく 200 に丸める（丸めの場所が handler でなく repo であることは、照合のときの注意で、SECURITY.md には書かない）。応答に `actorLoginName`・`targetLoginName`・`clientIp`）、保存期間の方針は現在なく行は残り続けること（`client_ip` とログイン名＝個人情報を含む）を同じ段落にまとめる。小節の先頭で、パスワードを変える 3 経路のいずれでも、成功後に `auth.password_change` が 1 件、DB にだけ書かれる（`slog` の `user.update` とは別の記録）ことを書く。
- [ ] API キーの失効の扱い: 個別の失効は `api_key.revoke`（slog）。パスワード変更・無効化・logout-all による一括失効（#336）は専用のイベントを出さない。パスワード変更は `auth.password_change`（DB）と `user.update`（slog）、実際に無効化されたときは `user.update`（slog）で追える。logout-all は監査に残らない。
- [ ] 節末の「Logs must never include passwords, request bodies, or other secrets」に、DB の `detail` と `client_ip` にも当てはまることを 1 文添える。
- [ ] 「Authentication and authorization (current)」の中の `Password change (…):` の箇条書き（段落。節ではない）に、API キー失効の箇条書き（#336）の次の項目として、`auth.password_change` が DB に残ることと上の小節への案内を 1 文足す。

## Task 2: コードと照合する（書いた事実ごと）

- [ ] `grep -rn "InsertSecurityAuditEvent\|persistPasswordChangeAudit" backend --include='*.go' --exclude='*_test.go'` で、`InsertSecurityAuditEvent` の本番の呼び出しが `security_audit_event.go` の 1 件だけ（ほかは `model.go` のインターフェース定義）で、`persistPasswordChangeAudit` の呼び出し元が 2 か所（`auth_handler.go`・`users_handler.go`）であることを確かめる。DB に書くイベントは `newPasswordChangeAuditEvent` の `auth.password_change` だけ。
- [ ] `grep -rn "changeOwnPasswordAndReissue" backend --include='*.go' --exclude='*_test.go'` で、呼び出し元が 2 か所（本人の `POST /api/auth/change-password` と本人の `PATCH /api/users/{self}`）であることを確かめ、`users_handler.go` の admin の経路が `in.Password != nil` のときに書くことを読んで確かめる。これで 3 経路になる。
- [ ] `logoutAll` の本体に `securityAudit` / `audit*` の呼び出しがないこと、`auditUserUpdateIfNeeded` が `before` と `after` の差（無効化は実際に変わったとき）で出すこと、`grep -rn '"api_key.revoke"\|auditAPIKeyRevoke' backend --include='*.go' --exclude='*_test.go'` が `security_audit.go` の定義と `api_keys_handler.go` の呼び出しだけであることを確かめる。
- [ ] `security_audit_migrate.go` の DDL と SECURITY.md の列の一覧を突き合わせ、`grep -n "fk_security_audit" backend/internal/kanban/security_audit_migrate.go database/init/001_schema.sql` で 4 行すべて（2 ファイル × 2 本）が `ON DELETE RESTRICT` であることを確かめる。
- [ ] `security_audit_event.go` の `defaultSecurityAuditListLimit`（50）・`maxSecurityAuditListLimit`（200）と、`ListSecurityAuditEvents` の丸め（200 超は 200）、`security_audit_handler.go` の 400 の条件（数値でない・1 未満・複数指定）と `requireAdmin` を SECURITY.md と突き合わせる。
- [ ] `grep -rn "DELETE FROM users" backend database scripts --exclude='*_test.go'` がヒットしないことを確かめる（ユーザー削除 API がない根拠）。
- [ ] 「DB の監査テーブルは無い」という趣旨の記述が残っていないこと（`grep -rn -i "audit table\|DB audit\|database audit\|only.*slog" SECURITY.md README.md docs --include='*.md'`）。`docs/openapi.yaml` の `/api/security-audit` の説明（既定 50・最大 200・admin・不正な `limit`）との関係を確かめる。`maximum: 200` は契約上の上限で、実装は 200 超を丸めるため、矛盾とはみなさず、挙動を SECURITY.md と verification.md に書く（openapi は変えない）。
- [ ] 既存の slog のイベント名の列（`auth.login` ほか）が、`security_audit.go` の呼び出しと一致したままであることを確かめる。

## Task 3: docs/verification.md

- [ ] 末尾（#338 の節の後）に、`### 監査ログの記述が実装と合う（#339）` の見出しで足す（既存の節と同じ形式）。機能の確認内容の要約（DB に保存するイベントは `auth.password_change` だけ、一覧 API は admin 限定、`limit` の既定 50・上限 200、保存期間の方針はない、一括失効の監査の出方、`security_audit.persist` の警告）。コードのファイル名・行は書かない。「テスト:」の行の代わりに「照合:」の行（コードの読解と grep で確かめたこと。方法だけ）を置く。OpenAPI の `maximum: 200` と丸めの関係は Task 2 の結果を書く。実際の API での確認は未実施と書く。

## Task 4: 検証

- [ ] Task 2 の照合を実行し、結果を控える（OpenAPI の照合もここだけで行う）。Task 3 の `verification.md` に結果が反映されていることを確かめる。
- [ ] `git status --short` と `git diff --stat` で、変更が `SECURITY.md` と `docs/verification.md`（と、未追跡の設計書・プラン）だけであること。
- [ ] 別カードの候補 (a)〜(d) は設計書の範囲外に残っていること。
