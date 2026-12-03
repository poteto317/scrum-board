# #285 サイドバー幅リサイズ 実装プラン

## 気をつける知見
- L-1611: pointerup で移動なしでも prefs を書かない／未保存時に inline 固定しない
- L-527: 別 pointerId のイベントでジェスチャを誤終了しない

## タスク
1. [x] `sidebar-width-prefs.ts`: `clampSidebarWidthPx` / `readSidebarWidthPx` / `readSavedSidebarWidthPx` / `writeSidebarWidthPx` / `applySidebarWidthCss` / `applySavedSidebarWidthCss`。単体: clamp・非数→fallback・範囲外 clamp・キー保持・未保存は CSS fallback
2. [x] `app.css`: `--app-sidebar-width`、右端 `.sidebar-resize-handle`、折りたたみ時非表示
3. [x] `app.html`: 展開時のみリサイズハンドル
4. [x] `app.ts`: ctor で `applySavedSidebarWidthCss()`（`readSidebarWidthPx` 直 apply 禁止）；`sidebarResizePointerId` 一致時のみ move/終了；pointerup/cancel/lostcapture；変更時のみ `writeSidebarWidthPx`；折りたたみ中はハンドル無しで prefs 非変更
5. [x] `app.spec.ts`: ハンドル表示／ドラッグで CSS 変数／無変更で LS 非更新／折りたたみでハンドル無し／別 pointerId で誤終了しない／起動時保存値 apply・未保存で inline 無し
6. [x] `frontend/scripts/run-ng-test.mjs` で prefs + app が緑

## 手動確認（任意）
- 狭幅（例: 600px）でも展開サイドバー右端ドラッグで幅が変わる
- 幅変更後もボード本文が横スクロールで破綻しない（flex）

## 非ゴール
#286 / #287、ドック幅の変更。
