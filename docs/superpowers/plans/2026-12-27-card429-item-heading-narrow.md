# アイテム詳細の見出しが、スマホ幅で崩れないようにする 実装プラン（#429）

設計: [2026-12-27-card429-item-heading-narrow-design.md](../specs/2026-12-27-card429-item-heading-narrow-design.md)

気をつける知見: L-1623（はみ出しは要素の右端だけで判断しない）、L-1268（すべてのレイアウトで確かめる）、L-792（クラスを共通の CSS へ移さない）。

- [x] `frontend/src/app/item-detail.spec.ts` に、画面に入った `item-detail.css` を確かめるテストを足し、落ちることを見る。`<style>` の `sheet.cssRules` を使い、幅の条件の外の規則と、`@media (max-width: 750px)` の中の規則を分けて照らす。
  - 幅の条件の外: `.detail-heading` が `flex-wrap: wrap`、`.detail-heading-main` が `flex: 1 1 230px`、`.detail-heading-actions` が `margin-left: auto` を持ち、`flex-shrink: 0` を持たない。`.detail-heading-toolbar` と `.detail-copy-actions` が `flex-wrap: wrap`。
  - `@media (max-width: 750px)` の中: `.detail-heading` が `flex-direction: column`・`flex-wrap: nowrap`・`align-items: stretch`、`.detail-heading-main` が `flex: none`、`.detail-heading-actions` が `position: relative`・`align-items: flex-start`・`margin-left: 0`、`.copy-command` が `position: static`。この規則は、`.copy-command` の `position: relative` より後ろにある。
- [x] `frontend/src/app/item-detail.css` に上の指定を入れる。
  - 750px 以下の `.detail-heading` には `flex-wrap: nowrap` も入れる。
  - `.copy-command` の `position: relative` はファイルの後ろの方にあり、同じ強さの指定は後に書いた方が勝つ。`position: static` は、それより後ろに置いた `@media (max-width: 750px)` に書く。
- [x] 設計の「テスト」のとおりに、直す前と後の画面を測る。メニューは、名前の長いコマンドを入れた幅 280px の状態でも測る。
- [x] `docs/verification.md` に結果を書く。
- [x] 全テスト、本番用のビルドを通す。`item-detail.css` は 1 部品の CSS の上限（警告 6kB、エラー 8kB）に近いので、ビルドの出力で確かめる。
- [ ] すべてコミットしてから `git fetch origin && git rebase origin/main` し、`./scripts/security-checks.sh` を通す。その後にコミットを足すか main が進んだら、やり直す。
