# #230 テンプレート管理ハンバーガー — 実装計画

> **For agentic workers:** Steps use checkbox (`- [ ]`) syntax.

**Goal:** テンプレート CRUD をハンバーガー経由の `/item-templates` に移し、アイテム追加ダイアログから管理 UI を外す。

**Architecture:** 既存 `ItemTemplatesCreateSession` を管理ページで再利用。`ItemTemplateCreatePanel` は select のみ。メニューは catalog id＋admin フィルタ。

**Tech Stack:** Angular、既存 header-menu / ActiveProjectContext、Vitest。

---

## Task 1: メニュー ID・BE 許可・ルート骨格

**Files:**
- Modify: `frontend/src/app/header-menu.ts`
- Modify: `frontend/src/app/header-menu.component.ts`
- Modify: `backend/internal/kanban/header_menu.go`（＋既存 header_menu テスト）
- Modify: `frontend/src/app/app.routes.ts`（`canActivate: [authGuard]`）
- Test: `frontend/src/app/header-menu.spec.ts` / `header-menu.component.spec.ts`
- Test: `backend/internal/kanban/header_menu_handler_test.go`（`open_item_templates` 受理）

- [ ] `open_item_templates` を FE catalog と BE の board/backlog・itemDetail 両許可 map に追加。`resolvePageKind('/item-templates')===board` を header-menu.spec で固定
- [ ] `actionDisabled` に `open_item_templates` を他 `open_*` と同列追加。切替中 disabled と `/item-templates` navigate を component spec で固定
- [ ] `AuthSession` を header-menu に注入し、`visibleIds` と `settingsCatalog` の両方で admin のみ含める（両経路のテスト）
- [ ] `ItemTemplatesPage` を lazy route＋`authGuard` で登録
- [ ] BE 許可リスト成功系テスト更新

## Task 2: 管理ページ本体

**Files:**
- Create: `frontend/src/app/item-templates.ts` / `.html` / `.css`（shell 先例: `recurring.ts` の ActiveProjectContext＋RouterLink）
- Reuse: `item-templates-create-session.ts`
- Test: `frontend/src/app/item-templates.spec.ts`

- [ ] コンポーネント `providers: [ItemTemplatesCreateSession]`。`ActiveProjectContext`＋`ProjectSession`。`bindProjectSwitchReload` で切替再 load
- [ ] ページローカル `saving`＋`confirmFn`。create/update/remove/onDrop/move を panel から移植。`adminMessage` をページに表示
- [ ] 非 admin は案内＋読取（load 可・CRUD 無し・リダイレクトしない）
- [ ] テスト分割: board.spec の **select/apply は board に残す**。reorder・create while saving・「テンプレート管理」系は item-templates.spec へ移す（DnD・confirm 含む）

## Task 3: create-panel から管理 UI 削除

**Files:**
- Modify: `frontend/src/app/item-template-create-panel.html` / `.ts`
- Modify: `board.ts` / `board.html` / `backlog.ts` / `backlog.html` / `project-ai-proposal-card.ts` / `.html`（`isItemTemplateAdmin`・`[isAdmin]` 削除）
- Modify: `board.spec.ts` / `project-ai-proposal-card.spec.ts`（admin でも「テンプレート管理」`not.toContain`）

- [ ] manage ボタン・manageOpen・`adminMessage` 削除。select・listError のみ
- [ ] `.ts` の CRUD/DnD・`DragDropModule`・`isAdmin` 入力を削除。呼び出し側の admin バインド削除
- [ ] board / AI proposal：追加・提案 UI に「テンプレート管理」が出ない assert（admin 含む）
- [ ] AI 提案カードは選択維持
## Task 4: 手動スモーク（実装後）

- [ ] admin: ハンバーガー → 管理ページで CRUD
- [ ] board/backlog 追加: 選択のみ
- [ ] 非 admin: メニュー項目無し
