# カバレッジと性能の記録の画面の一覧処理とグラフの計算を共通にする 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/387?project=1

## 目的

`coverage.ts` と `perf.ts` にある一覧の読み込み・切り替え時の読み直し・削除と、`coverage-chart.ts` と `perf-chart.ts` にある座標の計算を、それぞれ 1 か所にまとめる。振る舞いは変えない。

カードの記述との違いは次のとおり。

- 2 画面の違いは「呼ぶ API と、読み直しで片付ける状態」だけではない。カバレッジは `load`（再読み込み）でも内訳の取得を取り消し、読み込みの成功後と削除の成功後に内訳を選び直す。性能は `load` では何も片付けず、削除の成功後に展開と比較の選択を外す。
- グラフは、y の目盛りと読み上げのラベルのほか、点が持つ値の名前（`percent` / `medianMsAvg`）と値の出し方（性能は `averageMedianMs`）も違う。
- どちらの画面も、削除の確認ダイアログは出さない。

## 変えないこと

番号は「テスト」の表に対応する。

1. `load`: 開始時に `loading` を立て、`error` と `actionError` を消す。`busyId` と削除の世代には触らない（実行中の削除はそのまま反映する）。
2. `load`: プロジェクトが未選択なら、API を呼ばずに一覧を空にして `loading` を下ろす。`endSwitch()` は呼ばない。
3. `load`: 成功でも失敗でも、`endSwitch()` を呼ぶ時点では `loading` はまだ真。失敗では一覧を空にして `error` を出す。
4. `load`: 後から読み込みや読み直しが始まっていたら、応答（成功・失敗）も完了も何も変えない。
5. `reloadForProjectSwitch`: 前の読み直しの要求は中断する。`load` の要求は中断しない。
6. `reloadForProjectSwitch`: 開始時に削除の世代を進めて `busyId` を消し、`loading` を立て、`error` と `actionError` を消す。一覧は応答まで残す。
7. `reloadForProjectSwitch`: 未選択なら一覧を空にし、`loading` を下ろして `endSwitch()` を呼ぶ。
8. `reloadForProjectSwitch`: 成功でも失敗でも、`loading` を下ろしてから `endSwitch()` を呼ぶ。成功では一覧を差し替え、失敗では一覧を空にして `error` を出す。
9. `reloadForProjectSwitch`: 後から `load` が始まっていたら、応答は何も変えない（`endSwitch()` も呼ばない）。
10. `remove`: `busyId` があるとき、切り替え中、未選択のときは何もしない。
11. `remove`: 開始時に `busyId` を立てて `actionError` を消す。成功したら行を除き、画面ごとの後始末をしてから `busyId` を消す。
12. `remove`: 失敗したら一覧と画面の状態を残し、`actionError` を出して `busyId` を消す。
13. 切り替え前の削除の応答（成功・失敗）は、今の一覧に同じ id があっても何も変えない。切り替え後に始めた削除の `busyId` も消さない。
14. 画面の破棄後: 読み直しの要求は中断する。`load` と削除の要求は中断しないが、応答は何も変えない。切り替えの通知は受けない。
15. 切り替えの通知（`ProjectSession.onSwitched`）で読み直す。
16. カバレッジ: `load` と読み直しは、開始の時点で内訳の取得を取り消す。内訳の選び直しは一覧の成功と削除の成功で行い、`endSwitch()` より後。破棄で内訳の取得を中断する。
17. 性能: `load` は展開・選択・samples の取得を残し、読み直しは 3 つとも片付ける。削除の成功は、消した行の展開と選択だけを外す。破棄で samples の取得を中断する。
18. グラフの点の座標、`polyline`、ラベル、並び順（作成日時 → id。解釈できない日時は 0）、1 件は中央、空は `null`、入力の配列を変えない。

画面の公開している名前（`items`、`loading`、`error`、`actionError`、`busyId`、`pageBusy`、`projectSwitching`、`chart`、`load`、`reloadForProjectSwitch`、`remove` ほか）、テンプレート、CSS、API の呼び方も変えない。

## 2 画面の差

| 項目 | カバレッジ | 性能 | 扱い |
| --- | --- | --- | --- |
| 呼ぶ API | `list/deleteCoverageRecord(s)` | `list/deletePerfRecord(s)` | 引数 `list`・`remove` |
| 世代の確認の時点 | 一覧は `next`・`error`（`load` は `finalize` も）、削除は `next`・`error`・`finalize` | 同じ | クラスに持つ |
| 切り替えの終了を知らせる時点 | 下の表 | 同じ | クラスに持つ |
| `loading` と `error` | 下の表 | 同じ | クラスに持つ |
| `load` の開始で片付ける | 内訳の取得（`cancelBreakdownFetch`） | なし | 引数 `onLoadStart` |
| 読み直しの開始で片付ける | 内訳の取得 | 展開、比較の選択、samples の取得 | 引数 `onSwitchReloadStart` |
| 一覧の成功後 | 内訳を選び直す | なし | 引数 `onLoaded` |
| 削除のガード・確認 | `actionLocked`・`pageBusy`・未選択。確認なし | 同じ | クラスに持つ |
| 削除の成功後 | 行を除き、内訳を選び直す | 行を除き、展開と選択を外す | 行を除くのはクラス、残りは引数 `onRemoved` |
| 削除の失敗 | `actionError` | 同じ | クラスに持つ |
| `actionError` を使う他の処理 | 内訳の取得 | samples の取得 | 呼び出し側に残す（同じ信号に書く） |
| 破棄後 | 内訳の購読を解除し、内訳の世代を進める | samples をすべて取り消す | 画面ごとの分は呼び出し側の `onDestroy` |
| 前のプロジェクトの応答 | 一覧と削除は世代で捨てる。内訳は取得の取り消しと内訳の世代 | 一覧と削除は同じ。samples は取得の取り消しと id ごとの世代 | 内訳と samples は呼び出し側に残す |

## `load` と `reloadForProjectSwitch` の差

どれも今のまま残し、2 つのメソッドは 1 つにしない。

| 項目 | `load` | `reloadForProjectSwitch` |
| --- | --- | --- |
| 前の読み直しの要求 | 中断しない（世代で捨てる） | 中断する |
| 自分の要求の購読 | 持たない（中断できない） | `projectSwitchSub` に持つ |
| 削除の世代・`busyId`・`actionLocked` | 触らない | 進める・消す |
| 未選択のときの `endSwitch()` | 呼ばない | 呼ぶ |
| `loading` を下ろす時点 | `finalize`（`endSwitch()` と `onLoaded` の後） | `next`・`error` の中（`endSwitch()` の前） |
| 値を出さずに完了したとき | `loading` を下ろす | `loading` は立ったまま |

## 変わること（決めたこと）

1. **一覧の状態と処理は、新しいクラス `ProjectRecordList<T>` に置く。** 画面は `private readonly list` として持ち、今の公開している名前はその別名か、1 行で委譲するメソッドにする（card386 の `AddItemDraft` と同じ形）。
2. **読み込みの開始、切り替えの通知の登録、破棄の後始末は `start()` にまとめる。** 順序は今と同じ（`load` → 通知の登録 → `onDestroy`）。画面は `ngOnInit` で `start()` を呼び、画面ごとの `onDestroy` は自分で登録する。
3. **内部の実行順が 2 つ変わる。観測できる違いはない。** 性能の展開・選択・samples の片付けは、世代を進めて `busyId` を消すより前になる。破棄の後始末は、クラスと画面の 2 つのコールバックに分かれる。どれも同期の信号の更新と購読の解除だけで、間に処理は走らない。
4. **グラフの座標の計算は、関数 `buildRecordChart` にする。** y は「高さの割合（0〜1）」を引数で受け、`PAD_Y + innerH * (1 - ratio)` の式は変えない。

## 新しい関数・ファイル

`frontend/src/app/project-record-list.ts`

```ts
export type ProjectRecordListDeps<T extends { id: number }> = {
  projectSession: ProjectSession;
  destroyRef: DestroyRef;
  list: (projectId: number) => Observable<{ items: T[] }>;
  remove: (id: number, projectId: number) => Observable<unknown>;
  /** `load` の最初に呼ぶ。 */
  onLoadStart?: () => void;
  /** 読み直しの最初に呼ぶ。 */
  onSwitchReloadStart?: () => void;
  /** 一覧の成功で、`endSwitch()` の後に呼ぶ。 */
  onLoaded?: () => void;
  /** 削除の成功で、行を除いた後・`busyId` を消す前に呼ぶ。 */
  onRemoved?: (record: T) => void;
};

export class ProjectRecordList<T extends { id: number }> {
  constructor(deps: ProjectRecordListDeps<T>);
  readonly projectSwitching: Signal<boolean>;
  readonly items: WritableSignal<T[]>;
  readonly loading: WritableSignal<boolean>;
  readonly error: WritableSignal<string>;
  readonly actionError: WritableSignal<string>;
  readonly busyId: WritableSignal<number | null>;
  readonly pageBusy: Signal<boolean>;
  start(): void;
  load(): void;
  reloadForProjectSwitch(): void;
  remove(record: T): void;
}
```

`loadGeneration`、`actionGeneration`、`projectSwitchSub`、`actionLocked` はクラスの `private` にする。`list` と `remove` には `(id) => this.api.listPerfRecords(id)` の形の矢印関数を渡し、`Api` のメソッドは呼ぶ時点で読む。

`frontend/src/app/record-chart.ts`

```ts
export type RecordChartRow = { id: number; createdAt: string };

export type RecordChartGeometry<T> = {
  width: number;
  height: number;
  /** 作成日時 → id の昇順。 */
  rows: { record: T; x: number; y: number }[];
  polyline: string;
};

/** `heightRatio` は記録 1 件の高さを 0〜1 で返す。記録が空なら null。 */
export function buildRecordChart<T extends RecordChartRow>(
  records: readonly T[],
  heightRatio: (record: T) => number,
): RecordChartGeometry<T> | null;
```

幅・高さ・余白の定数はこのファイルに移す。

## 置き換える場所

| ファイル | 対象 | 置き換え後 |
| --- | --- | --- |
| `coverage.ts`・`perf.ts` | `projectSwitching`、`items`、`loading`、`error`、`actionError`、`busyId`、`pageBusy` | `list` の別名（`chart` などの `computed` より前に置く） |
| 同 | `load`、`reloadForProjectSwitch`、`remove` の中身 | `list` への 1 行の委譲 |
| 同 | `loadGeneration`、`actionGeneration`、`projectSwitchSub`、`actionLocked` | 削除 |
| 同 | `ngOnInit` | `list.start()` と、内訳・samples の後始末の `onDestroy` |
| `coverage.ts` | 内訳の片付けと選び直し | `onLoadStart`・`onSwitchReloadStart` は `cancelBreakdownFetch`、`onLoaded`・`onRemoved` は `ensureBreakdownForCurrent` |
| `perf.ts` | 展開・選択・samples の片付け | `onSwitchReloadStart`・`onRemoved` |
| `coverage-chart.ts` | `buildCoverageChartModel` | 割合は `Math.min(100, Math.max(0, percent)) / 100`。点とラベルを組み立てる |
| `perf-chart.ts` | `buildPerfChartModel` | 先に全件の最大値を出し、割合は `値 / 最大値`（最大値が 0 なら 1 で割る）。最大値は並び順によらない。点の値は `averageMedianMs` をもう一度呼ぶ（純粋な関数） |
| `README.md` の構成 | `add-item-draft.ts` の近く | `project-record-list.ts`（カバレッジ・性能の記録の一覧の読み込み・読み直し・削除）と `record-chart.ts`（2 つの推移グラフの座標）の 2 行を足す |

`docs/` には、直す記述はない。

## 触らない場所と理由

- `load` と `reloadForProjectSwitch` の統合: 上の表の違いを引数や分岐にすると、1 つずつの流れが追えなくなる（L-7600）。一覧の購読が 2 つ似たまま残る。
- 内訳と samples の取得: 1 件だけを持つ形と id ごとに持つ形で、世代・失敗・中断の扱いが違う（L-309）。
- テンプレートと CSS: 列、ボタンの class と文言（性能は「削除中…」を出さない）が違う。
- `chart` の `computed`: 2 行の条件のために部品を増やさない（L-309）。
- `bindProjectSwitchReload`: そのまま使う。
- `actionLocked`: `busyId` のガードと重なるが、削除すると「振る舞いが同じ」ことの説明が要るので、そのまま移す。
- 型 `CoverageChartModel`・`PerfChartModel` と点の型: 公開している名前なので残す。

## テスト

`coverage.spec.ts`・`perf.spec.ts`・`coverage-chart.spec.ts`・`perf-chart.spec.ts` は変えずに通す。

今のテストで固定できていない点は次のとおり。

- 「遅れた削除の応答を無視する」の 2 件は、切り替え後の一覧に削除した id が無いので、世代の確認を消しても通る。
- 読み直しは `reloadForProjectSwitch()` を直接呼んでいて、切り替えの通知の経路を通らない（L-1763）。
- 一覧の古い応答、`endSwitch()` の時点、未選択、削除のガード、削除中の状態、破棄後、samples の取り消し、削除の成功で消した行の展開を外すことは、どれも確かめていない（読み直しで展開を外すことは `perf.spec.ts` にある）。
- グラフの座標は、カバレッジの 1 件のときの x（中央）しか確かめていない。

置き換える前に、次の 2 つを足し、今のコードで通ることを確かめる（L-296）。

- `record-list-screens.spec.ts`: 1〜15 は両画面で回し（`describe.each`）、16・17 は画面ごとに書く。
- `record-chart.spec.ts`: 今の `buildCoverageChartModel`・`buildPerfChartModel` の結果を値で固定する。

応答は要求ごとに別の `Subject` にして、新しい要求を先に扱う（L-1849）。

| 番号 | 作る状態と確かめること |
| --- | --- |
| 1 | 失敗で `error` と `actionError` を出してから `load`。削除の実行中に `load` し、`load` の直後も `busyId` が残り、一覧の応答のあとで削除を成功させると行が消える |
| 2 | `error` と `actionError` を出し、`switching` を真、`activeId` を null にして `load`。一覧がある状態から始め、一覧の API は呼ばれず、2 つの文言と `items` が空、`loading` が偽、`switching` は真のまま |
| 3 | `endSwitch` を spy し、呼ばれた時点の `loading()` が真。失敗では、一覧がある状態から `items` が空になり `error` が出る |
| 4 | `load` を保留 → 読み直しを保留 → 古い `load` を成功、別のケースで失敗。一覧・`error`・`loading`・`switching` が変わらない |
| 5 | 読み直しを 2 回: 1 回目の `Subject.observed` が偽。`load` を保留して読み直し: `load` の側は真 |
| 6 | `error` と `actionError` を出し、削除と一覧を保留して読み直す。2 つの文言が消え、`busyId` は null、`loading` は真、`items` は前のまま |
| 7 | 読み直しと削除を保留し、`error`・`actionError` を出して、`switching` を真、未選択にして読み直す。前の読み直しの `observed` が偽、2 つの文言と `items` が空、`busyId` は null、`loading` と `switching` が偽。そのあと古い削除を失敗させても `actionError` は空のまま |
| 8 | 3 と同じ spy で `loading()` が偽（成功・失敗）。成功で一覧が差し替わり、失敗では一覧が空になって `error` が出る |
| 9 | 読み直しを保留 → `load` を保留 → 読み直しに応答。一覧・`loading`・`switching` が変わらない |
| 10 | 条件を 1 つずつ作る。`busyId.set(99)` だけ、`switching` だけ、`activeId` の null だけ |
| 11 | `actionError` を出してから削除を保留。成功後に `busyId` が null。後始末の時点の `busyId()` は、カバレッジは内訳の取得の呼び出しで、性能は `expandedId` を消す呼び出しの spy で読む |
| 12 | 2 件の一覧で失敗。行・展開・選択が残り、文言が出て、`busyId` は null |
| 13 | 削除を保留 → 同じ id を含む一覧に読み直す → 同じ行を展開・選択し（性能）、別の行の削除を保留 → 古い削除を成功、別のケースで失敗。行・展開・選択・`actionError`・`busyId` が変わらない |
| 14 | 保留中の `load`・読み直し・削除のそれぞれで破棄して応答する。`observed` と、一覧・`switching`・`busyId`。破棄後の `viewFromDeepLink` で一覧の API が呼ばれない |
| 15 | `session.viewFromDeepLink(2)` で、id 2 の一覧を読み、終わると `switching` が偽 |
| 16 | 内訳を保留して、一覧も保留の `load` と読み直し。直後に内訳の `observed` が偽で `breakdownLoading` が偽。`onLoaded` の順は `endSwitch` と内訳の API の呼び出し順で見る。破棄で `observed` が偽。`load` と読み直しの取り消しは、未選択でも確かめる |
| 17 | 展開・選択・保留中の samples を作り、一覧を保留にした `load` では残り、読み直しでは消える。削除では別の行の展開が残り、消した行の展開は外れる。破棄で `observed` が偽。`load` で残ることと読み直しで消えることは、未選択でも確かめる |
| 18 | 順不同・同じ日時・解釈できない日時の 3 件で、点の全項目と `polyline` とラベルを `toEqual`。0 未満と 100 超、全部 0、1 件、空、入力の順が変わらないこと |

足したテストは、守っている行を 1 つ消すと落ちることを確かめる。次の 2 つは外から観測できないので、テストを足さない。

- `actionLocked`（`busyId` のガードと常に同じ結果になる）。
- 破棄のあとの `actionLocked = false`（破棄後に画面を操作する経路がない）。

## 気をつける知見

- L-296: 置き換える前にテストを足す。
- L-7767: 移すだけのコードは、分岐・比較・呼び出し・判定の順を変えない。例外は「変わること」3 の 2 つだけ。
- L-236: y と x の計算式の形を変えない。
- L-309・L-7600: 条件の違うものは、まとめずに呼び出し側に残す。
- L-040: 古い応答は世代で捨て、`switching` は読み直しが終わるまで下ろさない。
- L-1849・L-1763: 古い応答のテストは要求ごとに分け、本番の入口（切り替えの通知）も通す。
- L-7935: 削除の要求は、破棄で中断しない（今のまま）。

## 範囲外

- 同じ形のごみ箱・アーカイブ・コード行数の画面。
- 今の振る舞いで気になる点（直すなら別のカード）: `load` は未選択のとき `endSwitch()` を呼ばない。性能の再読み込みは、展開と選択を残す。
