# 細い画面で、画面の見出しがボタンに押されて折り返す問題を直すプラン（#431）

設計: [2026-12-27-card431-page-heading-narrow-design.md](../specs/2026-12-27-card431-page-heading-narrow-design.md)

気をつける知見: L-8443（狭い幅の見出しとボタンの並び）、L-1623（狭い画面の収まりの測り方）

- [x] 設計の「テスト」にある画面と幅で、直す前の見出しの行数と高さ、ボタンの位置、ページの幅を測って控える。
- [x] `frontend/scripts/check-dialog-modal-open-css.mjs` の、`styles.css` の指定を並べた一覧に次を足し、`npm run test:css-contract` が落ちることを見る。
  - `.page-heading` に `flex-wrap: wrap`
  - `.page-heading > :first-child` に `flex: 1 1 0` 、`min-width: min(100%, 240px)`、`overflow-wrap: anywhere`
- [x] `frontend/src/styles.css` の `.page-heading` に `flex-wrap: wrap` を足し、直後に `.page-heading > :first-child` の規則を足す。効かなくなる `justify-content` は、`styles.css` と検査の一覧の両方から消す。検査が通ることを見る。
- [x] 設計の「テスト」の条件で画面を測り、直す前の値と比べて、結果を `docs/verification.md` に書く。
- [x] 画面の全テスト、本番用のビルドを通す。
- [ ] コミットの後に `./scripts/security-checks.sh` を通す。
