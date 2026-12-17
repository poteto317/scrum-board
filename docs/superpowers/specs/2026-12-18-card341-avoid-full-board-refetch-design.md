# カード 341 設計書: 小さな用途のために全ボード JSON を無条件に取り直さない

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/341?project=1

## 問題

次の 3 つの経路が、小さな用途のために `GET /api/board`（全ボード JSON）を、条件付き GET（ETag と 304）を使わずに取り直している。

1. `sprint-detail.ts`: 読込・プロジェクト切替・アクション後の `reloadSprint` の 3 か所で `forkJoin({ sprint, board })`。ボードから使うのは候補アイテムの一覧だけ。
2. `favorites-session.ts`: アプリ起動時とプロジェクト切替ごとに `api.board()`。使うのは `favorite` のアイテムだけ。ボード画面では同じ GET が 2 本並ぶ。
3. `project-switcher.ts` の選択リストを開くたびに、`ProjectBoardCache.refreshOthers` が他の全プロジェクトのボードを強制再取得する（状態の点のため）。

`/api/board` は `Cache-Control: no-store` だが、バックエンドは `replyJSONWithETag` で ETag を付け、`etagMemo` がボードの revision から本文を読まずに 304 を返す。既に `Api.boardConditional`（`If-None-Match`、304 を `notModified` に写す）と `resolveBoardConditional`（`boardConditional` を持たない部分的なテスト用の Api への後退）があり、ボード画面のポーリングは使っている。上の 3 経路だけが使っていない。

## 実装の事実（読んで確かめたこと）

- `GET /api/board` は ETag を返し、revision が変わらなければ 304（`handler.go` の `replyJSONWithETag`、`etag_memo.go`）。書き込みは revision を動かす（`withRevisionBump`）ので、書き込みの後の 304 は古い答えにならない。revision の更新は best-effort（失敗はログだけ）で、`etag_memo.go` の TTL（60 秒）のコメントのとおり、通知されない変更（更新の失敗、DB の直接編集）では最大 60 秒古い答えになり得る。これはボード画面のポーリングと同じ許容とする。revision はグローバルなので他のユーザーの変更も反映され、`canEdit` などはメモが viewer 単位。
- `getJSONConditional` は、`etag` があれば `If-None-Match` を付け、304 を `{ status: 'notModified', etag }` に写す。
- `ProjectBoardCache.refreshOthers` は `enqueueBoardRefresh` で `api.board(id)` を、同時実行 2 本（`MAX_IN_FLIGHT`）の待ち行列で呼ぶ。応答は `boardWriteGen` と `epoch` が合うときだけ `writeBoardSnapshot` で書き、書くたびに `revision` を進める（選択リストの点が再計算される）。
- `AuthSession` は `projectBoardCache.clear()` を呼ぶ（ログアウト・ユーザーの切替）。`clear()` は `epoch` を進めて遅れた応答を捨てる。
- `buildSprintMemberCandidates` は、ボードのアイテムのうち編集できるものと、スプリントのメンバーから候補を作る（結果は `sort` するだけで、元のアイテムは書き換えない）。`favoritesFromBoard` は読み取りだけ。
- 3 経路とも、取得したボードの `items` だけを使う。
- `api.board()`（`projectId` なし）はサーバーで保存済み設定の `ActiveProjectID` のボードを返す。クライアントの `activeId` は、URL の `?project=` による deep link（`ephemeralActiveView`、設定は PATCH されない）で保存済み設定とずれることがある。 favorites は今までどおり `projectId` なしで取得し、挙動を変えない。

## 決めたこと

設計は、完了条件（3 経路が、最初の取得を除いて条件付き GET になり、304 のとき取り直さない）に必要な最小にする。重なった取得の 1 本化（共有）や、取得の順序の管理は入れない（決めたこと 8）。

1. **条件付き取得を 1 か所にまとめる。** 新しい root のサービス `BoardConditionalFetcher`（`board-conditional-fetcher.ts`）を作る。`fetch(api, projectId?)` は、プロジェクトのキー（`etagFetchKey`。`undefined` は 0）ごとに、最後の ETag と本文を**1 組で**持つ。ETag があれば `If-None-Match` を付けて `resolveBoardConditional` で取得し、200 なら組を保存して本文を返し、304 なら持っている本文を返す。戻り値は `{ board, etag, notModified }`。ETag と `epoch` は `defer` で包んで**購読の時点**で取る（`fetch()` を呼んだあと `clear()` し、そのあとで購読しても、古い ETag を送らない）。
2. **ETag が空のとき。** 200 に ETag が付かない場合（サーバーが付けない、`boardConditional` を持たない部分的なテスト用の Api で `resolveBoardConditional` が `etag: ''` を返す場合）は、組を保存せず、`If-None-Match` も付けない（毎回無条件の取得）。「2 回目が 304」のテストは `boardConditional` を持つモックが前提。
3. **本文は複製しない。** 3 経路は読み取りだけなので（`favoritesFromBoard` と `buildSprintMemberCandidates` は元を書き換えない）、`Readonly<BoardData>` で返す（浅い `Readonly` なので `items` の要素は型では守られない。「読み取りだけ」は規約とテストで守る）。書き込み先に渡す所（`ProjectBoardCache.writeBoardSnapshot`）は既に複製するので、そこが境界になる。`SprintDetail` が取得した `items` を書き換える箇所があれば（実装時に確認）、その箇所だけ浅いコピーを渡す。
4. **世代と `clear()`。** `epoch` を fetcher が持ち、`clear()` で進める。`clear()` を呼ぶのは `AuthSession.clearSubject()`（ログアウト・ユーザーの切替）で、`projectBoardCache.clear()` と並べて `fetcher.clear()` を直接呼ぶ（`ProjectBoardCache` は注入を持たず `new` で作るスペックが多いので、fetcher を持たせない。`clearSubject()` を通らずにユーザーが変わる経路が無いことを実装時に確かめる）。`clear()` は組を全部捨てる。`clear()` の前に始まった取得は、応答が戻っても保存しない（取得した本人の呼び出し元には返してよい）。304 は、**送った ETag**で組と突き合わせる（304 の ETag が別の表記（`W/`、プロキシ）でも一致として扱う）。突き合わせられない場合（組が無い、取得中に `clear()` で `epoch` が変わった、組が別の ETag の新しい組に差し替わった）は、`If-None-Match` なしの GET をもう一度行う。`If-None-Match` を送っていない要求への 304 はサーバーの異常なのでエラーにして止める（再帰しない）。組は最大でプロジェクト数分（`ProjectBoardCache` の snapshot と二重）をログアウトまで持ち、上限は設けない。
5. **古い応答が遅れて届く場合。** 保存は ETag と本文の組で行うので、古い応答が新しい組を後から上書きしても、次の条件付き GET は古い ETag を送り、サーバーの revision と合わず 200 で組が直る（304 が返るのはサーバーの状態がその ETag と同じときだけで、そのとき組の本文は正しい）。順序の管理（通し番号）はしない。書き込みの直後の再読込（`reloadSprint`）は新しい取得なので、書き込みで revision が進んだあと古い ETag では 304 にならない。
6. **3 経路をこのサービスに替える。**
   - `FavoritesSession.loadForActiveProject`: `api.board()` を `fetcher.fetch(api, undefined)` に替える（`projectId` は今までどおり付けない。サーバーの既定のプロジェクトのまま、挙動は変えない。`activeId` の明示は別カードの候補）。304 のときも本文から `favoritesFromBoard` を作る。
   - `SprintDetail`: `load`・`reloadForProjectSwitch`・`reloadSprint` の `api.board(projectId)` を `fetcher.fetch(api, projectId)` に替える。
   - `ProjectBoardCache.enqueueBoardRefresh`: `api.board(id)` を `fetcher.fetch(api, id)` に替える。fetcher は `refreshOthers(api, fetcher, activeId, projectIds)` の引数で受ける（`project-switcher.ts` が fetcher を注入して渡す）。応答の処理順は、`epoch` → `boardWriteGen` → 304 の判定。prefetch（`enqueue`）は今までどおり `api.board` のまま。fetcher の組は 3 経路が共有するが、snapshot を書くのは `ProjectBoardCache` だけなので、snapshot が組と同じ状態とは限らない（例: スプリント詳細が組を S1 に更新し、snapshot は S0 のまま）。そこで `ProjectBoardCache` が `snapshotEtag`（プロジェクトごと）を持ち、書き込みを `writeBoardSnapshot` の 1 か所に集める。`writeBoardSnapshot(projectId, items, columns, settings, etag?)` は、`etag` があれば `snapshotEtag` に記録し、無ければ（`putBoard`・prefetch・ラベルの反映など他の出所）捨てる。`clear()` も空にする。refresh は、304 で、かつ `snapshotEtag` が取得結果の ETag と一致するときだけ書き込みを省く（`revision` を進めない）。それ以外（200、304 でも不一致・記録なし）は、fetcher の本文を ETag つきで書く。
7. **サーバーは変えない。** `Cache-Control: no-store` のまま。`If-None-Match` はスクリプトが付けるので、ブラウザのキャッシュには頼らない（ボード画面のポーリングと同じ）。専用の軽い API は作らない。
8. **入れないもの（過剰として外した）。** 重なった取得の共有（refCount）、`fresh`、通し番号、`structuredClone`、`activeId` の明示。重なった取得の 1 本化が要るなら別カード。
9. **テスト（完了条件）。** 「無条件に取り直さない」は、最初の取得（`If-None-Match` なし）を除いて、2 回目以降が ETag つきの条件付き GET で、304 のとき本文を取り直さないこと。
   - テストの階層: favorites は実 `Api` の HTTP で、`AuthSession` のテストは fetcher を通した実 HTTP で `If-None-Match` を確かめる。`SprintDetail` と `refreshOthers` は `Api.boardConditional` の呼び出し引数（`(projectId, etag)`）で確かめる（`Api.boardConditional` が `If-None-Match` を付けることは `api-requests.spec.ts` が固定している）。以下の (a)〜(d) は実 HTTP の形で、3 経路それぞれで、実 `Api` と `provideHttpClient()`／`provideHttpClientTesting()` の `HttpTestingController` を使う（既存の `Api` モックの describe は触らず、実 `Api` の describe を足す。`auth-session.spec.ts` の作りに倣う。sprint-detail は `/api/board` だけを `expectOne` し、スプリントの GET は別にフラッシュする）。(a) 1 回目の応答に ETag ヘッダを付けて flush、(b) 2 回目の `expectOne` の `If-None-Match` が 1 回目の ETag と一致、(c) 304 を本文なしで flush、(d) 結果が同じで、`verify()` で余分な `/api/board` が無い、ことを確かめる。実装が毎回 200 を取りに行くと (b) で落ちる。
   - `BoardConditionalFetcher` の単体テスト: 組の保持、ETag が空なら保持しない、`boardConditional` を持たない Api への後退、`clear()` 前に始まった応答を保存しない、304 で組が無いときの無条件の再取得、ユーザー A → `clear()` → ユーザー B（A の ETag を送らない）→ `clear()` → A の順序、古い応答が後から保存されても次が 200 で直る。
   - `AuthSession` のテスト: 実 HTTP で 1 回取得 → `clearSubject()` → 次の GET に `If-None-Match` が付かない（`clearSubject()` から `fetcher.clear()` に届く配線の固定。`vi.spyOn(fetcher, 'clear')` の呼び出し確認も併せる）。
   - `refreshOthers`: 別の経路で組が更新され snapshot が古いとき（組 S1・snapshot S0 のあとの 304）は snapshot を S1 に書き直す。refresh の取得中に `putBoard` で世代が進むと、304 でも snapshot を書き換えず `revision()` も進まない（処理順 `epoch` → `boardWriteGen` → 304）。2 回目が `If-None-Match` つきで、304 かつ `snapshotEtag` が一致するとき `revision()` が進まず、記録が無いときは書く。prefetch で温めたあとの refresh が 200 → 304 の順でも snapshot が保たれ、304 で `revision()` が進まない。
   - `reloadSprint`: 書き込み（revision が進む）のあとの再読込は、古い ETag を送り、200 の本文で候補が更新される。
   - ボード画面の取得は範囲外のため、ボード画面と favorites の同じ GET が 2 本並ぶ点は残る（favorites の 2 回目以降は 304）。

## 範囲外

- ボード画面自体の読み込み・ポーリング（`board.ts` など）。ボード画面の GET をこのサービスに寄せること。
- 軽い専用 API（件数だけ、`favorite=1` だけ）。実プロジェクトの件数と JSON サイズの計測。
- スプリント詳細 API に候補を載せること、`ProjectBoardCache` の snapshot を候補に使うこと（snapshot は ETag を持たず、鮮度の保証がない）。
- 本文が変わったときの転送量（200 のときは今までと同じ全ボード JSON）。
