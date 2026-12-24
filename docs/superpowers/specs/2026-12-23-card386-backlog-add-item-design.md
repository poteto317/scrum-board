# バックログの「アイテムを追加」をボードと共通にする 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/386?project=1

## 目的

バックログが手書きしている追加フォームを `AddItemPanel` に置き換え、ボードとバックログで重複している作成の処理と、コピー・コマンドのメニューの配線を 1 か所にする。振る舞いは変えない。

カードの記述は今のコードとおおむね合っている。補足は次のとおり。

- HTML の違いは 3 つの id（と `label` の `for`）だけで、束縛も文言も同じ。
- ボードの `close()` は列の追加ダイアログも閉じ、`formError` は列の追加と共用している。
- `addItem` の違いには、ボードの `normalizeItem` と、閉じた直後の高さの計測も含まれる。
- `HostListener` はクラスのメンバーにしか付けられないので、1 つの関数にはまとめられない。
- コマンドのメニューを閉じる場面は、バックログの方が多い（下の表）。

## 変えないこと

- 画面の見た目、DOM の id、エラー文言、API に送る内容。
- コンポーネントの公開している名前（`itemForm`、`newItemLabelIds`、`createPending`、`formError`、`commandMenu`、`openCommandItemId`、`copyItemLink`、`openItem`、`addItem` などすべて）。
- ガードの条件と評価の順。
- 成功したときの順序（一覧とキャッシュへ反映 → ラベルと添付の控えを消す → ダイアログを閉じる → ボードはカードの高さの計測 → アップロードの開始）。そのあとで `saving` を戻し、フォームを有効にする。
- 画面を離れたあとに作成の応答が返っても、反映とアップロードを行うこと。作成の購読に `takeUntilDestroyed` は付けない。

## ボードとバックログの差

| 項目 | ボード | バックログ | 判断と扱い |
| --- | --- | --- | --- |
| `openItem` のガード | `loading`・`reordering`・`switching` | 左に加えて `saving`・`error`・列が 0 件 | 揃えると振る舞いが変わる。呼び出し側に残す |
| `addItem` の追加のガード | `reordering`・`switching` | `switching` だけ | 同上。引数 `blocked` にする |
| 列の取得元 | `data().columns` | `columns()` | どちらも表示中のプロジェクトの列（意図した差）。引数 `columns` |
| 成功時の反映 | `normalizeItem` して `data`、`rememberBoardCache` | 応答をそのまま `items`、`rememberBacklogCache`（ディープリンク中は書かない） | 画面ごとの持ち物。引数 `created` |
| 閉じたあと | 高さの計測 | なし | 引数 `afterClose` |
| エラーの表示 | `formError`（列の追加と共用） | `formError` | 同じ。信号はコンポーネントが持ち、クラスに渡す |
| 添付の失敗の帯 | `createAttachError` | 同じ | 同じ。クラスが持つ |
| フォーカス | `autofocus` と native dialog の復帰 | 同じ | 同じ。並べ替え後のフォーカス移動は追加と無関係なので触らない |
| `close()` | `saving` でなければ閉じる（列の追加も閉じる） | `saving` でなければ閉じる | コンポーネントに残す |
| 破棄の後始末 | 追加の処理の後始末はない。メニューは閉じない | メニューを閉じる | 呼び出し側に残す |
| 切り替え中・後の応答 | 送信は `switching` で止まる。送信後に切り替わると、今の一覧に足して今のプロジェクトのキャッシュに書く | 同じ | 同じ。今のまま（範囲外） |
| メニューを閉じる場面 | `HostListener`、`.board-scroll` のスクロール | 左に相当するものに加えて、再読み込み、切り替え、行が消えたとき、破棄 | 呼び出し側に残す |
| `HostListener` の条件 | `document:click`、Escape、`window` の resize と scroll | 同じ | クラスに残す |
| フォームの CSS | `styles.css` だけ | 同じ | 下の「見た目」 |

## 変わること（決めたこと）

1. **`AddItemPanel` に `idPrefix` を足し、バックログでも使う。** ボードは `''`、バックログは `'backlog-'` を渡す。`idPrefix` は必須にする。今は既定値がある `error`・`titleErrorArmed`・`pendingHint`・`pendingBusy` も必須にする。束縛を忘れるとビルドで分かる（L-7797）。
2. **作成の状態と処理は、新しいクラス `AddItemDraft` に置く。** コンポーネントは `addDraft` として持ち、今の公開している名前はその別名か、1 行で委譲するメソッドにする。
3. **コピーとコマンドのメニューの生成は、関数 `createItemCopyActions` にする。** 使わなくなる `private` のフィールド（`appOrigin`、`copyStatus`、`linkCopy`、`commandCopy`）は消す。
4. **バックログの DOM は、`app-add-item-panel` の要素が 1 つ増える。** `display: contents` なので見た目は変わらない。
5. **テンプレートの選択の要素（`app-item-template-create-panel`）の静的な属性 `selectid` が、DOM から消える（両画面）。** 束縛にすると属性として出ない。id ではなく、CSS もテストも参照しないので、見た目の比較では外す。

## 新しい関数・ファイル

`frontend/src/app/add-item-draft.ts`

```ts
export type AddItemDraftDeps = {
  api: Api;
  projectSession: ProjectSession;
  itemTemplates: ItemTemplatesCreateSession;
  saving: WritableSignal<boolean>;
  formError: WritableSignal<string>;
};

export type AddItemSubmit = {
  /** 画面ごとの追加のガード。 */
  blocked: () => boolean;
  columns: () => Column[];
  /** 一覧とキャッシュへ反映し、添付のアップロード先に使うアイテムを返す。 */
  created: (card: Item) => Item;
  closeDialog: () => void;
  afterClose?: () => void;
};

export class AddItemDraft {
  constructor(deps: AddItemDraftDeps);
  readonly form: FormGroup<{ title: FormControl<string>; description: FormControl<string> }>;
  readonly titleErrorArmed: WritableSignal<boolean>;
  readonly labelIds: WritableSignal<number[]>;
  readonly pending: CreateItemPendingAttachments;
  readonly attachError: WritableSignal<string>;
  reset(): void; // openItem のガードより後ろ、modal.set より前の処理
  paste(event: ClipboardEvent): void;
  selectFiles(event: Event): void;
  removeFile(index: number): void;
  submit(options: AddItemSubmit): void;
}
```

`frontend/src/app/item-copy-actions.ts`

```ts
export function createItemCopyActions(deps: {
  api: Api;
  appOrigin: AppOrigin;
  destroyRef: DestroyRef;
  zone: NgZone;
  injector: Injector;
}): {
  copyLinkAnnouncement: Signal<string>;
  copyCommandAnnouncement: Signal<string>;
  copyFeedback: Signal<string>;
  copyFeedbackKind: Signal<CopyFeedbackKind | ''>;
  commandMenu: CommandMenu;
  copyItemLink(number: number, projectId?: number): Promise<void>;
};
```

`AddItemPanel`: `readonly idPrefix = input.required<string>();`。テンプレートは `[selectId]="idPrefix() + 'item-template'"`、`[id]="idPrefix() + 'card-title'"`、`[attr.for]="idPrefix() + 'card-title'"`（説明も同じ形）。クラスのコメントは、ボードとバックログの両方が使う内容に直す。

## 置き換える場所

| ファイル | 対象 | 置き換え後 |
| --- | --- | --- |
| `board.ts`・`backlog.ts` | `newItemLabelIds`、`createPending`、`createAttachError`、`itemForm`、`titleErrorArmed` | `addDraft` の別名（`pendingFiles` などは今のまま `createPending` から取る） |
| 同 | `openItem` のガードより後ろ | `addDraft.reset()` と `modal.set('item')` |
| 同 | `onCreateDescriptionPaste`、`onCreateAttachmentSelected`、`removeCreatePendingAt` | `addDraft` への委譲 |
| 同 | `addItem` | `addDraft.submit({...})` |
| 同 | コピーとメニューのフィールド、`copyItemLink` | `createItemCopyActions` の結果 |
| `backlog.html` | ダイアログの中のテンプレートの選択と `<form>` | `<app-add-item-panel>`（束縛は `board.html` と同じで、`idPrefix="backlog-"`） |
| `board.html` | `<app-add-item-panel>` | `idPrefix=""` を足す |
| `backlog.ts` の `imports` | `ReactiveFormsModule`、`LabelPicker`、`ItemTemplateCreatePanel` | `AddItemPanel` |

`addDraft` は、`saving` と `formError` の宣言より後ろ、別名のフィールドより前に置く（フィールドの初期化の順）。

## 触らない場所と理由

- `close()`: ボードでは列の追加と共用で、中身はコンポーネントの `modal` の操作（L-7600）。
- `openItem` のガード、`onItemTemplateApplied`、`dismissCreateAttachError`: 画面で条件が違うか、移しても 1 行の委譲が残るだけ（L-309）。
- `HostListener`: 基底クラスやディレクティブにするのも、`addEventListener` に変えるのも、数行の重複に見合わない。後者は変更検知の動きも変わる。
- ダイアログの外枠（`dialog`・見出し・×）: id と中身が違う（ボードは列の追加も出す）。
- 2 つの HTML に並ぶ `<app-add-item-panel>` の束縛: `draft` を丸ごと渡せば短くなるが、パネルが状態の持ち主に依存するので、今の入力と出力のままにする。
- `CreateItemPendingAttachments`、`CommandMenu`、`CopyLinkFeedback` などの既存の部品: そのまま使う。

## 見た目

`board.css` と `backlog.css` には、フォームの中の要素とクラスに当たる規則が無い。見た目は `styles.css` で決まり、部品に移してもカプセル化の影響は受けない。

念のため、`scratchpad/c385/` の道具を `scratchpad/c386/` に写して、変更の前後で全要素の計算値と位置を比べる。

- 画面はボードとバックログ。幅は 1280px と 375px。
- 状態は、開いた直後、空で送信（タイトルのエラー）、添付を 1 件選んだあと、作成の失敗（固定の応答に無い `POST /api/items` は 404 になる）。
- 要素のパスは「タグ:兄弟の中の順番」でできている。`app-add-item-panel` の子は、その要素の位置に並んでいるものとして順番を数え、その要素自体は比較から外す（段を飛ばすだけでは、後ろの兄弟の順番がずれる）。
- 開いた直後の `document.activeElement` の id も前後で比べる。
- 入力欄とボタンの hover・focus・focus-visible も比べる。差は 1 つも許さない。

## テスト

既存のスペックで固定できている振る舞い:

- 作成で送る内容と Todo 列が無いとき（`board.spec.ts`、`backlog.spec.ts`）
- タイトルのエラーを出す時点（`add-item-validation-timing.spec.ts`、両画面）
- ラベル、添付の受け付けと削除、作成後のアップロードと失敗の帯（両画面のスペック）
- フォームの DOM の配線（`board-split-wiring.spec.ts`。ボードだけ）
- コピーとコマンドのメニュー（両画面のスペック）

変更の前に足すテスト（今のコードで通ることを確かめる。L-296）:

1. `board-split-wiring.spec.ts` のアイテムのフォームのケースを、両画面で回す。作成の失敗の表示、追加中の表示、添付の読み込み中の無効化とヒント、貼り付け・選択・削除、テンプレートの反映、ラベルの送信と再読み込みを含む。
2. 両画面で、3 つの id と `label` の `for` が対応している。
3. 両画面で、保存中は × と `close()` で閉じない。
4. 両画面で、作成の成功後に一覧・`ProjectBoardCache`・ダイアログが更新される。
5. ボードで、高さの計測が呼ばれる時点でダイアログは閉じていて、アップロードはまだ始まっていない。
6. 両画面で、作成の応答の前に画面を破棄しても、添付がアップロードされる。
7. 両画面の `addItem` が、追加のガードの条件で API を呼ばない（バックログは `reordering` では止まらない）。
8. 両画面で、開き直すと、前のエラーの文言・選んでいたテンプレート・入力・ラベル・添付の控えが消えている。
9. 両画面で、文字だけの貼り付けは止めない（`preventDefault` しない）、ファイルを選んだあと入力欄の値が空に戻る（同じファイルを選び直せる）、保存中は貼り付けと選択を受け付けない。
10. 両画面で、作成の成功後にラベルと添付の控えが空になり、アップロードを始める時点では `saving` がまだ真で、そのあとで `saving` が戻りフォームが有効になる。

足したテストは、束縛を 1 つ消す、順序を入れ替える、などで落ちることを確かめる。`createItemCopyActions` は両画面のスペックで通るので、単体のスペックは足さない。

## 気をつける知見

- L-296: 置き換える前にテストを足す。
- L-7797: 切り出した部品の入力の束縛漏れ。必須の入力にする。
- L-7796: `saving` は信号のまま渡し、送信のガードは呼んだ時点の値を読む。
- L-309・L-7600: 条件の違うものは、まとめずに呼び出し側に残す。
- L-1610: 添付の失敗は、作成の失敗と分けて帯に出す。
- L-7935: 画面を破棄したあとに返る作成の応答の扱い（テスト 6）。
- L-1216: 破棄のあとに完了する処理は URL を読まないので、今のまま続ける。

## 範囲外

- 作成の応答の前にプロジェクトが切り替わると、今のプロジェクトのキャッシュに前のプロジェクトのアイテムが混ざる（表示では `itemsForActiveProject` で除かれる）。両画面の今の動きで、直すなら別のカードにする。
- `openItem` と `addItem` のガードを画面の間で揃えること。
