# カード 343 設計書: AI チャットのパネルを開くまで読み込まない

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/343?project=1

## 問題

`app.html` の `<app-ai-chat-fab>` は全ページに常に描画され、`ai-chat-fab.ts` が `ProjectAiChat`（`project-ai-chat.ts` は 1,171 行。提案・ツール表示などを含む）を静的 import している。パネルは `@if (open())` の内側だが、コンポーネントのコードは初期バンドル（`main`）に入る。変更前のビルドでは `main` が 589.77 kB（転送 143.57 kB）、`Initial total` が 598.62 kB で、`angular.json` の initial 予算の警告（500kB）を超えていた。パネルを開かないセッションが大半のはず（推測）。

## 実装の事実（読んで確かめたこと）

- `ProjectAiChat` を import しているのは `ai-chat-fab.ts` と `ai-chat-page.ts` の 2 つ。後者は `app.routes.ts` の `loadComponent`（遅延）経由なので、初期バンドルに入る原因は `ai-chat-fab.ts` だけ。
- `<app-project-ai-chat>` は `ai-chat-fab.html` の `.ai-chat-fab-body` の中、`@if (open())` と `@if (projectId(); as chatProjectId)` の内側に 1 か所だけある。入力（`projectId`、`focusItem`、`layout`）と出力 4 つ（`conversationChange`、`sendingChange`、`descriptionApplied`、`commentApplied`）を持つ。
- `ai-chat-fab.css` に `.ai-chat-fab-body > app-project-ai-chat` の高さの連鎖のルールがあり、スペックが正規表現で固定している（`@defer` は余計な DOM を足さないので、そのまま効く）。
- `ai-chat-fab.spec.ts` は同期の `openPanel(f)` でパネルを開き、すぐ `app-project-ai-chat` を見ている（`openPanel(f)` の呼び出しが 50 か所）。
- フォーカス: `openPanel` が最初にフォーカスするのはヘッダーの `新しいタブ` ボタンで、チャットより DOM 順で前なので、`@defer` で遅れても変わらない。`project-ai-chat.ts` は生成時にフォーカスを奪わない。`closePanel` と Esc は `panelRef` とヘッダー・本文の要素だけを見るので、`@defer` の影響を受けない。

## 決めたこと

1. **`<app-project-ai-chat>` を `@defer (on immediate)` で包む。** パネルが開いて（`@if (open())` が真になって）ブロックが描画されたときに、チャットのコードを読み込む。`ProjectAiChat` は `imports` に残し、`ai-chat-fab.ts` の他の場所では参照しない（Angular は、`@defer` の中でしか使っていない standalone コンポーネントを遅延チャンクに分ける）。
2. **`@loading` と `@error` を置く。** `@loading`: `読み込み中…`（`role="status"`）。`@error`: `チャットを読み込めませんでした。ページを再読み込みしてください。`（`role="alert"`）。デプロイ直後の古い画面でチャンクが 404 になる場合に備える。Angular の `@defer` は 1 度失敗すると、そのブロックの失敗状態が残る（再読み込みで直る）ので、再試行の仕組みは作らない。`@placeholder` は置かない（`on immediate` なので出番が無い）。
3. **先読み（prefetch）は入れない。** 初回に開くときだけ、遅延チャンク（実測 60.89 kB、転送 15.41 kB。`ai-chat-page` と共有）の読み込みを待つ。`@loading` に `minimum` と `after` は付けない: 読み込みが速ければ `読み込み中…` はほぼ見えず、遅ければ即座に出る。チャンクが読み込み済みなら、開き直しでは待たずに表示する（失敗済みなら即エラー表示）。ホバーやアイドルでの先読みは、体感の改善の測定が無いので範囲外にする（別カードの候補）。
   - `新しいタブ` ボタンは、読み込み中・失敗時も有効のまま（会話を引き継がずに専用ページを開く）。失敗時の退路として許容する。
   - `@loading` の `role=status` は、挿入時に読み上げられない支援技術がある。読み込みは一瞬で、パネルは `aria-label` 付きの dialog なので許容する。常設の live region は範囲外。
4. **状態表示のスタイル。** `.ai-chat-fab-status`（色は `--muted`、余白 0.75rem）と、失敗時の修飾 `.ai-chat-fab-status--error`（`--danger`）を `ai-chat-fab.css` に足す。`project-ai-chat.css` の `.ai-chat-status` / `.ai-chat-error` と色をそろえる。`anyComponentStyle` の予算（6kB 警告）に収まる。
5. **予算は変えない。** `Initial total` が 500kB の警告より下がる（実測は下記）ので、見直す必要が無い。
6. **テスト。**
   - 既存の 50 か所の `openPanel(f)` は、遅延チャンクの読み込みを待つ `await openPanel(f)`（クリック → 変更検知 → fake timers を進める → `whenStable` → 変更検知）に直し、テストを `async` にする。vitest の fake timers が遅延読み込みを止めるので、`advanceTimersByTimeAsync(0)` で進める。最初の動的 import の前に、スペックの `beforeAll` でモジュールを読み込んでおく。
   - テスト内で `@defer` を完結させ、保留のロードを次のテストへ残さない（Manual の新規テストは `getDeferBlocks` で進める）。
   - 新しいテスト（`DeferBlockBehavior.Manual` で状態を手で進める）: パネルを開いた直後はヘッダーと閉じるボタンがあり、チャットは無い → `Loading` で `読み込み中…` → `Complete` でチャットが出て状態表示が消える。`Error` で `再読み込み` を含む案内が出て、チャットは無く、閉じるボタンで閉じられる（自動では閉じない）。読み込み中に閉じて開き直すと、チャットは 1 つだけ出る。読み込み中に `新しいタブ` を押すと、会話の指定なしで専用ページを開く。失敗後に開き直したときの挙動（Angular が失敗状態を保持する）は、`Manual` の描画では確かめられないのでテストしない（Angular の挙動を前提にした、未検証の既知の制約）。
   - 変異で、新しいテストが落ちることを確かめる: `@defer` を外して静的に描画する、`@error` を外す、`@loading` を外す。
7. **完了条件と確かめ方。**
   - (a) `main` が減る: `npm run build` の出力で確かめる。実測（変更前 → 後。`.ai-chat-fab-status` の CSS を足した後のビルド）: `main` 589.77 → 430.69 kB（転送 143.57 → 111.08 kB）、`Initial total` 598.62 → 439.54 kB（転送 145.95 → 113.46 kB）。
   - (b) `initial` 予算の警告（500kB）が出ない: 同じビルド出力で確かめる。`anyComponentStyle` の警告（`item-detail.css`、`board.css`）は、このカードの前から出ており、触らない。予算の値は変えない。
   - (c) パネルを開くと従来どおり表示される: 単体テスト全体が緑（すべての `openPanel` 呼び出しを遅延読み込みを待つ形に直し、`@defer` の状態のテストを足した）で確かめる。
   - (d) チャット本体が `main` に残っていない: ビルドの遅延チャンクの一覧に、チャットの別チャンクが出ることで確かめる（`ai-chat-page` の遅延ルートと共有）。実ブラウザ（DevTools の Network で開いた時点にチャンクが取得される、オフラインで `@error` が出る）は、この環境では確かめない。`docs/verification.md` に確認手順を 1 行残す。

## 範囲外

- 他のコンポーネント（`BackToTop`、`ProjectSwitcher` など）の遅延読み込み。
- 先読み、再試行。
- `anyComponentStyle` の警告（`item-detail.css`、`board.css`）の解消。
- 実ブラウザでの体感・実測の転送時間（ビルドの数値だけを確かめる）。
- ホバーやアイドルでの先読み、失敗時の再試行は、別カードの起票候補。
