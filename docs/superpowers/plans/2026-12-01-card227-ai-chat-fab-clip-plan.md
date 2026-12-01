# #227 AIチャット FAB 見切れ Implementation Plan

**Goal:** FAB ドック通常表示で AI チャット下部が見切れず、メッセージ一覧だけスクロールできるようにする。

**Architecture:** page と同型の flex + `min-height:0` を FAB シェル〜`app-project-ai-chat` ホストまで通し、スクロール責任を `.ai-chat-list` に限定する。

**Tech Stack:** Angular CSS、既存 `ai-chat-scroll`、component spec（`ai-chat-fab.spec.ts` 優先）

**Design:** `docs/superpowers/specs/2026-12-01-card227-ai-chat-fab-clip-design.md`  
**受け入れ6の充足:** `ai-chat-fab.spec.ts` の dock 回帰 1 本で満たす。

---

### Task 1: 再現の固定と原因 1 点の確定

**Files:** `frontend/src/app/ai-chat-fab.css`, `frontend/src/app/ai-chat-fab.html`, `frontend/src/app/project-ai-chat.css`（読取のみ。TS は変更しない）

- [x] 手動再現 **または** 設計調査メモの仮説を DOM/computed style で反証（どちらか一方で可。両方必須ではない）
- [x] パネル → `.ai-chat-fab-body` → `app-project-ai-chat` → `.ai-chat--dock` → list/compose で欠ける段を実測
- [x] **完了条件:** 修正 1 箇所を本節に追記し、仮説と異なれば `design.md` の「調査メモ／推奨方針」を同期してから Task2 へ
- [x] ホストと fab-body など複数段が欠けている場合は設計を更新し、直す最小 1 段を再固定（一度に複数段を広げない）
- [x] 期待: パネル固定高さ内で list が伸び、compose が下端

**確定した修正箇所:** `frontend/src/app/ai-chat-fab.css` の `.ai-chat-fab-body > app-project-ai-chat`（ホストを flex 子として伸ばす。`:host` ではなく fab-body 配下セレクタに固定＝dock のみ・page 非接触）

### Task 2: 回帰を先に赤くする（受け入れ 6）

**Files:** `frontend/src/app/ai-chat-fab.spec.ts`（優先拡張）。汎用 CSS contract 新設はしない

- [x] 既存 fab `setup` の `getLatestProjectAIChat` mock で 40 短文メッセージを返す（HTTP 実サーバ seed なし。component 内部 state の直接 set ではない）
- [x] dock ホスト高さチェーンの CSSOM 契約＋長い履歴 DOM／compose マウントを示す失敗テストを **1 本**追加（jsdom では scroll 寸法・compose 矩形可視は担保しない → 受け入れ1–2は手動スポット）
- [x] Task3 の CSS 修正前に赤を確認

### Task 3: CSS 修正（高さチェーンのみ）

**Files:** `frontend/src/app/ai-chat-fab.css`（Task1 確定どおり。`project-ai-chat.css` は触らない）

- [x] dock 時ホスト／欠け段に `display:flex; flex:1; min-height:0; height:100%`（または同等）を付与
- [x] `.ai-chat-list` が唯一の `overflow:auto`（パネル全体は `overflow:hidden` 維持）
- [x] 幅・ブレークポイント・page 分岐を触らない
- [x] Task2 の回帰が緑になることを確認

### Task 4: 残検証

**Files:** なし（実行）

- [x] page 退行: 当 repo の `ai-chat-page.spec.ts` を `npx ng test --include='**/ai-chat-page.spec.ts' --no-watch --browsers=ChromeHeadless`（または慣例同等）で必須実行
- [x] #162 dock スポット: 最下部付近で新規 stick／上スクロール中は非追従（設計受け入れ 4）— 既存 `ai-chat-scroll` / project-ai-chat stick テストを退行なしとして扱い、CSS は list overflow を維持
- [x] バナー／履歴トグルはスポットのみ（DOM 構造非変更のため省略可）
- [x] （Task3 で未実行なら）`ai-chat-fab.spec.ts` も同系で最終緑確認

## 結果

### ローカル

- Task1–4 完了。`ai-chat-fab.spec.ts` + `ai-chat-page.spec.ts` 緑（62）
- 修正: `ai-chat-fab.css` に `.ai-chat-fab-body > app-project-ai-chat` 高さチェーン

### PR 後

- （マージ後）
