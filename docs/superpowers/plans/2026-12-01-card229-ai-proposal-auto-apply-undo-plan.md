# #229 提案即時適用 + Undo Implementation Plan

**Goal:** 新規 AI 提案を手動適用なしで反映し、直前 1 件をタブ内 Undo できる。

**Architecture:** onDone の pending ID 差分 → 共有 apply 経路を直列実行。status/description は claim 前スナップ、item_create は create 成功後スナップ。

**Design:** `docs/superpowers/specs/2026-12-01-card229-ai-proposal-auto-apply-undo-design.md`

**依存:** Task1 → Task2 → Task3。Task4 は 1–3 の後。

---

### Task 1: Undo helper + 適用経路の公開／item_create 原文固定

**Files:** undo helper, `project-ai-proposal-card.ts`, 必要なら `project-ai-proposal-rules.ts`（create フィールド固定の純粋関数があれば）, specs

- [x] 単一 Undo スロット helper（次適用で上書き）
- [x] 親から呼べる auto-apply（busy／dismiss 中は開始しない。失敗理由表示は card 側）
- [x] status/description: **claim 前**に旧 columnId／本文をスロットへ
- [x] item_create: テンプレ／draft 無視で提案フィールド固定 create。**成功レスポンス**の number／id をスロットへ
- [x] stale／block／権限なしは apply せず理由表示（再試行ボタンなし）。一時失敗は pending＋手動再試行維持

### Task 2: onDone オーケストレーション

**Files:** `project-ai-chat.ts`, `project-ai-chat.spec.ts`

- [x] onDone コールバック入口で、**更新前**の `messages()` を基準にレスポンス内の新規 pending ID のみ列挙（会話切替直後・履歴 GET・`replaceFrom` 再表示は呼ばない／対象外）
- [x] 直列 auto-apply（card の busy／dismiss ガードに委譲）。成功のたびに Undo スロット更新
- [x] 二重 claim・複数 pending 直列の spec（履歴非適用＋送信後 auto + undo の回帰）

### Task 3: Undo UI

**Files:** proposal-card / chat UI, specs

- [x] 「元に戻す」表示。status／description 逆 PATCH、create は DELETE（不可なら Undo 不可）
- [x] 次の即時適用で上書き。リロードで消える。表示タイマーは任意・非必須

### Task 4: プロンプト文言 + 検証

**Files:** `ai_project_chat_context.go`, 関連テスト

- [x] 「適用を押す」→ 即時反映の説明へ
- [x] 既存 apply 失敗／release 系 spec が緑のまま
- [x] `npm`／Go の該当テスト緑

## 結果

### ローカル

- Task1–4 完了。proposal-card / chat / undo helper 緑。kanban go test 緑。

### PR 後

- （マージ後）
