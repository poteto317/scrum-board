# #443 実装プラン

設計書: `docs/superpowers/specs/2026-12-29-card443-platform-dialog-design.md`

## 気をつける知見

- L-1067: ダイアログは既存の `dialog[appModal].modal-backdrop` の形を使う（中央寄せの指定がある）。
- L-408: 開くボタンとダイアログのボタンは、キーの繰り返しを無視する。
- L-408（ダブルクリック）: ダイアログの中の `(click)` は `isRepeatedClick` なら `preventDefault` して何もしない。
- L-879: モーダルなので背後のボタンは押せない。開くハンドラは処理中なら何もしない。
- L-8051: `cancel` を止めても閉じられることがあるので、`close` を受けて状態をそろえる。

## Task 1: テスト

ファイル: `frontend/src/app/projects.spec.ts`

`test/dialog-stub.ts` の `stubDialog` を使う（すでに使っていればそのまま）。対象環境の 4 つのテストを次に置き換える。開くには `button[aria-label="メイン の対象環境を設定"]` を押し、ダイアログの中の操作は `app-project-platforms` の中で行う。「保存」は `.form-actions button`、「×」は `button[aria-label="閉じる"]`。

- [x] ラベル: 対象環境がある行にだけラベルの一覧が出る（管理できない行にも出る）。チェックボックスは最初は無い。「設定」ボタンは管理できる行にだけある。
- [x] ダイアログ: 開くと 7 つのチェックボックスが保存済みの値で出る。iPadOS と Linux を足して保存すると、その順の配列を送り、ダイアログが閉じ、ラベルと通知が更新される。
- [x] 変えずに「保存」すると、何も送らずに閉じる。
- [x] 「×」と `cancel` で閉じると選択が捨てられ、開き直すと保存済みの値に戻る。
- [x] 失敗の表示は開いている間はダイアログの中の 1 つだけで、「×」で閉じると消える。一度変えて元に戻して「保存」すると送らない。ほかの処理中（`session.mutating`）は「×」で閉じられ、「保存」は送らない。
- [x] 保存の途中は「×」が無効で、`cancel` でも閉じず、「保存」を 2 回押しても 1 回だけ送る。失敗するとダイアログの中に理由が出て、選択が残り、もう一度保存できる。全部外すと空の配列を送る。
- [x] 前の失敗の表示は、開くときに消える。`close` イベントでダイアログが消える。開いている間に `canManage` が false になると消える。
- [x] `close` で閉じた後に保存が成功するとラベルが変わり通知は出ず、失敗は画面の上に出る。一覧から消えるとダイアログが消える。画面の処理中は「対象環境」ボタンが押せない。
- [x] ダイアログのスタブは `describe` の `beforeEach` で入れ、`afterEach` で `resetTestingModule` の後に戻す。
- [x] 画面を離れた後に保存が終わっても、通知を出さず、値は反映される。
- [x] ダイアログの中の `detail: 2` のクリックは、チェックボックス、「×」、「保存」のどれも動かさない。
- [x] 押し続けた Enter（`repeat`）の `keydown` が、開くボタン、「×」、「保存」で打ち消される。
- [x] `npx ng test --watch=false --include src/app/projects.spec.ts` で失敗を確かめる。

## Task 2: 実装

ファイル: `project-platforms.ts`、`projects.ts`、`projects.html`、`projects.css`

- [x] `ProjectPlatforms` を、`dialog appModal class="modal-backdrop"` を持つ部品にする。`closed = output<void>()`。自分の保存の途中を表す `saving = signal(false)` を持つ。
  - `save()`: `saving()` か `busy()` なら何もしない。`draft()` が無いか、保存値と同じ要素（順は問わない）なら `closed.emit()`。それ以外は `saving` を true にして送り、成功で、部品が破棄済み（`destroyRef.destroyed`）なら何も出さず、そうでなければ `notice.emit(...)` の後に `closed.emit()`、失敗で `saving` を false にする。
  - `close()`: `saving()` なら何もしない。`ProjectSession.error` を空にして `closed.emit()`。
  - `(cancel)` は `preventDefault` して `close()`。`(close)` は `closed.emit()`（失敗の表示は消さない）。
  - 部品のホスト要素に `addEventListener('click', fn, true)`（テンプレートの `(click)` はキャプチャを指定できない）で受け、`detail > 1` は `preventDefault` と `stopImmediatePropagation` をする（チェックボックス、「×」、「保存」のどれも反応しない）。
  - チェックボックスは `saving() || busy()` で無効、「×」は `saving()` で無効、「保存」は `saving() || busy()` で `aria-disabled`。
  - 失敗の理由は `ProjectSession.error()` をダイアログの中に `role="alert"` で出す。
- [x] `ProjectsPage` に `platformsOf = signal<number | null>(null)`、`platformsProject = computed(...)`（`list()` から、`canManage` のものだけ）、`openPlatforms(project)`（`pageBusy()` なら何もしない。`notice` と `projectSession.error` を空にする）を足す。
- [x] `openPlatforms(project, event)` で開いたボタンを覚え、`closed` を受けたら `platformsOf` を空にして、`afterNextRender` でそのボタンに `focus()` する。
- [x] `projects.html`: 画面の上の失敗の表示は `!platformsProject()` のときだけ出す。行にラベルの一覧、操作の並びにボタンを足し、行の中の `app-project-platforms` を消して、画面の下に `@if (platformsProject(); as target)` で 1 つ置く。
- [x] `projects.css`: `.project-platform-labels` を足す。
- [x] テストが通る。

## Task 3: 検証と文書

- [x] `npm test` と `npm run build`。
- [x] ビルドした画面を偽の API で開き、ラベル、ダイアログ、保存、フォーカスの戻り先を、PC と携帯の幅で確かめる。
- [x] README と `docs/verification.md` を直す。
