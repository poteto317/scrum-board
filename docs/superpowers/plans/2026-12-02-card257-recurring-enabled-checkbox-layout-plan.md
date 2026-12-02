# カード #257 ルール編集画面の「有効」チェックボックスのレイアウト 実装プラン

設計: `docs/superpowers/specs/2026-12-02-card257-recurring-enabled-checkbox-layout-design.md`

コマンドは `cd /Users/mash/Desktop/scrum-board/frontend` で実行する。Node は Angular CLI の engines（`^22.22.3 || ^24.15.0 || >=26`）に合う版を使う（この環境では `export PATH=$HOME/.nvm/versions/node/v24.15.0/bin:$PATH`）。

## 実施状況

Task 1〜3 は実施済み。Task 1 の赤は、契約が `node scripts/check-dialog-modal-open-css.mjs` で stderr 4 行・exit 1（追加した 5 件のうち、`margin-top` は現状の `.checkbox-row` に既にあるため 4 件）になることを実装前に確認した。`recurring.spec.ts` のテストは現状で緑で、jsdom の `label` のクリックによる切り替えが成立することを確認した。実装後、契約の変異 8 件（`width` の書き換え、後ろの上書き、規則の削除、コメントアウト、`nowrap` の削除、`flex: none` の削除、`margin: 0` の削除、`margin-top` の削除）はすべて赤。別のセレクタ（`.recurring-form .checkbox-row input`）による上書きは契約を素通りし、検証ページの実測（チェックボックス 374px）だけが捕まえることを確認した（設計書の既知の限界）。`recurring.spec.ts` のテストは、`input` を `label` の外へ出す変異と、`label` の `class` を外す変異で赤。実ファイルでの再測定は、432・312・240px のすべてで設計書の値と一致。`.checkbox-row input` の規則を既存の `@media (min-width: 720px)` の中へ移す変異（⑫）も赤になる。範囲の確認（`recurring.css` に `.checkbox-row input` 以外の `input` 系の規則が無いこと、`.checkbox-row` が `recurring.html` だけに出てくること）は `grep` で確認済み。`npm test`（`css-contract` の単体 22 件、`ng test` 156 ファイル / 1828 テスト）は緑で、`npm run build` はエラー 0 件。Task 4（コミット）は未実施。

## Task 1: 失敗するテストと契約を書く

- `scripts/check-dialog-modal-open-css.mjs` に、`recurring.css` を `readCss('src/app/recurring.css')` で読み、`ruleDeclares` で `['.checkbox-row input', 'flex', 'none']`・`['.checkbox-row input', 'width', 'auto']`・`['.checkbox-row input', 'margin', '0']`・`['.checkbox-row', 'white-space', 'nowrap']`・`['.checkbox-row', 'margin-top', '0.35rem']`（変えないと決めた行の上の余白）を検査する。エラー文言は #254 の検査と同じ形式（`recurring.css missing contract: … (#257)`）にする。冒頭コメントに #257 を足す。
- `scripts/css-contract.mjs` に `withoutAtRuleBlocks(css)`（`@media` などのブロックを丸ごと除き、最上位の規則と `@import` のような文の at-rule を残す）を足し、`scripts/css-contract.test.mjs` に単体テストを 7 件足す（ブロックの除去と最上位の保持、`@media` の中だけにある規則が契約を満たさないこと、文の at-rule の保持、空文字・連続・入れ子の at-rule、値の中の `@` が at-rule にならず後ろの規則が残ること、文字列の中の `{`・`}`・`;` と `@import url(…)` の中の `;`、閉じていないブロック）。先にテストを書き、`withoutAtRuleBlocks` が未定義で赤になることを確認してから実装する。`check-dialog-modal-open-css.mjs` は `recurring.css` をこの関数に通してから契約を検査する。
- `src/app/recurring.spec.ts` に、「ルールを追加」を押して編集フォームを開き（初期値は `form.controls.enabled.value === true`）、`label.checkbox-row` が `input[type=checkbox]` を内包し、その `label` をクリックすると `form.controls.enabled.value` が `false` になる（もう一度クリックすると `true` に戻る）ことを確かめるテストを足す（1 件。ルールを追加するボタンの取り方・開き方は、既存の「merges a created rule…」のテストの書き方に揃える）。
- 赤の確認: `node scripts/check-dialog-modal-open-css.mjs` が、`recurring.css` に規則が無いため、stderr に 4 行（追加した契約の 5 件のうち、`margin-top` は現状の `.checkbox-row` に既にあるため 4 件）を出して exit 1 になる。spec のテストは、現状のマークアップで成立するため緑のまま（文言クリックの関連付けが既に成立している回帰ガード）。jsdom が `label` のクリックで内包する `input` を切り替えること（label の起動動作）は、このテストを追加して `node scripts/run-ng-test.mjs --no-watch --include src/app/recurring.spec.ts` を実行し、緑になることで確かめる。

## Task 2: 実装する

- `src/app/recurring.css` の `.checkbox-row` に `white-space: nowrap` を足し、`.checkbox-row input { flex: none; width: auto; margin: 0; }` を足す。グローバルの `input` を打ち消す理由を、英語のコメントで 1 行書く。
- 契約チェックが緑になり、`recurring.spec.ts` が全て緑のままであることを確認する。

## Task 3: 検証

- `npm test`（契約チェック、単体、`ng test` 全件）と `npm run build` が成功する。
- 変異の確認（各回、元へ戻してから次へ。⑫`.checkbox-row input` の規則を既存の `@media (min-width: 720px)` の中へ移すと、契約が赤になること。`recurring.css` は、スクラッチ用ディレクトリ（`/private/tmp/claude-501/-Users-mash-Desktop-scrum-board/027398d5-cae4-4d0b-8c29-1955cf1d49ee/scratchpad/`）に退避したコピーから `cp` で戻す。リポジトリ内に退避ファイルは置かない）: `node scripts/check-dialog-modal-open-css.mjs` が、①`.checkbox-row input` の `width: auto` を別の値に書き換える、②後ろに `.checkbox-row input { width: 100%; }` を足す、③`.checkbox-row input` の規則を削除する、④その規則を `/* … */` で囲む、⑤`.checkbox-row` の `white-space: nowrap` を削除する、⑥`flex: none` を削除する、⑦`margin: 0` を削除する、のそれぞれで赤になること。さらに、⑧`.checkbox-row` の `margin-top` を削除する、でも赤になること。
- 契約で捕まらないこと（既知の限界）の確認: ⑨`recurring.css` の末尾に別のセレクタの上書き（`.recurring-form .checkbox-row input { width: 100%; }`）を足すと、契約は緑のままで、検証ページの実測だけがチェックボックスの幅の復活を捕まえることを確かめて、元へ戻す（設計書の記載の裏付け）。
- `recurring.spec.ts` のテストの変異: ⑩`recurring.html` で `<input>` を `</label>` の後ろへ出す、⑪`label` から `class="checkbox-row"` を外す、のそれぞれで、テストが赤になること（`label` のクリックで切り替わらない、または `label.checkbox-row` が無い）。
- 範囲の確認: `recurring.css` に、チェックボックスに当たりうる `input` 系の規則（`input`・`input[type=checkbox]`・`.recurring-form input`）が `.checkbox-row input` 以外に無いこと、`.checkbox-row` が `recurring.html` だけで使われていることを `grep` で確かめる。
- 実ファイルでの測定: 実装後の `recurring.css` と、ビルド済みのグローバル CSS（`npm run build` の出力 `frontend/dist/frontend/browser/styles-*.css`。`dist` は `.gitignore` 済み）を読み込む検証ページ（設計書のマークアップ）を、リポジトリの外のスクラッチ用ディレクトリに作ってローカルで配信し、実装前の測定（設計書）と同じ値（13px、1 行、左端の一致、`scrollWidth` と `clientWidth` の一致。ダイアログ幅 432・312・240px）になることを確かめる。
- 実測の結果（実装後の実ファイルでの値）は、設計書の「修正後の測定」に追記する（必須のゲート）。
- 本番での修正後の見た目は未デプロイのため不可。

## Task 4: コミット

- 責務ごとに分ける: テストと実装（fix）、設計書とプラン（docs）。
