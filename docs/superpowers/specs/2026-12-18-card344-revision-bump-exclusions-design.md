# カード 344 設計書: ボードの版を上げなくてよい書き込みを広げる

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/344?project=1（関連: #315 版による 304 近道）

## 問題

カードの改善案は「影響しない保存系・投稿系のルートを除外リストに足す。4xx（400/404/409/422）も中立にする」で、両方がこのカードの範囲。

`withRevisionBump`（`backend/internal/kanban/revision_bump.go`）は、GET・HEAD・OPTIONS 以外のリクエストで、応答の直前とハンドラー終了後の 2 回、`board_revision` を進める。版が進むと `etagMemo` が無効になり、5 秒ポーリング中の全クライアントの次の 1 回が、DB 読み取り → JSON 生成 → SHA-256 → 304 の高コストの経路になる。除外は AI チャット・ログイン系・`pr-titles`・`link-previews`・`purge` だけで、ボード・バックログ・アイテム詳細の応答に影響しない保存（ヘッダーメニュー、リストの絞り込み、週報、性能・カバレッジの記録、API キー）や、書き込みの前に決まる 400/404/409 でも版が進む。

## 実装の事実（読んで確かめたこと）

- 版を読む 304 近道は 5 つの GET だけが使う: `backlog`、`board`、`boardMeta`、`getItem`、`getItemByNumber`（`handler.go` の `tryRevisionNotModified`）。
- 次の機能の読み取り元（`GetHeaderMenu`、`GetListFilter`、`GetWeeklyReport`、`ListPerfRecords`、`ListAPIKeys`、カバレッジの一覧）は、それぞれの専用の GET ハンドラーだけで、上の 5 つの応答には出ない。
- API キーは認証（ミドルウェア）で使われ、304 近道は認証の後に判定される。キーの作成・失効は、閲覧者や権限を変えない（ユーザーの役割・状態・ACL の変更は、除外せず版を進める）。
- 非 GET ハンドラーを `HandleFunc` の一覧から全て読んだ（ハンドラー → リポジトリのメソッドまで追い、`fail` と各 `failXxx` が写す 400/404/409 のエラーと、`dbError` が MySQL のエラー番号を写す先を確認した）。通常のルートは、検証 → 1 トランザクション（失敗はロールバック）→ 返信の順で、**データを永続化したあとで 400・404・409 を返す経路は無い**。コミット後の失敗（添付の保存先の失敗、誤記修復など）は 5xx になる。`422` を返す経路は今は無い。
- **例外は、複数件を 1 件ずつ書くジョブの 5 経路**（`POST /api/trash/purge`、`/api/recurring/run`、`/api/sprints/run-weekly`、`/api/archive/auto-archive`、`/api/admin/repair-doubled-text`。スケジューラーと管理者が呼ぶ。洗い出しは、非 GET ハンドラーのうち、リポジトリの呼び出しがループ・バッチ・ページ送りで複数回書くもの、または `/run`・`/purge`・`auto-` のような一括処理の名前を持つものを読んだ）。途中で失敗すると前の分が残る。例: `RunWeeklySprints`（`sprint_weekly.go`）は規則ごとに `ExecContext` で INSERT し、`dbError` が MySQL の 1452 を `ErrProject`（400）、1451 を `ErrProjectConflict`（409）に写す。`ArchiveDoneItems` はバッチごとにコミットする。このため、ジョブ経路は 4xx でも版を進める（`repair-doubled-text` は 4xx にならないことまでは確かめきれていないので、安全側に倒して含める）。
- 認証より前の応答: ジョブ経路（認証を共有する 4 経路）は認証前に 415（JSON でない）または 403（トークンも管理者も無い）、それ以外の匿名の POST は 401 で、どれも既存の中立のステータス。匿名の呼び出しが 400/404 に届く道は無い。認証済みの低権限ユーザーが不正な本文で版を動かせなくなるのは、むしろ改善。
- 競合による例外が 1 つのクラスで残る: コミット後に行を読み直して、その間に別のリクエストが行を消すと `ErrNotFound` で 404 になる（`ReplaceItemACL`、`CreateSprint`、`CreateRecurringRule` など）。その行を消す側も非 GET で、2xx で終わる限り、自分のコミットの後に版を進めるので、版は書き込みより先に進む。消す側も書き込みの後に 4xx で終わる経路が無い（上のジョブ経路を除く）ことと合わせて、新しい古さは増えない。
- 既存のテスト（`revision_bump_test.go`）は、400・404・409 が 2 回進むこと、`PUT /api/list-filter` が除外されないことを固定している。これらを新しい決まりに合わせて直す。

## 決めたこと

1. **除外するルートを足す**（`revisionBumpExclusions`）: `PUT /api/header-menu`、`PUT /api/list-filter`、`PUT /api/weekly-reports`、`POST /api/perf-records`、`DELETE /api/perf-records/{id}`、`POST /api/coverage-records`、`DELETE /api/coverage-records/{id}`、`POST /api/users/me/api-keys`、`DELETE /api/users/me/api-keys/{id}`。足さないもの: ユーザー・プロジェクト・ラベル・テンプレート・スプリント・コメント・添付・ACL など、5 つの応答に出るもの。
2. **中立にするステータスを足す**: 400・404・409・422 を、新しい関数 `revisionRejectedStatus` に置く（既存の `revisionNeutralStatus` は 401・403・429・415 のまま）。「書き込みの前に決まる応答」という既存の考え方の延長で、理由は上の事実。**ジョブの 5 経路は対象外**（`revisionBumpJobPatterns` という別の一覧に持ち、401・403・429・415 だけを中立にする）。5xx（特に 500・503）と 2xx・3xx、ステータスが決まらないまま終わったとき（パニック）は、これまでどおり進める。422 は今は返す経路が無いが、将来の追加で版が不用意に進まないよう含める。
3. **決まりを守らせる注意をコードに書く**: `revisionRejectedStatus` のコメントに、「書き込みの後に 400/404/409/422 を返さない。書き込みの後の失敗は 5xx にする。複数件を非トランザクションで書くジョブ経路は `revisionBumpJobPatterns` に足す」という前提を書く。`revisionNeutralStatus` の既存のコメント（「何も書き込む前に決まる応答」）も、新しい分け方に合わせて直す。ハンドラーを足す人がこの前提を知れるようにする。
4. **ドキュメントを直す**: `docs/api.md` の「ボードの版」の段落を箇条書きに分け、中立のステータス（401・403・429・415 と、400・404・409・422）、除外の考え方（ボード・バックログ・アイテム詳細の応答に出ない保存）、ジョブ経路は 4xx でも進めること、を書く。ルートの一覧そのものは書かず、`revision_bump.go` を参照させる（一覧が 2 か所でずれないように）。
5. **テストで固定する**（完了条件）:
   - 単体: `TestRevisionBumpByStatus` の表（`withRevisionBump` 越しに `revisionNeutralStatus` と `revisionRejectedStatus` を確かめる。400・404・409・422・401・403・429・415 は 0 回、200・201・204・500・503 は 2 回）。除外の一覧が実在のルートであること（既存のテスト）と、除外されない隣のルート（既存の `TestRevisionBumpDoesNotExcludeNeighbours` から `PUT /api/list-filter` を外し、`PUT /api/command-template-defaults`、`PATCH /api/users/1`、`POST /api/users` のような実在する近い別のルートを足す。実在しないパス（`PUT /api/list-filter/x` など）は、除外の一覧が空振りしても通るので、検査としては使わない）。
   - 結合（`NewHandler(fresh())` に実際のリクエスト）: 追加した 9 ルートの成功のリクエストで、版が変わらないこと。各リクエストが 200・201・204 で終わることも確かめる（4xx のまま通って「版が変わらない」とならないように）。準備: `perf-records`・`coverage-records` は `?projectId=1`、`weekly-reports` は `?weekStart=2026-11-29`、`DELETE` 系は先に作った記録の ID、ログイン済みの Cookie（`request` ヘルパー）。比較対象として、アイテムの作成で版が 2 進むこと。さらに、新しく中立にした 400 の 1 例（不正な本文の `POST /api/items`）と 404 の 1 例（存在しないアイテムの `PATCH`）で版が変わらないこと。ジョブ経路は、4xx の応答でも版が 2 進むこと（`revisionBumpJobPatterns` の単体テスト: 404 と 400 を返すダミーのハンドラーで、ジョブ 5 経路が 2 回進む。非ジョブの 400 が 0 回であることは `TestRevisionBumpByStatus` が固定する）。409 の例として、重複した列名の `POST /api/columns` で版が変わらないこと。
   - 変異: 除外から 1 ルートを消す、`revisionRejectedStatus` から 404 を消す、除外を広げすぎる（`PATCH /api/users/{id}` を足す）、`revisionBumpJobPatterns` から 1 経路を消すのそれぞれで、テストが落ちること。

6. **構造の変更**: `bumpingWriter` に、ジョブ経路かどうか（`partialWrites`。`withRevisionBump` が `isRevisionBumpJob` で決める）を持たせ、`skipsBump` が使い分ける（ジョブ経路は `revisionNeutralStatus` のみ、それ以外は `revisionNeutralStatus` か `revisionRejectedStatus`）。`settle` と、パニックを含む終了時の `defer` の 2 か所が `skipsBump` を使う。除外とジョブの照合は共通の `newPatternMatcher` で作る。外部（`cmd/server` ほか）からの参照は `handler.go` の組み立てだけで、影響しない。
7. **競合の順序**: 書き込みのコミットは、2xx で終わる側の bump より前に起きる。bump は応答の直前（と終了後）で、コミットの後だから。この順序は再現が難しいので、テストでは固定しない（範囲外に書いた）。
8. **テスト名の対応**: 単体は `TestRevisionBumpByStatus`・`TestRevisionBumpJobRoutesBumpOnRejections`・`TestRevisionBumpJobRoutesAreRealRoutes`・`TestRevisionBumpDoesNotExcludeNeighbours`、結合は `TestRevisionBumpExcludedSettingsAndRecordsLeaveTheRevisionAlone`（9 ルート）・`TestRevisionBumpSkipsRejectionsDecidedBeforeAnyWrite`（400・404・409 の各 1 例）。

## 範囲外

- 版を 2 回進める仕組み（応答の前後）を 1 回にすること、ルートごとに版を分けること、MySQL への書き込み頻度の計測。
- 競合の順序（書き込みのコミットの後に、消す側が版を進めること）のテストでの固定。再現が難しいため。
- 除外の一覧の自動検査（ルートごとに「5 つの応答に出るか」を機械的に判定する仕組み）。
- 書き込みの後に 4xx を返す経路が将来できたときの検知（コメントで前提を残すだけ。`fail` の写しをテストで固定する案は別カードの候補）。
- 除外の効果（DB 読み取りの削減、304 の割合）の計測。効果の確認は別カードにする。

## 未確認

- ヘッダーメニュー・リストの絞り込み・週報の実際の保存頻度（カードの未確認の点のとおり）。ここでは、頻度に関わらず、版を進める必要が無いことを確かめた。
