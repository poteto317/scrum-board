# #365 設定画面ログアウト 実装計画

設定画面から、この端末だけをログアウトできるようにする（受け入れ条件: 設定画面の中にボタンを追加する）。バックエンド変更なし（`POST /api/auth/logout` は既存）。
決めたこと: 既存の `.logout-all-block` の直前に独立した `.logout-block` を置く（パスワード節内）。`AuthSession.logout()` を呼び、成功・失敗どちらでも `/login` へ遷移する（失敗時もローカル状態は消える。`users.ts` の既存 `logout()` と同じ）。二重送信は `logoutSaving` と先頭ガードで防ぎ、「すべての端末」実行中とは相互に無効化する（範囲は2つのログアウト系ボタンのみ）。CSSは追加しない。
- [x] `settings.spec.ts` を先に書く。`setup` に `logout` モックを足し、遷移は既存と同じ `navigateByUrl` の spy で検証する。正常遷移、失敗でも遷移、送信中の disabled・文言「ログアウト中…」・メソッド直呼びの再入拒否・完了後の復帰、`logout` 実行中は `logoutAllDevices()` が、`logoutAll` 実行中は `logout()` が呼ばれないこと（方向ごとに別テスト）。
- [x] `settings.ts` に `logoutSaving`、`logoutBusy`（computed）、`logout()` を追加し、`logoutAllDevices()` の先頭ガードを `logoutBusy()` にする。世代カウンタは持たない（先頭ガードで多重実行が止まるため）。
- [x] `settings.html` に `.logout-block`（説明文とボタン）を追加し、両ボタンの `disabled` を `logoutBusy()` にする。ラベル切替は各ボタン自身の saving のみ。
- [x] `cd frontend && npm test -- --watch=false --include src/app/settings.spec.ts` と `npm run build` を実行する。実画面でボタン表示、`/login` 遷移、余白、別ユーザーでログインして前ユーザーのボードが見えないこと（`clearSubject()` が既にキャッシュを消す前提）を確認する。
