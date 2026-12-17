# カード 339 設計書: SECURITY.md の監査ログの記述を実装に合わせる

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/339?project=1

## 問題

`SECURITY.md` の「Security audit logging」節は「There is no DB audit table」と書く。実装には DB の `security_audit_events` テーブルがあり、管理者向けの `GET /api/security-audit` で一覧を返す。文書の表にもこの経路はない。API キーの一括失効（#336）が監査にどう出るかも書かれていない。調査のとき、監査ログの置き場所を取り違え、`client_ip` とログイン名が DB に残る点も運用者に伝わらない。

## 実装の事実（読んで確かめたこと。コードは変えない）

- テーブル `security_audit_events`: `id`、`created_at`、`event`、`outcome`、`actor_user_id`、`target_user_id`、`client_ip`、`detail`（JSON）。`actor_user_id`・`target_user_id` は `users(id)` への外部キーで `ON DELETE RESTRICT`（`security_audit_migrate.go`、`database/init/001_schema.sql`）。ユーザーを削除する API はない（アプリのコードに `DELETE FROM users` もない）。直接 SQL で削除しても、監査行が残っている限り `RESTRICT` で失敗する。
- DB に保存するイベントは `auth.password_change`（`outcome=success`、`detail={"password_changed":true}`）の 1 種類だけ。書き込む関数は `persistPasswordChangeAudit` の 1 つで、呼び出し元は 2 か所（`auth_handler.go` の `changeOwnPasswordAndReissue`、`users_handler.go` の admin が他人のパスワードを変える経路）。これで、パスワードを変える 3 つの経路（本人の `POST /api/auth/change-password`、本人が自分に対して行う `PATCH /api/users/{self}`、admin が他人に対して行う `PATCH /api/users/{id}`）のすべてが、成功後に 1 件ずつ書く。書き込みに失敗してもパスワード変更は成功のままで、再試行はせず、`security_audit.persist` / `failure`（`error` 属性、WARN）を `slog` に出すだけ。失敗した行は DB にも残らず、`slog` の `user.update` が唯一の記録になる。欠落に気づく手がかりはこの警告だけ。
- 一覧は `GET /api/security-audit`。admin のみ（`requireAdmin`）。新しい順（`created_at DESC, id DESC`）。`limit` は 1 以上で、既定 50、上限 200（200 を超える値は 200 に丸める）。不正な `limit` は 400。応答は `{"events":[…]}`。各行は `actorLoginName`・`targetLoginName`（`users` から結合。見つからなければ空）と `clientIp` を含む。
- 保存期間・削除の方針はない（削除する SQL もジョブもない）。行は残り続ける。
- 他のイベント（`auth.login`・`user.create`・`user.update`・`api_key.create`・`api_key.revoke`・`item.acl.update`・`ai.credits.update`）は、従来どおり `slog`（Cloud Logging）だけ。
- #336 の API キーの一括失効（パスワード変更・無効化・logout-all）は、専用の監査イベントを出さない。`api_key.revoke` は、利用者が個別に失効したとき（`api_keys_handler.go`）だけ。パスワード変更なら `auth.password_change`（DB）と `user.update`（slog）が、無効化なら `user.update`（slog）が残る。logout-all は監査イベントを出さない。

## 決めたこと

1. **直すのは `SECURITY.md` だけ。** コードは変えない。保存期間の方針は「現在はない」と事実を書く（削除のジョブを作るのは別の話で、このカードの範囲外）。
2. 「There is no DB audit table」を、「`auth.password_change` だけが DB の `security_audit_events` にも保存される。それ以外のイベントは `slog`（Cloud Logging）だけ」に直す。
3. 既存の表は `slog` イベントの表で、`auth.password_change` は DB にだけ書かれ `slog` には出ない。そのため `auth.password_change` は表に入れず、DB の小節だけで書く（`slog` の `user.update` とは別の記録であること、書き込み失敗は警告のログだけで変更は成功のままであること）。表には `security_audit.persist` / `failure`（WARN）の行を足し、「DB への書き込みに失敗したとき、欠落に気づくための警告」と書く。
4. 節の中に、DB の監査の小節を足す: テーブルの列、`client_ip` と（一覧では結合される）ログイン名が残ること、外部キーの `RESTRICT`、`GET /api/security-audit`（admin、新しい順、`limit` の既定・上限・不正値）、保存期間・削除の方針は現在ないこと（行は残り続ける）。
5. API キーの失効の扱いを足す: 個別の失効は `api_key.revoke`（slog）。パスワード変更・無効化・logout-all による一括失効（#336）は、専用のイベントを出さず、パスワード変更なら `auth.password_change`（DB）と `user.update`（slog）、無効化なら（実際に無効化されたとき）`user.update`（slog）で追える。logout-all は監査に残らない。
6. 文書は英語（既存の節に合わせる）。コードの記述と食い違わないよう、数値（既定 50・上限 200）と名前（列・イベント・パス）はコードと照合して書く。
7. `SECURITY.md` の書き方（既存の記述との重複・矛盾を作らない）:
   - 節の冒頭の「Search Cloud Logging …」の案内は slog のイベントに限る。`auth.password_change` は Cloud Logging では検索できないので、同じ列挙に混ぜず、DB の小節で `GET /api/security-audit`（admin）と書き分ける。
   - 表への追記は `security_audit.persist` / `failure` の 1 行だけ（`auth.password_change` は表に入れない。列も足さない）。Search の列挙には `security_audit.persist`（WARN）を足す。節末の「Failures on user/ACL/credits HTTP paths do not emit audit events …」の近くに、`security_audit.persist` は DB への書き込みの失敗の警告で、HTTP の失敗の監査ではないと 1 文添える。
   - 「Password change」節に、`auth.password_change` が DB に残ることと DB の小節への案内を 1 文足す。
   - 節末の「Logs must never include passwords, request bodies, or other secrets」は、DB の `detail` と `client_ip` にも当てはまると 1 文添える。
   - DB の小節は、個人情報（`client_ip`、一覧で結合されるログイン名）が保存期間なしで残り続けることを、保存期間の記述と同じ段落にまとめて書く。
8. `docs/verification.md` に、記述の確認項目を足す。既存の節と同じく機能の確認内容の要約として書き、「テスト:」の行の代わりに「照合:」の行（照合の方法だけ。ファイル名と行は書かない）を置く（DB に保存するイベントは `auth.password_change` だけ、一覧 API は admin 限定、`limit` の既定 50・上限 200、保存期間の方針はない、一括失効の監査の出方）。コードのファイル名や行を並べない（実装が動くと文書がまたずれる）。照合は、コードの読解・grep と、既存の `SecurityAudit` テストの実行で行い、そのテストが固定している範囲と確かめられなかった範囲を書く。実際の API での確認は未実施と書く。

## 範囲外

- コードの変更。次は、別カードの候補として設計書に残す（優先度の高い順）:
  - (a) `client_ip` とログイン名を無期限に DB に残していること。保存期間の方針と削除ジョブ（個人情報の保持）。
  - (b) 外部キーが `ON DELETE RESTRICT` で、ユーザー削除の経路を足すと監査の行が障害になること。
  - (c) logout-all の監査イベントがなく、#336 の一括失効が slog 上でも追いにくいこと。
  - (d) DB に残るのが `auth.password_change` だけで、`api_key.revoke` などは slog だけであること。
  - (f) 本人が自分に対して行う `PATCH /api/users/{id}` の行数と、書き込み失敗の警告（`security_audit.persist`）を固定するテスト。
  - (e) `docs/openapi.yaml` の `/api/security-audit` の `limit` は `maximum: 200`（契約上の上限）だが、実装は 200 超を 400 にせず 200 に丸める。このカードでは openapi を変えず、SECURITY.md と verification.md に挙動を書く。
- 本番での実際の確認。
