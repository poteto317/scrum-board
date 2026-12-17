# カード 343 実装プラン: AI チャットのパネルを遅延読み込みにする

設計書: `docs/superpowers/specs/2026-12-18-card343-lazy-ai-chat-panel-design.md`。気をつける知見: `@defer` の中でしか使わない依存だけが遅延チャンクになる（他の静的参照が残ると効かない）、失敗した場合の表示（`@error`）、スペックは遅延読み込みを待つ（fake timers と相性が悪い）、`@defer` の状態は `DeferBlockBehavior.Manual` で決定的にテストする、効果はビルドの数値で確かめる。

検証コマンド（すべて `frontend/` で実行）: `node scripts/run-ng-test.mjs --watch=false --include='**/ai-chat-fab.spec.ts'`、`npm test -- --watch=false`、`npm run build`。

変更するファイル（これだけ）: `frontend/src/app/ai-chat-fab.html`、`ai-chat-fab.css`、`ai-chat-fab.spec.ts`、`docs/verification.md`、設計書、このプラン。`ai-chat-fab.ts` は、`imports: [ProjectAiChat]` を残したまま、import の上に「テンプレート以外で参照しない」注意のコメントだけを足す（ロジックは変えない）。

## Task 0: ベースライン

- [ ] 変更前の数値は設計書に記録済みなので再測定しない（`main` 589.77 kB、転送 143.57 kB、`Initial total` 598.62 kB）。フロントの全テストは 178 ファイル・2278 テストで全件通過。`ai-chat-fab.spec.ts` は 57 本。

## Task 1: スペックを遅延読み込みに対応させる（緑のまま）

- [ ] `openPanel` を `async` にする（クリック → `detectChanges` → `vi.advanceTimersByTimeAsync(0)` → `whenStable` → `detectChanges`）。`openPanel(f)` を呼ぶ `it` を `async` にして `await` を付ける。`beforeAll` で `import('./project-ai-chat')` を先に済ませる。
- [ ] `node scripts/run-ng-test.mjs --watch=false --include='**/ai-chat-fab.spec.ts'` が全件通ること（この時点では `@defer` が無いが、`await` が増えただけなので緑のはず）。`grep -c 'openPanel(f)' src/app/ai-chat-fab.spec.ts` と `grep -c 'await openPanel(f)' src/app/ai-chat-fab.spec.ts` がどちらも 50 で等しいこと（`await` の無い呼び出しが 0。関数定義は `openPanel(f: Fab)` なので数に入らない）。

## Task 2: 失敗するテストを先に書く（赤）

- [ ] `setup` に `deferManual` オプション（`DeferBlockBehavior.Manual`。`DeferBlockBehavior` と `DeferBlockState` の import も一緒に足す）を足す。
- [ ] `describe('lazy chat chunk')` に 5 本を、次の順に書く（`it` の名前）: (1) `keeps the chat out of the panel until its chunk has loaded, then shows it`（開いた直後はチャットが無く、`Loading` で `読み込み中…`、`Complete` でチャットが出て状態表示が消える）、(2) `closes while the chunk is loading and shows one chat after reopening`、(3) `opens the full page without a conversation while the chunk is still loading`（読み込み中に `新しいタブ` を押すと、会話の指定なしで専用ページを開く）、(4) `tells the user to reload when the chunk cannot be loaded`（`Error` で `再読み込み` を含む案内が出て、チャットは無い）、(5) `can still close the panel after the load failed`（失敗後も閉じるボタンで閉じられる）。各 Manual テストは最後に `Complete` か `Error` まで進めて、保留のロードを次のテストへ残さない。
- [ ] 同じコマンドで赤を確認する。期待する落ち方: `@defer` が無いので、`getDeferBlocks()` が空（`[block]` が undefined）か、開いた直後にチャットがある、のどちらか。5 本とも落ち、既存のテストは落ちない。

## Task 3: テンプレートとスタイル（緑）

- [ ] `ai-chat-fab.html` の `<app-project-ai-chat>` を `@defer (on immediate) { … } @loading { … } @error { … }` で包む。`ai-chat-fab.css` に `.ai-chat-fab-status` と `.ai-chat-fab-status--error`（`--muted` / `--danger`）。同じコマンドで全件緑にする。

## Task 4: 確かめる

- [ ] 変異は、変異の前に `ai-chat-fab.html` を一時ファイルへコピーしておき、各変異のあとに戻す。変異ごとに期待して落ちるテスト: `@defer` を外して静的に描画 → 5 本すべて（`getDeferBlocks` が空）、`@error` を外す → (4)(5)、`@loading` を外す → (1)。戻したあとに、一時コピーと `cmp src/app/ai-chat-fab.html <一時ファイル>` が一致し、コマンドが再び全件緑であること。
- [ ] `npm run build`: `main` ≒ 430 kB、`Initial total` ≒ 439 kB、チャットの遅延チャンク ≒ 61 kB（`ai-chat-page` と共有）が一覧に出る。`initial` 予算（500kB）の警告が出ない。`item-detail.css`・`board.css` の `anyComponentStyle` の警告 2 件は元からあり、残ってよい。`dist/frontend/browser/` で `grep -l 'app-project-ai-chat' *.js` を実行し、約 61 kB のチャンク（`ai-chat-page` と共有）にチャット本体があること、`main-*.js` はテンプレートの要素生成・CSS・動的 import の参照だけを持ち、コンポーネント本体（`ProjectAiChat` の定義）を持たないことを確かめる。
- [ ] `docs/verification.md` に、変更前後の数値、仕組み、既知の制約（初回の読み込み待ち、失敗時は再読み込み、先読みなし）、実ブラウザの確認手順（未実施）、未確認（実ブラウザの体感）、別カードの候補を書く。
- [ ] `npm test -- --watch=false` で、ファイル数・件数が Task 0 と同じ（全体は 2278 + 5 = 2283 テスト、`ai-chat-fab.spec.ts` は 62 本）で全件通る。`git status --short` が上の「変更するファイル」だけで、`git diff --stat` の `ai-chat-fab.ts` がコメント 2 行だけ。
