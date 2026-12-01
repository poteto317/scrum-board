# #228 AIチャットをブラウザの新しいタブで開けるようにする

## 背景

カード本文: AIチャットを、ブラウザの新しいタブで開けるようにする。

現状: FAB ドックの「全画面」は同一タブで `router.navigate(['/ai-chat'], { queryParams })` し、成功時にドックを閉じる（`expandToPage`）。ボード／詳細を残したまま別タブでチャットを開く手段はない。`window.open` は frontend 全体で未使用。

### 再現（受け入れの前提）

1. ボード等で FAB を開きドック表示
2. （任意）会話を選ぶ／新しい会話を開始／アイテム詳細から開く
3. 「新しいタブ」相当のボタンをクリック（ユーザー操作。プログラマティック open ではない）
4. 期待: 新しいタブに `/ai-chat`、元タブは元の URL／画面のまま

## ゴール

- FAB ドックから、表示中のプロジェクト／会話を引き継いだ `/ai-chat` を **新しいブラウザタブ** で開ける
- 元タブのボード／詳細コンテキストを失わない（同一タブ遷移に依存しない）

## 非ゴール

- チャット UI の新規デザイン
- バックエンド変更
- ブラウザ外への導線
- ポップアップブロッカー無効化のハック
- 同一タブ全画面導線の併存（本カードでは置き換え）

## 推奨方針

**A: 既存「全画面」操作を新タブ open に置き換える**

1. `expandToPage` で `Router.createUrlTree(['/ai-chat'], { queryParams: aiChatPageQueryParams(...) })` → `serializeUrl` + `prepareExternalUrl` した URL を `window.open(url, '_blank')` する（第3引数に `noopener` を付けると成功時も `null` になるブラウザがある）
2. **成功判定:** 戻りが非 `null` のとき `opened.opener = null`（noopener 相当）してからドックを閉じる。`null`（ブロック等）では開いたまま。例外は `createUrlTree`／`serializeUrl`／`prepareExternalUrl` が投げた場合のみ同扱い
3. ブロック時の UI: 新規バナーは必須にしない。ドックが開いたまま＝最低限の気づき。文言トーストは任意（今回スコープ外可）
4. ボタン文言／aria-label を「新しいタブ」向けに更新
5. 既存 `expandToPage` の navigate 成功／false／reject 前提 spec は `window.open` 非 null／`null`（必要なら createUrlTree throw）に差し替え。query 契約（project・conversation・`new`・詳細 project）は維持

### 却下

| 案 | 理由 |
| --- | --- |
| 同一タブ navigate を残し別ボタン追加 | カードは新タブが主。二重導線はノイズ |
| Router を経由しない手組み URL | `aiChatPageQueryParams` 契約が割れやすい |
| 第3引数だけで `noopener,noreferrer` | 成功時も `null` になりドック閉鎖判定が壊れる。`opened.opener = null` で代替 |

## 受け入れ

1. FAB ドックでボタンを押すと新しいタブで `/ai-chat` が開き、クエリに現在の `project`（詳細コンテキストでは detail の project。ボードの activeId と食い違う場合も正しい方）が付く。会話が決まっていれば `conversation`（保存済み ID または未保存の `new`）が付く
2. 元タブの URL／画面（ボード・詳細等）は変わらない（同一タブ `navigate` しない）
3. 会話未確定（読み込み途中）は conversation クエリ無しで開きうる
4. 送信中はボタン disabled（`chatSending` ガード維持）
5. `window.open` が `null` のときドックは閉じない（ブロック再現はブラウザ設定またはテストで `null` stub。追加トーストは任意）
6. 回帰: `ai-chat-fab.spec.ts` で `window.open` 引数（URL・`_blank`・noopener 系）と成功時閉鎖／`null` 時非閉鎖、既存 query 引き継ぎ契約を固定

## 主な変更箇所

- `frontend/src/app/ai-chat-fab.ts`（`expandToPage`）
- `frontend/src/app/ai-chat-fab.html`（ラベル）
- `frontend/src/app/ai-chat-fab.spec.ts`（navigate → open spy）

## 結果

- `expandToPage` を `createUrlTree` + `prepareExternalUrl` + `window.open(url, '_blank')`（成功時 `opener = null`）に置換。ラベルは「新しいタブ」。
- 回帰: `ai-chat-fab.spec.ts`（open spy・query・null/throw・文言）
