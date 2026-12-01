# カード #225: ヘッダー中央プロジェクト選択 実装プラン

> **For agentic workers:** 設計に従う。L-974。#167 中央は `.app-header` へ移管。**触らない:** ProjectSwitcher の選択ロジック／API。

**Goal:** プロジェクト選択をページ topbar からグローバルヘッダー中央へ移す。

**Design:** `docs/superpowers/specs/2026-12-01-card225-header-project-switcher-design.md`

**知見:** #167 grid→header、trailing 右端、L-974

### Task 1: マークアップ
- [x] `app.html`: switcher + `.header-trailing`（header-end + menu）
- [x] `app.ts`: `ProjectSwitcher` imports
- [x] board/backlog: topbar から switcher 削除、不要 imports 整理

### Task 2: スタイルと契約
- [x] `app.css`: header grid `1fr auto 1fr`、switcher 列2中央（`min-width:0`）、trailing 列3右；680px で `.header-end { display:none }` 維持
- [x] `styles.css`: page-topbar の 3列/switcher 削除、単純 layout、breadcrumb ellipsis 維持
- [x] `header-menu.component.css`: ホストの `margin-left:auto` を外す
- [x] `check-dialog-modal-open-css.mjs`: **`app.css` を読み** `.app-header > app-project-switcher` の grid-column:2 / justify-self:center と margin-left:auto 禁止を検査。page-topbar grid-center / switcher 条項は削除

### Task 3: テスト
- [x] `app.spec.ts`: header 内に 1 つ・grid-column 2；任意ルート（例: /sprints stub）でも header に switcher
- [x] board/backlog.spec: topbar に switcher 無し；`children` / `tagName` 断言を breadcrumb のみに更新
- [x] `header-menu.component.spec.ts`: `lastElementChild=.header-trailing`、trailing 末尾=menu（margin-left:auto 期待は削除）
- [x] `npm test` 緑

### Task 4: 完了
- [ ] 設計の結果節を更新、#225 solution
- [ ] PR → CI → merge → digest / lessons-push
