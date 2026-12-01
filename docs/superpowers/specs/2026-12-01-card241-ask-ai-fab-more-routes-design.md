# #241 「AIに聞く」をボード・バックログ以外でも表示 — 設計

## 目的
認証済みのプロジェクト画面で、右下の「AIに聞く」FAB をボード・バックログ以外でも使えるようにする。

## 現状
- `isAiChatRoute` が `/`・`/backlog`・`/items/:number` のみ true → `App.showAiChatFab` / `AiChatFab.showEntry` が false
- 加えて `resolveChatProjectId` は `pageKind === 'other'` のとき null（`clear()` 後は projectId が無く FAB 非表示）
- アイテム詳細は既に対象。`/items/:n/solution`・`/ai-chat`・settings 等は対象外

## 方針（決めたこと）
1. **`isAiChatRoute`**: 除外リスト方式。次以外は true（クエリは無視）: `/login`、`/ai-chat`、`/items/:number/solution`。`App.showChrome`（login 以外かつ認証 chrome）と揃えるが、FAB 表示自体は従来どおり `authenticated`＋`projectId` 必須。
2. **`resolveChatProjectId`**: detail のみ `detailProjectId`。**それ以外（board / backlog / other）はすべて `activeProjectId`**（変更の実体は other を含めること。board/backlog は現状維持）。
3. **フォーカスアイテム**: detail 以外は無し。pageKind が一時的に board のまま他画面へ残っても、プロジェクト解決は active なので FAB は動く。新規 pageKind は不要。`clear()` しても `activeProjectId` がある限り FAB／チャットは破棄しない（送信中も継続）。
4. **`activeProjectId` が無いとき**: FAB は非表示（現状の `showEntry` と同じ）。
5. **BackToTop**: `isAiChatRoute` 連動のまま。

## 対象ルート（受け入れで見る例）
settings / sprints / sprints/:id / roadmap / trash / archive / users / projects / recurring / item-templates / weekly-report（いずれも除外リスト外）。

## 非ゴール
- solution・`/ai-chat` への FAB、auth `error` 状態での FAB 表示変更

## 受け入れ
1. 上記対象ルートで、アクティブプロジェクトがあるとき FAB が見えプロジェクトチャットが開く
2. `/ai-chat`・solution・プロジェクト未選択では FAB なし
3. board / backlog / detail の既存挙動は維持
4. `isAiChatRoute` / `resolveChatProjectId` のユニットテストを更新
