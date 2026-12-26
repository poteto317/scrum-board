# 細い画面で、「AIに聞く」のパネルを画面に収める 実装プラン（#430）

設計: [2026-12-27-card430-ai-chat-narrow-design.md](../specs/2026-12-27-card430-ai-chat-narrow-design.md)

気をつける知見: L-1623（はみ出しは要素の右端だけで判断しない）、L-1268（すべてのレイアウトで確かめる）。

- [x] `item-detail.spec.ts` の中にある、部品の CSS で最後に勝つ値を返す関数（`cascadedValue`）を、テスト用の補助ファイルへ移し、`item-detail.spec.ts` もそれを使う。調べる幅の条件（`(max-width: 750px)` など）を引数で渡す。
- [x] `frontend/src/app/app.spec.ts` に、その関数で `app.css` を確かめるテストを足し、落ちることを見る。
  - 幅の条件の外: `.app-body.ai-chat-dock-open .app-main` の `padding-right` が `var(--ai-chat-dock-width)`。`.app-body.ai-chat-dock-open` の `overflow-x` は指定なし。
  - `@media (max-width: 639px)` を含めたとき: 同じセレクターの `padding-right` が `0px`、`overflow-x` が `clip`。
- [x] 同じファイルに、パネルを開くと `.app-body` に `ai-chat-dock-open` が付き、閉じると外れるテストを足す。
- [x] `frontend/src/app/app.css` の、いまの `.app-body.ai-chat-dock-open .app-main` の直後に `@media (max-width: 639px)` を足す。
- [x] 設計の「テスト」のとおりに、直す前と後の画面を測る。
- [x] `docs/verification.md` に結果を書く。
- [x] 全テスト、本番用のビルドを通す。
- [ ] すべてコミットしてから `git fetch origin && git rebase origin/main` し、`./scripts/security-checks.sh` を通す。その後にコミットを足すか main が進んだら、やり直す。
