# AIチャット待機キュー件数の表示（アイテム #246）

## 背景

#245（`docs/superpowers/specs/2026-12-02-card245-ai-chat-send-while-busy-design.md`）で FIFO と送信中入力は入った。本カードは「待機中のメッセージが何件あるか分かるように表示する」。

## 決めたこと

| 事項 | 採用 |
|------|------|
| 表示 | **A** ステータス付近に「待機中 N 件」。条件は **`queuedCount ≥ 1`**（`sending` に依存しない。onSent→drain の隙間でも見える） |
| データ | **B** 正本は既存 `sendQueue`。`clearSendQueue` 内と enqueue の push 後で `queuedCount.set(length)`。drain の shift ごとにも同期 |
| 範囲 | **C** 表示のみ。FIFO・入力挙動は #245 のまま |

残論点なし。

## 受け入れ

1. 送信中に追送すると「待機中 1 件」などが見える。
2. 消化・破棄で 0 になると表示が消える。破棄経路の網羅は #245 の `clearSendQueue` 入口（会話切替・`startNew`・gone 等）に委ね、本 PR は length 同期（enqueue / shift / `clearSendQueue`・`resetScope`）と追送 DOM を検証する。
3. バックエンド変更なし。

## 知見

- L-037 / L-040: キュー破棄入口は #245 と同じ。件数表示は length 同期だけを追加する。

## 非目標

- キュー内容のプレビュー・並べ替え・個別キャンセル。
