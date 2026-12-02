# AIチャットドック幅リサイズ（#249）Plan

> 設計: `docs/superpowers/specs/2026-12-02-card249-ai-chat-resizable-width-design.md`

**Goal:** ドック幅をドラッグ変更し localStorage で保持する（モバイルは従来全幅）。

**Architecture:** prefs モジュール（clamp/read/write）→ document CSS 変数適用 → FAB 左縁ハンドル。

**知見:** mouseup で保存；未保存時は CSS 既定を触らない；≤639px でハンドル非表示。

### Task 1 — prefs + 変数適用
- [ ] `ai-chat-dock-width-prefs.ts` + clamp + tests
- [ ] bootstrap / open 時に保存値があれば `--ai-chat-dock-width` をセット
- [ ] モバイルでは上書きを外す（またはメディアクエリ優先の方針を CSS で保証）

### Task 2 — ハンドル（前提: Task1）
- [ ] `ai-chat-fab` 左縁ハンドル + pointerdown/move/up
- [ ] 初回ドラッグで computed を読んで開始；up で save
- [ ] ≥640px のみ表示
- [ ] spec: 幅変化・保存呼び出し
