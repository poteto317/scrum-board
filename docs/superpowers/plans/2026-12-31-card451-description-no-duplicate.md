# 説明の生テキストと整形表示を同時に出さない 実装プラン（#451）

設計書: [2026-12-31-card451-description-no-duplicate-design.md](../specs/2026-12-31-card451-description-no-duplicate-design.md)

**Goal:** 入力欄と整形表示を、必ずどちらか一方だけ表示する。

変更はすべて `frontend/src/app/`。各タスクで、先にテストを書いて失敗を確かめてから実装する。

## Task 1: `DescriptionEditMode`（`description-edit-mode.ts` / `description-edit-mode.spec.ts`）

```ts
/** コンポーネントの injection context で `new` する。 */
export class DescriptionEditMode {
  readonly editing: Signal<boolean>;
  begin(): void;   // 編集を始める。待っている終了の判定は取り消す
  end(): void;     // すぐに終える（対象の切り替え）
  leaveIfUnfocused(): void; // 終了の判定を予約する。ポインターを押している間は、離すまで待つ
}
```

- [x] テスト: `begin` で true、`end` で false。
- [x] テスト: `leaveIfUnfocused` の後、フォーカスが host の外なら false。host の中・`.description-link-dialog` の中なら true のまま。
- [x] テスト: `pointerdown` の後の `leaveIfUnfocused` は、`pointerup` / `pointercancel` まで true のまま。離した後のタスクで false。
- [x] テスト: 予約の後に `begin` すると true のまま。破棄の後は、リスナーとタイマーが残らない。
- [x] 実装: `document` の `pointerdown` / `pointerup` / `pointercancel` を capture で聞く。判定は `setTimeout(0)`。`DestroyRef` で片付ける。

## Task 2: `DescriptionBlocksEditor` の切り替え

- [x] テスト（`description-blocks-editor.spec.ts`）:
  - 見出し・リンク・画像付きの説明、リンク付きのソリューションで、`.blocks-preview` があれば `textarea.block-input` が無く、本文の全体が整形表示に出る。
  - 本文のクリックと「編集」ボタンで、入力欄だけになり、本文が入り、フォーカスが当たる。
  - 整形表示の間は「編集」だけ、入力欄の間は「リンク」だけが出る。`disabled` では「編集」を押せない。
  - リンク・画像・動画・ボタン・拡大ダイアログのクリック、文字の選択中、`disabled` では編集を始めない。
  - フォーカスが外へ出ると整形表示に戻り、`blurLeave` は 1 回出る。
  - 書式の無い本文にフォーカスして `# 見出し` を入力しても、入力欄が残る。
  - 編集中に `itemNumber` / `projectId` が変わると、整形表示に戻る。
  - 編集中に `disabled` になると整形表示になり、`disabled` が戻っても整形表示のまま。
  - 対象の切り替えの後、書式の無い本文の入力欄に残ったフォーカスのまま `# ` を入力しても、入力欄が残る。
  - 外からの更新でブロックが減った後の「編集」は、今ある最後のブロックにフォーカスする。
  - 削除の確認ダイアログにフォーカスがある間は、編集が終わらない。
  - 入力欄に触れずにリンクを追加しても、入力欄だけになり、挿入位置へフォーカスする。
  - 編集中に削除の確認を閉じると、最後に触ったブロックへフォーカスが戻る。
  - 変換中に `disabled` / `projectId` が変わると、`compositionChange(false)` が出て、保留していた本文が反映される。
  - 変換中に対象を切り替えた後、Enter でブロックを分けても編集が終わらない。
  - 書式の無い本文で、変換中に `disabled` になると、未確定の文字が入力欄から消える。
  - 編集中に外からの更新でフォーカス中の欄が消えると、整形表示に戻る。
  - 編集中でないときの添付の挿入は、整形表示のまま本文へ入る。
- [x] 実装（`.ts`）: `rendering = computed(() => hasRichContent() && (disabled() || !editMode.editing()))`。`onFocus`・`onInput`・`focusBlock` で `begin()`。`startEditing()`・`onRenderedClick(event)` を足す。`onRenderedClick` は `target.closest('a, button, img, video, dialog')` に当たるクリックと、選択範囲があるクリックを無視する。`replaceBlockText` は編集中のときだけフォーカスする。`itemNumber` / `projectId` の effect で `end()` を呼び、`focusedIndex` をフォーカスのある欄（無ければ 0）に合わせる。`disabled` の effect で `end()`。どちらも変換中なら解除・通知・保留の反映をする（`cancelComposition()`。最後に入力欄を `blocks` で書き直し、未確定の文字を捨てる）。これらの effect は入力の signal だけを追跡し、残りは `untracked` で囲む。削除の確認を閉じる処理は `closeDeleteConfirm()` にまとめ、編集中なら `focusBlock` を呼ぶ。`focusBlock` は、描画後の欄の数に番号を収める。`applyExternalValue` は、編集中なら `leaveIfUnfocused()` を呼ぶ（フォーカス中の欄が消えて `focusout` が届かない場合に備える）。
- [x] 実装（`.html` / `.css`）: `rendering()` で整形表示と入力欄を `@if` / `@else` で分ける。ツールバーは `rendering()` のとき「リンク」の代わりに「編集」（`[disabled]="disabled()"`）を出し、「添付」はどちらでも残す。`focusout` は host で聞く。整形表示のカーソルは `text`。
- [x] 重複を前提にした既存のテスト（`shows the screenshot and controls without duplicating the editable text`、`item-detail.spec.ts` の `always shows borderless block inputs…`、入力欄を直接触るもの）を、新しい動きに合わせる。

## Task 3: 使わなくなったコードを消す

- [x] `descriptionEditorPreview`（`description-view.ts`）と `DescriptionRichText.editorPreview`、それぞれのテストを消す。

## Task 4: 検証

- [x] `frontend/` で `npm test`、`npm run build`。
- [x] 実際のブラウザで、クリック・「編集」・外側のクリック・リンクの追加を確かめる。
