# スプリント詳細とユーザー画面の更新処理を共通にする 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/390?project=1

## 目的

`frontend/src/app/sprint-detail.ts` の 5 つの操作と `users.ts` の 4 つの操作にある「処理中の印を立てる → エラーを消す → API を呼ぶ → 結果を反映する」の繰り返しを、それぞれのファイルの private メソッドにまとめる。振る舞いは変えない。ファイルをまたぐ共通化はしない。

カードの記述との違いは次のとおり。

- `users.spec.ts` は存在しない。`UsersPage` を読み込むスペックは 1 つもない（`users-session.spec.ts` は `UsersSession` だけを見る）。置き換える前に新しく作る。
- `sprint-detail.ts` の 5 つの違いは、印・API・`confirmComplete` のエラーと後始末のほかに、始める前の確認と入力の検査がある。これは共通の部分の手前なので、各メソッドに残す。
- 「古い応答を捨てる」のは `sprint-detail.ts` だけである。`users.ts` には世代も `finalize` もない。
- `users.ts` の 4 つは、`patchUser` の中身と一覧の更新のほかに、始める前の入力（`resetPassword` と `rename` の `window.prompt`）が違う。

## 対象の比較

### sprint-detail.ts

| 項目 | `saveMeta` | `saveVelocity` | `saveMembers` | `activate` | `confirmComplete` |
| --- | --- | --- | --- | --- | --- |
| 始める前の確認（どれかで return） | `sprint` なし、`savingMeta`、切替中 | `sprint` なし、`completed` 以外、`savingVelocity`、切替中 | `sprint` なし、`!membersEditable()`、`savingMembers`、切替中 | `sprint` なし、`planned` 以外、`activating`、切替中 | `sprint` なし、`!completeOpen()`、`completing`、切替中 |
| 入力の検査 | `validateSprintMetaForSave` の失敗は `saveError`。patch がなければ `metaDirty` を false | 解析の失敗は `saveError`。値が同じ、または `null` と `sprint.velocity == null` なら `metaDirty` を false | なし | なし | `validateSprintCompleteVelocity` の失敗は `completeError` |
| 処理中の印 | `savingMeta` | `savingVelocity` | `savingMembers` | `activating` | `completing` |
| 消すエラー | `saveError` | `saveError` | `saveError` | `saveError` | `completeError` |
| API | `patchSprint(id, patch, pid)` | `patchSprint(id, { velocity }, pid)` | `replaceSprintItems(id, selectedIds(), pid)` | `activateSprint(id, pid)` | `completeSprint(id, velocity, pid)` |
| 成功 | `reloadSprint` | `reloadSprint` | `reloadSprint` | `reloadSprint` | `completeOpen` を false → `reloadSprint` |
| 失敗の出し先 | `saveError` | `saveError` | `saveError` | `saveError` | `completeError` |

次は 5 つで同じである。

- 順序は、`++actionGeneration` → 印を true → エラーを空に → `activeId()` を読む → API を呼ぶ → `finalize` → `subscribe`。
- 応答は、成功・失敗とも世代が違えば何もしない。`finalize` も世代が同じときだけ印を false にする。
- 印を戻すのは `finalize` だけで、成功・失敗の処理より後に走る。成功の処理で呼ぶ `reloadSprint` の開始時点では、印はまだ true。
- 読み直しには、採番した世代をそのまま渡す。`onDone` は渡さない。
- 購読は解除しない（`takeUntilDestroyed` もない）。古い応答は世代で捨てる。
- 返り値はない。

`completeError` を使う成功でも、読み直しの失敗は `reloadSprint` の中で `saveError` に出る。`confirmComplete` は `closeComplete()`（`completing` の間は何もしない）を使わず、`completeOpen` を直接 false にする。`completeForm` は成功でも失敗でも書き換えない。下書きは操作では書き換えず、読み直しの `applyLoaded` が置き換える。

### users.ts

| 項目 | `setDisabled` | `setRole` | `resetPassword` | `rename` |
| --- | --- | --- | --- | --- |
| 始める前の確認 | `!isAdmin`、`busyId() != null` | 同左 | 同左 | 同左 |
| 入力 | なし | なし | `prompt`。`null` か `''` で return（trim しない） | `prompt`（初期値は表示名）。`null` か、trim して空なら return |
| `patchUser` の中身 | `{ disabled }` | `{ role }` | `{ password }` | `{ displayName }` |
| 成功 | 一覧の該当行を応答に置き換える → `busyId` を null | 同左 | `busyId` を null だけ | `setDisabled` と同じ |

次は 4 つで同じである。順序は `busyId.set(user.id)` → `actionError` を空に → `patchUser`。失敗は `actionError.set(errorMessage(err))` → `busyId` を null。一覧は応答の時点で読み、`null` なら何もしない。世代・`finalize`・購読の解除・読み直し・返り値はない。

### 処理中の印の OR

`canLeave` と `beforeUnload` の OR は、どちらも `savingMeta`・`savingMembers`・`savingVelocity`・`activating`・`completing` の 5 つで、順も同じである。違うのは `isDirty()` との組み合わせだけで、`canLeave` は先に OR を見て確認の文言を分け、`beforeUnload` は `isDirty() || OR` で 1 つにする。この順はどちらも変えない。

## 変えないこと

1. 各操作の始める前の確認と入力の検査（条件、順、出すエラー、`metaDirty`、`prompt` の文言と初期値）。
2. リクエストの前に消すエラーは、その操作の出し先だけ。もう一方は残す。
3. 応答の前に印が true になり、応答のあと false になる。`users.ts` は `busyId` が対象の id になり、null に戻る。
4. API の引数。`activeId()` を読む時点（エラーを消した後、API を呼ぶ前）と `selectedIds()` を読む時点。
5. `actionGeneration` は 5 つで 1 本を共有する。古い応答は、成功・失敗・`finalize` のどれも何も変えない。
6. 成功の順（`confirmComplete` はダイアログを閉じてから読み直す）と、読み直しに渡す世代。
7. `users.ts` は `finalize` を足さない（値を返さずに完了した場合、`busyId` は残る）。画面を離れた後の応答でも `UsersSession` の一覧を更新する（購読を解除しない）。
8. `canLeave` の 2 つの確認の文言と優先順、`beforeUnload` の条件。
9. テンプレートとテストが使う名前（public のメソッドと signal）、`users.ts` の `create` と `logout`。

## 変わること（決めたこと）

観測できる振る舞いの変化はない。

- `sprint-detail.ts` に private の `runSprintAction` を 1 つ足し、5 つの共通の部分を移す。違いは引数で渡し、分岐の引数は作らない。
- 5 つの印の OR を private の `computed`（`actionInFlight`）にする。
- `users.ts` に private の `runUserPatch` と `replaceUser` を足す。一覧の置き換えは `resetPassword` 以外が使うので、真偽値の引数で分けず、成功時の関数を渡す。

`computed` への影響は次のとおり。`canLeave` と `beforeUnload` はイベントの中で同期に読むので、読んだ時点の 5 つの signal の値が返る（`computed` は読むときに作り直す）。テンプレートは `actionInFlight` を読まないので、再描画は変わらない。テンプレートの `[disabled]` にある OR は、切替中を含むなど集合が違うので置き換えない。

## 新しい関数・ファイル

本番の新しいファイルはない。

`sprint-detail.ts`（`@angular/core` から `WritableSignal`、`rxjs` から `Observable` を型として足す）。

```ts
private readonly actionInFlight = computed(
  () =>
    this.savingMeta() ||
    this.savingMembers() ||
    this.savingVelocity() ||
    this.activating() ||
    this.completing(),
);

private runSprintAction(
  busy: WritableSignal<boolean>,
  errorTarget: WritableSignal<string>,
  request: (projectId: number | undefined) => Observable<unknown>,
  onSaved?: () => void,
): void {
  const generation = ++this.actionGeneration;
  busy.set(true);
  errorTarget.set('');
  const projectId = this.projectSession.activeId() ?? undefined;
  request(projectId)
    .pipe(
      finalize(() => {
        if (generation === this.actionGeneration) busy.set(false);
      }),
    )
    .subscribe({
      next: () => {
        if (generation !== this.actionGeneration) return;
        onSaved?.();
        this.reloadSprint(generation);
      },
      error: (err) => {
        if (generation !== this.actionGeneration) return;
        errorTarget.set(errorMessage(err));
      },
    });
}
```

`users.ts`。

```ts
private runUserPatch(
  userId: number,
  patch: Parameters<Api['patchUser']>[1],
  onUpdated?: (updated: UserPublic) => void,
): void {
  this.busyId.set(userId);
  this.actionError.set('');
  this.api.patchUser(userId, patch).subscribe({
    next: (updated) => {
      onUpdated?.(updated);
      this.busyId.set(null);
    },
    error: (err) => {
      this.actionError.set(errorMessage(err));
      this.busyId.set(null);
    },
  });
}

private replaceUser(updated: UserPublic): void {
  const list = this.session.users();
  if (list) {
    this.session.users.set(list.map((u) => (u.id === updated.id ? updated : u)));
  }
}
```

## 置き換える場所

| ファイル | 関数 | 置き換え後（確認と検査は残す） |
| --- | --- | --- |
| `sprint-detail.ts` | `saveMeta` | `runSprintAction(this.savingMeta, this.saveError, (pid) => this.api.patchSprint(sprint.id, patch, pid))` |
| 同 | `saveVelocity` | `runSprintAction(this.savingVelocity, this.saveError, (pid) => this.api.patchSprint(sprint.id, { velocity }, pid))` |
| 同 | `saveMembers` | `runSprintAction(this.savingMembers, this.saveError, (pid) => this.api.replaceSprintItems(sprint.id, this.selectedIds(), pid))` |
| 同 | `activate` | `runSprintAction(this.activating, this.saveError, (pid) => this.api.activateSprint(sprint.id, pid))` |
| 同 | `confirmComplete` | `runSprintAction(this.completing, this.completeError, (pid) => this.api.completeSprint(sprint.id, velocity, pid), () => this.completeOpen.set(false))` |
| 同 | `canLeave` | 5 つの OR を `this.actionInFlight()` にする |
| 同 | `beforeUnload` | `this.isDirty() \|\| this.actionInFlight()` |
| `users.ts` | `setDisabled` | `runUserPatch(user.id, { disabled }, (u) => this.replaceUser(u))` |
| 同 | `setRole` | `runUserPatch(user.id, { role }, (u) => this.replaceUser(u))` |
| 同 | `resetPassword` | `runUserPatch(user.id, { password })` |
| 同 | `rename` | `runUserPatch(user.id, { displayName }, (u) => this.replaceUser(u))` |

## 触らない場所と理由

| 対象 | 理由 |
| --- | --- |
| 各操作の確認と検査 | 条件と後始末が操作ごとに違う（L-309、L-7600） |
| `load`、`reloadForProjectSwitch`、`reloadSprint` | カードの対象外。世代の使い方が違う。`reloadForProjectSwitch` の印を false にする 5 行は OR ではない |
| `openComplete`、`closeComplete` | 通信をしない |
| `users.ts` の `create` | 印が `creating` で、`UsersSession` を通し、フォームを戻す。`logout` も形が違う |
| テンプレート | public の名前を変えないので差分がない |

## テスト

`sprint-detail.spec.ts`・`sprint-detail-project.spec.ts`・`users-session.spec.ts` は変えない。

### 今のスペックが固定している点

| 操作 | 固定している | 固定していない |
| --- | --- | --- |
| `saveMeta` | 引数の一部、失敗の文言と下書き、検査の失敗、成功後の読み直し | 印、二重の実行、切替中、古い応答、エラーを消すこと、patch なし |
| `saveVelocity` | 引数、失敗の文言と下書き、成功後の反映 | 印、二重、状態と切替中の確認、古い応答、解析の失敗、値が同じ |
| `saveMembers` | 引数、成功後の `getSprint` | 失敗を含むそれ以外すべて |
| `activate` | 引数、実行中はボタンが無効、成功後の `getSprint` | 失敗、印が戻ること、二重の呼び出し、確認、古い応答 |
| `confirmComplete` | 引数、失敗の文言が画面のどこかに出る、失敗でダイアログが残る | 出し先が `completeError` であること、成功で閉じること、印、確認、検査、古い応答 |
| OR の 2 か所 | `canLeave` の未保存の場合 | 印が 1 つ立つ場合、`beforeUnload` |
| `users.ts` | なし | すべて |

### 置き換える前に足すテスト

2 つの新しいファイルを作り、今のコードで通ることを確かめてから置き換える（L-296）。置き換えのあとも、この 2 つのスペックは変えずに通す（カードの完了条件の `users.spec.ts` は、ここで足すものを指すと読む）。API は代わりのオブジェクトにし、要求ごとに別の `Subject` を返す（L-1849）。`window.prompt`・`window.confirm` は `vi.spyOn` で差し替える。`<dialog>` は既存の `test/dialog-stub.ts` を使う。

`sprint-detail-actions.spec.ts`（5 つの操作を `describe.each` で回す。操作ごとに、状態、呼ぶ準備、API、印、出し先を表で持つ）。

- 始める前: `saveError` と `completeError` の両方に古い文言を入れて呼ぶ。応答の前に、自分の印だけが true、出し先だけが空、API が 1 回で引数が一致（project id は 1）。
- 呼び出しの順: 代わりの API の中で、呼ばれた時点の状態を記録する。その時点で、自分の印は true、出し先は空になっている。
- 二重の実行: 応答の前にもう一度呼んでも API は 1 回。
- 確認: `sprint` が null、切替中、状態が違う（`saveVelocity` は `planned` と `active`、`activate` は `active` と `completed`、`saveMembers` は `completed`）、`completeOpen` が false、のそれぞれを単独で作り、API を呼ばない。印が true の場合は二重の実行が兼ねる。
- 検査: `saveMeta` の検査の失敗と patch なし、`saveVelocity` の解析の失敗、同じ値（`3` と `'3'`）、`velocity` が `null` と `''`、`undefined` と `''`（2 つ目の条件だけが真）、`confirmComplete` の負の値。設定済みの `velocity` を空にした場合は、検査を通って `null` を送る。API を呼ばず、エラーと `metaDirty` が今のとおり。
- 早期の return で変わらない側: 確認と検査と `prompt` の取り消しで return する場合は、古い文言を入れておき、出し先でない側も含めてエラー・印・`completeOpen` が変わらないことを見る（`users.ts` の `actionError` も同じ）。
- 成功: `getSprint` が 1 回増え、その時点で印は true、`completeOpen` は `confirmComplete` だけ false（他の 4 つは先に true にしておき、true のまま）。読み直しの応答が `sprint` に反映する。完了後に印が false。
- 失敗: 出し先にだけ文言が出て、もう一方は古い文言のまま。印は false、読み直さない、`completeOpen` は変わらない。
- 古い応答: 呼ぶ → `reloadForProjectSwitch()` → 切り替えの読み込みに応答を返し、呼ぶ準備（下書き、選択、`completeOpen` など）をやり直す → 同じ操作をもう一度呼び、API が 2 回目に呼ばれたことを確かめる → 1 回目を成功、別のケースで失敗。2 回目の印は true、エラーと `completeOpen` は応答を返す直前のまま（出し先は空、もう一方には古い文言が残ることがある）、読み直さない。
- 古い読み直し: 成功後の読み直しを保留し、`reloadForProjectSwitch()` のあとで成功、別のケースで失敗を返す。`sprint` と `saveError` が変わらない。世代が同じ読み直しの失敗は `saveError` に出る（`confirmComplete` も）。
- 別の操作との重なり: 5 つの操作が、それぞれ先と後の両方になる 7 組を作り、先の操作の応答の前に後の操作を始める（組は、同じスプリントの状態で呼べるものを選ぶ）。後の API が呼ばれる。後から始まる側にも回すのは、各操作が世代を進めることを確かめるためである。先の応答は、成功でも失敗でも、読み直しもエラーの表示もせず、先の印は true のまま残る。2 つ目の応答は普通に反映する。先の印が残るのは「範囲外」に書いた今の不具合で、振る舞いを変えないことを確かめるために固定する。テストの中に、直すときはこの期待値を変えることをコメントで書く。
- 値を返さない完了: 印が false に戻り、読み直しもエラーの表示もしない。
- 破棄: `f.destroy()` のあとの成功と失敗で、読み直しもエラーの表示もしない。
- OR: 5 つの印を 1 つずつ単独で true にし、`canLeave` が「保存中です。…」で確認して戻り値を返すこと、`beforeUnload` が `preventDefault` することを確かめる。印を false に戻すと確認も抑止もしない。下書きが dirty で印もある場合は「保存中」の文言、dirty だけなら「未保存」の文言と `preventDefault`。

`users.spec.ts`（4 つの操作を回す。`UsersSession` は本物、`Api` は代わり、`provideRouter([])`）。

- 確認: 管理者でない場合、`busyId` が別の id の場合を単独で作る。`patchUser` も `prompt` も呼ばない。
- 入力: `resetPassword` は `null` と `''` で呼ばず、空白だけならそのまま送る。`rename` は `null`、`''`、空白だけで呼ばず、前後の空白を除いて送る。`prompt` の引数を確かめる。
- 始める前: 応答の前に `busyId` が対象の id、`actionError` が空、`patchUser` の引数が完全に一致。代わりの `patchUser` の中で記録した状態でも、`busyId` が対象の id、`actionError` が空になっている。
- 成功: `setDisabled`・`setRole`・`rename` は対象の行だけが応答になる。`resetPassword` は一覧の配列が同じまま。`busyId` が null。応答の前に一覧を差し替えた場合は新しい一覧を置き換え、`null` の場合は `null` のまま。
- 失敗: サーバーの文言、文言がない場合の既定の文言。`busyId` が null、一覧は同じ。
- 値を返さない完了では `busyId` が残る。`f.destroy()` のあとの成功でも一覧が更新される。

足したテストは、書き換えた呼び出し側の行（印、出し先、`completeOpen` を閉じる関数、`replaceUser` を渡す 3 行）を 1 つずつ壊すと落ちることを確かめる。`computed` の 5 つの項も 1 つずつ消して確かめる。

テストを足さないもの（外から観測できない）: 成功・失敗の中の `set` 同士の順と、`activeId()` を読む行とエラーを消す行の順（どちらも同期の代入で、間に処理が走らない）。`saveMembers` の `!sprint` の項（`sprint` がなければ `membersEditable()` も false で、次の項で return する）。`reloadSprint` に `this.actionGeneration` を渡す形との違い（直前で 2 つが等しいことを確かめている）。

最後に `cd frontend && npm test -- --watch=false` と `npm run build` を実行する。

## 気をつける知見

- L-296: 置き換える前に、今のコードで通るテストを足す。
- L-7767: 分岐・比較・呼び出し・判定の順を変えない。
- L-868: 世代で応答を捨てるなら、印が残らないように明示して戻す。今のコードは操作が重なるとこれに反するが、このカードでは直さず「範囲外」に書く。
- L-1849: 古い応答のテストは要求ごとに `Subject` を分ける。
- L-309・L-7600: 条件の違う部分はまとめない。
- L-311: 使わない引数や関数を作らない。

## 範囲外

今の振る舞いで気になる点。直すなら別のカードにする。

- `actionGeneration` を 5 つで共有し、確認は自分の印だけを見る。ある操作の実行中に別の操作を始めると（例: メンバーの保存中に名称の欄から離れて `saveMeta`）、先の操作の応答は捨てられ、その印は true のまま残る。プロジェクトの切り替えか画面を離れるまで戻らない。
- ルートの id が変わって `load()` が走っても `actionGeneration` は進まず、印も戻らない。
- 読み直しの `applyLoaded` は下書きを置き換えるので、保存中の別の入力が消えることがある。
- `reloadSprint` の引数 `onDone` は、どの呼び出しも渡していない。
- `users.ts` の更新には、値を返さずに完了した場合の `busyId` の戻しがない。
