# #229 提案の即時適用と Undo

## 背景

カード本文: 現状は作成・ステータス変更・説明書き換えを提案として出し、利用者が「適用」を押したとき初めて反映される。適用待ちをやめ即時反映し、直前の変更を Undo で取り消せるようにする。

現状（#150）:
- ツールが `pending` 提案を保存 → カードに「適用」「破棄」
- FE `apply()`: claim(`applied`) → item API → 失敗時 `release` で pending 復帰（`item_create` は作成成功後の番号記録失敗では release しない）
- 成功後の Undo／toast なし（インライン status のみ）
- system prompt は「画面で適用を押したとき」と説明している

### 再現（受け入れの前提）

1. アイテム詳細またはボードで AI チャットを開き、提案が出る質問を送る（ストリーム完了で pending が付く）
2. 「適用」を押さずとも item が変わることを確認
3. 対照: 過去会話を開き直しただけの古い pending は自動適用されない

## ゴール

- AI が出した適用可能な提案は、利用者の「適用」クリックなしでアイテムへ反映される
- 直前に即時適用した変更を Undo で取り消せる（最低 1 段・タブ内メモリ）
- 既存の提案状態機械（pending/applied/dismissed）と item API 契約を壊さない

## 非ゴール

- 複数提案の無制限 Undo 履歴 UI
- サーバ側の汎用 Undo ログ基盤
- 提案以外の手動編集の Undo
- トースト基盤の全面刷新
- テンプレ編集パネル経由の create フロー維持（即時適用時は提案原文で create。手動テンプレ編集は非ゴール）

## 推奨方針

**A: ストリーム完了で付いた新規 pending に共有適用経路を自動実行し、成功時だけローカル Undo スナップショットを残す**

1. **新規到着の定義:** `onDone` レスポンスの `messages` に含まれる提案 ID のうち、直前状態に無かった `pending` のみ自動適用対象。GET 履歴・会話切替・リロード・`replaceFrom` で再表示されただけの pending は対象外（受け入れ 3）
2. **複数 pending:** 同一レスポンス内は **直列**（配列順）。同一 item への連続は既存 claim／stale 判定に従う
3. **即時適用:** カードの適用ロジックを親から呼べるよう公開／抽出した共有経路（claim → item API）。`item_create` はテンプレ session／draft を無視し **提案フィールド固定**で create
4. **Undo スナップショット（クライアント・タブ内）:** **claim（`applied` 遷移）より前**に旧値を固定。create は item API 成功レスポンスの number／id（提案の `createdItemNumber` 記録成否に依存しない）
   - `status_change`: 旧 `columnId`
   - `description_edit`: 旧 description 本文
   - `item_create`: create 成功の number／id。Undo＝既存 DELETE。権限不足なら「Undo 不可」
5. **Undo UI:** 成功後「元に戻す」。単一スロット（次の即時適用で上書き）。表示は目安 30s（必須タイマーではない。次適用または手動で消えてよい）。リロードで消える既知制限
6. **失敗:** stale／`blockReason`／権限なしは自動適用しない・理由表示・再試行ボタンなし。一時失敗は pending のまま手動再試行
7. **破棄との競合:** 自動適用開始前の dismiss を優先。適用中は dismiss／再 apply を busy で抑止
8. **プロンプト:** BE の「適用を押す」文言は即時反映に合わせて更新（文言のみ）

### 却下

| 案 | 理由 |
| --- | --- |
| BE でツール実行時に即 item 更新 | ストリーム中の部分失敗・権限が重い。FE 既存 apply を再利用 |
| Undo をサーバ永続化 | 非ゴール |
| 適用 UI を全廃 | 一時失敗の再試行と旧 pending 消化ができなくなる |

## 受け入れ

1. 新規 pending（3 kind）は手動適用なしで反映され `applied` になる。`item_create` はテンプレ編集なしで create される
2. 直後に Undo でき、status は旧 `columnId` へ、description は旧本文へ戻る。item_create は DELETE 可能なとき削除；不可なら「Undo 不可」
3. 履歴表示・リロードだけでは古い pending を自動適用しない
4. 一時失敗は pending のまま再試行可。stale／block／権限なしは自動適用せず理由表示（再試行ボタンは出さない）
5. 二重適用されない（claim）
6. 同一レスポンスの複数 pending は直列適用。Undo スロットは最新 1 件（次適用で上書き。表示タイムアウトは任意）。タブ閉じ／リロードで Undo 不可
7. 回帰: proposal card／自動適用・Undo の単体テスト緑。system prompt 文言を即時反映に合わせる

## 主な変更箇所

- `frontend/src/app/project-ai-proposal-card.ts`（`applyFromAuto`・テンプレ無視 create・auto 時のみ Undo スナップ）
- `frontend/src/app/project-ai-chat.ts` / `.html`（onDone オーケストレーション・Undo ボタン）
- `frontend/src/app/project-ai-proposal-undo.ts`（スナップ＋実行）
- `backend/internal/kanban/ai_project_chat_context.go`（プロンプト文言のみ）

## 結果

- onDone の新規 pending を `applyFromAuto` で直列即時適用。テンプレ無視の create。
- タブ内 Undo スロット＋「提案の適用を元に戻す」。system prompt を即時適用＋Undo に更新。
