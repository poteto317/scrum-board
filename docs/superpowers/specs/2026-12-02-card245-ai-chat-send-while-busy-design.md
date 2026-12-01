# AIチャット送信中も次メッセージを入力・送信できる（アイテム #245）

## 背景

カード要件:

- 送信後も入力欄に文字が残る。応答まで入力できない。
- 期待: 送信直後に入力欄を空にする。処理中も次を入力・送信できる。他エージェントのチャットと同様。
- 確認: 処理中に届いたメッセージを順番処理するかキューに積むか。

現状:

- `composeInactive` が `sending` を含むため `#ai-chat-input` と送信ボタンが disabled。
- 送信成功経路では `draft` は主に `onSent`（応答確定後）で空になる（`resetScope` / `cancelEdit` など別経路でも空にしうる）。
- `send()` は進行中ストリームを `cancelSendRequest` で abort してから新規送信する（キューなし）。
- `imageBusy` は送信ボタンの `disabled` にあるが、`send()` 本体は未ガード（Enter 経路は通りうる）。

## 決めたこと

| 事項 | 採用 |
|------|------|
| 送信直後の下書き | **A** 送信受付時に `draft`（と送信に使った pending 画像）をすぐクリア |
| 送信中の入力 | **B** `sending` を `composeInactive` から外し、入力・送信 UI を使える |
| 処理中の追加送信 | **C** FIFO キュー。進行中は abort せず、完了後に次を送る |
| 連打・空送信 | **D** 既存 `checkDraft` / `event.repeat` を維持。キュー中も同一 |
| 会話切替・削除・反映 | **E** `actionsLocked` / `deleting` / `applying` / credits は現状どおり（送信中は会話操作ロック維持） |
| 編集再送 | **F** 編集確定の送信も同じクリア・キュー規則。編集モードは送信受付で解除（現行 `onSent` 側の整理を前倒し） |

残論点なし（推奨 C を採用。カードの確認事項はキュー＝順番処理）。

## 目的と受け入れ条件

1. 送信を押した直後（または Enter 送信直後）に入力欄が空になる。
2. AI 応答ストリーム中も入力欄に文字を打てる。
3. ストリーム中に次のメッセージを送信すると、現在の応答を中断せず、完了後に順番に送られる。
4. キュー待ち中も入力欄は空にでき、さらに追加入力・送信でキューに足せる。
5. 削除中・反映中・credits ブロック・未 settle では従来どおり compose 不可。
6. 画像 `imageBusy` 中は送信しない（ボタン disabled に加え、`send()` 入口でも return。Enter 経路も含む）。
7. プロジェクト切替・画面離脱で in-flight / キューは破棄し、別プロジェクトへ漏らさない（既存 `stillCurrent` / scope ガードと同型）。
8. 送信受付で下書きを空にしたあとストリームが失敗しても、空のままにする（失敗メッセージは既存 `onSendFailed`。下書きは復元しない＝他エージェント同様）。

## 技術方針

### composeInactive

- `sending` を外す: `!settled || deleting || applying || creditsLoading || composeBlocked`。
- `sending` 表示（「調べています…」）は残す。
- **送信中もロックする副 UI:** 履歴メッセージの編集開始・画像添付（`imageAttachInactive` / `lastEditable` 相当）には `sending` を残すか明示加算する。本カードが解くのは下書き入力と送信ボタンだけ。

### 送信受付

1. `imageBusy` なら return（ヒントは既存）。続けて draft / target バリデーション。
2. 通過後、本文と imageIds・target をローカルにキャプチャ。
3. `draft.set('')`、pending 画像をクリア（送信に載せた分）。編集中なら editing 解除。**この時点で下書きは捨てる**（後続の API 失敗でも復元しない）。
4. いま `sending` ならジョブをキューへ push して return。
5. そうでなければストリーム開始（連投での **abort 置換はしない**。追加分はキュー）。

### キュー消化

- ジョブは `{ text, imageIds?, conversation, replaceFrom, scope }` を持つ。
- 消化タイミング: ストリームの `onDone` / `onError` で messages／error を確定し **`setSending(false)` した直後**。`autoApplyNewPendings` は非目標どおりキューと独立（apply 中は `applying` で compose が再び inactive になりうるが、既に積んだキューは apply 完了を待たない。apply 開始前に消化してよい）。
- 消化前チェック: `stillCurrent(scope)`、ジョブの conversation と現在会話の一致（`sameConversation` と同型）、`composeBlocked` / `creditsLoading` / `imageBusy` / `deleting`。失敗したらそのジョブは捨てて error 表示し、次があれば続けて試す。
- **sending が true の間だけ** actionsLocked。消化の瞬間に false になる隙で `startNew` / 会話切替が走ったら、それらの入口でキューを空にする（下記破棄）ので次ジョブは送らない。
- キュー破棄: 会話切替・削除・`startNew`・`resetScope`（プロジェクト切替）・destroy。

### FAB / expand

- `chatSending` で expand を止める現行は維持してよい（ページ遷移とストリームの競合回避）。本カードの主眼は compose。

## 非目標

- ストリームのキャンセル UI（ユーザーが明示 abort）。
- 並列に複数ストリームを同時表示。
- バックエンドの変更・OpenAPI。
- 提案カード apply の完了待ちでキューを止めること（独立）。

## 知見

- L-037 / L-040: キュー消化と stream 完了で scope・conversation を見る。`resetScope` でキュー破棄。
- L-038: 送信受付とストリーム開始の間で下書きを先に空にし、途中状態を画面に残さない。
- L-001: 消化時バリデーション失敗は error 表示し、ジョブを黙って成功扱いにしない。

## テスト観点

1. send 後すぐ draft が空（応答前）。
2. sending 中に input が disabled でない。
3. sending 中に二通目を送ると一通目完了後に二通目 API が呼ばれる（一通目を abort しない）。
4. 既存の locked while busy（deleting 等）は維持。
5. `resetScope` / 会話切替でキューが空になり、旧ジョブが送られない。
6. 消化時に credits ブロックならジョブ破棄＋ error（次があれば継続試行）。
