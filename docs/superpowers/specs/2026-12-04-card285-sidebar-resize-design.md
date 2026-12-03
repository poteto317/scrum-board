# #285 左サイドメニュー幅のドラッグ変更

## 問題
左サイドバーは固定 220px（折りたたみ時 52px）で、ユーザーが幅を変えられない。

## 方針
#249 ドック幅リサイズから **次だけ** 踏襲する（viewport 連動 max・モバイル sync 停止・流体 CSS は対象外）:

- localStorage キー + CSS 変数
- pointer capture によるドラッグ
- 開始幅と終了幅が異なるときだけ persist（L-1611）
- 未保存時は inline を付けず CSS fallback に任せる（L-1611）
- 終了イベント: `pointerup` / `pointercancel` / `lostpointercapture`
- 開始時の `pointerId` と一致するイベントだけが move/終了を進める（L-527）

詳細:

- prefs: `scrum-board.sidebar-width-px`、clamp 160–400、CSS 変数 `--app-sidebar-width`
- 既定の層:
  - CSS fallback: `var(--app-sidebar-width, 220px)`（キー無し、または非数・空）
  - キーがあり有限数: clamp して inline 適用（範囲外も clamp。キーは消さない）
  - 起動時は `applySavedSidebarWidthCss()`（有効な保存値があるときだけ inline）
- 展開時のみ右端ハンドル。折りたたみ中はハンドル非表示・幅 52px 固定（prefs 非変更）
- 狭 viewport でもリサイズ可（ドックのようなモバイル無効化はしない）。ユニットでハンドル操作を固定し、手動で狭幅ブラウザも確認可
- メインは flex。幅変更でレイアウトが崩れないこと（サイドバー幅 CSS 変数 + flex で担保。専用 e2e は置かない）

## 非ゴール
折りたたみ幅の可変、モバイル専用 UI、サーバー永続化、キーボード微調整、ドック幅変更、#286/#287。

## 決めたこと
- min/max/CSS fallback: 160 / 400 / 220
- 永続化キーと CSS 変数はサイドバー専用

## 完了条件
- 右端ドラッグで幅が追従する
- clamp 内に収まる
- 再読込後も（保存済みなら）幅が残る
- ドラッグ無しの pointerup では localStorage が増えない（L-1611）
- 別 pointerId の pointerup ではジェスチャが誤終了しない（L-527）
- 折りたたみ時はハンドル無し。メイン領域は flex のまま破綻しない
