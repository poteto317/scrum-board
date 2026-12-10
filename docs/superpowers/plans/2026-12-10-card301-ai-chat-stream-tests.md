# プラン: #301 AIチャットストリーム受信テスト

## 知見（設計から）
- L-001: done/error／解析失敗の後に途中終了エラーを重ねない
- L-002: 失敗ペイロード形を取り違えない
- L-132: UTF-8 分割
- L-040: UI 世代は対象外

## Task 0
- [ ] スコープは `frontend/src/app/project-ai-chat-stream.spec.ts`（本番 `.ts` の挙動変更なし）
- [ ] Abort / fetch reject は対象外（設計どおり）
- [ ] 既存 `SSE parsing` describe は最小スモークとして残す

## Task 1: fetch モックとストリームヘルパ
- [ ] Response 風（ok / status / headers Content-Type / `body.getReader` **または** `body: null`）
- [ ] 非 SSE 用に `text()` を返す（JSON / plain / 空文字）
- [ ] `Uint8Array` チャンク列を返す mock reader
- [ ] `vi.stubGlobal('fetch', ...)`、各テスト後 restore

## Task 2: 受け入れ・設計ケース（すべて `postProjectAIChatStream`）
- [ ] UTF-8 分割（L-132）→ 結合一致・onDone・onErrorなし
- [ ] SSE `\n\n` 跨ぎ＋複数 delta → 順に onDelta → onDone
- [ ] done 後 reader 終了 → 途中終了 onError なし（L-001）
- [ ] error SSE → `onError({ status: 0, error: <data> })`、途中終了なし（L-001）
- [ ] 壊れた SSE data → `onError({ status: 0, error: { message: 'ストリームの解析に失敗しました。' } })`、途中終了なし（L-001）
- [ ] 終端イベントなし → `onError({ status: 0, error: { message: 'ストリームが途中で終了しました。' } })` 1回
- [ ] HTTP 非 SSE JSON → `onError({ status: <HTTP>, error: parsed })`
- [ ] HTTP 非 SSE plain text → `onError({ status: <HTTP>, error: { message: text } })`
- [ ] HTTP 非 SSE 空 body → `onError({ status: <HTTP>, error: {} })`
- [ ] SSE だが body null → `onError({ status: 0 })`

## Task 3: 検証
- [ ] `cd frontend && npx vitest run src/app/project-ai-chat-stream.spec.ts`
- [ ] 既存 buildBody / SSE スモークが緑
