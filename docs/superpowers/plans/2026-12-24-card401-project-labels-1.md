# #401 ラベルをプロジェクトごとに分ける 第 1 段階（画面とロックの下準備）実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** ラベルを分ける前に、画面がプロジェクトごとの一覧を扱えるようにし、ラベルの変更のロックの順をそろえる。

**Architecture:** `LabelsSession` が「どのプロジェクトの一覧か」を持ち、画面は `followProjectLabels` で表示中のプロジェクトに合わせる。サーバのラベルはまだ共有で、`projectId` を受け取っても無視する。この段階だけを公開しても、一覧の中身は変わらない。

**Tech Stack:** Go / MySQL 8、Angular 22（signals）/ Vitest

**設計:** `docs/superpowers/specs/2026-12-24-card401-project-labels-design.md`（「出す順」の 1）

## Global Constraints

- ラベルはまだ共有なので、「ほかのプロジェクトには影響しません。」と、移動でラベルが替わる説明は出さない。
- ロックの順: 列（`lockColumnRows`）→ アイテム → `labels` → `item_labels`。
- 保存された絞り込みの値は、画面の都合で消さない。
- 新しい動きには、直す前のコードで失敗するテストを付ける。直す前から通るテストは「見張り」と書いて区別する。
- 段階 1 だけの間は、プロジェクトを切り替えると、ラベルの絞り込みが読み込みの終わりまで外れる（今は一覧が共有なので効き続ける）。読み込みが失敗すると外れたままになる。段階 2 で必要になる動きなので受け入れる。

---

### Task 1: ラベルの変更のロックと、履歴の名前の順（Go）

**Files:** `backend/internal/kanban/label_repo.go`、`labelsHistoryJSON` のあるファイル、テストは `card_lock_integration_test.go`（MySQL）と `label_test.go`

- [ ] テスト: `card_lock_integration_test.go` の、列のロックを待つことを確かめる表（`writers`）に、改名と削除を足す。
- [ ] テスト: `labelsHistoryJSON` は、同じ名前の集まりなら id の順が違っても同じ文字列になる。見張り: 元のスライスの順は変えない、名前の大文字と小文字が変わったときは違う文字列になる。`label_test.go` の `TestLabelsHistoryJSON` の期待値は `["api","bug"]` に直す。
- [ ] 実装: `UpdateLabel` は、トランザクションの最初で列のロックを取る。`DeleteLabel` はトランザクションにして、同じく最初に取る。

```go
tx, err := r.DB.BeginTx(ctx, nil)
// ...
defer tx.Rollback()
if _, err = lockColumnRows(ctx, tx); err != nil {
	return err
}
res, err := tx.ExecContext(ctx, `DELETE FROM labels WHERE id=?`, id)
```

- [ ] 実装: `labelsHistoryJSON` は、名前を写してから `slices.Sort` で並べる。
- [ ] `replaceItemLabelsTx` などのロックの順の説明を、改名と削除も列から取る形に直す。

### Task 2: `LabelsSession` をプロジェクトごとにする

**Files:** `labels-session.ts`、`api-workspace.ts`、`label-manager-dialog.ts`、`labels-session.spec.ts`、`label-manager-dialog.spec.ts`、`api-requests.spec.ts`、`api.spec.ts`（引数と URL）

**Produces:**

```ts
readonly projectId: Signal<number | null | undefined>; // undefined = まだ分からない、null = 使えるプロジェクトが無い
use(projectId: number | null, options?: { opening?: boolean }): void;
export function followProjectLabels(
  projectId: () => number | null | undefined, // undefined はまだ分からない
  onSwitch?: () => void,
): void;
// api
listLabels(projectId: number); createLabel(projectId: number, input: LabelInput);
```

- [ ] `use` は、プロジェクトが変わったら一覧を消し、進行中の読み込みを捨てて読み直す。`mutationGeneration` は進めない。`null` なら読まない。同じプロジェクトなら、今の `load()` と同じく読み直す。
- [ ] `clear()`（ログアウト）は、今までどおり進行中の改名と削除の反映も止める。
- [ ] 作成の応答は、プロジェクトが変わっていたら一覧に足さない。改名と削除の応答は、一覧だけを飛ばし、控え、絞り込み、`changes$` には必ず反映する。
- [ ] 改名と削除の応答が、同じプロジェクトの一覧を読んでいる途中に届いたら、その読み込みは古いので捨てる。まだ 1 度も読めていないときは、捨てた代わりに読み直す（`load({ force: true })`）。読み直さないと、一覧が空のまま直らない。
- [ ] `followProjectLabels` は、`computed(projectId)` の値が変わったときだけ `use` を呼ぶ。詳細はアイテムから id を求めるので、そのまま effect で読むと、保存やポーリングのたびに一覧を読んでしまう。
- [ ] `syncWithObservedItems` は、`item.projectId` が一覧と違うアイテムを飛ばす。
- [ ] `knownLabelIds` は、一覧を読めていればその id、最初の一覧を待っている間だけ `null`（保存された id をそのまま使う）、ほかは空（絞り込まない）。
- [ ] ラベル管理は、開いている間に一覧のプロジェクトが別のものに変わったら閉じる。プロジェクトが分かる前（`undefined`）に開いたときは、最初の id が決まっても閉じない。
- [ ] `projectId` が `undefined` の間は `loading` を真にする（`computed`）。`clear()` は `undefined` に戻す。
- [ ] テスト: 切り替えの後に届く一覧、作成、改名、削除の応答。切り替え中と最初の読み込みの失敗での `knownLabelIds`。見張り: 再読み込みの失敗では一覧が残る。`null` では要求が出ない。A で改名中に B へ移って A に戻り、読み込み中に応答が届いても、一覧が読める。アイテムの項目が変わっても、読み込みが増えない。最初の読み込み中に同じ値で呼ばれても、`knownLabelIds` は `null` のまま。別のプロジェクトのアイテムで読み直さない。`clear()` の既存のテスト。

### Task 3: ボードとバックログ

**Files:** `board.ts`、`backlog.ts`、既存の `*-project-switch.spec.ts`、`list-filter-bar.spec.ts`

- [ ] それぞれの field initializer か constructor で `followProjectLabels` を呼び、`ngOnInit` の `labelsSession.load()` を消す。

```ts
followProjectLabels(
  // 分かる前は undefined、使えるプロジェクトが無ければ null
  () => this.projectSession.shownProjectId(),
  () => this.addDraft.dropLabels(),
);
```

- [ ] テスト: 開いたとき、表示中のプロジェクトの id で 1 回だけ読む。切り替えで読み直す。`/?project=` の一時的な表示でも、そのプロジェクトで読む。切り替えの読み込みが失敗しても、アイテムが全部は隠れない。
- プロジェクトの一覧の取得が失敗しても、`syncActiveFromBoard` が盤面の応答から `activeId` を入れるので、ラベルは読める。初めて開いたときだけ、ラベルの取得が盤面の取得の後になる。

### Task 4: アイテムの追加

**Files:** `add-item-draft.ts`、`add-item-panel.ts`、`add-item-panel.html`、`board.html`、`backlog.html`、`add-item-screens.spec.ts`。`createItem` の引数を完全一致で見る `board.spec.ts`、`backlog.spec.ts`、`board-split-wiring.spec.ts` も直す

- [ ] `submit` は、押した時点の `projectSession.shownProjectId()` を `projectId` として送る。無ければ送らない。失敗したら `recheckIfRefused` を呼び、使えなくなったプロジェクトなら一覧を取り直す。
- [ ] `dropLabels()` は、選んでいるラベルがあるときだけ外し、「プロジェクトを切り替えたため、ラベルの選択を外しました。」を `role="status"` で出す。ラベルを選び直すか、`reset()` で消す。
- [ ] テスト: 送る `projectId`、切り替えで外れて知らせが出る、見張り: 選んでいなければ出ない、開き直すと消える。

### Task 5: アイテムの詳細

**Files:** `item-autosave.ts`、`item-labels.ts`、`item-detail.ts`、`item-detail.html`、`item-autosave.spec.ts`、`item-detail-project.spec.ts`、新規の `item-detail-move.spec.ts`

- [ ] `followProjectLabels` に、ログイン中で詳細を読めていて `projectId` が正ならその id、そうでなければ `undefined` を渡す。`labelsLoadTriggered` の effect を消す。**Task 2 と同じコミットに入れる**。
- [ ] `applyProjectSave` は `Pick<Item, 'projectId' | 'number' | 'labels' | 'updatedAt'>` を受け、1 回の `item.set` で反映する。この時点で `item().number` も新しい番号になる。
- [ ] `projectDirty` は、`applyProjectSave` を呼んだ時点で自動保存が飛んでいるときだけ立てる。`dropInFlight()` と自動保存の失敗でも下ろす。
- [ ] 自動保存の応答: `projectDirty` で、応答の `projectId` が今と違えば、`projectId`、`number`、`labels` を手元のまま残す。そうでなければ全部サーバの値を使う。
- [ ] ラベルの保存の応答の `projectId` が今と違うのは、ほかの人が移した後だけ（自分の移動とは同時に起きない）。応答の方が新しいので、`projectId`、`number`、`labels` をまとめて採用する。
- [ ] ポーリング: 取りに行った時点の `projectMoveGeneration` かアイテムの `projectId` が今と違えば応答を捨て、アイテムと列の ETag（`itemPollEtag`、`boardMetaEtag`）を消す。消さないと、次が 304 になって変更が出ない。
- [ ] 互いにぶつかる操作は、黙って断らずに、欄を無効にして見せる。
  - 移している間: ラベルの選択、ステータス欄（reactive form なので `editLocked` の effect で制御する）、アクセス権の欄。
  - ラベルかアクセス権を保存している間: プロジェクトの欄。
  - フォーカスは今と同じにする（操作した欄は、今も保存の間は無効になる）。
- [ ] テスト: 下の偽のサーバで、移した応答のラベルが出る。移す前に出した自動保存の応答が後から届いても戻らない。移した後に自動保存が無い状態で、ほかの人が移した応答が来たら新しくなる。ラベルの保存でも同じ。移した後に届いた、移す前のポーリングを捨て、次の周期では反映する（番号の比較では落ちない形にする）。欄の無効化。表示中と違うプロジェクトのアイテムでは、アイテムのプロジェクトで読む。

**テストの偽のサーバ:** 今の `item-detail-project.spec.ts` の偽の API は、条件付き GET を持たず（ポーリングが黙って失敗する）、番号もラベルも振り直さない。(projectId, 番号) で引き、移すと番号とラベルを変え、条件付き GET も返すものに替える。

### Task 5b: 移した後に、別のアイテムへ替わらないようにする

**前からある不具合。** 移すとサーバは番号を振り直すが、詳細は「移動先のプロジェクト + 元の番号」でポーリングする。移動先に同じ番号のアイテムがあると、画面がそのアイテムに替わり、続けて編集すると別のアイテムを書き換える。

- [ ] effect で、同じ `id` のアイテムの番号が URL の番号と違うか、アイテムのプロジェクトが URL の `project`（無ければ、読み込んだ時点のプロジェクト）と違えば、`router.navigate(['/items', number], { queryParams: { project }, replaceUrl: true })` で URL を置き換える。自分が移したときも、ほかの人が移したときも同じ。画面を離れた後は effect が動かないので、別の画面の URL は変わらない。
- [ ] この置き換えの間だけ、経路の変化による読み直しを止める（`replacingUrl` の印。`navigate` の結果が出たら下ろす）。編集中の内容は残る。Router の経路が新しくなるので、`load()`、`routeNumber`、メニュー、戻る・進むはそのまま正しい。
- [ ] 置き換えたら、`itemCommands.load(新しい番号, 移動先)` を呼ぶ。保存していないコマンドの選択（`itemCommands.isDirty()`）がある間は、プロジェクトの欄を無効にする。
- [ ] ポーリングの応答は、番号の比較をやめ、画面のアイテムと `id` が違えば捨てる。画面のアイテムが無いときだけ番号を比べる。
- [ ] テスト（`RouterTestingHarness`）: 番号 3 を移すと 9 になり、移動先には別の番号 3 がある。次のポーリングは 9 で取りに行き、**9 の応答で変えたタイトルが画面に出る**。URL が変わる。編集中の下書きが残り、詳細を読み直さない。その後の `load()` は 9 を読む。移動の途中で画面を離れたら URL は変わらない。ほかの人が移したときも URL が変わる。

### Task 6: 全体の確認

- [ ] Go の全テスト（`KANBAN_TEST_DSN` を指定した `go test ./...`）と、`frontend` の `npm test` を同時に走らせる。続けて `npx tsc --noEmit -p tsconfig.app.json` と `npx prettier --check`。
- [ ] 新しいテストごとに、対応する修正を外すと失敗することを確かめる。

## コミットの分け方

1. `fix(api)`: ラベルの改名と削除も、列のロックから取る
2. `fix(api)`: ラベルの履歴を名前の順で比べる
3. `feat(frontend)`: ラベルの一覧をプロジェクトごとに読む（Task 2、3、Task 5 の 1 項目め、Task 4 の `dropLabels` と知らせ）
4. `fix(frontend)`: 表示中のプロジェクトにアイテムを追加する（Task 4 の `projectId` の送信）
5. `fix(frontend)`: 移したアイテムを、移動先の番号とラベルで表示し続ける（Task 5 の残りと Task 5b。同じ関数とテストの偽のサーバを使うので分けない）
6. `docs`: 設計とプラン
