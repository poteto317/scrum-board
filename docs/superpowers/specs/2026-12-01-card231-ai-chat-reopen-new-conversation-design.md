# #231 AIチャット再表示は新しい会話（設定で切替）

## 背景

カード本文: 現在は前回の続きから表示されるが、開き直した場合でも初期表示は常に新しい会話とする。前回の続きにしたい需要もあり得るので、設定画面から選べるようにする。デフォルトは新しい会話。

現状:
- FAB 再オープン／プロジェクト切替／ページ初回は `loadShownConversation` → 既定で `getLatestProjectAIChat`（最新会話）
- `initialConversationId === 'new'` のときだけ空の新会話
- AI 関連の利用者 prefs は横断検索が localStorage（`project-ai-chat-cross-project-prefs.ts`）。サーバ prefs は無し
- `/settings` は既存（AI クレジット等あり）

## ゴール

- 既定の再表示初期画面を **新しい会話** にする
- 設定で「新しい会話」／「前回の続き（最新）」を選べる（デフォルト＝新しい会話）
- URL／`initialConversationId` で明示指定された会話は設定に優先する

## 非ゴール

- サーバ永続のユーザー prefs API 新設
- 端末 localStorage のログインユーザー別分離・マルチタブ同期
- 会話一覧 UI の刷新
- ストリーム中の再オープン挙動の変更（既存キャンセル／破棄に従う）

## 推奨方針

**A: localStorage prefs ＋ Settings のトグル。`loadShownConversation` の既定分岐だけ変える**

1. **prefs:** `project-ai-chat-reopen-prefs.ts` に key・`read`/`write`。値: `'new' | 'latest'`。未設定・不正は `'new'`。端末ローカル・ログイン非分離（cross-project 同型）
2. **Settings:** `/settings` にラジオ「再表示時の初期画面」: 「新しい会話」（default）／「前回の続き（いちばん新しい会話）」。AI 未設定でも表示（利用設定であり credits とは独立）。即 write
3. **適用:** 毎回 `loadShownConversation` 先頭で `readReopenMode()`（Settings 変更後、リロードなしで次回再表示に効く）。明示 target 無しで `new`→`showLoaded(null,[])`、`latest`→`loadLatestConversation`。FAB／切替／page 共通
4. **優先順位:** 明示 `initialConversationId`（数値／`'new'`）＞ prefs。履歴選択・送信後は従来どおり。「前回の続き」＝API の最新 1 件（直前に履歴で見ていた古い会話ではない）
5. **明示 ID が 404:** prefs と同じ既定分岐（`new`→空・`getLatest` 非呼び出し、`latest`→最新）
6. **AI ページ URL:** prefs=`new` で明示無しのとき最新 ID を URL に自動挿入しない。既存どおり `showConversation(null)` が `conversation=new` を emit／replaceUrl してよい
7. **回帰:** FAB 閉じ→開き・プロジェクト切替でも prefs どおり。コメント更新。404+prefs=new のテストを既存「falls back to latest」から差し替え／追加

### 却下

| 案 | 理由 |
| --- | --- |
| 常に新会話のみ（設定なし） | カードが設定必須 |
| サーバ workspace prefs | 非ゴール。localStorage 先例あり |
| 専用設定ページ新設 | `/settings` が既にある |

## 受け入れ

1. 設定未変更（または「新しい会話」）で FAB を閉じ→開き／プロジェクト切替／AI ページ初回いずれも、初期は新しい会話（最新を自動表示しない。`?conversation` 無しなら最新 ID を URL に自動挿入しない）
2. 設定を「前回の続き」にすると、再表示で最新会話が開く
3. `?conversation=new` や明示 ID は設定より優先。明示 ID が 404 のときは prefs の既定分岐へ落ちる
4. デフォルトは新しい会話。単体テスト緑
5. ユーザ切替・プロジェクト切替・invalid `conversation` も同一 prefs 分岐（`resetScope`→`loadShownConversation`）
## 主な変更箇所

- 新規 reopen prefs モジュール
- `frontend/src/app/settings.ts` / `.html`（ラジオ）
- `frontend/src/app/project-ai-chat.ts`（`loadShownConversation`・404 フォールバック）
- `frontend/src/app/ai-chat-target.ts` / `ai-chat-page.ts`（コメント／URL 同期）
- 関連 spec（settings / project-ai-chat / fab / ai-chat-page）

## 結果

（実装後に記入）
