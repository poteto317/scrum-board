# カード 182: アイテム詳細の 5 秒再取得を 304 にする

## 要件

アイテム詳細は 5 秒ごとに `GET /api/items/by-number/{n}` を呼び、変更が無くても 200 と本文を返す。変更が無いときは 304 にして本文を送らない。

ボード・バックログ・board/meta は既に `replyJSONWithETag` と `getJSONConditional` がある。

## 決めたこと

- `getItem` と `getItemByNumber` の成功応答を `replyJSONWithETag` にする（enrich・PR タイトル・関連フィルタ後の JSON で ETag を取る）。
- 閲覧拒否・404・enrich 失敗（5xx）などは ETag を付けない。
- OpenAPI は `GET /api/items/{id}` と `GET /api/items/by-number/{number}` の両方に ETag / If-None-Match / 304 を書く。by-number には既存実装どおり `projectId` クエリも契約に載せる（`resolveByNumberProjectID` と同型）。
- フロントは `itemByNumberConditional` を追加する。ETag は `(number, projectId)` ごと。ルート番号や project が変わったら捨てる。
- **conditional を使うのは live refresh（poll）だけ。** `loadCardForRoute` / `load()` / AI proposal など初回・明示再読込は無条件 `itemByNumber` のまま。ただし無条件 GET が 200 で返したら、その応答の ETag でストアを更新する（次の poll が古い If-None-Match を送らない）。
- **item-detail** の live refresh: `forkJoin` で meta は従来どおり、card は conditional。card が `notModified` のときは **カード差し替えだけ抑止**し、meta が 200 なら `columns` は更新する。
- **item-solution** も同じ `itemByNumber` の 5 秒 poll があるので、同じ conditional と ETag 保持にする。
- 初回ロードは無条件 GET。最初の 200 から ETag を覚える。

## テスト

- バックエンド: 同じ本文なら If-None-Match で 304・本文なし。更新後は 200。id 経路と by-number の両方。
- フロント: 304 で item を差し替えない。200 で差し替える。ETag を次の poll に載せる。meta だけ変わったときは columns を更新する。
- poll の 5xx・ネット失敗では表示中の item を消さず、304（notModified）と混同しない。

## 範囲外

- 同じ poll 内の `board/meta` を conditional にする（Todo #217）。
- ポーリング間隔や visibility の変更。
- 履歴・コメントのポーリング。
- `load()` / AI proposal など poll 以外の呼び出しを conditional に切り替えること。
