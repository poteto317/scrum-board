# プロジェクト AI チャット SSE ストリーミング設計

## 背景
#183 でキャッシュ・usage のみ。#218 で回答を逐次表示。

## 決めたこと（推奨案）
| 項目 | 決定 |
|--|--|
| 輸送 | `text/event-stream` SSE（同一 POST `/api/projects/{id}/ai-chat` に `Accept: text/event-stream` または `?stream=1`） |
| イベント | `delta`（text 断片）, `done`（最終メッセージ・usage）, `error`（code/message） |
| モデル | Anthropic/OpenAI Messages.Stream 相当（既存 client の stream API） |
| 保存 | ターン完了後に現行どおり永続化 |
| タイムアウト | stream 中は write flush；proxy_buffering は deploy 注記のみ（変更最小） |
| FE | fetch/ReadableStream または EventSource 風パーサで途中表示 |

## やらない
- WebSocket、途中キャンセル UI（Abort はあれば）

応答ヘッダに `X-Accel-Buffering: no` を付ける（nginx バッファ抑制）。
