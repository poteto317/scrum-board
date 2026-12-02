# カード #254 自由配置チェックボックスの縦位置と改行 実装プラン

設計: `docs/superpowers/specs/2026-12-02-card254-free-layout-checkbox-design.md`（#253 と同じ、グローバル規則の漏れの取りこぼし。#253 は #242 `2026-12-01-card242-filter-bar-align-design.md` の見落としを直したもの）

以下のコマンドは、特記が無ければ `cd /Users/mash/Desktop/scrum-board/frontend` で実行する。Node は v24.15.0 以上（`export PATH=$HOME/.nvm/versions/node/v24.15.0/bin:$PATH`）。

## 実施状況

Task 1〜3 は実施済み。Task 1 の「赤の確認」は、CSS を後から直したため、HEAD の `styles.css` に一時的に戻して再現した（下記）。

## Task 1: 契約チェックを追加し、修正前の CSS で赤にする

- `scripts/css-contract.mjs` に、セレクタ完全一致のルールの最終値を判定する純粋関数 `ruleDeclares` を足し（ルール本体の抽出は `marginIsResetByRule` と共通の `ruleBodies`）、`css-contract.test.mjs` で単体テストする。`scripts/check-dialog-modal-open-css.mjs` には、#253 と同じ形の個別の検査として、`.layout-toggle` の margin（`marginIsResetByRule`、四辺を判定）と、`.layout-toggle` の `white-space: nowrap`、`.layout-toggle input` の `flex: none`・`width: auto`（`ruleDeclares`）を足す。関数呼び出し型の検査は、正規表現の配列（`styleChecks`）には載らないため、配列には入れない。
- 赤の確認: `git show HEAD:frontend/src/styles.css > /private/tmp/styles.head.css` で HEAD の CSS を取り、`styles.css` をそれで一時的に置き換えて `node scripts/check-dialog-modal-open-css.mjs` が失敗することを確認する。確認後に元の `styles.css` へ戻し、`git diff --stat` で `src/styles.css` の差分が残っていることを確かめる。

## Task 2: CSS を直す

- `src/styles.css` の `.layout-toggle` に `margin: 0` と `white-space: nowrap`、`.layout-toggle input` に `flex: none` と `width: auto` を足す（理由をコメントで残す）。
- 契約チェックが成功することを確認する。
- 破壊確認: 次の 4 つを 1 つずつ壊して失敗することを確かめ、そのつど戻す。`margin: 0` → `margin: 23px 0 10px`、`white-space: nowrap` → `normal`、`flex: none` → 削除、`width: auto` → `100%`。

## Task 3: 検証

- 対象は本番のボード画面（`/board?project=1`、読み取りと一時的なスタイル注入だけで、データは変更しない）。幅 1470px。
- 修正前: `.layout-toggle` のラベル、チェックボックス、文言、`.toolbar-count`、`.board-summary` の縦中心（`getBoundingClientRect` の top + height / 2）、文言の高さ（行数）、チェックボックスの幅を測る。
- 修正後: 同じ内容を測る。`<style>` を 1 つ注入して修正後の指定を当て、測定後にその `<style>` を取り除き、残っていないことを確認する。
- 狭いデスクトップ幅: 一時 `<style>` で `.board-toolbar` の幅を 401px（幅 1170px のツールバーを、ビューポート 701px 相当に絞った値）にし、全ての子要素の右端がツールバーの右端以内か、`scrollWidth` と `clientWidth` が一致するかを測る。測定後に幅の指定と `<style>` を取り除く。
- ツールバーの下: `.board-columns` の上端（`top`）を修正前後で測る（20px 上がることを確認）。
- `npm test` と `npm run build` が成功する。

## Task 4: コミット

- 責務ごとに分ける: 契約チェックと CSS（実装）、設計書とプラン（docs）。
