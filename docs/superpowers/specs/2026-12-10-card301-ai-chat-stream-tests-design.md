# 設計: #301 プロジェクトAIチャットのストリーム受信経路テスト

## 背景
週次カバレッジ点検 #300。`project-ai-chat-stream.ts` 行カバレッジ約 30%。既存は `buildProjectAIChatPostBody` と `consumeSSEForTest`（単一ブロック）のみで、公開関数 `postProjectAIChatStream` の Fetch 応答処理を通していない。

## 目標
`postProjectAIChatStream` の受信経路をユニットテストで固定する（本番 API 変更なし）。

## 受け入れ条件（カード本文）
1. SSE イベント境界と日本語 UTF-8 が複数チャンクに分割されても、差分と完了が順番どおり通知される。
2. `done` / `error` の SSE で終了したとき、途中終了エラーが重複通知されない。
3. 終端イベント前の切断と、SSE 以外の HTTP エラー（JSON／テキスト）を区別して `onError` に通知する。

## 方針
- `fetch` と `ReadableStream` を vitest でモックし、`postProjectAIChatStream` を直接呼ぶ。
- 実装は原則変更しない。テスト追加のみ。
- **AbortSignal**: 現行実装は abort 時に Promise が reject し `onError` を呼ばない。本カードの受け入れ対象外。
- **既存 `SSE parsing`（`consumeSSEForTest`）**: `handleSSEBlock` の最小スモークとして残す。delta→done の順序保証と途中終了の正本は `postProjectAIChatStream` 経路のテストに置く。

## 知見
- **L-040**: UI 世代ガードは `project-ai-chat` 側。本カードでストリームに世代を足さない。
- **L-002**: 失敗ペイロード形（body null / 途中終了 / HTTP 空・JSON・テキスト / SSE error・解析失敗）を互いに取り違えない。
- **L-132**: UTF-8 分割ケースでカバー。
- **L-001**: done/error／解析失敗の後に途中終了エラーを重ねない。

## 途中終了エラーの形（固定）
`{ status: 0, error: { message: 'ストリームが途中で終了しました。' } }`

## テストケース
| ケース | 期待 |
| --- | --- |
| UTF-8 分割 | 日本語1文字のバイト列をチャンク途中で割る。`onDelta` 断片を結合すると期待文と一致（U+FFFD なし）。最後に `onDone`。`onError` なし |
| SSE `\n\n` 跨ぎ | イベント区切りをチャンク境界で割る。複数 delta（例: `"日本"` のあと `"語"`）が順に来てから `onDone`。`onError` なし |
| done 後に reader 終了 | `onDone` のみ。途中終了エラーの `onError` なし |
| error SSE | `onError({ status: 0, error: <SSE data オブジェクト> })`。途中終了メッセージは一度も出ない |
| SSE data JSON 解析失敗 | `onError({ status: 0, error: { message: 'ストリームの解析に失敗しました。' } })`。その後 reader 終了でも途中終了メッセージなし |
| 終端イベントなしでストリーム終了 | 上記「途中終了エラー」の形で `onError` 1 回 |
| HTTP 非 SSE（JSON body） | `onError({ status: <HTTP>, error: parsed })` |
| HTTP 非 SSE（plain text） | `onError({ status: <HTTP>, error: { message: text } })` |
| HTTP 非 SSE（空 body） | `onError({ status: <HTTP>, error: {} })` |
| SSE だが `body` が null | `onError({ status: 0 })` |

## 対象外
- UI（project-ai-chat コンポーネント）結合
- 実サーバへの E2E
- バックエンド SSE 生成の変更
- AbortSignal 経路
