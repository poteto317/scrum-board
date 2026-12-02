# カード #256 繰り返し画面「ルールを追加」ボタンのスタイル 実装プラン

設計: `docs/superpowers/specs/2026-12-02-card256-recurring-add-rule-button-design.md`

コマンドは `cd /Users/mash/Desktop/scrum-board/frontend` で実行する。Node は Angular CLI の engines（`^22.22.3 || ^24.15.0 || >=26`）に合う版を使う（この環境では `export PATH=$HOME/.nvm/versions/node/v24.15.0/bin:$PATH`）。

## 実施状況

Task 1〜3 は実施済み。Task 1 の赤は、実装前に再現した（`expected [] to deeply equal [ 'ルールを追加' ]`）。実装後は、`class="primary"` を両方外す・保存だけ外す・追加だけ外す・編集ボタンに誤って付ける、の 4 パターンですべて赤、元に戻すと `recurring.spec.ts` 21 件が緑。契約チェックは 5 つの変異（背景の書き換え、後ろの上書き、規則の削除、コメントアウト、共有グループの nowrap の削除）すべてで赤。`npm test` は 1827 件が緑で、ビルドもエラー 0 件。範囲の確認（class の無い `<button` の列挙）は 27 件で、設計書の記載と一致する。Task 4（コミット）は未実施。

## Task 1: 失敗するテストを書く

- `src/app/recurring.spec.ts` に、一覧にルールがある状態で、ページ内の `button.primary` の文言が、編集フォームを開く前は「ルールを追加」だけ、「ルールを追加」を押して編集フォームを開いたあとは「ルールを追加」と「保存」になることを、完全一致で確かめるテストを足す（1 件）。既存の `setup` を使い、`button` 要素に限って `querySelectorAll('button.primary')` で取る（見出しの `h2` の「ルールを追加」には当たらない。編集フォームの中身は、開いている間だけ描画される）。
- `scripts/check-dialog-modal-open-css.mjs` の、`ruleDeclares` を使う検査の並び（`[セレクタ, プロパティ, 値]`）に、`['.primary', 'background', 'var(--accent)']` と `['.primary, .secondary, .danger-button', 'white-space', 'nowrap']` を足す。#254 と同じ形で、`styleChecks` に正規表現は足さない。
- 契約チェックは、現状の `styles.css` に両方の規則が既にあるため、追加した時点で緑になる（ガードを足すので赤の段階は無い。赤は Task 3 の変異で確かめる）。
- 赤の確認: `node scripts/run-ng-test.mjs --no-watch --include src/app/recurring.spec.ts` で、追加したテストだけが赤になる（`class` が無く、一覧が空になるため。実測では `expected [] to deeply equal [ 'ルールを追加' ]` と出る）。

## Task 2: 実装する

- `src/app/recurring.html` の「ルールを追加」ボタンと「保存」ボタンに `class="primary"` を付ける。
- 上のテストが緑になり、`recurring.spec.ts` の既存のテストが全て緑のままであることを確認する。

## Task 3: 検証

- `npm test`（契約チェック、単体、`ng test` 全件）と `npm run build` が成功する。
- 変異の確認（各回、元へ戻してから次へ。`styles.css` は退避したコピーから戻す）: `node scripts/check-dialog-modal-open-css.mjs` が、①`.primary` の `background` を別の値に書き換える、②`.primary` の規則の後ろに `.primary { background: #000; }` を足す、③`.primary` の規則を削除する、④`.primary` の規則を `/* … */` で囲む、⑤共有グループの `white-space: nowrap` を削除する、のそれぞれで赤になること。
- 範囲の確認: `frontend/src/app/*.html` で `class=` の無い `<button` を列挙し、繰り返し画面以外の分は設計書の範囲外に書いた内容と一致することを確認する。
- 本番での修正後の見た目は未デプロイのため不可（設計書の実測は、ページ上でクラスを付けた状態で行った）。

## Task 4: コミット

- 責務ごとに分ける: テストと実装（fix）、設計書とプラン（docs）。
