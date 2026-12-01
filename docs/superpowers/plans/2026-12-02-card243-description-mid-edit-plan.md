# 説明欄途中編集修正プラン（#243）

> **For agentic workers:** 設計書 `docs/superpowers/specs/2026-12-02-card243-description-mid-edit-design.md` に従い、タスク順に実装する。コミットは `/commit-ja` に任せる（本プランでは commit しない）。

**Goal:** 説明欄の textarea で途中キャレットが、同一本文の再バインドやノイズ CD で飛ばないようにする。

**Architecture:** `DescriptionBlocksEditor` 内だけ。常時 `[value]` をやめ DOM 同期ヘルパへ。`value()` effect に同一 serialize スキップと composition 中の外部適用延期を足す。

**Tech Stack:** Angular（signals）、既存 spec（Vitest）。

**知見:** L-038（IME 中に全文・構造を同時確定しない）。L-037/L-040 の attachments 世代強化はしない。

---

### Task 1: 失敗するテスト（途中キャレット維持）

**Files:**
- Modify: `frontend/src/app/description-blocks-editor.spec.ts`

- [ ] **Step 1:** ホストから複数文字の説明を渡し、textarea 途中に `setSelectionRange` → 同一文字列で親 value を再セット → `detectChanges` 後も `selectionStart` が途中のまま。
- [ ] **Step 2:** 同じセットアップで、フォーカス維持のまま `attachments` 相当のノイズ CD（例: コンポーネントの `attachments.set([...])` をテストから触れるならそれ、無ければホスト側の無関係 input 変更や `fixture.detectChanges` 連打で CD を踏む）のあとでも `selectionStart` 維持。
- [ ] **Step 3:** 途中キャレットのまま `input` イベントで1文字挿入し、挿入後もキャレットが挿入位置の直後であること（末尾へ飛ばない）。
- [ ] **Step 4:** 上記が現状失敗することを確認してから実装へ。

### Task 2: DOM 同期ヘルパと `[value]` 除去

**Files:**
- Modify: `frontend/src/app/description-blocks-editor.html`
- Modify: `frontend/src/app/description-blocks-editor.ts`
- Modify: `frontend/src/app/description-blocks-editor.spec.ts`

- [ ] **Step 1:** テンプレートの `[value]="blocks()[gapIndex]"` を削除する。
- [ ] **Step 2:** `syncTextareaDom()` を追加: 各 `areas()` について、(a) 非フォーカス or (b) `el.value !== blocks()[i]` のときだけ `el.value = blocks()[i]`。フォーカス判定は `document.activeElement === el`。
- [ ] **Step 3:** 初回マウント・`blocks` 更新・`value()` 適用・`syncFromSerialized` から `afterNextRender` で sync+resize（既存 `resizeAllSoon` にまとめてよい）。
- [ ] **Step 4:** テスト: 初期表示で複数ブロック（改行あり）の textarea 値が出ること。Task 1 のテストが通ること。

### Task 3: `value()` effect の分岐強化

**Files:**
- Modify: `frontend/src/app/description-blocks-editor.ts`
- Modify: `frontend/src/app/description-blocks-editor.spec.ts`

- [ ] **Step 1:** effect を設計どおり分岐 1–4 に整理。同一 serialize で return。
- [ ] **Step 2:** `composing` 中の分岐 3 は `deferredExternalValue` に溜め DOM/blocks を触らない。`onComposition(false)` では **先に** 既存どおり DOM→blocks を確定して `emitText` し、**その後** `deferredExternalValue` があればそれを適用してクリアする（「最新 value() 再評価」だけに頼らない。親が再 emit しないと effect は再走しない）。
- [ ] **Step 3:** composing 外の分岐 3 で selection 控え → `blocks.set(parseDescriptionBlocks(next))` → focusedIndex / selection clamp。
- [ ] **Step 4:** **必須**テスト: compositionstart 中に親 value を別文字列へ → textarea/blocks は旧のまま → compositionend 後に新文字列へ。
- [ ] **Step 5:** （任意）外部で違う本文（非 composition）→ 内容更新＋ clamp。

### Task 4: 回帰確認

**Files:** なし（実行のみ）

- [ ] **Step 1:** プロジェクト慣例の Vitest で `description-blocks-editor.spec.ts` を実行（例: `cd frontend && npm test -- description-blocks-editor`。`package.json` の scripts に合わせる）。
- [ ] **Step 2:** 失敗があれば Task 2–3 を直す。緑になるまで次へ進まない。
- [ ] **Step 3:** 手動受け入れ（デプロイ後またはローカル）: 説明の先頭・途中・末尾クリックと矢印キーで編集できること（カード #243 / 発見時の #242 相当）。自動化必須ではないが完了報告に含める。

## 完了条件

- 設計の受け入れ 1–5 を満たす。
- Task 1・Task 3 Step 4 の新規テストが緑。
- バックエンド／OpenAPI 変更なし。
