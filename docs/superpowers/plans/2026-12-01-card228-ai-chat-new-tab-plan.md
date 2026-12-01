# #228 AIチャット新タブ Implementation Plan

**Goal:** FAB ドックから `/ai-chat` を新しいブラウザタブで開き、元タブのコンテキストを残す。

**Architecture:** 既存 `aiChatPageQueryParams` + `Router.createUrlTree` / `serializeUrl` で URL を組み立て、`Location.prepareExternalUrl` でアプリの base href を載せたうえで `window.open(url, '_blank')`。成功時は `opened.opener = null`。同一タブ `navigate` は使わない。

**Tech Stack:** Angular Router、`Location`、既存 AiChatFab

**Design:** `docs/superpowers/specs/2026-12-01-card228-ai-chat-new-tab-design.md`

**完了ゲート:** Task1（赤）と Task2（実装）は同じ検証通過単位で扱う。

---

### Task 1: 回帰を先に赤くする（expect 差し替え）

**Files:** `frontend/src/app/ai-chat-fab.spec.ts`

- [x] `expandToPage` 系の `router.navigate` 期待を `window.open` spy に差し替え（先に赤）
- [x] 第2引数 `_blank`、第3引数なし、成功時 `opened.opener === null` を断言
- [x] 非 null → ドック閉鎖；`null` → ドック維持；`createUrlTree` throw → 維持（必須）
- [x] `router.navigate` が呼ばれないことを断言
- [x] URL に project / conversation / `new` / 詳細 project の既存契約を維持
- [x] ボタン文言／aria-label「新しいタブ」の DOM 契約を追加
- [x] navigate false/reject 系 it は open `null`／throw に置換
- [x] `expanding` は finally で解除される既存／更新 it でカバー

### Task 2: expandToPage を新タブ open に変更

**Files:** `frontend/src/app/ai-chat-fab.ts`, `frontend/src/app/ai-chat-fab.html`

- [x] `createUrlTree` + `serializeUrl` + **`prepareExternalUrl`（必須・base href）** で URL 組み立て
- [x] `window.open(url, '_blank')`；非 null なら `opener = null` してドック閉鎖
- [x] ボタン文言／aria-label を新しいタブ向けに更新
- [x] `chatSending` / `expanding` ガード維持

### Task 3: 検証

- [x] `node scripts/run-ng-test.mjs --include='**/ai-chat-fab.spec.ts' --watch=false` 緑
- [x] `ai-chat-page.spec.ts` は変更なしだが同コマンドで退行確認（FAB からの page 契約が URL ベースでも page 側読込が壊れないこと）
- [x] 手動スポット: (1) 新タブ URL に project/conversation (2) 元タブ URL 不変 (3) conversation 無し／`new` (4) 送信中 disabled (5) 可能ならブロック時ドック維持

## 結果

### ローカル

- Task1–3 完了。`ai-chat-fab.spec.ts` + `ai-chat-page.spec.ts` 緑（63）

### PR 後

- （マージ後）
