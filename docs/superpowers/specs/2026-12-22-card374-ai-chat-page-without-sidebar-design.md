# AIチャットの専用画面で左メニューを出さない（#374）

## 原因

専用画面（`/ai-chat`。ドックの「新しいタブ」で開く）も、ほかの画面と同じ左メニュー（`aside.app-sidebar`、既定 220px）を出す。会話が長くなって下へスクロールすると、左メニューの中身は上へ流れ、その列が空白として残る。

## 変更

利用者が選んだ方針: この画面では左メニューを出さず、チャットを横幅いっぱいに広げる。

- `ai-chat-target.ts`: `isAiChatPageRoute` を足し、パスの整形を `isAiChatRoute` と共有する。
- `app.ts`: ルートのパスが `/ai-chat`（クエリ、フラグメント、末尾のスラッシュは無視）のとき偽になる `showSidebar` を追加する。
- 直接開いた直後は、最初の画面遷移が終わるまで `router.url` が `/` のままになる。左メニューが一瞬出ないよう、`routeUrl` の初期値は `Location.path()`（空なら `router.url`）から取る。`ngOnInit` の `routeUrl.set(this.router.url)` も遷移の前に走るので、同じ取り方にする。`loginPath` の判定も揃える。
- `app.html`: `@if (showSidebar())` のときだけ `aside` を描く。サイドバーの履歴メニューも `aside` の中にあるので一緒に消える。
- `ai-chat-page.css`: 左の余白は「main の端まで伸ばす」ために 0 にしていた。左に何も無くなると文字が画面の端に付くので、右と同じ 1rem にし、見出しの `padding-left` は外す。

画面の移動は、ヘッダー（ホームへのリンク、検索、メニュー）と画面の「戻る」でできる。サイドバーの開閉と幅の保存値は変えないので、ほかの画面は変わらない。

## テスト

`app.spec.ts`: `/ai-chat` では `.app-sidebar` が無く、ほかの画面へ移ると戻ること。`app-main` は両方で残ること。最初の遷移の前でも左メニューと FAB が出ないこと。`ai-chat-target.spec.ts`: 専用画面の URL の判定。
