# app.spec.ts の AI チャットのドックのテストを安定させる（#456）設計

## 問題

`frontend/src/app/app.spec.ts` の「marks the body only while the AI chat dock is open」が、実行のたびに成否の変わる失敗をする（`TypeError: this.api.listProjectAIConversations is not a function`）。

原因:

- ドックのチャット（`app-project-ai-chat`）は `ai-chat-fab.html` の `@defer (on immediate)` の中にある。
- `app.spec.ts` の API のモックには、チャットが呼ぶメソッドが無い。
- テストはドックを開いて同期で閉じる。遅延読み込みがまだなら、チャットは描画されず成功する。読み込み済みなら、開いた直後の変更検知でチャットが描画され、モックに無いメソッドを呼んで失敗する。読み込み済みかどうかは、同じワーカーで先に何が動いたかで変わる。

## 目的

遅延読み込みの状態によらず、同じ結果になる。

## 範囲外

- 製品コードは変えない。
- チャットの中身の動きは `ai-chat-fab.spec.ts` などで確かめているので、`app.spec.ts` では確かめない。

## 仕様

- `app.spec.ts` の `setupApp` の `TestBed.configureTestingModule` に `deferBlockBehavior: DeferBlockBehavior.Manual` を指定する。遅延ブロックは自動では進まず、読み込み済みでもチャットは描画されない。
- 対象のテストは、ドックを開いた後に `await f.whenStable()` と変更検知を行い、ドックの本文（`.ai-chat-fab-body`）があって `app-project-ai-chat` が無いことを確かめる。指定を外すと、読み込みが終わってチャットが描画されるので、毎回失敗する。

## 決めたこと

- API のモックにチャットのメソッドを足す方法は採らない。チャットが呼ぶメソッドが増えるたびに、`app.spec.ts` がまた不安定になる。
- `app.spec.ts` が確かめるのはアプリの枠（ヘッダー、サイドバー、ドックの開閉）で、遅延ブロックの中身ではない。そのため、`setupApp` を使うすべてのテストに効くよう、`setupApp` に指定する。ほかの `configureTestingModule`（`setupAppAtUrl` など）はドックを開かないので、変えない。

## 気をつける知見

- L-7908: 遅延ブロックのテストは、読み込みのタイミングに頼らない。手で与えた状態だけを確かめるテストは書かない。指定を外す変異で落ちることを確かめる。
