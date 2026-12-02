# カード #255 アイテム追加のバリデーションエラーの表示タイミング 実装プラン

設計: `docs/superpowers/specs/2026-12-02-card255-add-item-validation-timing-design.md`

コマンドは `cd /Users/mash/Desktop/scrum-board/frontend` で実行する。Node は Angular CLI の要件（v24.15 以上）を満たすものを使う（この環境では `export PATH=$HOME/.nvm/versions/node/v24.15.0/bin:$PATH`）。

## 実施状況

Task 1〜3 は実施済み。実装を先に入れたため、Task 1 の赤の確認は、実装の 4 ファイル（`board.ts`・`backlog.ts`・`board.html`・`backlog.html`）を HEAD の内容に一時的に戻して再現した。

## Task 1: 失敗するテストを書く

- `src/app/add-item-validation-timing.spec.ts` を追加する（ボード・バックログの両方、全 16 件）。blur でエラーが出ない、submit と実際のボタンのクリックで出る、失敗後は blur で消えず有効な入力で消え、空に戻すと再び出る、開き直しで消える、有効なタイトルでの保存中の拒否や説明欄の超過だけでは武装しない、説明のエラーは変えない。変異の確認として、`titleErrorArmed` の条件を外す（常に `true`）と、「保存中の拒否では武装しない」と「説明欄の超過だけでは武装しない」の各 2 件（ボード・バックログ）、計 4 件が赤になり、条件を `itemForm.invalid`（フォーム全体）に変えると「説明欄の超過だけでは武装しない」の 2 件が赤になることも確認する（いずれも実行して確認済み）。
- 赤の確認: 実装の 4 ファイルを `git show HEAD:<パス>` の内容で一時的に置き換え、`node scripts/run-ng-test.mjs --no-watch --include src/app/add-item-validation-timing.spec.ts` を実行する。「blur でエラーが出ない」の 2 件（ボード・バックログ）だけが、`AssertionError: expected [ 'タイトルを1〜200文字で入力してください。' ] to deeply equal []` で失敗し、他の 14 件は緑であること（TypeError などの別の失敗ではないこと）を確認する。確認後に実装を元へ戻し、全 16 件が緑に戻ることを確かめる。

## Task 2: 実装する

- `board.ts`・`backlog.ts`: `titleErrorArmed` シグナルを追加し、`openItem()` で `false`、`addItem()` の先頭でタイトルが無効なら `true`（`markAllAsTouched()` の置き換え）にする。
- `board.html`・`backlog.html`: タイトルのエラーの条件を `titleErrorArmed() && itemForm.controls.title.invalid` にする。
- 上のテストが全て緑になることを確認する。変異の確認: `board.ts`・`backlog.ts` の `openItem()` から `titleErrorArmed.set(false)` を外し、「開き直しで消える」の 2 件が赤になることを確かめてから元へ戻し、全 16 件が緑に戻ることを再確認する。

## Task 3: 検証

- `npm test`（契約チェック、単体、`ng test` 全件）と `npm run build` が成功する。
- 本番のボードでの手動確認は、コードが未デプロイのため不可。DOM のテストで代える。

## Task 4: コミット

- 責務ごとに分ける: テストと実装（fix）、設計書とプラン（docs）。
