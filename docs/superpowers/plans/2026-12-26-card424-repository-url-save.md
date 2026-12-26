# URL 欄の Enter での保存と結果の通知 実装プラン（#424）

設計: [2026-12-26-card424-repository-url-save-design.md](../specs/2026-12-26-card424-repository-url-save-design.md)

- [x] 直す前の画面で、フォーカスが外れることと、同じエラーで画面が変わらないことを再現する
- [x] `frontend/src/app/projects.spec.ts`: テストを 7 件足し、直す前に落ちることを見る
- [x] `frontend/src/app/send-key.ts`: `isSendKey` とそのテストを、`project-ai-chat-rules` から移す
- [x] `frontend/src/app/projects.ts`: Enter の処理、成功の通知、エラーを保存ごとに新しくする。押し続けは、既存の `ignoreRepeatedKey` で止める
- [x] `frontend/src/app/projects.html`: Enter、`readonly`、`aria-disabled`、エラーの作り直し。通知を `app-copy-feedback-banner` に出す
- [x] `frontend/src/app/projects.css`: `aria-disabled` の「保存」を、`disabled` と同じ見た目にする
- [x] フロントエンドの全テストと本番のビルドを通す
- [x] 画面で、フォーカス、通知、エラー、見た目（広い幅と 375px）を見る

main に入れる前に、すべてコミットしてから `git fetch origin && git rebase origin/main` を実行し、`./scripts/security-checks.sh` を通す。検査の後にコミットを足すか、main が進んだら、やり直す。
