# プロジェクト画面の URL 欄の読み上げ 実装プラン（#423）

設計: [2026-12-26-card423-repository-url-a11y-design.md](../specs/2026-12-26-card423-repository-url-a11y-design.md)

- [x] `frontend/src/app/projects.spec.ts`: 名前とエラーのテストを足し、直す前に落ちることを見る
- [x] `frontend/src/app/projects.html`: 欄とボタンの名前、エラーとの結び付きを足す
- [x] フロントエンドの全テストと本番のビルドを通す
- [x] 画面で、見た目が変わらないこと（広い幅と 375px）と、読み上げの名前を見る

main に入れる前に、すべてコミットしてから `git fetch origin && git rebase origin/main` を実行し、`./scripts/security-checks.sh` を通す。検査の後にコミットを足すか、main が進んだら、やり直す。
