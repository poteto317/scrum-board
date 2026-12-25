# カード414 ヘッダーの全プロジェクトの件数を Todo だけにする 実装プラン

**目的:** ヘッダーに「全プロジェクト Todo 12」だけを出し、Doing と Review を出さない。

**設計書:** `docs/superpowers/specs/2026-12-26-card414-header-todo-only-design.md`

**気をつける知見:** L-002（失敗を 0 件に見せない）、L-154（読み上げも状態に合わせる）、L-203（古い説明を残さない）、L-663（消えた文言の確認は部分一致でも行う）、L-1594（利用者が変わったら前の値を捨てる）

## Task 1: 表示を Todo だけにする

**ファイル:** `frontend/src/app/todo-count.spec.ts`、`frontend/src/app/todo-count.ts`

- [x] 先にテストを直し、落ちることを確かめる。
  - 「distinguishes loading and errors from zero and recovers on the next poll」: 取得中と失敗で、画面は「—」、`aria-label` と `title` は「全プロジェクトのTodo件数 —」。`{ count: 0 }` で隠れ、`aria-label` が無い。次の取得の `{ count: 2 }` で「Todo 2」が出る。
  - 「shows only the Todo count for all projects」を足す: `{ count: 2, doing: 3, review: 1 }` で、子要素の文字が `['全プロジェクト', 'Todo 2']` だけになり、画面に「合計」「Doing」「Review」が無く、`aria-label` と `title` が「全プロジェクトのTodo 2件」になる。
  - 「shows Doing and Review even without Todo」は「stays hidden without Todo even when Doing or Review has items」に替える。`{ count: 0, doing: 3, review: 2 }` で、要素が隠れ、文字が空で、`aria-label` と `title` が無い。
  - ほかの 4 本は変えない。
- [x] `todo-count.ts` を直す。
  - `CountResponse` を `{ count: number }` にし、`entries` を `count = signal<number | null>(null)` に替える。`visibleCounts` の import を消す（`status-counts.ts` は一覧が使うので残す）。
  - テンプレートは、`null` なら「—」、0 より大きければ `<span class="scope">全プロジェクト</span>` と `<span>Todo {{ todo }}</span>`。0 なら何も描かず、`[hidden]` を付ける。`@if (count(); as todo) {…} @else if (count() === null) { — }` と書く（`as` は 0 も偽とみなすので、`@else` だけだと 0 件で「—」が出る）。
  - `label` は、`null` なら「全プロジェクトのTodo件数 —」、0 なら `null`、ほかは「全プロジェクトのTodo N件」。
  - スタイルと、取り直し・認証の処理は変えない。
- [x] `npm test -- --watch=false`（全件）と `npm run build` が通る。

## Task 2: 文書と画面の確認

**ファイル:** `docs/superpowers/specs/2026-12-20-card358-status-counts-design.md`、`docs/superpowers/specs/2026-12-20-card361-design.md`、`docs/verification.md`

- [x] #358 と #361 の設計書の末尾に、ヘッダーの表示は #414 で「全プロジェクト Todo 12」に変えたことを 1 行ずつ足す。#358 には、一覧の件数はそのままであることも書く。
- [x] `grep -rn "全プロジェクト合計" frontend/src README.md docs/api.md docs/openapi.yaml` が 0 件になる。
- [x] 本番用にビルドした画面（偽の API）で、幅 1500px は 1 行、幅 375px は 2 行に積まれ、横にはみ出さず、Doing と Review が出ないことを確かめる。結果を `docs/verification.md` に書く。
