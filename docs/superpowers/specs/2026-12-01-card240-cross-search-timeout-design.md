# #240 横断検索タイムアウト — 設計

## 目的
横断検索（`POST /api/projects/{id}/ai-chat` + `crossProjectSearch` + `search_items`）が時間内に終わり、タイムアウト時は原因が分かるメッセージを出す。

## 現状
- 常に `LIMIT 201` + `cardFields` 全文 + title/desc/solution/comment LIKE
- ツール limit 既定 10 でも最大行を全文取得
- tool/model 失敗は同じ「AIチャットに失敗しました。時間をおいて再試行してください。」

## 方針（決めたこと）
1. **取得行数（単一・横断）**: SQL は OFFSET 無し。先頭から `fetch = min(maxItemSearchMatches+1, offset+limit+1)` 行。Go で offset から limit 件切る。`more`/`Truncated` は「fetch 行取れた（= まだ続きがありうる）」＝ `len(rows)==fetch`。`lookedAtMatches` の「常に 201 前提」は、fetch 済み長さに合わせて整理する。
2. **大きな offset**: `offset+limit+1 > max+1` のときは fetch を max+1 にクリップ。ページが limit 未満になりうる（現状の max offset=199 と同じ天井）。プロンプトの offset 説明は「先頭から最大 200 件を見たうえでのページ」のまま／必要なら一言更新。
3. **一覧フィールド**: SELECT=`cardListFields`。WHERE の solution LIKE は維持。snippet は実質 description。
4. **横断のみコメント検索オフ**（単一 PJ のヒット対象は不変）。
5. **tool timeout 文言**（JSON `aiChatFailed` と SSE `projectChatFailureSSE` の両方）:  
   「検索またはツールの処理が時間切れになりました。横断検索では条件を絞るか、プロジェクト内検索を試してください。」  
   モデル失敗は既存文言のまま。
6. **memoryRepo** の検索も同じ fetch / コメント規則 / list 形に揃える。
7. 所要を #240 コメントへ。

## 非ゴール
- 全文検索エンジン、新 REST、timeout 秒の大幅延長、単一 PJ の comment ヒット変更

## 受け入れ
1. SQL LIMIT がページ由来（上限 201）。executor・MySQL・memory で固定
2. list 形 SELECT。横断は comment LIKE なし／単一はあり
3. tool timeout の JSON と SSE が専用文言。モデル失敗は旧文言
4. テスト緑。所要をコメント記録
