# 検証記録

主要機能の確認内容の要約です。アプリ手順の正本は [README](../README.md)、HTTP API 契約の正本は [OpenAPI](openapi.yaml) です（[短い API 案内](api.md) は非規範）。個人の作業メモやローカルボードのアイテム番号は含みません。

## 自動化

- Go: `go test -race ./...`、`go vet ./...`（専用 MySQL 向け統合テストは `KANBAN_TEST_DSN` 指定時。未指定は skip）
- Angular: 単体テストと本番ビルド（`npm test -- --watch=false`、`npm run build`）

## Docker / smoke

- Compose で MySQL・Go API・Nginx 配信の Angular が起動すること
- 使い捨ての Compose プロジェクト（別ポート・`-p`）で `scripts/smoke.py` による API 直通と Web プロキシ経由の受け入れ確認（手順は README）

## 機能ごとの確認（要約）

### MVP 基盤

- 実 MySQL での CRUD、Unicode、部分更新、ステータス変更、同名列 409、不正入力 400、削除後 404
- 再起動前後のボード JSON 一致、初期サンプルの重複なし
- 狭い画面での列横スクロール、広い画面での縦積み・折返し

### タスク番号

- 表示用 `number` と内部 `id` の分離、詳細 URL は `/items/:number`
- 採番の冪等性、作成失敗時の番号非消費、削除後の非再利用、並行作成

### ステータス変更 API

- `PATCH /api/items/by-number/{number}/status` による列名指定の変更
- 交差する number/id、境界値、失敗時の非更新と内部詳細の非漏洩

### GitHub PR 紐付け

- HTTPS の PR URL のみ保存、trim、解除、部分更新での保持
- 補助表移行・rollback・削除 cascade、同時初回保存時の deadlock 回避

### 詳細の自動保存

- デバウンス / 最大間隔 / blur / ステータス変更での保存
- IME 中の非送信、失敗時の入力保持、ルート再利用・遷移前 flush

### 変更履歴と復元

- 作成・更新の同トランザクション追記、no-op 非増加、ページング
- 導入時 baseline、専用 CLI による過去記録の import（冪等・全体 rollback）

### AI で整えて Todo 起票

- 偽 Anthropic サーバーでのリクエスト形・失敗分類・センチネル非漏洩の単体/統合確認
- **実 Claude API への接続確認は未実施**（鍵設定後は `POST /api/items/refined` を実キーで1回呼び、契約は OpenAPI の同 path を参照）
- `scripts/smoke.py` は課金のため新エンドポイントを呼ばない

### 文字サイズ拡大

- CSS の文字サイズ拡大と固定寸法の調整、複数幅での横溢れ回帰の解消
- HTML / TypeScript / API / DB は変更なし

### 文字サイズ縮小

- CSS の文字サイズを現状の約0.8倍に縮小し、関連固定寸法・列幅帯を調整
- HTML / TypeScript / API / DB は変更なし
- 複数幅（1440 / 列幅帯境界 / 680 ヘッダー境界 / 375）での表示確認
- 列幅帯修正後に 1051→237px・1052→256px の境界を再確認

### 列の並び替え

- `PUT /api/columns/order` と UI のドラッグ&ドロップ / キーボード並び替え
- 400 / 409 / 永続化、並び替え後の列追加、専用 Compose での smoke

### カード自由配置（高さを保つ横移動）

- 初回（未設定）は上詰め（`pack`）。見た目・操作は従来どおり
- ツールバー「自由配置」トグルで `pack` ↔ `free`。読込中・失敗中・設定保存中・並び替え保存中・切替シーケンス中・カードドラッグ中は切替不可（理由を aria / 短文で示す）
- `pack` → `free`: DOM 計測で全カードの `offsetY` を `PUT /api/items/order`（`offsetYs`）→ 成功後に `PATCH /api/board/settings`。どちらか失敗で設定は `free` にせず UI を戻しバナーで知らせる
- `free` → `pack`: `PATCH /api/board/settings`。応答の `items` でボードを置換（再 GET しない）。失敗時はトグルを戻す
- `free` では絶対配置。列間ドロップで `offsetY` 不変（高さ維持）。同列ドロップで元の高さに CDK の移動量（`distance.y`。ドラッグ中のページのスクロール分を含む）を足した高さへ更新し（0 未満は 0）空きが残る。CDK sorting 無効・`connectedTo` 維持。上下矢印キー並べ替えは `pack` のみ
- ライブ更新（ポーリング）で `settings` / `offsetY` が落ちないこと。再読込・別クライアントでもサーバーから復元
- `GET /api/board` の `settings` / `offsetY`、`PATCH /api/board/settings`、`PUT /api/items/order` の `offsetYs`（省略時は offset 維持・長不一致/負/小数/100000 超・`columns[]` 未知フィールドは 400）

### アイテムの並び替え・列間移動

- `PUT /api/items/order` と CDK ドラッグ&ドロップ（列内・列間）/ 上下キー
- 複数 PR を持つアイテム: `GET /api/board`・バックログ・並び替え（`PUT /api/items/order`、`PUT /api/backlog/order`。後者の応答は位置が変わったカードだけ）・列移動の応答に重複がなく、欠落（返すべきカードが抜けること）もなく、`prUrls` が登録順で保たれ、並び替え・列移動の履歴は status だけが変わること（`TestMultiPRCardsStayWholeThroughEveryReadAndMoveMySQL`）。`prUrls` の更新は全列ロックで直列化され、並行初回保存で 1213 にならないこと
- アイテムのドラッグ開始領域（マウスは左端中央のハンドル `.card-drag-handle` と本文 `.task-card-body`、指はハンドルだけ。#455）: `<article class="task-card" cdkDrag>` の直下にドラッグハンドル `<button type="button" class="card-drag-handle" cdkDragHandle>`（`⋮⋮` アイコン、アイテム左端の上下中央に常時表示）、`<div class="card-quick-actions">`（コマンドメニューとコピーボタン `<button class="copy-card-link">`）、本文リンク `<a class="task-card-body" href>` を兄弟として配置。コピーボタンは `.card-quick-actions` の中にあり、本文リンクの中にはない。マウスドラッグ（8px 閾値）は `.card-drag-handle` と `.task-card-body` から、タッチ長押しドラッグ（200ms 遅延）は `.card-drag-handle` からのみ開始でき、`.task-card` の余白・`.copy-card-link`・`.copy-command-button` からはドラッグが開始されないこと。Ctrl を押しながらの本文からも始まらないこと（macOS の Ctrl+クリックは右クリック相当）。本文からのドラッグの後に click が起きず、詳細へ遷移しないこと。`.task-card-body` の通常クリックと Enter は詳細へ遷移し、Ctrl/Cmd 付きのクリックはブラウザー既定に任せ、`.card-drag-handle` の単なるクリックやドラッグ後は遷移が起きないこと
- ボードの自動反映（5 秒ごとのポーリング。`startLiveRefresh`）との両立: アイテムのドラッグ中・保存中（`reordering` / `saving`）・作成モーダル表示中・列のドラッグ中は、ボードを更新しない（取得もしない）。ドラッグは `cdkDragStarted` から `cdkDragEnded`（離してからプレビューが戻り終わるまでの最大 300ms を含む）まで。CDK はドロップのインデックスをドラッグ開始時のリストに対して出すので、ドラッグ中にボードが差し替わると別のアイテムが動いて保存される。再現していた条件は、Todo に A〜E を置き、B を掴んだまま別経路で A を消して 5 秒待ってからドロップする、というもの（修正前の PUT は `[B,D,E,C]` で、B ではなく C が動いた）。修正後は動くのは B で、PUT の `itemIds` は掴んだときの並び `[A,B,C,D,E]` を元にした `[A,C,D,B,E]` になる（A は消えているのでサーバーは 409 を返し、誤ったアイテムは保存されない。画面は元に戻り、次のポーリングで `[B,C,D,E]` になる）。別経路で並びだけを変えた場合（同じアイテム集合）は 200 で保存され、動くのは掴んだアイテムである。上詰めのドロップ時は、`item.data` の id が移動元の `previousIndex` のアイテムと一致しなければ何も保存しない（自由配置は CDK の番号を使わず、アイテムの ID と元の列で動かすので照合しない。列の先頭でないアイテムも別の列へ移せること。#455）。ドラッグが終われば（no-op のドロップを含む）ポーリングは再開し、次の取得で別経路の変更が入る。保存より前に出した取得の遅い応答が、保存した順序を巻き戻さない（応答は、取得を始めたときの `data` のままのときだけ適用）。実ブラウザー（使い捨て MySQL につないだ別ポートの API と `ng serve`。マウスイベントを JavaScript から `mousedown` → 段階的な `mousemove` → 待つ → `mouseup` で送る）で、修正前のコードは上の `[B,D,E,C]` を再現し、修正後は、掴んでいる間は 12 秒待っても画面が差し替わらず取得のリクエストも出ない（ドロップ後に再開し、5 秒後には最新の `[B,C,D,E]` になる）ことを確認。`board-card-drag-live-refresh.spec.ts`（fake timers と `Api.board` のモック。実マウスのドラッグも含む）で、ガードを 1 つずつ外す変異（`enabled` から `draggingCardId` を外す／照合を外す／古い応答のフィルターを外す／`ended` で下ろさない／`released` で下ろす／立てない）がどれも落ちることを確認
- コピーボタン（アイテムリンクのコピー機能との両立）: 単なるクリックは URL のコピーだけで、遷移も並べ替えも起きない。コピーボタン上からドラッグしてもアイテムは移動しない。上下矢印キー（↑/↓）による列内移動は `.card-drag-handle` にフォーカスがあるときのみ動作し、移動完了・失敗後も `.card-drag-handle` にフォーカスが残ること（コピーボタンや本文リンク上の ↑/↓ ではアイテムは動かない）
- タッチ: ハンドル（`.card-drag-handle`）を 200ms 押し続けてから動かしたときだけドラッグが始まり（マウスはハンドルか本文の上で 8px 移動時に即時開始）、押し続けずにスワイプしたときやハンドル以外（`.task-card`・`.task-card-body`・`.copy-card-link`）を触ったときはドラッグが始まらず、`touchmove` が `preventDefault` されないこと。CDK は有効なハンドルにインラインで `touch-action: none` を付けるので、本文の計算値が `auto` で、本文からのスワイプでページがスクロールすること（2027-01-02 に本番用ビルドとモックの API、Chrome のタッチのエミュレーションで確認。実機では確かめていない）
- ドラッグ中、ポインターを端に置いたまま動かさなくてもボード（横）とページ（縦）がスクロールし続け、ドロップで止まること（実ブラウザーで、端に 1.5 秒静止して横に約 460px 進むことを確認）。列ごとに縦スクロールバーは出ないこと
- キーボード操作のアナウンスに移動後の位置が入り、続けて動かしても毎回読み上げられること。アイテムのフォーカス枠が `.card-list` の padding 内で切れないこと（実ブラウザーの Tab キーで確認）
- 400 / 409 / 永続化、詳細ステータス移動が末尾、再起動で DnD 順が消えないこと
- 使い捨て MySQL（`scrumboard_numbering_test`）で、`CreateItem` / `UpdateItem`（列移動・タイトル・説明の編集。PR リンクの書き換えは別のテストで固定）/ `DeleteItem` / `ReorderItems` の並行混在が MySQL 1213（デッドロック）にならないこと（ストレステスト。交差が起きるかはタイミング次第で、`CreateItem` / `UpdateItem` が全列ロックを取っていなかった修正前は reorder の大半が 1213 になった）。あわせて、決定的なテストで、7 つのアイテム書き込み経路（作成・列移動・PR リンクの書き換えを伴う更新・削除・アイテムの並べ替え・バックログの並べ替え・履歴取り込み）がどれも、別のトランザクションが全列ロックを保持している間は、アイテム行に触れる前にそこで待つことを確認する（どの経路のロックを外してもこのテストが落ちる）。履歴取り込み（`ImportHistory`）も、`ReorderItems` / `CreateItem` と交差してデッドロックしないこと（決定的テスト。修正前は取り込み側が 1213 で失敗）。`ReorderItems` の 409 / 400 が、古いアイテム集合・他列のアイテム混入・存在しない列などで返り、DB が変わらないこと
- 列内の並び替えや位置のずれで、触っていないアイテムの `updatedAt` が変わらないこと（列が変わったアイテムだけ更新）
- `position` 列のない旧スキーマの DB から `InitializeCardPositions` で `created_at, id` 順に採番され、再起動で手動の順序が保たれ、`updatedAt` が変わらないこと
- `go test` / `npm test -- --watch=false`（全件）/ `npm run build`

### プロダクトバックログ

- `GET /api/backlog` / `PUT /api/backlog/order` と `/backlog` UI のドラッグ&ドロップ / 上下キー並び替え
- 全ステータス（Done 含む）表示、バックログ／ボードからの新規追加（ステータス選択なし・常に Todo）
- 400 / 409 / 永続化、並び替え後のアイテム追加が末尾、Create と Reorder の並行
- `ReorderBacklog` もアイテム行に触れる前に全列ロック（`lockColumnRows`）を取り、`ReorderItems` / `CreateItem` / `UpdateItem` / `DeleteItem` / `ImportHistory` と交差してデッドロックしないこと（使い捨て MySQL の決定的テスト `TestCardWritersQueueOnTheAllColumnsLockMySQL` で、`ReorderBacklog` のロックを外すと落ちることを確認。統合前の `ReorderBacklog`（`items` を主キー順にロックするだけ）は、`ReorderItems` と 80 並行で混在させると約 3 分の 1 が MySQL 1213 になることをレビューで実測した。マージ時にこのリポジトリの Go テストで並行ストレステストを組んだが交差を再現できず検出力がなかったため、決定的テストを根拠にする）
- `ReorderBacklog` のロック範囲（#316）: 全列ロックのあと、位置を行ロックなしの `SELECT` で読み、位置が変わる行だけを id 昇順で `UPDATE` する（全カードの行ロックと全件の読み直しをやめた）。位置の変わらないカードを別のトランザクションが `FOR UPDATE` で持っていても並べ替えは待たず（`TestMySQLReorderBacklogDoesNotWaitOnUnmovedCard`）、変わるカードを持っていれば待って、解放後に完了すること（`TestMySQLReorderBacklogWaitsOnMovedCard`）。タイトル・説明だけの `UpdateItem`（全列ロックを取らず、行ロックのあとに読んだ位置を書き戻す）が、並べ替えの結果を古い位置で上書きしないこと（`TestMySQLUpdateItemTitleOnlyKeepsReorderedPosition`）
- `PUT /api/backlog/order` の応答（#316）: 位置が変わったカードだけで、変わらなければ空の配列（`TestMySQLReorderBacklogReturnsChangedCardsOnly`、ハンドラは `TestReorderBacklogRespondsWithChangedCardsOnly`）。文の数は、変更ありで 5、変更なしで 3（`TestReorderBacklogQueryCountNearConstantMySQL`）。ハンドラは全件の `Backlog` も 1 件ずつの `GetItem` も読まず、軽い `BacklogOrder` を 1 回読む（`TestReorderBacklogHandlerReadsAreLight`）。フロントは応答を手元の一覧に id で差し替える（`backlog-reorder-merge.spec.ts`、配線は `backlog-cached-return.spec.ts`）
- ユーザー API キーの SQL（#333、使い捨て MySQL）:
  - 平文が保存されず、`key_hash` が SHA-256 の 16 進、`key_prefix` が先頭 12 文字であること（`TestMySQLAPIKeyStoresOnlyTheHash`）
  - 名前の長さの境界（80 文字は成功、81 文字・空は `ErrInvalidUserInput`。`TestMySQLAPIKeyNameBounds`）
  - 一覧と失効が持ち主に限られ、新しい順（id 降順）であること（`TestMySQLAPIKeyListAndRevokeAreScopedToTheOwner`）
  - ハッシュ検索が、失効後・未知で `ErrUnauthorized`、無効なユーザーは返ること（`TestMySQLUserByAPIKeyHash`）
  - 最終使用の更新が失効済みのキーに入らないこと（`TestMySQLTouchAPIKeyLastUsed`）
- コメントの SQL（#333、使い捨て MySQL。`comment_crud_integration_test.go`）:
  - 取得・更新・削除が別アイテムの ID を弾くこと（`TestMySQLGetComment`、`TestMySQLUpdateComment`、`TestMySQLDeleteComment`）
  - アーカイブ済み・削除済みのアイテムでは更新も削除もできないこと（`TestMySQLUpdateCommentRejectsInactiveCards`、`TestMySQLDeleteCommentRejectsInactiveCards`）
  - 既知の不具合: 本文を変えない更新（同一本文・`body` 省略）は `RowsAffected` が 0 になり 404 を返す。テストでは固定していない
- アイテムの `position`（列内の並び順）と `backlogPosition`（バックログの優先順位）が独立していること。一方の並び替えがもう一方を変えないこと

### コマンドテンプレート

- `GET` / `POST` / `PATCH` / `DELETE /api/command-templates`。作成は 201、部分更新は 200、削除は 204。`name` は前後空白を除去し、`template` は除去しない。制御文字、長さ（`name` 1〜60、`template` 1〜2000）、型不正、未知フィールド、空の PATCH は 400。全体 50 件を超える作成は 400。無い id は 404。プレースホルダクエリだけで保存し、サーバーは文字列を実行せず `{{url}}` も置換しない
- フロントの `resolveCommand` はリテラル `{{url}}` だけを、そのアイテムの絶対詳細 URL（`origin + /items/{number}`）へ置換する。複数の `{{url}}` はすべて置換し、`{{x}}` や `{{URL}}` は残す
- ボードと詳細のコマンドメニューは**そのアイテムの表示セット**のみ（カタログ全件ではない）。0 件は「このアイテムにコマンドがありません。」でコピーしない。アイテム分の GET 失敗は通信エラー文言で、空案内と混同しない。成功は「コマンドをコピーしました」、失敗は「コマンドをコピーできませんでした」
- 詳細の「このアイテムで出すコマンド」で紐付けを保存できる。管理ダイアログでカタログ CRUD に加え、チェック後の任意操作「全アイテムに適用」（置き換え）と「新規の初期にする」がある。押すまでサーバーは変わらない。アイテム作成時に defaults がコピーされ、defaults 変更は既存に追従しない
- 詳細画面だけの「コマンドを管理」ダイアログで追加・更新・削除の成否を伝える。成功は短い成功文、400 は API の `message`、通信失敗と 5xx も失敗文を出し、黙ってダイアログを閉じない。テンプレート本文はテキストとして表示し、HTML として挿入しない

### プロジェクト選択の Todo 数（#334）

- ヘッダーのプロジェクト選択のリストで、各プロジェクトの名前の右に、そのプロジェクトの Todo 列のアイテム数のバッジが出る。0 件は `0`、Todo 列が無いプロジェクトも `0`。
- 件数は、状態ドットと同じボードのキャッシュから数える（取得は増やさない）。キャッシュにスナップショットが無いプロジェクトは、バッジを出さない（件数が分からないことと 0 件を区別する）。
- アクティブなプロジェクトは、ボード画面を一度開くまでバッジが出ない。再現手順: `/backlog` へ直リンクで開き、プロジェクト選択のリストを開く（他のプロジェクトにはバッジが出て、アクティブだけ出ない）。ボードを開くと出る。
- 他のプロジェクトは、リストを開いた直後は直前のキャッシュの値で、再取得が終わると差し替わる。アクティブなプロジェクトは、ボード画面の更新に追従する。バックログ画面だけで Todo を増減した直後は、ボードのキャッシュが更新されないので、アクティブなプロジェクトの件数（と状態ドット）は、ボード画面を開き直すまで古いことがある（既知。取得を増やさない方針による）。
- 読み上げ: バッジは `aria-hidden`。`aria-label` が `名前, Todo N 件`（Doing・Review があるときは `名前, Doing, Todo N 件`）。
- 単体テスト: `project-status-dots.spec.ts`（件数の計算と読み上げの文言）、`project-switcher.spec.ts`（バッジの有無・0 件・開いたままの更新・アクティブのバッジなし）。
- 実ブラウザでの目視で確認すること: 3 桁の件数の見え方、ハイライト時のバッジの枠の見え方。

### 添付ストレージの設定（#335）

- 原因: 本番の Cloud Run に `ATTACHMENT_GCS_BUCKET` が無く、添付の保存・取得が 503（「添付ストレージが設定されていません。」）だった。AI チャットからの起票後の画像添付は「すべて失敗」と表示されていた。
- 2026-12-18 に、ユーザーの承認のもと手で実施した本番の変更（`--project scrum-board-prod`）:
  - `gcloud storage buckets create gs://scrum-board-prod-attachments --location=asia-northeast1 --uniform-bucket-level-access --public-access-prevention`
  - `gcloud storage buckets add-iam-policy-binding gs://scrum-board-prod-attachments --member=serviceAccount:scrum-board-runtime@scrum-board-prod.iam.gserviceaccount.com --role=roles/storage.objectUser`
  - `gcloud run services update scrum-board --region asia-northeast1 --update-env-vars ATTACHMENT_GCS_BUCKET=scrum-board-prod-attachments`
- 本番の現状の確認（読み取りだけ）: `gcloud storage buckets describe gs://scrum-board-prod-attachments --format='yaml(uniform_bucket_level_access,public_access_prevention)'` が `enforced` と `true`。`gcloud storage buckets get-iam-policy` に実行 SA の `roles/storage.objectUser` がある。`gcloud run services describe scrum-board --region asia-northeast1` の環境変数に `ATTACHMENT_GCS_BUCKET` がある。
- 動作の確認: 1×1 の PNG を作業中のカードに添付 → 201、内容の取得 → 200、削除 → 204（添付は残していない）。
- `deploy-gcp.sh` は `--env-vars-file` で環境変数を全部置き換えるので、`ATTACHMENT_GCS_BUCKET` もそこに書く。`scripts/check-deploy-attachment-bucket.sh`（`scripts/deploy-guards.sh` でも実行）が、書き出し・関数の呼び出しと、`gcloud` をスタブにしたバケット関数の分岐（既存で準拠 → 作成しない、既存で非準拠・権限不足 → 停止、見つからない → 作成）を確かめる。
- デプロイを実行する人に要る権限と、無いときの手順は、`scripts/deploy-gcp.sh` の冒頭のコメントを参照する。
- 画面: 添付 API が HTTP エラーで本文に `message` を返したとき、「チャット画像の添付にすべて失敗しました。」の前にその文言が付く（`project-ai-proposal-card.spec.ts`、`project-ai-proposal-chat-images.spec.ts`、`api-error.spec.ts`）。
- 未対応（別カード）: 古い添付の削除・孤児オブジェクトの扱い・保存期間。

### 資格情報の変更で API キーも失効する（#336）

- 失効する操作: 本人のパスワード変更（`POST /api/auth/change-password`、本人の `PATCH /api/users/{id}`。管理者が自分自身を変える場合も）、管理者による他人のパスワードの再設定、ユーザーの無効化、`POST /api/auth/logout-all`。そのユーザーの有効な API キーがすべて `revoked_at` つきで失効し、そのキーでの認証は 401 になる。別のユーザーのキーは失効しない。
- 失効しない操作: 表示名・ロール・Firebase 紐付けの変更、有効なユーザーを「有効」にする更新。無効化のあと再び有効にしても、失効したキーは戻らない（キーを作り直す）。
- 既に失効したキーの `revoked_at` は書き換わらない。キーが 0 件のユーザーでも、これらの操作は成功する。
- API キーで認証した本人の `PATCH`（`currentPassword` つき）は 200 を返し、使ったキー自身も失効する。
- 画面: 設定画面でパスワードを変更すると、作成直後に 1 度だけ表示した新規キーのバナーが閉じ、API キーの一覧が再取得されて空になり、文言は「パスワードを変更しました。他の端末のセッションと API キーは無効です。」になる。
- 既知の制約: 失効のトランザクションのあとに、処理中の別のリクエストが作ったキーは有効のまま残る（窓は 1 リクエスト分。同じ操作をもう一度行えば閉じる）。
- テスト: `TestMySQLAPIKeys…`・`TestMySQLRevokeSessionsAndAPIKeysForUser`・`TestMySQLCredentialChangesSucceedForAUserWithoutKeys`（`KANBAN_TEST_DSN` つき。`credential_revocation_integration_test.go`）、`credentialChangeFixture` を使う HTTP のテスト（`api_key_auth_test.go`）、`settings.spec.ts`。
- 原子性: 別の接続でキーの行ロックを握り、失効の UPDATE を期限つき ctx で失敗させると、パスワード変更・全端末ログアウトのどちらも全体がロールバックされる（`TestMySQLCredentialChangeRollsBackWhenKeyRevocationFails`、`credential_revocation_integration_test.go`）。

### 開発用画面（web-dev / 自動反映）

- `./scripts/dev-web.sh`（または `stop web` + `--profile dev up -d web-dev`）で `:4200` に `ng serve` が起動すること
- 公開ポート経由の `/api/board` が JSON（HTML フォールバックでない）を返すこと
- 既定の `docker compose`（profile なし）では `web-dev` が含まれないこと
- `frontend` の CSS 変更で `web-dev` が再ビルドし、クライアントへ反映されること
- `npm test -- --watch=false` と `npm run build` が通ること

### Scheduler トークンの強度の検証と、失敗の制限・記録（#337）

- 起動: `SCHEDULER_JOB_TOKEN` が 32 バイト未満（前後の空白を除く）だとサーバーが起動に失敗する。32 バイトなら起動する。未設定・空はトークン認証なし（管理者セッションだけ）で起動する。エラーにトークンの値と長さは出ない。日本語など多バイトの値は、バイト数で数える。
- スクリプト: `deploy-gcp.sh` と `ensure-*-scheduler.sh` 6 本は、31 バイトまたは空白を含むトークンで、gcloud・docker・openssl を呼ぶ前に止まる。相対パス・別のディレクトリから起動しても同じ。`scripts/check-scheduler-token-strength.sh`（`scripts/deploy-guards.sh` が実行）が確かめる。
- 制限: 誤ったトークンを同じ IP から 5 回送ると、6 回目は正しいトークンでも 403。別の IP・別の /64 は影響を受けない。ジョブ 7 経路すべてで同じ。管理者セッションは、ロック中も通る。ヘッダーなし・空白だけ・Content-Type 不正・サーバーのトークンが空、は数えない。成功を挟んでも、15 分以内の失敗の累計 5 回でロックされる。ログインの制限とは別に数える。
- 記録: 失敗は `auth.login` / `failure`、ロック中の拒否は `auth.login` / `locked`（`auth_method=scheduler_token`、`login_name=scheduler`、`client_ip`）。ログにトークンの値は出ない。
- 本番に反映する前: Secret Manager の `scrum-board-scheduler-job-token`（`SECRET_ID_SCHEDULER_JOB_TOKEN` で変えていればその名前）の長さを、README の手順（`| tr -d '\n' | wc -c`）で確かめる。32 より小さいと、新しいリビジョンが起動に失敗する（旧リビジョンは動き続ける）。
- ローテーション: Secret Manager に新しい版 → ジョブ 7 本（週次スプリントは手動）をまとめて更新 → 7 本とも 2xx を確認。更新の途中の失敗は、15 分で解ける。
- 既知の制約: Cloud Scheduler のジョブ設定にトークンが平文で残る（`cloudscheduler.jobs.get` で読める）。OIDC への移行は別カード。失敗の数はプロセスごと（複数インスタンスでは各自）。共有の送信元 IP では、古いトークンのジョブが他のジョブを最大 15 分止めうる。
- テスト: `scheduler_job_auth_test.go`、`cmd/server/wiring_test.go`（`TestCheckSchedulerJobToken…`・`TestRunChecksTheSchedulerTokenFirst`）、`scripts/check-scheduler-token-strength.sh`。

### MCP が API キーで /api を呼べる（#338）

- 設定: `SCRUM_BOARD_API_KEY` があると、MCP は全リクエストに `X-Api-Key` を付け、`Authorization` は付けない（`SCRUM_BOARD_AUTH_*` が揃っていても）。前後の空白は除く。空・空白だけは未設定で、Basic 認証への切り替えは行わない。
- 起動時の検査: 空白（内部）・改行・タブ・NUL・DEL・非 ASCII を含むキーは `invalid_api_key`。`http:` の非ループバックでは `insecure_auth_transport`。両方が成り立てば `invalid_api_key`、不正な base URL は `invalid_base_url` が先。エラーにキーの値は出ない。
- リダイレクト: `redirect: 'manual'`。3xx は `HTTP 3xx` の失敗で、本文は返さない。実際の Node の `fetch` で、リダイレクト先に要求が届かない（`X-Api-Key` が出ない）ことを、ローカルの 2 サーバーで確認した（既定のままの `fetch` は、リダイレクト先へ `X-Api-Key` を送る）。
- テスト: `mcp/src/config.test.ts`・`http.test.ts`・`tools.test.ts`（`npm test`）。変異（`X-Api-Key` の削除、`redirect` の削除、Basic の併用、平文 HTTP の検査の削除、`trim()` の削除、ASCII の範囲の緩和、エラー文言へのキーの混入、判定順序の入れ替え）で落ちることを確認した。
- 未確認: 本番の `/api` での実際の挙動（カードの「未確認の点」）。サーバーが `X-Api-Key` を受け付けることは、バックエンドの既存のテストが固定している。
- 範囲外: `scripts/upload-coverage-record.mjs` の `SCRUM_BOARD_AUTH_*`（別のクライアント）。

### 監査ログの記述が実装と合う（#339）

- `SECURITY.md` の「Security audit logging」は、DB に保存する監査イベントが `auth.password_change` の 1 種類だけであり、ほかのイベントは `slog`（Cloud Logging）だけであることを書く。`auth.password_change` は DB にだけ書かれ、`slog` には出ない（別に `user.update` が出る）。
- パスワードを変える 3 つの経路（本人の `POST /api/auth/change-password`、本人が自分に対する `PATCH /api/users/{id}`、admin が他人に対する `PATCH /api/users/{id}`）は、成功後にそれぞれ 1 件を書く。書き込みに失敗してもパスワード変更は成功のままで、再試行せず、`security_audit.persist` / `failure`（WARN）だけが残る。
- 一覧は admin 限定の `GET /api/security-audit`。新しい順、`limit` の既定は 50。数値でない・1 未満・複数指定は 400。200 を超える値は 400 ではなく 200 に丸める（`docs/openapi.yaml` の `maximum: 200` は契約上の上限で、挙動の説明として矛盾とはみなさない）。
- 保存期間の方針はなく、`client_ip` とログイン名（一覧で結合）が残り続ける。ユーザーを削除する API はなく、直接 SQL でも監査行が残っていれば `ON DELETE RESTRICT` で失敗する。
- API キーの一括失効（#336）は専用のイベントを出さない。パスワード変更は `auth.password_change`（DB）と `user.update`（`slog`）、実際に無効化されたときは `user.update`（`slog`）で追える。`logout-all` は監査に残らない。`api_key.revoke` は利用者が 1 本を失効したときだけ。
- 照合: コードの読解と grep（DB に書く呼び出し元とイベント名、パスワードを変える経路、`limit` の丸めと 400 の条件、外部キー（スキーマとマイグレーションの 2 か所）、ユーザー削除の SQL の有無、`slog` のイベント名の一覧）で確かめた。「DB の監査テーブルは無い」という趣旨の記述が `SECURITY.md`・README・docs に残っていないことも確かめた。
- 既存テスト（`go test ./internal/kanban -run SecurityAudit`、通る）が固定している範囲: 本人の `POST /api/auth/change-password` と admin のパスワード再設定が、メモリ上のリポジトリに 1 件ずつ書くこと。一覧が admin 限定であること。イベント名ごとの `slog` の出方。セッション作成に失敗しても `user.update` の `slog` が出ること。一覧の `limit` の既定・上限・不正値は、メモリ上のリポジトリで確かめている。
- 固定していることを確かめられなかった範囲: 本人が自分に対して行う `PATCH /api/users/{id}` が DB の行を 1 件だけ書くこと、書き込みに失敗したときの `security_audit.persist` の警告、セッション作成に失敗したときに `auth.password_change` の行が残ること（テストが見ているのは `slog` の `user.update` だけ）。
- MySQL 上では、テーブルが作られること（冪等）しか確かめていない。MySQL での 200 への丸め・新しい順・ログイン名の結合・`RESTRICT` は、スキーマとコードの読解で確かめたが、実行して確かめていない。
- 未確認: 実際の API・本番での確認（コードの読解と上のテストだけ）。
- 範囲外（別カードの候補）: 保存期間の方針と削除ジョブ（個人情報の保持）、ユーザー削除と `RESTRICT` の関係、`logout-all` の監査イベント、DB に保存するイベントの拡大、`docs/openapi.yaml` の `limit` の説明（丸めの記述）、固定していない範囲（本人の `PATCH` の行数、書き込み失敗の警告、セッション作成に失敗したときの行、MySQL 上の一覧）のテスト。

### プロジェクト AI チャットの SSE が本番の配線で flush される（#340）

- 原因: `withRouteTimeouts` が SSE の POST も `http.TimeoutHandler` に通していた。`TimeoutHandler` は応答をためて `Flush` を持たないので、`delta` が全部 `done` と一緒に届いていた。
- 直し: `?stream=1` または `Accept: text/event-stream` の `POST /api/projects/{id}/ai-chat` は `TimeoutHandler` を通さず、同じ 50 秒を `context` の期限として持つ（`projectChatContext` の予算は `TimeoutHandler` のときと同じ）。判定のルールは `kanban.ProjectChatWantsStream` の 1 か所。
- 同時に直したこと: flush すると、切断後の `delta` の書き込み失敗で実チャッターがモデル呼び出しを打ち切り、質問が保存されない退行が出る。`projectChatSSE` は最初の失敗（書き込みか `Flush`）で壊れた扱いにし、以後は何も書かず成功を返す（警告は 1 回）。`bumpingWriter` に `FlushError` を足し、`ResponseController` 越しに内側の `Flush` の失敗が届くようにした。
- 確認: `buildHandler`（`main` が `Server.Handler` に渡すものと同じ）を `httptest.NewServer` で動かし、偽の Anthropic（1 回目はツール呼び出しの JSON、2 回目は SSE でゲートが開くまで止める）に対し、最初の `delta` が `done` より前、モデルの応答の終わりより前にクライアントへ届くことを読んで確かめた（ヘッダーと各行に 5 秒の期限）。分岐を外すと 5 秒で落ちる。存在しないプロジェクトへの SSE の POST は 404 の JSON。
- ストリームの途中の失敗: 履歴の切り詰めで保存が stale になったときは、`delta` を送った後なら `error` イベント（`code=invalid`）で終わり、JSON をストリームに混ぜない（前なら従来の JSON の 400）。`done` の本文が JSON にできないときは、固定の `server_error` の `error` イベントになる。それぞれテストで固定した。
- 変異: 6 件（期限の付与を外す、判定から経路の条件を外す、`broken` の確認を外す、書き込み失敗を返す、`FlushError` をなくす、判定から `Accept` を外す）はすべてテストが落ちる。
- 範囲外の観察: ツールがあるとき、実チャッターは 1 回目の呼び出しを `delta` なしの JSON で行う（`chatWithTools` の `callDelta`）。1 回目で答えが決まる質問は、画面では `done` まで何も出ない。ストリームを 1 回目にも広げるかは別カードの候補。
- 未確認: 実ブラウザ・Cloud Run（nginx 経由）での表示のタイミング。`http.Server` の `WriteTimeout`（60 秒）が実際に書き込みを切る挙動。
- 既知の制約: `delta` の書き込みと `Flush` は、受け取りが止まったクライアントでは `http.Server` の `WriteTimeout`（60 秒）まで止まり、その間はモデルのストリームを読めない。モデルの 40 秒の上限が先に尽きると、その回答は残らない（質問の保存と利用量の記録は独立して動く）。書き込みごとの期限（`SetWriteDeadline`）は別カードの候補。
- 範囲外（別カードの候補）: 1 回目の呼び出しのストリーム、書き込みごとの期限、SSE の再接続とハートビート、チャットの上限時間の見直し。

### 小さな用途の全ボード JSON が条件付き取得になる（#341）

- 原因: スプリント詳細（読込・プロジェクト切替・保存/開始/完了の再読込）、サイドバーのお気に入り、プロジェクト選択リスト（開くたびに他の全プロジェクト）が、`GET /api/board` を `If-None-Match` なしで取り直していた。`/api/board` は `Cache-Control: no-store` だが、サーバーは ETag を付け、revision が変わらなければ本文を読まずに 304 を返す。
- 直し: `BoardConditionalFetcher`（root）がプロジェクトのキーごとに ETag と本文を 1 組で持ち、2 回目以降は `If-None-Match` を付ける。304 のときは持っている本文を返す。3 経路はこのサービスを使う。サーバーは変えていない。
- 304 と snapshot: 選択リストの状態の点は `ProjectBoardCache` の snapshot から作る。snapshot は、取得した本文の ETag を `snapshotEtag` に記録し、304 でその ETag が一致するときだけ書き直しを省く（`revision` を進めない）。`putBoard`・prefetch・ラベルの反映など他の書き込みは記録を捨て、次の 304 で書き直す。別の経路（スプリント詳細など）が本文を新しくして snapshot が古いままのときも、304 で書き直す。
- ユーザーの切替: `AuthSession.clearSubject()` が `ProjectBoardCache.clear()` と並べて `fetcher.clear()` を呼ぶ。`clear()` の前に始まった応答は保存しない。実 HTTP のテストで、`clearSubject()` の後の GET に `If-None-Match` が付かないことを固定した。
- お気に入り: 今までどおり `projectId` を付けない（サーバーの既定のプロジェクト）。`activeId` を明示すると deep link での結果が変わるので、このカードでは変えていない。
- 変異: 14 件のうち 13 件はテストが落ちる（ETag を付けない、`clear()` で組を捨てない、`clear()` 前の応答を保存する、購読時でなく呼び出し時に ETag を取る、一致を見ずに 304 で省く、他の書き込みが記録を捨てない、ラベル反映が記録を捨てない、世代の検査を 304 の判定の後ろに置く、`clearSubject()` から `fetcher.clear()` を呼ばない、お気に入りに `projectId` を渡す、組の ETag が食い違う 304 に答える、304 の ETag で突き合わせる、`If-None-Match` なしの 304 の止め方を外す）。1 件（空の ETag の組を保存する）は、空の ETag を `If-None-Match` に使わない実装のため結果が変わらない同値の変異。
- 既知の制約: 組は最大でプロジェクト数分の本文を、`ProjectBoardCache` の snapshot と二重に、ログアウトまで持つ（上限なし）。304 が古い答えになるのは、revision の更新の失敗（ログだけ）と DB の直接編集のときで、`etag_memo.go` の TTL（60 秒）までは古いままになり得る。ボード画面のポーリングと同じ許容。200 のときの転送量は今までと同じ。
- 未確認: 実プロジェクトの件数・JSON サイズ・転送量（計測していない）。実ブラウザでの 304 の発生。
- 範囲外（別カードの候補）: ボード画面と favorites が同じ時刻に出す GET の 1 本化、favorites の `activeId` の明示（deep link で表示中のプロジェクトのお気に入りにする）、列ごとの件数だけを返す軽い API、`prefetch` の条件付き取得。

### AI チャットの添付画像が 304 で BLOB を読まない（#342）

- 原因: `GET /api/projects/{id}/ai-chat-images/{iid}/content` が、`If-None-Match` を照合する前に `bytes`（最大 5MiB）を読んでいた。ETag は `id` と本文の大きさだったので、304 のときも画像全体を MySQL から読んでいた。履歴のサムネイルも `loading="lazy"` が無く、会話を開くと全画像を一斉に取りに行った。
- 直し: `GetProjectAIChatImageMeta`（`bytes` を選ばない。戻り値は `ByteSize` を持たない `ProjectAIChatImageMeta`）で行を先に読み、所有を確かめて ETag を作る（`"<id>-<created_at の UnixMicro>"`）。一致すれば本文を読まずに 304。一致しなければ本文を読んで配信する。キャッシュ用ヘッダーは、304 または本文を読めた後にだけ付ける。履歴のサムネイルに `loading="lazy"` と `decoding="async"` を付けた。スキーマは変えていない（`byte_size` 列は足さない）。
- 前提: ETag が行の値から作られるのは、`bytes` が保存後に変わらないから。`UPDATE project_ai_chat_images` が `bytes`・`content_type`・`created_at` を書かないこと、`REPLACE` や upsert が無いことを、ソースを読むテスト（`TestProjectAIChatImageRowIsFrozenAfterInsert`）で固定した。`Repository` のコメントにも書いた。
- デプロイ時: ETag の形が変わるので、ブラウザの持つ ETag は一致せず 200 で取り直される。ローリングデプロイ中は旧 revision と新 revision が同時に応答するので、200 が複数回出ることがある（304 が 200 になるだけで、整合性は壊れない）。旧形式の ETag では 304 にならないことをテストで固定した。
- テスト（MySQL）: 実 MySQL への SQL を記録するコネクタ（`recordingConnector`）で、200 では `bytes` を選ぶ SQL が出る（記録が効いている）、304 の間は `bytes` を選ぶ SQL が 0 回（画像行を読む SQL は 1 回出る）、`GetProjectAIChatImageMeta` 単体の読みも `bytes` を選ばないことを固定した。MySQL のステータス変数（`Innodb_rows_read` など）は、メタも本文も主キーで 1 行を読むので値が同じで、代替にならない。別ユーザー・別プロジェクトは、所有者の正しい ETag を付けても 404 でキャッシュ用ヘッダーが付かない。未ログインは 401。MySQL とメモリの両方の実装で確かめた（メタの後に本文が消える場合だけメモリ）。
- 変異（実行した 12 件）: すべてテストが落ちる（304 でも本文を読む、ETag を `id` だけ・ミリ秒・旧形式にする、メタが `bytes` を選ぶ、メタの所有の絞り込みを外す、304 のキャッシュ用ヘッダーを外す、キャッシュ用ヘッダーを本文より前に付ける、SQL の記録を無効にする、`bytes` を書く `UPDATE` を足す、`loading="lazy"` を外す、`decoding="async"` を外す）。
- 未確認: 実際の画像サイズの分布と、本番での DB の読み出し量・応答時間の変化（計測していない）。実ブラウザでの 304。
- 範囲外（別カードの候補）: 縮小サムネイル（保存時の小さい派生画像と配信 API。表示は 4.5rem 角だが実体は原寸）、`byte_size` 列の追加、画像サイズの分布の計測。

### AI チャットのパネルを開くまでチャットのコードを読み込まない（#343）

- 原因: 全ページに描画される `AiChatFab` が `ProjectAiChat`（1,171 行）を静的 import しており、パネルを閉じたままでもチャットのコードが初期バンドルに入っていた。
- 直し: `<app-project-ai-chat>` を `@defer (on immediate)` で包み、パネルを開いたときに遅延チャンクとして読み込む。`@loading`（`読み込み中…`）と `@error`（再読み込みの案内）を置く。`ai-chat-page.ts` は元から遅延ルートなので、チャンクは共有される。予算は変えていない。
- ビルド（変更前 → 後）: `main` 589.77 kB → 430.69 kB（転送 143.57 kB → 111.08 kB）、`Initial total` 598.62 kB → 439.54 kB（転送 145.95 kB → 113.46 kB）。状態表示の CSS を足した後のビルドで測った。遅延チャンクは 60.89 kB（転送 15.41 kB。チャット本体はこのチャンクにあり、`main` はテンプレートの要素生成・CSS・動的 import の参照だけを持つことを、ビルド出力の grep で確かめた）。`initial` 予算の警告（500kB）は出なくなった。`item-detail.css`・`board.css` の `anyComponentStyle` の警告は、このカードの前から出ており、触っていない。
- テスト: `DeferBlockBehavior.Manual` で、開いた直後はチャットが無い → `Loading` で `読み込み中…` → `Complete` でチャットが出る、`Error` で再読み込みの案内が出て、失敗後も閉じるボタンで閉じられる、を固定した。すべての `openPanel` 呼び出しを、遅延読み込みを待つ `await openPanel(f)` に直した（fake timers が遅延読み込みを止めるので `advanceTimersByTimeAsync(0)` で進める）。読み込み中に閉じて開き直してもチャットは 1 つだけ、読み込み中に `新しいタブ` を押すと会話の指定なしで専用ページが開く、も固定した。失敗後に開き直したときに失敗状態が保持される挙動は Angular の仕様で、テストでは確かめていない（`ai-chat-fab.spec.ts` は 57 → 62 本）。
- 変異（実行した 3 件）: `@defer` を外す → 5 本すべて、`@error` を外す → 失敗表示の 2 本、`@loading` を外す → 読み込み表示の 1 本が落ちる。
- 既知の制約: 初めてパネルを開くときは、チャンクの読み込みの間 `読み込み中…` が出る（先読みはしない）。チャンクが読み込めなかった（デプロイ直後の古い画面など）ときは、そのブロックは失敗状態のまま残るので、ページの再読み込みが要る。
- 実ブラウザでの確認手順（未実施）: DevTools の Network で、パネルを開いた時点でチャット用の `chunk-*.js` が取得されること、オフラインで開くと `チャットを読み込めませんでした` が出ること。
- 未確認: 実ブラウザでの体感、実際の転送時間（ビルドの数値だけを確かめた）。
- 範囲外（別カードの候補）: ホバーやアイドルでの先読み、失敗時の再試行、他の常時描画のコンポーネントの遅延読み込み、`anyComponentStyle` の警告の解消。

### 影響しない書き込みでボードの版を進めない（#344）

- 原因: `withRevisionBump` は、除外一覧と「書き込みの前に決まる応答」（401 / 403 / 429 / 415）以外の書き込みで、版を 2 回進めていた。ヘッダーメニュー・リストの絞り込み・週報・性能とカバレッジの記録・API キーの保存や、400 / 404 / 409 で断られた要求でも、全員の 304 の近道が無効になっていた。
- 直し: 除外一覧に 9 ルート（`PUT /api/header-menu`・`/api/list-filter`・`/api/weekly-reports`、`POST` と `DELETE` の `/api/perf-records`・`/api/coverage-records`、`POST` と `DELETE` の `/api/users/me/api-keys`）を足した。400 / 404 / 409 / 422 を `revisionRejectedStatus` として中立にした。ただしジョブの 5 ルート（`revisionBumpJobPatterns`）は、途中の失敗で前の分が残るので、4xx でも進める。`bumpingWriter` は、ジョブのルートかどうか（`partialWrites`）を持ち、`skipsBump` で中立かを決める。
- 確かめた事実: 5 つの条件付き GET（`backlog`・`board`・`board/meta`・`getItem`・`getItemByNumber`）の応答に、除外した 9 ルートの書き込みは出ない（各データを読むのは自分の GET だけ）。実在のルートのパターンと一致する（`TestRevisionBumpExclusionsAreRealRoutes`）。
- テスト: `TestRevisionBumpByStatus`（表）、`TestRevisionBumpJobRoutesBumpOnRejections` と `...AreRealRoutes`（ジョブ 5 ルート）、`TestRevisionBumpExcludedSettingsAndRecordsLeaveTheRevisionAlone`（9 ルートが 2xx で終わり、版が変わらない。対照として `POST /api/items` は 2 回進む）、`TestRevisionBumpSkipsRejectionsDecidedBeforeAnyWrite`（400・404・409 の各 1 例）、`TestRevisionBumpDoesNotExcludeNeighbours`（`PUT /api/command-template-defaults`・`PATCH /api/users/1`・`POST /api/users` は進める）。
- 変異（実行した 5 件。変異ごとに `go vet` は通り、戻したあとは `cmp` で一致）: 除外から `PUT /api/header-menu` を消す → 9 ルートのテスト、`revisionRejectedStatus` から 404 を消す → `TestRevisionBumpByStatus` と 400・404・409 のテスト、除外に `PATCH /api/users/{id}` を足す → `TestRevisionBumpDoesNotExcludeNeighbours`、ジョブから `/api/sprints/run-weekly` を消す → ジョブの 2 本、`revisionNeutralStatus` に 500 を足す → `TestRevisionBumpByStatus` とジョブのテスト。
- 数値の確認: 除外に足したルートは 9 本（リストの 4 行）、`revisionBumpJobPatterns` は 5、`tryRevisionNotModified` の呼び出しは 5 か所。
- 既知の制約: 書き込みの後に 4xx を返す経路が将来できると、古い 304 が最大 60 秒返る（コメントで前提を残すだけで、テストでは検知しない）。コミットの後に行を読み直す経路（`ReplaceItemACL`・`CreateSprint` など）が、同時の削除で 404 になっても、削除した側が 2xx で版を進めるので古さは増えない（順序はテストで固定していない）。5xx は書き込みの後にも起きるので、進めたままにした。
- 未確認: 実際の保存頻度、本番での 304 の割合（効果は計測していない）。
- 範囲外（別カードの候補）: 版を 2 回進める仕組みを 1 回にする、ルートごとに版を分ける、`fail` の写しをテストで固定して前提を守る。

### 「AIに聞く」で OpenAI のモデルも選べるようにする（#396）

- 確かめ方: 偽の OpenAI（Responses API の SSE）と偽の Claude を相手に、単体テスト、`buildHandler` を通したテスト、実ブラウザで確かめた。
- 実ブラウザ（Chrome、MySQL 8.4）: 既定は Claude、OpenAI に切り替えると送り先の案内が出て、同じ会話の続きが OpenAI に届く。アイテムを探す質問で、推論の項目とツールの結果が 2 回目の要求に入る。401 のとき画面は固定文で、ログには `provider`・`model`・`upstream_code=invalid_api_key` だけが出る（鍵と OpenAI の文章は出ない）。読み直しても選択が残り、同じブラウザでも別の利用者（お試し）では Claude に戻る。Todo の作成の間は選べない。幅 288px に絞っても入力欄の並びははみ出さない。
- **本物の OpenAI とは通信していない**（鍵が無いため）。鍵を設定した後に、README の「OpenAI を使う」の手順 4 で確かめる。

### AI に、登録した人とお試しの合計の 1 日の上限を付ける（#405）

- 確かめ方: 偽の Claude を相手に、単体テスト、実 MySQL（同時の要求、日の境目、お試しの掃除の後）、実ブラウザで確かめた。主な分岐を 1 つずつ壊した 18 件は、すべてテストが落ちた。
- 実ブラウザ（Chrome、MySQL 8.4、上限を 3 件にした）: 登録した人が 3 件使うと、入力欄の上の案内が合計の上限に替わる。4 件目は断られ、書いた文が入力欄に戻る。Todo の作成は校正をせず原文で作り、その理由を出す。自分の 3 回が残っているお試しの人も断られ、「0時から、また使えます」は出ない。管理者は使え、設定画面に「3 / 3 件」と案内が出る。サーバーのログに `shared ai daily limit used=3 limit=3` が 1 行出る。
- **Cloud Logging のアラートは作っていない**（本番の環境が要るため）。`docs/ai-ops-limits.md` の条件は、ログが文字の行で出ることから決めた。作るときに、手順のとおり一度確かめる。

### 参加者の追加を、招待と承認にする（#406）

- 確かめ方: 単体テスト、実 MySQL（同時の招待・承認・追加・削除を含む）、実ブラウザで確かめた。
- 変異: 主な分岐を 1 つずつ壊した。落ちなかった 3 件は、余分な 2 つの条件（断られた招待を更新から除く、招待を消すときに `user_id` も照合する）が原因だった。条件を消し、関係する変異をやり直すと、すべて落ちた。分離レベルを既定に戻す、プロジェクトのロックを共有にする、の 2 件では、同時実行のテストがデッドロックを検出した。
- 実ブラウザ（Chrome、MySQL 8.4、登録した 2 人と管理者）: 居る人と居ない名前の招待で、文と一覧が同じ形になる。プロジェクトが 1 つも無い人にも、ヘッダーの下に件数が出る。参加するとプロジェクトが選ばれ、フォーカスは見出しに移る。断ると確認の文が出て、招待した人の一覧には残る。作成者が今までの追加を呼ぶと、招待に変わったと返る。管理者がすぐに追加すると、招待中の行が消える。

### アイテム・繰り返しルール・1 人の添付に上限を付ける（#407）

- 確かめ方: 同じ確かめを、実 MySQL とテスト用のメモリーの両方のリポジトリにかけた。同時の作成・移動・追加と、ロックを待った後に数えることは、実 MySQL で確かめた。CI には MySQL が無いので、上限の SQL は CI では確かめられない。
- 変異: 主な分岐を 1 つずつ壊した 21 件は、すべてテストが落ちた。1 件（アイテムに添付するときに、大きさの無い行を埋める）は最初は落ちず、テストを足した。
- ブラウザーでは確かめていない。画面の変更は、サーバーが返した理由を今ある欄に出すことだけで、部品のテストで確かめた。

### AI の全体の使用量と、コマンドのテンプレートの見える範囲を絞る（#409）

- 管理者以外の `GET /api/ai/usage` は 403、`GET /api/ai/credits` は全体の量（`limitTokens`・`usedTokens`・`remainingTokens`）を出さない。全体の上限に達したときだけ `unlimited` が false、`remainingTokens` が 0 になること
- 一般の利用者の設定画面には「AI 利用状況」が無く、「AI の残り」に、「AIに聞く」と校正の今日の残りが出ること。合計の上限に達した人には件数の代わりに理由が、AI が使えないときは理由だけが出ること
- 全体の上限に達したとき、「AIに聞く」は、管理者には「設定を開く」を、ほかの人には「管理者に上限の変更を依頼してください。」を出すこと
- 共通のコマンドのテンプレートが、管理者と、管理者が作ったプロジェクト（作成者の記録が無いものを含む）の参加者にだけ見えること。アイテムのプロジェクトではなく、人で決まること。ほかの人には 3 つの GET が空で、選択の PUT は 403 になり、保存済みの選択が残ること
- 見られない人のアイテム詳細に、「コマンド」「コマンド一覧」のボタンと「このアイテムで出すコマンド」の欄が出ないこと。一覧の読み込みに失敗したときは、欄に失敗の文が出ること

### 題名を外部へ取りに行く回数に上限を付ける（#408）

- 確かめ方: 偽の GitHub・偽の Web ページ・偽の DNS を相手に、時計を進める単体テストと、HTTP を通したテストで確かめた。同時の要求は `-race` で確かめた。
- 変異: 主な分岐を 1 つずつ壊した 33 件は、すべてテストが落ちた。2 件（ログの番号の衝突、全員の合計の付け忘れ）は最初は落ちず、テストを足した。
- **本物の GitHub や Web ページは相手にしていない。** 画面は変えていないので、ブラウザーでも確かめていない。

### コメントの「投稿」ボタンの見た目を整える（#410）

- 確かめ方: 単体テストで、「投稿」と編集中の「保存」だけに `primary` が付くことを確かめた。
- 実ブラウザ（Chrome、画面の幅 1,470px）: 編集中は「保存」と「投稿」の 2 つに `primary` の色が出る。「投稿」と「添付」、「保存」と「キャンセル」は、高さ（41.6px）・角の丸み・文字の大きさがそろい、並び順は変わらない。押せない間は薄くなる。コメント欄を幅 320px に狭めても、はみ出さない。
- 画面全体を携帯の幅にした確認と、携帯の実機での確認はしていない（ウィンドウを縮められなかった）。ボタンの見た目に、画面の幅で変わる CSS は無い。

### ヘッダーの選択の一覧から、使わないプロジェクトを隠す（#411）

- 確かめ方: 同じ確かめを、テスト用のメモリーと実 MySQL の両方のリポジトリにかけた（自分だけに効く、使えないプロジェクトは 404、参加し直すと表示に戻る）。画面は部品のテストで確かめた。
- 実ブラウザ（Chrome、画面の幅 1,456px、MySQL 8.4、プロジェクト 26 件）: キーボードだけで、一覧を開き、「表示するプロジェクトを選ぶ」へ進み、チェックを外し、Escape で選択のボタンに戻れる。外した物は、読み直した後も一覧に出ない。URL から開くと、隠した物も一覧の先頭に出る。Tab で外へ出ると閉じる。保存に失敗すると、チェックが戻り、プロジェクト名の付いた文が出る。長い名前でも、枠を幅 288px に狭めても、横にはみ出さない。
- 変異: 主な分岐を 1 つずつ壊した 42 件は、すべてテストが落ちた。
- 画面全体を携帯の幅にした確認、携帯の実機、読み上げソフトでの確認はしていない。別の利用者に効かないことは、ブラウザーでなくサーバーのテストで確かめた。

### スプリントの詳細で、欄を編集したまま「開始」「完了」を押す（#398）

- 直す前（Chrome、基本情報の `PATCH` を 1 秒遅らせた）: ゆっくり押すと、押し下げた時にボタンが無効になり、クリックが届かず開始されない。すぐ離すと、保存と開始の要求が並んで出る。名称を空にして「完了」を押すと、エラーと一緒に確認のダイアログも開く。
- 直した後（`PATCH` を 1.5 秒遅らせた）: ゆっくり押しても、「開始中…」になり、保存が届いた後に開始の要求が 1 回だけ出る。名称が空のとき、通信に失敗したときは、開始も完了もせず、エラーを出して入力を残す。失敗した後にもう一度押すと、保存してからダイアログが開く。Tab と Enter だけでも同じ。
- 保存を待つ間に、履歴で別のスプリントの詳細へ移ると（離れる確認で OK）、保存だけが届き、どちらのスプリントも開始されない。
- 変異: 主な分岐を 1 つずつ壊した 20 件は、すべてテストが落ちた。
- 携帯の実機と Safari では確かめていない。完了のダイアログを閉じた後、フォーカスは「完了」に戻らない（編集していないときも同じで、この変更の前からの動き）。

### スマホ表示のステータス選択をチェックボックスに一本化する（#412）

- 確かめ方: 単体テストと、本番用にビルドした画面（偽の API、アプリ内のブラウザー）で確かめた。
- 幅 375px: 「表示するステータス」のセレクトボックスは出ない。何も選ばなければ 5 列が縦に並び、チェックした列だけになり、外すと戻る。横にはみ出さない。Todo のカードを下の Doing までドラッグすると、Doing に移って保存される（マウスの操作を画面の中から送って確かめた）。
- 幅 1280px: 「自由配置」が出る。ステータスで絞り込んでも、列はすべて残る。（#428 で、チェックした列だけを出すように変えた）
- 変異: 主な分岐と文言を 1 つずつ壊した 5 件は、すべてテストが落ちた。
- 携帯の実機、読み上げソフト、本物のサーバーでは確かめていない。

### ヘッダーの全プロジェクトの件数を Todo だけにする（#414）

- 確かめ方: 単体テストと、本番用にビルドした画面（偽の API、アプリ内のブラウザー）で確かめた。応答は Todo 12・Doing 3・Review 2。
- 幅 1500px: 「全プロジェクト Todo 12」が 1 行に出る。幅 375px: 「全プロジェクト」と「Todo 12」が 2 行に積まれ、ページは横にはみ出さない。どちらも Doing と Review は出ず、読み上げの名前は「全プロジェクトのTodo 12件」。
- Todo が 0 件（Doing 3・Review 2）: 表示が隠れ、読み上げの名前も付かない。取得の失敗（500）: 「—」になり、名前は「全プロジェクトのTodo件数 —」。
- 変異: 0 件と未取得の分岐を 1 つずつ壊した 3 件は、すべてテストが落ちた。
- 携帯の実機、読み上げソフト、本物のサーバーでは確かめていない。

### Done を 30 件までにし、超えた分をアーカイブへ移す（#413）

- 確かめ方: 実 MySQL のテストで、Done に入る経路（作成、繰り返し、状態の変更、プロジェクトの変更、ドラッグ、ゴミ箱から戻す、アーカイブの解除）ごとに、30 件ある Done に 1 件入れると最も古い 1 件だけが移ることを確かめた。同時に入れても 30 件を超えず、デッドロックも起きない（上限の処理が無い段階のテストでは、同時の作成でデッドロックが起きていた）。
- 本物のサーバー（使い捨ての MySQL 8.4、本番用にビルドした画面、アプリ内のブラウザー、幅 1500px）: Done が 45 件ある DB で起動すると、古い 15 件が移って 30 件になる。Todo のカードを Done へドラッグすると、Done は 30 件のままで、最も古い 1 件がアーカイブの画面の先頭に出る。「元の列へ戻す」を押すと、戻したものは Done に残り、次に古い 1 件が代わりに移って、再読み込みしなくても一覧の先頭に出る。
- 変異: 主な分岐、並び順、各経路の呼び出しを 1 つずつ壊した 28 件は、すべてテストが落ちた。2 件（Close にも上限がかかる、ゴミ箱のアイテムも数える）は最初は落ちず、テストを足した。
- 本番のデータでは確かめていない。携帯の実機と読み上げソフトでも確かめていない（画面の変更は、アーカイブの説明の文と、解除した後に一覧の先頭を取り直す処理）。

### 大きい本文を、アップロードの経路だけに限る（#417）

- 確かめ方: `deploy/Dockerfile` と同じダイジェストの nginx で `deploy/nginx.conf` を動かし、後ろに応答だけを返すサーバーを置いた。IP を変えるため、確かめる間だけ `set_real_ip_from` を広げた。
- 直す前: 2MiB を超える本文が、ログインと会員登録の経路でも後ろのサーバーに届く。
- 直した後: ログイン、会員登録、お試し、`/api/items`、アップロードに似た別の経路は、2MiB を 1 バイト超えると 413 になり、後ろに届かない。分割転送でも同じ。ちょうど 2MiB の本文は通る。2 つのアップロードの経路は、26MiB が通り、28MiB は 413 になる。
- 同時の数: 1 つの IP で 4 件つないだまま送ると、5 件目は 503 と「添付処理が混雑しています。…」の JSON が返る。`PUT`、分割転送、本文付きの `GET` も同じ。本文の無い `GET` と、別の IP は通る。合わせて 8 件つなぐと、9 件目は 503 になる。その間も `/api/items` は通る。1 件が終わると、次が通る。後ろのサーバーが返した 503 は、そのまま届く。
- `frontend/nginx.conf` でも、本文の上限は同じ結果になった。
- 検査スクリプトは、設定を 1 か所ずつ壊した 23 通りで落ちる。
- 本番の Cloud Run と、本物の動画では確かめていない。

### Go の標準ライブラリの脆弱性（#418）

- 直す前: `govulncheck` で、アプリのコードから呼ばれる脆弱性が、本番のビルドの go1.27.4 で 6 件、`go.mod` の go1.26.11 で 5 件。
- 直した後: go1.27.5 と go1.26.12 のどちらでも 0 件（CI と同じ版の `govulncheck`）。
- `deploy/Dockerfile` の `api-build` の段でできた `/server` は、`go version` で go1.27.5。
- `go vet ./...` と `go test ./...` は、両方の版で通る。使い捨ての MySQL 8.4 につないだ `internal/kanban` の 1,571 件は、go1.27.5 ですべて通る（スキップなし）。
- 本番には、次にデプロイするまで効かない。

### API キーの本数の上限（#419）

- テスト: `api_key_limit_test.go`（MySQL とメモリの両方）。21 本目は、全プロジェクト用も限定も 409 になる。管理者とほかの人は断られない。発行と失効を繰り返しても、失効した行は 21 行を超えない。残すのは、発行ではなく失効が新しい行である。残り 2 本のときの 8 件の同時の発行は、2 件だけが通る（MySQL）。限定キーの発行は、`projects` のロックを待たない（プロジェクトの作成と止まり合わない）。
- 実装を 1 か所ずつ壊した 8 通り（`FOR UPDATE` を消す、`projects` をロックするなど）で、テストが落ちる。
- 使い捨ての MySQL 8.4 につないだ全テストが通る（スキップなし）。手元の負荷が高いと、`TestMySQLImportAndDeleteConcurrent` と `TestMySQLListSprintsStatementCountDoesNotGrowWithSprintsOrItems` が期限（20 秒と 3 秒）を超えて落ちることがある。前者は変更前の main でも落ちた。
- 画面では確かめていない。断られた文が出る欄は、ほかの失敗と同じ。

### 脆弱性と秘密情報の検査の手元での実行（#420）

- `scripts/security-checks.sh` は、この変更のコミットで 6 つの検査（`govulncheck`、`npm audit` 2 つ、mcp のテストとビルド、`deploy-guards.sh`、`gitleaks`）が全部通る。
- 壊したコミットでは、6 つとも落ちて終了コードが 1 になる。壊した所は、本番のイメージの Go（1.27.4）、`go.mod` の Go（1.26.11）、脆弱な npm の依存（frontend）、lock ファイルに無い依存（mcp）、`server_tokens on`、足した次のコミットで消した偽のトークン。トークンは、同じコミットに全部を許可する `.gitleaks.toml`、`gitleaks:allow`、`.gitattributes` の `-diff` を足しても見つかり、値は表示されない。
- 実行中に TERM を送ると、終了コードが 130 になり、コンテナと一時フォルダは残らない。無いコミットと、`origin/main` を含まないコミットは、検査せずに断る。
- 時間は計算機の混み具合で大きく変わる（約 1 分半から 10 分ほど）。
- `deploy-guards.sh` は、Debian のコンテナと macOS で、13 本の検査と 8 本の `--selftest` が通る。

### ステータスのチェックボックスと表示を一致させる（#428）

- 確かめ方: 単体テストと、本番用にビルドした画面（偽の API、アプリ内のブラウザー）で確かめた。
- 幅 1280px: 保存した絞り込みが Todo と Doing のとき、その 2 列だけが出る。チェックを変えるたびに、チェックの入ったステータスと列が一致する。最後の 1 つを外すと、全部にチェックが入って全列が出る。絞り込んだまま列を追加すると、その列にチェックが入って表示され、読み直しても残る。
- 幅 375px: 同じく一致し、横にはみ出さない。
- バックログ: 保存した絞り込みが Todo だけのとき、Todo だけにチェックが入り、チェックを変えると件数と一覧が合わせて変わる。
- 変異: 主な分岐を 1 つずつ壊した 11 件は、すべてテストが落ちた。
- 携帯の実機、読み上げソフト、本物のサーバーでは確かめていない。

### スマホ幅でのアイテム詳細の見出し（#429）

- 確かめ方: 本物のサーバー（使い捨ての MySQL 8.4）と開発用の画面（アプリ内のブラウザー）で、要素の位置と `scrollWidth` を測った。
- 直す前: 幅 375px で、サイドバーを閉じても開いても「アイテムの詳細」が 1 文字ずつの 7 行になり、サイドバーを閉じた幅 320px ではページの幅が 371px になる。
- 直した後: サイドバーを閉じた幅 320・375・750px で、見出しは 1 行、ボタンはその下に並び、ページは横にはみ出さない。コマンドのメニューは、いちばん広い 280px でも画面の中に開く。
- 幅 751・768px: サイドバーを開くとボタンが見出しの下の行へ移り、右にそろう。768px で AI チャットを横に開いても、サイドバーの開閉によらず、ボタンは本文の欄に、メニューは画面に収まる。両方を開いたときは、見出しが 2 行になる。
- 幅 1280px: ボタンとメニューの位置は、直す前と同じ。
- スマホの幅でサイドバーを開いたままにすると、見出しは約 3 文字ずつ（320px では約 1 文字ずつ）に折り返し、ページは横にはみ出す。
- 携帯の実機、読み上げソフト、本番用にビルドした画面では確かめていない。

### 細い画面の「AIに聞く」のパネル（#430）

- 確かめ方: 本物のサーバー（使い捨ての MySQL 8.4）と開発用の画面（アプリ内のブラウザー）で、アイテムの詳細からパネルを開いて測った。
- 直す前: 幅 375px でサイドバーを閉じていると、パネルが 52〜427px に出て右が切れ、「送信」は画面の下に隠れる。
- 直した後: 幅 320・375・600・640px で、サイドバーの開閉と会話の履歴の開閉によらず、パネルの中のボタンと入力欄がすべて画面に収まり、ページは横にはみ出さない。
- 幅 375px でパネルを閉じると、本文の位置とページの幅は開く前に戻る。
- 幅 1280px: パネルと本文の位置は、直す前と同じ。
- AI は未設定の状態で測った。会話の中身がある画面、携帯の実機、本番用にビルドした画面では確かめていない。

### 細い画面での、画面の見出しとボタンの並び（#431）

- 確かめ方: 本物のサーバー（使い捨ての MySQL 8.4）と開発用の画面（アプリ内のブラウザー）で、見出しの横にボタンがある 8 画面と設定の画面を測った。中の文字の右端、ボタンの位置、ページの幅を見た。
- 直す前: サイドバーを閉じた幅 375px のロードマップで、見出しが 3 行に折り返し、ボタンの右端が 389px に出て、ページの幅が 390px になる。
- 直した後: サイドバーを閉じた幅 320・375px で、文字が固定の見出しは 1 行になり、ボタンは見出しの下へ移る。文字もボタンも枠に収まり、ページは横にはみ出さない。長いスプリント名は複数行に折り返す。
- 空白の無い 58 文字の英数字のスプリント名（サイドバーを閉じた幅 375px）: 枠の中で折り返す。直す前は、幅 768px でもページが 1176px に広がっていた。
- 幅 768px: サイドバーの開閉によらず収まる。ロードマップで「AIに聞く」のパネルも開くと、ボタンは見出しの下へ移る。サイドバーとパネルを両方開いたときだけ、ボタンが枠より 3px 広い。パネルには隠れない。
- 幅 1280px: ボタンの位置と見出しの高さは、直す前と同じ。
- 携帯の実機と、本番用にビルドした画面では確かめていない。

### ボードの Done を更新日時の新しい順に並べる（#432）

- 確かめ方: 本物のサーバー（使い捨ての MySQL 8.4）と開発用の画面（アプリ内のブラウザー）で、Done に 3 件を置いて操作した。
- 切り替え: ボタンを押すと、最後に直したアイテムが先頭に来る。読み込み直しても残る。
- ドラッグ（幅 1700px、マウス）: Todo から Done の下の方へ落とすと、画面でも保存した順でも先頭になる。Done の中で動かしても、並びも保存した順も変わらず、変えられないことを読み上げの欄に出す。Done の 2 番目に見えているアイテムを Doing へ移すと、そのアイテムが移る。
- 自由配置: 切り替えるとボタンが消え、保存した順に縦へ並ぶ。上詰めに戻すと新しい順に戻り、保存した順は変わらない。
- 幅 375px: ボタンは「＋」の左に収まり、ページは横にはみ出さない。
- 指でのドラッグ、スクリーンリーダーの読み上げ、携帯の実機では確かめていない。

### Todo の作成を選んだら横断検索のチェックを外す（#442）

- 確かめ方: 部品のテスト（直す前に失敗することを確かめた）と、本番用にビルドした画面（偽の API、アプリ内のブラウザー）。
- 横断検索にチェックを入れて「Todoアイテムの作成」を入れると、横断検索はチェックが外れて無効になり、保存値は `0` になる。Todo を外しても、チェックは外れたまま。
- 本物のサーバーと携帯の実機では確かめていない。

### 対象環境の一覧表示と設定ダイアログ（#443）

- 確かめ方: 部品のテストと、本番用にビルドした画面（偽の API、アプリ内のブラウザー）。
- 一覧は対象環境をラベルで出し、「対象環境」ボタンは管理できるプロジェクトの行だけに出る。
- ダイアログの「×」と「保存」で閉じると、開いたボタンにフォーカスが戻る。直す前は、どちらも body に落ちた。
- 携帯の幅（375px、エミュレーション）でダイアログとラベルが折り返し、横にはみ出さない。
- 本物のサーバーと携帯の実機では確かめていない。
