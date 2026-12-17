# カード 342 設計書: AI チャットの添付画像の 304 で BLOB を読まない

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/342?project=1

## 問題

`GET /api/projects/{id}/ai-chat-images/{iid}/content`（`getProjectAIChatImageContent`）は、`GetProjectAIChatImage` で行と `bytes`（最大 5MiB）を読んでから `If-None-Match` を照合する。ETag は `id` と `len(bytes)`（`ByteSize`）から作るので、304 のときも MySQL から画像全体を読む。添付ファイル（`attachment_handler.go`）はメタ行だけで ETag を作り、一致すれば BLOB を開かずに 304 を返す。カードの改善案（2）「サムネイルに loading=lazy と decoding=async を付ける」と完了条件「サムネイルが遅延読み込みになっている」が範囲に入っている。履歴のサムネイル（`project-ai-chat.html` の `ai-chat-msg-thumb`）は `loading="lazy"` も `decoding="async"` もなく、画像付きの会話を開くと全メッセージの画像を一斉に取りに行く。

## 実装の事実（読んで確かめたこと）

- `project_ai_chat_images` の列は `id, project_id, user_id, content_type, bytes(MEDIUMBLOB), message_id, created_at`。`byte_size` 列は無い（添付の `item_attachments` には `byte_size` がある）。
- 画像の `bytes` を更新する SQL は無い（`UPDATE project_ai_chat_images` は `message_id` を付けるだけ）。作成後は不変。
- `GetProjectAIChatImage` の呼び出し元は 3 つ: 配信ハンドラー、`loadPendingChatImages`（モデルへ送る画像。本文が要る）、`attachment_from_ai_chat.go`（添付へ複製。本文が要る）。
- 配信ハンドラーは 404（他人・他プロジェクト・無い行）を、304 より先に `ErrNotFound` で返している。`Vary: Cookie, Authorization` と `Cache-Control` は `setAttachmentCacheHeaders` が付ける。
- 既存のテスト `ai_project_chat_image_cache_test.go` は、実装前は ETag の形（`"<id>-<バイト数>"`）を固定していた（実装で `"<id>-<created_at の UnixMicro>"` の手書きリテラルの期待値に直した）。

## 決めたこと

1. **メタだけを読むメソッドを足す。** `Repository` に `GetProjectAIChatImageMeta(ctx, projectID, userID, imageID) (ProjectAIChatImageMeta, error)` を足す。戻り値は新しい型 `ProjectAIChatImageMeta`（`ID, ProjectID, UserID, ContentType, MessageID, CreatedAt`）で、`ByteSize` を持たない（読まない値を 0 で詰めた偽の `ProjectAIChatImage` を返さず、型で誤用を防ぐ）。`bytes` を読まず、これらの列だけを SELECT する。所有の確認（`project_id` と `user_id`）と `ErrNotFound` は `GetProjectAIChatImage` と同じ。ETag は `ProjectAIChatImageMeta` から作る。
2. **ETag を `id` と `created_at` から作る。** `"<id>-<created_at の UnixMicro>"`。根拠: 1) 画像の `bytes` を更新する SQL が無い（`UPDATE project_ai_chat_images` は `message_id` を付けるだけ）、2) `created_at` に `ON UPDATE` が無い（`001_schema.sql` と `projectAIChatImagesDDL`）、3) 接続は `ParseTime=true`・`Loc=UTC` で、同じ行から常に同じ時刻が読める（`DATETIME(6)` はマイクロ秒なので `UnixMicro` に丸めの差が出ない）、4) `AUTO_INCREMENT` は MySQL 8 で永続し、`TRUNCATE` や作り直しで `id` が巻き戻るときは `created_at` も変わる。 5) この「不変」は現在のコードの事実に依存する。`bytes` を更新する SQL が将来入ると、ETag が古い画像で一致してしまうため、`Repository` のコメントに「`bytes` は作成後に不変であることが ETag の前提」と書き、`UPDATE project_ai_chat_images` が `bytes` を更新しないことを、リポジトリのソースを読む小さなテストで固定する。 メモリ実装は `time.Now().UTC()` のナノ秒を `UnixMicro` で切り捨てるので、同じプロセスの中では安定する。スキーマは変えない（`byte_size` 列の追加と埋め戻しは、ローリングデプロイ中の旧サーバーの挿入が 0 を入れる、本番の埋め戻しが画像全体を読む、という別の費用があり、カードの完了条件に不要）。ETag の形が変わるので、既存のブラウザのキャッシュは 200 で取り直される。ローリングデプロイ中は旧 revision と新 revision が同時に応答し、形の違う ETag に当たるたびに 304 でなく 200 になりうる（回数は 1 回と限らない）が、劣化は「304 が 200 になる」だけで、整合性は壊れない（デプロイ直後に 200 が出ても異常ではない）。旧形式の ETag（`"<id>-<バイト数>"`）を送っても 304 にならないことをテストで固定する。
3. **配信の順序。** メタを読む → 404 なら 404 → ETag が一致すれば `bytes` を読まずに 304 → 一致しなければ `GetProjectAIChatImage` で本文を読んで配信する。メタと本文の間で行が消えた場合は `ErrNotFound`（404）。`Content-Type` と `ETag` などのキャッシュ用ヘッダー（`setAttachmentCacheHeaders`）は、304 を返すとき、または本文の取得に成功した後にだけ付ける（404 にキャッシュ用ヘッダーを付けない既存のテストを守る）。本文の読み込みは `id` と所有で絞る（今のクエリのまま）。
4. **`GetProjectAIChatImage` は変えない。** 本文が要る 2 つの呼び出し元はそのまま。配信の 200 の ETag は、304 の判定に使ったメタから作った文字列をそのまま付ける（本文の取得結果からは作らない。`projectAIChatImageETag` の引数は `ProjectAIChatImageMeta`）。
5. **サムネイルを遅延読み込みにする。** `project-ai-chat.html` の履歴のサムネイル（`ai-chat-msg-thumb`）に `loading="lazy"` と `decoding="async"` を付ける。下書きのサムネイル（`ai-chat-pending-thumb`、`previewUrl`）は対象外（ローカルの Blob URL）。
6. **テスト（完了条件）。**
   - MySQL のテスト: 画像を作って 200 で ETag を得る → 同じ ETag で再取得して 304 → その 304 の間に実行された SQL に `bytes` 列を選ぶものが無い。SQL の記録は、`mysql.NewConnector(cfg)`（`mysqlconfig.ApplyStandardDriverFlags` 済み。`InterpolateParams=true` なので `?` 付きの生 SQL が `QueryContext` に来る）を包む最小の `driver.Connector` のラッパーで `sql.OpenDB` した `*sql.DB` で行う。ラッパーは `recordingConnector` / `recordingConn` / `sqlRecorder`（骨子はプランの Task 2b）。`go-sql-driver` の conn は非公開型で、`driver.Conn` を埋め込んでも `Prepare/Close/Begin` しか昇格しないため、conn は内側を持ち、`QueryerContext` と `ConnPrepareContext` は記録して転送、`ExecerContext`・`ConnBeginTx`・`SessionResetter`・`Validator`・`Pinger`・`NamedValueChecker` は型アサーションで転送する（`database/sql` が別の経路に落ちて記録が空のまま通るのを避けるため、200 のとき `bytes` を選ぶ SQL が 1 回以上出ることを同じテストで確かめ、記録が効いていることを固定する）。記録は、リクエストの直前に消し、直後に読み出す。判定は、列として `bytes` を選ぶか（`\bbytes\b`。`item_attachments.byte_size` と混ざらない）。MySQL のステータス変数（`Innodb_rows_read`・`Handler_read_*`）は、メタの SQL も本文の SQL も主キーで 1 行を読むため値が同じで、`bytes` 列の有無を区別できず、代替にならない。
   - メモリのリポジトリのテスト（`KANBAN_TEST_DSN` なしでも動く）: `Repository` を埋め込んだカウント用ラッパーをテストに置き、304 のとき `GetProjectAIChatImage`（本文）が呼ばれず、`GetProjectAIChatImageMeta` が呼ばれる。
   - ヘッダーと認可（(d) 以外は MySQL とメモリの両方。プランのテスト名にも (a)〜(f) を付ける）: (a) 所有者が 200 で得た ETag を、別ユーザー・別プロジェクトの URL の `If-None-Match` に付けて送ると 404 で、`ETag` と `Cache-Control` が付かない（判定の順序を入れ替える変異を検出するため、正しい ETag を付ける）。(b) 所有者の 304 に `Vary: Cookie, Authorization`・`ETag`・`Cache-Control` が付き、本文が空。(c) 200 のとき `Vary`・`Cache-Control`・`ETag`・`Content-Type`・本文。(d) メタの後に本文が `ErrNotFound` になる（フック付きのラッパーで行を消す。MySQL では作れないので、メモリのテストだけ）ときは、キャッシュ用ヘッダーの無い 404。(e) 旧形式の ETag（`"<id>-<バイト数>"`）では 304 にならず 200。(f) 未ログインは 401 で、`ETag` と `Cache-Control` が付かない（この仕組みにプロジェクトのメンバー制は無いので、権限を失ったユーザーの項目は無い）。
   - `GetProjectAIChatImageMeta` の契約（所有確認、`ErrNotFound`、`bytes` を選ばない）を、MySQL 実装とメモリ実装の両方に同じ表形式のテストで確かめる。
   - 既存の ETag の形のテスト（`ai_project_chat_image_cache_test.go` の `want`）を新しい形に直す（同ファイルの他のテストは新しい形でも通る）。`wiring_test.go` の `smallRepo`（`kanban.Repository` を埋め込み）は、メソッド追加後も `go vet` が通り、画像のある経路で新しいメソッドを呼ばないこと。
   - フロント: `project-ai-chat.spec.ts` の「shows history thumbs from message.images」の `thumbs[0]` に、`getAttribute('loading')` が `'lazy'`、`getAttribute('decoding')` が `'async'` の確認を足す（そのテストは既に `toHaveLength(1)` で件数を確かめている）。別のテスト（画像つき送信）にある `toBeGreaterThanOrEqual(0)` は、このカードの範囲外なので触らない。

## 範囲外

- 縮小サムネイル（保存時の小さい派生画像、`<img srcset>`）。サムネイルは 4.5rem 角だが、実体は原寸のまま。別カードの候補（画像サイズの分布が未確認で、保存形式と配信 API の追加が要る）。
- `byte_size` 列の追加。画像のサイズ分布の計測。
- 添付ファイル側の配信（既にメタだけで 304）。
