# #231 AIチャット再表示設定 — 実装計画

**Goal:** 再表示の既定を新しい会話にし、Settings で latest に切替可能にする。

**Architecture:** localStorage prefs + `loadShownConversation` 既定分岐。明示 initial は優先。

**Tech Stack:** Angular Settings、Vitest、既存 cross-project prefs パターン。

---

## Task 1: reopen prefs モジュール

**Files:**
- Create: `frontend/src/app/project-ai-chat-reopen-prefs.ts`（＋spec）

- [ ] key・`AiChatReopenMode = 'new' | 'latest'`・read（default `new`）・write
- [ ] 不正値は `new`。単体テスト

## Task 2: Settings UI

**Files:**
- Modify: `settings.ts` / `.html` / `settings.spec.ts`

- [ ] AI 節に再表示モードのラジオ（新しい会話／前回の続き）
- [ ] 変更で即 write。初期表示は read

## Task 3: loadShownConversation 適用

**Files:**
- Modify: `project-ai-chat.ts` / `project-ai-chat.spec.ts`（fab 本番は触らない。`@if(open)` 再生成で足りる）

- [ ] 毎回 `readReopenMode()`。`target == null` で `new` → `showLoaded(null,[])`、`latest` → `loadLatestConversation`
- [ ] 明示 `new` / ID は従来どおり優先。404 後も prefs 分岐（new なら getLatest 非呼び出し）
- [ ] `project-ai-chat.ts` の「いちばん新しい」系コメントを prefs 既定に更新
- [ ] デフォルトで最新 GET を呼ばない／prefs=latest で呼ぶ／404+new で getLatest 非呼び出し
- [ ] first load 一式・不正 initial・projectId 変更・ユーザ変更の getLatest 前提を prefs=new/latest で更新

## Task 4: コメント・URL／ページ仕様（本番はコメント中心・fab.ts は変更しない）

**Files:**
- Modify: `ai-chat-target.ts`（28行・`aiChatPageQueryParams` 51行付近）/ `ai-chat-page.ts` / `ai-chat-page.spec.ts` / `ai-chat-fab.spec.ts` / `settings.spec.ts`

- [ ] 「指定なし＝最新」コメントを prefs 既定に更新（target・page query 両方）
- [ ] `?conversation` 無し＋prefs=new で最新 ID を URL に書かない／`conversation=new` は許容
- [ ] `ai-chat-page.spec` 無 query・invalid を new/latest 両方で分岐（latest 固定だけにしない）
- [ ] `ai-chat-fab.spec` openPanel・ユーザ切替・detail 別プロジェクト再オープンを prefs 別に更新（本番 fab 変更なし）
- [ ] settings.spec で AI 未設定でもラジオ表示（必須）
