# ヘッダーメニューと一覧の絞り込みの設定の同期処理を共通にする 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/388?project=1

## 目的

`header-menu-session.ts` と `list-filter-session.ts` にある「ワークスペースの設定を読み込み、手元の編集を少し待ってから保存する」処理を、1 つのクラス `WorkspaceSettingSync` にまとめる。振る舞いは変えない。

カードの記述との違いは次のとおり。

- カードが挙げる 7 つのフィールドのうち「保存中の印」`saveInFlight` は、代入されるだけで、どこからも読まれていない。新しいクラスには作らない（L-311）。
- 「失敗の文言」は画面に出ない。`errorMessage(error)` は fallback を渡さなくても必ず空でない文字列を返すので、`errorMessage(error) || *_SAVE_FAILURE` の右辺には到達しない。式はこの形のまま移す。`errorMessage(error, saveFailure)` に書き換えると、サーバーの文言がないときの表示が変わる。
- 一覧の絞り込みがラベルを取り除くのは、保存の応答だけでなく読み込みの応答も。さらに `pruneDeletedLabel` が手元の値と確定済みの値を直接書き換える。

## 2 ファイルの対応

`H` は `header-menu-session.ts`、`L` は `list-filter-session.ts` の行番号。全行を上から並べる。「名前だけ」は、型名・関数名・`prefs` と `filters`・`pageKind` と `view` を読み替えると同じになる行を指す。

| H | L | 内容 | 比較 | 扱い |
| --- | --- | --- | --- | --- |
| 1–3 | 1–3 | `@angular/core`・`Api`・`errorMessage` の import | 同じ | `errorMessage` はクラスへ移す。`signal` は別名にするので、セッションの import から外れる |
| 4–13 | 4–13 | 型と補助関数の import | 違う（対象の型と関数） | セッションに残し、引数で渡す |
| 15–16 | 15–16 | 失敗の文言の定数 | 名前と文言が違う | 定数はセッションに残し、`loadFailure`・`saveFailure` で渡す |
| なし | 17 | `LIST_FILTER_QUERY_MAX` | L だけ | L に残す |
| 18 | 19 | `SAVE_DEBOUNCE_MS = 300` | 同じ | クラスのファイルへ移す |
| 20–23 | 21–24 | `@Injectable({ providedIn: 'root' })`、`api`、`destroyRef` | 同じ（クラス名以外） | セッションに残す |
| 24 | 25–26 | 値の signal（L はコメントつき） | 名前だけ（`prefs` / `filters`） | クラスの `value`。セッションは別名にする |
| 25–26 | 27–28 | `loadError`・`saveError` | 同じ | クラスに持ち、別名にする |
| 27–31 | 29–33 | `confirmed`・`loadGeneration`・`saveGeneration`・`timer`・`saveInFlight` | 同じ（型以外） | クラスに持つ。`saveInFlight` は作らない |
| 32–33 | 34–37 | `saveQueued`・`hydrated`（L はコメントつき） | 同じ | クラスに持つ。コメントは対象を限らない文にして移す |
| なし | 39–40 | `deletedLabelIds` | L だけ | L に残す |
| 35–42 | 42–49 | `onDestroy`（タイマー取り消し、2 つの世代、`saveInFlight`） | 同じ | クラスのコンストラクタ。`saveInFlight` の行は除く |
| 44–46 | 51–53 | `pagePrefs` / `filter` | 名前だけ | セッションに残す |
| 48–49 | 55–56 | `load` の宣言と `force` | 同じ | クラス。セッションの `load` は委譲 |
| 50–52 | 57, 59–60 | `hadQueuedSave`、`saveGeneration++`、`saveInFlight = false` | 同じ | クラス。`saveInFlight` の行は除く |
| なし | 58 | 実行中の PUT を無効にする理由のコメント | L だけ | クラスに移す |
| 53–57 | 61–65 | `force` の片付けと `loadGeneration` | 同じ | クラス |
| 58–60 | 66–68 | GET と世代の確認 | 呼ぶ API が違う | `get` |
| 61 | 69 | `incoming` を作る | 違う（L は削除済みラベルを取り除く） | `fromResponse` |
| 62–63 | 70–71 | board・backlog の dirty | 同じ | クラス（`keys` で回す） |
| 64 | なし | `itemDirty` | H だけ | `keys` に `itemDetail` を入れる |
| 65 | 72 | `next` を複製 | 名前だけ | `clone` |
| 66–67 | 73–74 | dirty な項目は手元を残す | 名前だけ | `clonePart` |
| 68 | なし | `itemDetail` の同じ行 | H だけ | `keys` |
| 69–73, 77 | 75–80 | `confirmed` の board・backlog | 同じ | クラス |
| 74–76 | なし | `confirmed` の `itemDetail` | H だけ | `keys` |
| 78–81 | 81–84 | 値、`hydrated`、2 つの失敗の消去（順も同じ） | 名前だけ | クラス |
| 82–84 | 85–87 | 保存を予約する条件 | H は `itemDirty` が加わる | 「dirty な項目が 1 つでもある」にする |
| 85–91 | 88–94 | GET の失敗 | 文言だけ | クラス |
| 93–95 | 96–98 | `retryLoad` | 同じ | セッションに残す（`this.load` を通す） |
| 97–111 | 100–137 | `setHidden` / `setQuery`・`toggleStatus`・`toggleLabel` | 違う（操作） | セッションに残す。末尾の `afterLocalEdit(...)` は `this.sync.edited()` |
| なし | 139–174 | `pruneDeletedLabel`・`stripDeletedLabels`・`clear` | L だけ | L に残す。`confirmed` の書き換えは `sync.rewrite` |
| 113–118 | 176–181 | `afterLocalEdit` | 同じ（使わない引数の名前と型以外） | クラスの `edited`（引数なし） |
| 120–122 | 183–185 | `isDirty` | 比較の関数が違う | `partsEqual` |
| 124–134 | 187–197 | `bumpLoadGeneration`・`scheduleSave` | 同じ | クラス。`saveInFlight` の行は除く |
| 136–137 | 199–200 | `flushSave` の開始と `timer = undefined` | 同じ | クラス |
| 138 | 201–204 | 読み込み前の早期 return | 同じ（L はブロックとコメント） | クラス |
| 139–140 | 205–206 | 世代と `saveInFlight` | 同じ | クラス。`saveInFlight` の行は除く |
| 141–142 | 207–208 | 送る値の複製と PUT | 名前と API が違う | `clone`・`put` |
| 143–146 | 209–212 | PUT の成功の確認と印 | 同じ | クラス。`saveInFlight` の行は除く |
| 147 | 213 | `next` を作る | 違う（L はラベルを取り除く） | `fromResponse` |
| 148–151 | 214–217 | `confirmed`、値、`saveError` | 名前だけ | クラス |
| 152–157 | 218–223 | PUT の失敗 | 名前と文言だけ | クラス。`saveInFlight` の行は除く |
| 158–168 | 224–234 | 閉じ括弧と `clearTimer` | 同じ（H は末尾の改行がない） | クラス |

順序の違いはない。両方にある処理は同じ順で並んでいて、差は L だけ・H だけの行の挿入と、`itemDetail` の分だけである。`dirty` の判定は H が board → backlog → itemDetail、L が board → backlog で、判定は副作用がない。

違いのまとめは次のとおり。

- 外から渡すもの: 項目の名前の一覧、空の値、値と項目の複製、項目の比較、応答の整え方、GET と PUT、2 つの文言。
- 片方だけに残すもの: `LIST_FILTER_QUERY_MAX`、`deletedLabelIds`、`pruneDeletedLabel`、`stripDeletedLabels`、`clear`、画面の操作（`setHidden` / `setQuery`・`toggle*`）、`setHidden` の未知の id の早期 return。
- そろえて振る舞いを変えるものはない。H にはラベルの除去を足さず、L には未知の値の早期 return を足さない。

## 変えないこと

番号は「テスト」の表に対応する。

読み込み

1. `load` は、実行中の PUT の応答（成功・失敗）を、force かどうかに関係なく無効にする。
2. `load` の開始では、値・`loadError`・`saveError` を変えない。
3. force でない `load` は、保存待ちのタイマーを残す。取得中に発火すれば PUT し、そのあと届く GET の応答も受け付ける。
4. force の `load`（`retryLoad`）は、タイマーと保存待ちの印を消し、サーバーの値で上書きする。ただし開始時に保存待ちだった場合は、成功の 300 ms 後にそのサーバーの値を PUT する（保存待ちは片付けの前に控えるため）。印を消すことが効くのは、GET が失敗したときである。
5. 後から `load` が始まっていたら、古い GET の応答（成功・失敗）は何も変えない。
6. 読み込み済みのときの編集は、取得中の GET の応答（成功・失敗）を丸ごと捨てる。
7. 読み込み前の編集は、取得中の GET の応答を捨てない。編集した項目は手元を残し、ほかはサーバーの値にする。
8. 手元を残した項目は、確定済みの値も前のまま残す。ほかの項目の確定済みの値はサーバーの値にする。H の `itemDetail` も同じ。
9. GET の成功は、応答の複製を持ち、読み込み済みにして、`loadError` と `saveError` を消す。
10. GET の成功後に PUT を予約するのは、dirty な項目がある、`load` の開始時に `saveQueued` が立っていた、開始時にタイマーがあった、応答の時点で `saveQueued` が立っている、のいずれか。開始時の 2 つは force の `load` でも数える。どれでもなければ PUT しない。
11. GET の失敗は `loadError` を出すだけで、値・確定済みの値・`saveError`・保存待ちを変えない。

編集と保存

12. 読み込み前は PUT しない。保存待ちの印は残り、次の読み込みの成功後に送る。
13. 編集は、値の更新 → 読み込み済みなら世代を進める → タイマーを張り直す、の順。最後の編集から 300 ms 後に 1 回だけ PUT する。
14. PUT の実行中に編集したら、次の PUT を送る前でも、その応答（成功・失敗）は何も変えない。
15. 新しい PUT を送ったら、古い PUT の応答は何も変えない（編集も `load` も挟まない場合を含む）。
16. PUT の本文は、送る時点の値の複製。
17. PUT の成功は、応答（整えた後の複製）を確定済みの値と手元の値にし、`saveError` と保存待ちの印を消す。
18. PUT の失敗は、手元を確定済みの値の複製に戻し、保存待ちの印を消し、`errorMessage(error) || *_SAVE_FAILURE` を出す。予約済みのタイマーは取り消さない。
19. タイマーが発火したら、`timer` は空になる（次の `load` が保存待ちと数えない）。
20. GET と PUT の Observable が購読の中で同期に値や失敗を返しても、同じ結果になる。
21. 注入元の破棄で、タイマーを取り消し、実行中の GET と PUT の応答は何も変えない。要求の購読は解除しない。
22. ログアウトと主体の切り替えで、設定の状態を片付けない（今もどこからも片付けていない）。片付けの入口を新しく作らない。
23. H: カタログにない id の `setHidden` は、値を変えず、世代を進めず、PUT もしない。
24. L: 削除したラベルは、手元・確定済み・GET の応答・PUT の応答のすべてから除く。`pruneDeletedLabel` は PUT せず、世代も進めない。
25. L: 検索の文字列は 200 文字（コードポイント）に切り詰めてから値に入れる。
26. 公開している名前と型、signal の同一性（1 つのセッションに 1 つで、外からの `set` が保存に反映する）、`providedIn: 'root'`、`api` → `destroyRef` の順の注入と、値 → `loadError` → `saveError` の順の signal の作成、それに続く `confirmed` の代入。

使う側が触っている名前は次のとおり。どれも変えない。

| 名前 | 使う側 |
| --- | --- |
| `HeaderMenuSession.load` | `app.ts`、`login.ts`（`{ force: true }`）。`login.spec.ts`・`google-button.spec.ts` は `{ load }` だけの代わりを渡す |
| `HeaderMenuSession.pagePrefs`・`setHidden` | `header-menu.component.ts` |
| `HeaderMenuSession.loadError`・`saveError`・`retryLoad` | `header-menu.component.html` |
| `HeaderMenuSession.prefs` | セッションの外に使用はない（公開のまま残す） |
| `HEADER_MENU_LOAD_FAILURE` | `header-menu-session.spec.ts` |
| `ListFilterSession.load` | `board.ts`、`backlog.ts`、`list-filter-bar.spec.ts` |
| `ListFilterSession.filter` | `board.ts`、`backlog.ts`、`list-filter-bar.ts`、`list-filter-bar.html`、各スペック |
| `ListFilterSession.filters` | `labels-session.spec.ts`（`filters.set`） |
| `ListFilterSession.setQuery`・`toggleStatus`・`toggleLabel`・`clear` | `list-filter-bar.ts`・`.html`、`board.spec.ts`、`backlog.spec.ts` |
| `ListFilterSession.loadError`・`saveError`・`retryLoad` | `list-filter-bar.html` |
| `ListFilterSession.pruneDeletedLabel` | `labels-session.ts` |
| `LIST_FILTER_LOAD_FAILURE` | `list-filter-session.spec.ts` |
| `HEADER_MENU_SAVE_FAILURE`・`LIST_FILTER_SAVE_FAILURE`・`LIST_FILTER_QUERY_MAX` | 定義したファイルの外に使用はない（export のまま残す） |

スペックに、置き換えで移す private の名前（`confirmed` や世代など）を参照しているものはない。

## 変わること（決めたこと）

観測できる振る舞いの変化はない。内部の形は次のように変わる。

1. 同期の処理は、新しいクラス `WorkspaceSettingSync` に置く。セッションは `private readonly sync` として持ち、`prefs` / `filters`、`loadError`、`saveError` はその別名にする（card387 の `ProjectRecordList` と同じ形）。signal はクラスが 1 回だけ作る。
2. `confirmed`、世代、タイマー、印は、セッションのフィールドではなくクラスのフィールドになる。どれも private。
3. GET の成功の `confirmed` は、応答を複製してから dirty な項目だけを前の確定済みの値で上書きして作る。今は項目ごとに三項演算子で組んでいる。複製は純粋な関数で、`next` と `confirmed` が配列を共有しないことは変わらない。dirty の判定は、今と同じく `confirmed` を差し替える前にすべて済ませる。
4. `afterLocalEdit` の使われていない引数はなくなる。
5. `saveInFlight` はなくなる。代入（初期化子と 6 か所）だけがあって読む場所がないので、観測できる差はない。世代・タイマー・判定の順は変わらない。
6. 世代と印のフィールド（`loadGeneration`・`saveGeneration`・`saveQueued`・`hydrated`）の初期化子は、クラスのコンストラクタ本体より先に走るので、signal の作成より前に初期化される（今は後）。定数の代入だけなので、順は観測できない。

## 新しい関数・ファイル

`frontend/src/app/workspace-setting-sync.ts`。`@Injectable` は付けない。

```ts
export type WorkspaceSettingSyncDeps<K extends string, P, T extends Record<K, P>, R> = {
  destroyRef: DestroyRef;
  /** 手元の編集を項目ごとに残すときの、項目の名前。 */
  keys: readonly K[];
  empty: () => T;
  clone: (value: T) => T;
  clonePart: (part: P) => P;
  partsEqual: (a: P, b: P) => boolean;
  /** GET と PUT の応答を、手元で持つ複製にする。 */
  fromResponse: (res: R) => T;
  get: () => Observable<R>;
  put: (body: T) => Observable<R>;
  loadFailure: string;
  saveFailure: string;
};

export class WorkspaceSettingSync<K extends string, P, T extends Record<K, P>, R> {
  readonly value: WritableSignal<T>;
  readonly loadError: WritableSignal<string>;
  readonly saveError: WritableSignal<string>;
  constructor(deps: WorkspaceSettingSyncDeps<K, P, T, R>);
  load(options?: { force?: boolean }): void;
  /** `value` を書き換えた後に呼ぶ。 */
  edited(): void;
  /** 確定済みの値と手元の値の両方に同じ変換をかける。編集とは数えない。 */
  rewrite(change: (value: T) => T): void;
}
```

実装で決めておくことは次のとおり。

- `value`・`loadError`・`saveError`・`confirmed` は、今と同じ順でコンストラクタの中で代入する。世代と印のフィールドは初期化子のままでよい（「変わること」6）。`empty` は `value` 用と `confirmed` 用に 2 回呼ぶ。コンストラクタの引数プロパティ `deps` をフィールドの初期化子で即時に読むと型検査が通らない（TS2729）ので、`value` は初期化子にできない。
- `onDestroy` の登録はコンストラクタで行う。
- `rewrite` は `confirmed = change(confirmed)` のあとに `value.update(change)`。
- 型引数 `T` の項目への代入は、`(next as Record<K, P>)[key] = ...` の形にする。
- `get`・`put` は `() => this.api.headerMenu()` の形の矢印関数で渡し、`Api` のメソッドは呼ぶ時点で読む。`Api` を代わりのオブジェクトにしたスペックは、使わないメソッドを持たない。

セッション側の形（L の例）。型引数は明示する。

```ts
private readonly sync = new WorkspaceSettingSync<
  ListFilterView, ListFilter, WorkspaceListFilters, WorkspaceListFiltersInput
>({
  destroyRef: this.destroyRef,
  keys: ['board', 'backlog'],
  empty: emptyWorkspaceListFilters,
  clone: cloneWorkspaceListFilters,
  clonePart: cloneListFilter,
  partsEqual: listFiltersEqual,
  fromResponse: (res) => this.stripDeletedLabels(cloneWorkspaceListFilters(res)),
  get: () => this.api.listFilter(),
  put: (body) => this.api.putListFilter(body),
  loadFailure: LIST_FILTER_LOAD_FAILURE,
  saveFailure: LIST_FILTER_SAVE_FAILURE,
});
readonly filters = this.sync.value;
```

H は型引数が `PageKind, HeaderMenuPagePrefs, WorkspaceHeaderMenu, WorkspaceHeaderMenu`、`keys` が `['board', 'backlog', 'itemDetail']`、`clone` と `fromResponse` がどちらも `cloneWorkspaceHeaderMenu`。

## 置き換える場所

| ファイル | 対象 | 置き換え後 |
| --- | --- | --- |
| `header-menu-session.ts`・`list-filter-session.ts` | `prefs` / `filters`、`loadError`、`saveError` | `sync` の別名 |
| 同 | `confirmed`、`loadGeneration`、`saveGeneration`、`timer`、`saveInFlight`、`saveQueued`、`hydrated`、コンストラクタ、`SAVE_DEBOUNCE_MS` | 削除 |
| 同 | `load` の中身 | `this.sync.load(options)` の 1 行 |
| 同 | `afterLocalEdit`、`isDirty`、`bumpLoadGeneration`、`scheduleSave`、`flushSave`、`clearTimer` | 削除。呼び出しは `this.sync.edited()` |
| `header-menu-session.ts` | `setHidden` | 末尾だけ `this.sync.edited()` |
| `list-filter-session.ts` | `setQuery`・`toggleStatus`・`toggleLabel`・`clear` | 末尾だけ `this.sync.edited()` |
| `list-filter-session.ts` | `pruneDeletedLabel` | `deletedLabelIds.add` のあと `this.sync.rewrite(...)`（2 項目から `labelIds` を除く 1 つの変換） |
| `README.md` の構成 | `project-record-list.ts` の近く | `workspace-setting-sync.ts`（ヘッダーメニューと一覧の絞り込みの設定の読み込みと保存）の 1 行を足す |

## 触らない場所と理由

同じ形の同期処理がほかにないかを、`setTimeout`・`debounceTime`・`confirmed`・世代のフィールドで探した。「読み込み → 項目ごとのまとめ → 待ってから全体を保存 → 失敗で戻す」を持つのはこの 2 ファイルだけである。

| 対象 | 入れない理由 |
| --- | --- |
| `item-autosave.ts` | 1 件のアイテムをフォームの項目ごとに PATCH する。読み込みは持たず、最大待ち時間、IME、再試行、待機者がある |
| `item-solution.ts` | 1 つの文字列の自動保存。`debounceTime` と画面を離れるときの保存待ちを持つ |
| `settings.ts` の AI の上限、`weekly-report.ts` | ボタンで保存し、手元と読み込みをまとめない |
| `board-mobile-settings.ts` などのボードの設定 | 楽観的に 1 回 PATCH する。待ち時間と読み込みを持たない |
| `item-title-lookup.ts`、`item-search.ts`、コピー表示のタイマー | 保存をしない |
| `labels-session.ts` などの各セッション | 読み込みの世代だけが同じで、下書きと自動保存がない |

ほかに次は変えない。

- `list-filter.ts`・`header-menu.ts` の複製と比較の関数、`api-workspace.ts`、`api-error.ts`。
- `auth-session.ts`（変えないこと 22）。
- 2 つのセッションの画面の操作: 値の形が違う（L-309）。

## テスト

`header-menu-session.spec.ts` と `list-filter-session.spec.ts` は変えずに通す。`labels-session.spec.ts`・`list-filter-bar.spec.ts`・`board.spec.ts`・`backlog.spec.ts`・`header-menu.component.spec.ts` も変えない。

今のスペックでは固定できていない点が多い。たとえば、読み込み済みのときの編集で取得中の GET を捨てる世代の更新は、消しても通る（`ignores stale GET after local edits` は読み込み前の状態で、dirty の判定だけで値が残る）。

置き換える前に `frontend/src/app/workspace-setting-sync.spec.ts` を足し、今のコードで通ることを確かめる（L-296）。

- クラスは直接使わず、2 つのセッションの公開の操作だけを使う。置き換えの前後で同じスペックが通る。
- `describe.each` で両セッションを回し、片方だけの項目は別の `describe` に書く。
- `Api` は代わりのオブジェクトにし、要求ごとに別の `Subject` を返す（L-1849）。20 は `of` と `throwError` を返す。
- タイマーは `vi.useFakeTimers()`。

表の「既存」は、両スペックの対応するテストを指す。

| 番号 | 既存 | 足すテスト（作る状態と確かめること） |
| --- | --- | --- |
| 1 | なし | 読み込み済みで編集して PUT を保留 → `load` → 古い PUT を成功、別のケースで失敗。値と `saveError` が変わらない。`retryLoad`（force）でも同じで、古い PUT の応答は値を変えず、GET の応答のあとにもう 1 回 PUT が出る |
| 2 | なし | 保存の失敗と読み込みの失敗を出してから `load`。応答前は 2 つの文言と値がそのまま |
| 3 | なし | 編集して 100 ms で `load`、300 ms で PUT が出る。そのあと GET の応答が反映する |
| 4 | `retryLoad forces GET even when dirty`（値だけ。実タイマーで、応答後の PUT は見ていない） | 保存待ちがある状態（読み込み済みでタイマーがある場合と、読み込み前にタイマーが発火した後の場合）で `retryLoad`。応答の前は 300 ms 進めても PUT がない。応答のあと 299 ms では PUT がなく、300 ms でサーバーの値の PUT が 1 回出る。さらに、読み込み前に編集して元に戻し 300 ms → `retryLoad` が失敗 → `load` が成功 → PUT がない。PUT の実行中に `retryLoad` すると、GET の応答のあとに PUT が出る（送った後も、応答が来るまで保存待ちの印が立っている） |
| 5 | なし | `load` を 2 回。新しい方を先に成功させ、古い方を成功、別のケースで失敗。値と `loadError` が変わらない |
| 6 | なし | 読み込み → 2 回目の GET を保留 → board を編集 → 応答。backlog がサーバーの新しい値にならない。失敗では `loadError` が出ない |
| 7 | `keeps dirty board draft when reloading`、`keeps board dirty draft when backlog loads`、`ignores stale GET after ... edits` | 読み込み前に、`load` の後で編集。backlog はサーバーの値になる |
| 8 | なし | 読み込み → board を編集 → `load` → backlog を変えた応答 → PUT を失敗させる。board は前の確定済みの値、backlog は新しいサーバーの値。H は `itemDetail` を編集した場合も見る |
| 9 | `loads all ...`、`does not PUT before ...` | 保存の失敗と読み込みの失敗を出してから成功させ、2 つが消える。成功後に応答のオブジェクトの配列を書き換えても値が変わらない |
| 10 | `does not auto-PUT on load`、`does not drop pending debounce PUT ...` | 4 つの条件を 1 つずつ単独で真にする。(dirty) 読み込み → 編集 → `retryLoad` が失敗（手元は違うまま、保存待ちは消える）→ `load` が成功 → PUT。(開始時の `saveQueued`) 4 の読み込み前の場合。(開始時のタイマー) 読み込み → 編集 → `load` → 300 ms で PUT1（保留）→ GET の応答でタイマーが張られる → PUT1 を成功（印だけが下りる）→ `load` → 300 ms で PUT2 を成功 → GET の応答で PUT3 が出る。(応答時の `saveQueued`) `load` → 編集して元に戻す → 300 ms 進めてから応答 → PUT |
| 11 | `sets loadError on GET failure` | 値と保存の失敗の文言がある状態で失敗させ、`loadError` だけが変わる。読み込み前に編集して元に戻し 300 ms → `load` が失敗 → 次の `load` が成功すると PUT が出る（失敗は保存待ちを残す）。読み込み → `load` が失敗 → 編集 → PUT を失敗させると、読み込んだ値に戻る（失敗は確定済みの値を変えない） |
| 12 | `does not PUT before hydrate`（L は本文まで） | 9・10(a) で足りる。H で、そのあとの読み込みで編集を含む PUT が出ることを足す |
| 13 | `debounces PUT with ...` | 編集 → 200 ms → 編集。さらに 299 ms では PUT がなく、1 ms で 1 回だけ出る。画面の操作（`setHidden` の隠す・表示する、`setQuery`、`toggleStatus`、`toggleLabel`、`clear`）のそれぞれで、300 ms 後に変わった値の PUT が 1 回出る |
| 14 | `in-flight PUT does not rewind ...`（次の PUT を送った後だけ） | PUT を保留して編集し、300 ms 経つ前に成功、別のケースで失敗。値と `saveError` が変わらない |
| 15 | なし | 編集 → `load`（保留）→ 300 ms で PUT1 → GET の応答 → 300 ms で PUT2 → PUT1 を成功させても値が変わらない |
| 16 | `debounces PUT with ...`（本文） | 本文が値と同じ内容で、同じオブジェクトではない |
| 17 | なし | 送った値と違う内容で成功させ、値が応答になる。次の保存の失敗で応答の値に戻る。成功のあとの `load` は PUT しない。失敗の文言がある状態からの成功で `saveError` が消える |
| 18 | `PUT failure reverts ...` | サーバーの文言があればそれ、なければ「通信に失敗しました。接続を確認して再試行してください。」になる。失敗のあとの `load` は PUT しない。予約済みのタイマー: 読み込み → 編集 → `load` → 300 ms で PUT1 → GET の応答でタイマーが張られる → PUT1 を失敗 → 値が確定済みになり、300 ms 後にその値の PUT が出る |
| 19 | なし | 17 の「成功のあとの `load` は PUT しない」で足りる |
| 20 | なし | GET が同期に成功・失敗、PUT が同期に成功・失敗する代わりで、値・文言・次の `load` が PUT しないことを見る |
| 21 | なし | タイマーがある状態で `TestBed.resetTestingModule()` し、300 ms 後に PUT がない。GET と PUT が両方とも有効なまま実行中の状態（編集 → `load` → 300 ms で PUT）で破棄し、成功、別のケースで失敗を返しても値と 2 つの文言が変わらない。`Subject.observed` は真のまま |
| 22 | なし | テストは足さない。`auth-session.ts` に差分がないことと、セッションに片付けの公開メソッドが増えていないことを差分で確かめる |
| 23 | なし | 読み込み後、GET を保留して未知の id で `setHidden`。値が同じオブジェクトのままで、GET の応答が反映し、PUT が出ない |
| 24 | `toggles labelIds and prunes ...`、`does not resurrect ...` | (保存の世代) PUT を保留 → `pruneDeletedLabel` → その PUT を失敗させる → `saveError` が出て、戻した値にラベルがない（prune の後に新しい PUT は送らない）。(読み込みの世代) 読み込み済みで GET を保留 → `pruneDeletedLabel` → 応答の内容が反映し、ラベルは除かれる |
| 25 | `clips query to 200 characters` | なし |
| 26 | 既存の全スペックと `npm run build` | 値の signal を外から `set` して編集し、PUT の本文に反映する |

足したテストは、守っている行を 1 つ消すか移すと落ちることを確かめる。早期 return は、行を return の前へ移す変異も試す（`setHidden` の `edited()` を未知の id の return の前へ）。`flushSave` の `timer = undefined` は、行を消す変異で 17 と 18 が落ちる。

次は外から観測できないので、テストを足さない。

- 世代と印の初期化子と signal の作成の順: 定数の代入だけである。
- GET の応答の複製の片方を消すこと: `fromResponse` の複製と `clone(incoming)` の二重なので、9 の「応答を書き換えても値が変わらない」は片方だけでは落ちない。
- `flushSave` の `timer = undefined` を読み込み前の return の後ろへ移すこと: 残るのは発火済みのタイマーの id だけで、読み込み前にタイマーを張ったなら `saveQueued` も真なので、保存待ちの判定は変わらない。
- `*_SAVE_FAILURE` の右辺: 到達しない。
- GET の成功の中の、値・読み込み済み・文言の消去の順: 同期の代入だけで、間に処理が走らない。

## 気をつける知見

- L-296: 置き換える前にテストを足し、「変えないこと」の 1 項目ずつに対応させる。
- L-7767: 移すコードは、分岐・比較・呼び出し・判定の順を変えない。
- L-040・L-037: 古い応答は世代で捨てる。世代を進める場所を減らさない。
- L-1332: デバウンスの保存は、待っている編集を消す経路と、発火時に値を読む時点を変えない。
- L-1849: 古い応答のテストは要求ごとに分け、新しい要求を先に扱う。
- L-309・L-7600: 条件の違う操作はまとめず、セッションに残す。

## 範囲外

今の振る舞いで気になる点。直すなら別のカードにする。

- `retryLoad` の開始時に保存待ちがあると、編集を捨ててサーバーの値を取ったあと、その値をそのまま PUT する。
- ログアウトや別のユーザーでのログインで、下書き・確定済みの値・読み込み済みの印・予約済みのタイマーが残る。一覧の絞り込みは force でない `load` を使うので、前の主体の未保存の編集が次の読み込みで残りうる。
- `HEADER_MENU_SAVE_FAILURE` と `LIST_FILTER_SAVE_FAILURE` が画面に出ない。
- 保存の失敗のとき、予約済みのタイマーがあると、戻した値をもう一度 PUT する。
