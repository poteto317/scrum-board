# 画面を開けなかったときの知らせ 実装プラン（#426）

設計: [2026-12-26-card426-navigation-failure-design.md](../specs/2026-12-26-card426-navigation-failure-design.md)

気をつける知見: L-8020（消えた JS の要求）、L-7840（失敗した読み込みの再試行）、L-7910（失敗の表示の見た目）、L-166（同じ内容の alert の再読み上げ）、L-157（フォーカスが body に落ちる）。

- [x] `navigation-failure.spec.ts` を書き、落ちることを確かめる。失敗で知らせが出る、続けて失敗すると要素が変わる、次の遷移の開始で消える、「開き直す」が開こうとした URL を `NAVIGATE_OUT` に渡す、「閉じる」で消えてフォーカスが戻る、`App` がログイン画面とそれ以外の両方で出す。
- [x] `navigation-failure.ts` に部品 `app-navigation-failure` を作る。見た目は、コピーの失敗の通知と同じ変数（`--feedback-error-bg`、`--feedback-error-ink`）を使う。`--danger` は定義されていない。
- [x] `app.html` の先頭（`@if (showChrome())` の外）に置き、`app.ts` の `imports` に足す。
- [x] `trial-banner.ts` の `end()` で、設定画面への遷移の失敗を受け、ボタンを戻す。`trial-banner.spec.ts` に、ログアウトせずボタンが戻るテストを先に足す。
- [x] `item-detail.ts` で、削除できたら確認のダイアログを閉じてから移る。`item-detail.spec.ts` にテストを先に足す。
- [x] 全テスト、型検査、本番用のビルドを通す。
- [x] 部品を 1 つ消したビルドを仮の API につなぎ、設計の「確かめ方」のとおりに画面を見る。
- [ ] すべてコミットしてから `git fetch origin && git rebase origin/main` し、`./scripts/security-checks.sh` を通す。その後にコミットを足すか main が進んだら、やり直す。
