# カード #253 絞り込みツールバーの縦中央揃え 実装プラン

設計: `docs/superpowers/specs/2026-12-02-card253-filter-toolbar-align-design.md`（#242 `2026-12-01-card242-filter-bar-align-design.md` の取りこぼしを直す続き）

## Task 1: 契約チェックを追加して赤にする

ファイル: `frontend/scripts/check-dialog-modal-open-css.mjs`

- `src/app/list-filter-bar.css` を読み、セレクタ並びが `.list-filter-query, .list-filter-status` ちょうどのルール（先頭は行頭か直前のルールの `}` のあと）の **四辺の margin が最終的に 0** であることを `marginIsResetByRule` で検査する（純粋関数は `frontend/scripts/css-contract.mjs` の `marginIsResetByRule`、単体テストは `css-contract.test.mjs`、`npm test` に `test:css-contract-unit` として組み込み）。四辺とも 0 で終わることを見る（`margin-*` の個別指定・`!important`・セレクタの空白差を扱う）。後ろの宣言で `23px` に戻された場合も赤になる。検査前に CSS から `/* … */` のコメントを取り除く（コメントアウトされた宣言で緑にならないようにする）。
- 実行: `cd frontend && node scripts/check-dialog-modal-open-css.mjs`（CSS 修正前に終了コード 1 になること）。
- 追加の確認（変異テスト）: ① 後ろに `margin: 23px 0 10px;` を足す ② セレクタの先頭に `.app ` を付ける ③ `/* margin: 0; */` にコメントアウトする ④ ルールを削除する、のいずれでも終了コード 1 になること（4 件とも赤を確認済み）。テキスト検査のため、別ファイルの後勝ちのカスケードまでは保証しない。その確認は実測で行う。

## Task 2: CSS 修正

ファイル: `frontend/src/app/list-filter-bar.css`

- `.list-filter-query, .list-filter-status { margin: 0; }` を追加する（グローバル `label` の `margin: 23px 0 10px` を打ち消す理由をコメントで書く）。

## Task 3: 検証

- 契約チェック: `node scripts/check-dialog-modal-open-css.mjs`（緑）
- テスト: `cd frontend && npm test`（package.json の `test` は契約チェック → `test:run-ng-test-options` → `node scripts/run-ng-test.mjs`（`ng test`）を順に実行する。全体が緑）
- ビルド: `cd frontend && npm run build`（エラー 0。CSS 予算の既存警告は無視）
- 範囲の確認: `grep -rn "margin: 23px" frontend/src/styles.css frontend/src/app/board.css frontend/src/app/backlog.css` と `grep -rn "app-list-filter-bar" frontend/src/app ` で、グローバル `label` 規則以外に同種のマージンが無く、バーの利用画面がボードとバックログだけであることを確かめる。
- 実測（再現手順）: ボード（`/?project=1`）とバックログ（`/backlog?project=1`）で `.list-filter-query input`・`.list-filter-status`・`.list-filter-status input`・`.list-filter-manage-btn`・`.list-filter > .secondary` の `getBoundingClientRect()` の縦中心を比べ、1470px 幅で 1px 未満の差、`.list-filter` の幅を 360px にした折り返し時は同じ行の要素どうしで揃うことを確かめる。デプロイ前の本番ページでは、実装と同じ `margin: 0` を `.list-filter-query` と `.list-filter-status` に一時適用して測る。デプロイ後は一時適用なしで同じ測定をする。

## 実施状況

- Task 1: 実施済み。修正前の CSS で契約チェックが終了コード 1（赤）、コメントアウトでも終了コード 1 を確認。
- Task 2: 実施済み（`list-filter-bar.css`）。契約チェックが緑。
- Task 3: `npm test`（1810 件）・ビルドは緑。範囲の確認と実測（一時適用）は実施済み。
