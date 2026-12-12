# board.ts からコマンドメニュー・列ドラッグ・追加フォームを切り出す（カード #326）

## 目的

`frontend/src/app/board.ts`（約 1,400 行）から 3 つのまとまりを切り出す。コマンドメニューの処理は 1 か所にする。画面の動き、見た目、DOM のクラス名と role は変えない。

## 決めたこと

### 1. コマンドメニュー

- `command-menu.ts`（新規）:
  - `commandMenuPosition(rect, viewport)`: ボタンの矩形と画面の大きさから、`position: fixed` のスタイルを返す純粋関数（今の `fixedCommandMenuStyle` と同じ式）。
  - `class CommandMenu`: 開いている行の ID、テンプレート、エラー、読み込み中、スタイルの signal と、`toggle`・`copy`・`close`。`board.ts` と `backlog.ts` の同じ内容の実装を移す。クリックの操作の中で `ClipboardItem` を書く順序、世代番号で古い結果を捨てる条件は変えない。依存（`Api`・`AppOrigin`・`CopyCommandFeedback`・`NgZone`・`Injector`）はコンストラクターで受け取る。
  - 閉じる条件も `command-menu.ts` に置く。`isInsideCommandMenu(target)`（`.copy-command` の内側か）、`closeOnOutsideClick(target)`、`closeIfOpen()`。各画面の `HostListener` は呼び出しの 1 行にする。`item-detail` も `isInsideCommandMenu` を使う。
  - `item-detail` の複写（閉じる → origin の解決 → `copyResolved`）は残す。世代番号と読み込みの状態を持たない 4 行で、`CommandMenu` に寄せると使わない状態を持つことになる。
- `command-menu-list.ts`（新規、`app-command-menu-list`）: メニューの `<ul>` の表示だけ。入力は `templates`・`loading`・`error`・`menuStyle`・`fixed`、出力は `picked`（テンプレートとクリックのイベント）。`board`・`backlog`・`item-detail` の 3 画面で使う。
  - 今 3 つの CSS にある `.copy-command-menu`・`.copy-command-empty` の規則はこのコンポーネントの CSS に移す。`board`・`backlog` の `position: fixed` の上書きは `fixed` の入力でクラスを付けて当てる。ホスト要素は `display: contents`。`changeDetection` は周りに合わせて `Eager`。
- `board`・`backlog` の `HostListener`（外側のクリック、Escape、resize、scroll）はコンポーネントに残す。今 `closeCommandMenu` を呼んでいる場所はすべて `CommandMenu.close` に置き換える（`backlog` の読み込み・プロジェクト切り替え・破棄、「行が一覧から消えたら閉じる」effect を含む）。
  resize と scroll の「開いていなければ何もしない」判定は残し、外側のクリックと Escape は今と同じく無条件に閉じる（書き込み中の世代を scroll で進めない）。
- `backlog` は、既存の spec が読む `openCommandItemId` を `CommandMenu` の signal の別名として残す。
- `item-detail` は、読み込み済みのテンプレートを使う開閉の条件が違うので、`toggle` の処理は残し、表示だけを共通化する。

### 2. 列ドラッグ

- `column-drag.directive.ts`（新規、`appColumnDrag`）: 列の並ぶスクロール要素に付ける。`dragover`・`dragleave`・`drop` を受け、列の見出しからは `start`・`end`・`keydown` を呼ぶ。挿入位置の計算と横の自動スクロールを持つ。
- ドラッグ中の列 ID と挿入位置の signal は `Board` が持ったまま入力で渡す（テンプレートと既存のテストが読む）。
- 並べ替えの確定は出力 `moved`（`fromIndex`・`toIndex`・`focusColumnId`）で `Board` に返し、保存・巻き戻し・読み上げ・フォーカスは `Board.applyReorder` に残す。

### 3. 追加フォーム

`item-template-create-panel.ts` と同じく、状態は親が持ち、表示を子にする。

- `add-column-panel.ts`・`add-item-panel.ts`（新規）: モーダル内のフォームの表示。`add-item-panel` は、テンプレートの選択とその後ろの `<form>` を今の兄弟の並びのまま持つ。
  `FormGroup`・エラーなどは入力で受ける。`add-item-panel` の保存中は `Board.saving` の `WritableSignal` を受け、そのまま `app-item-template-create-panel` に渡す。
  2 つのパネルは、signal でないフォームの状態を読むので `changeDetection: Eager` にする。送信・テンプレートの適用・貼り付け・添付の選択と削除・ラベルの変更は出力で返す。ラベルの一覧・読み込み中・エラー・再読み込みは、`add-item-panel` が `ItemTemplateCreatePanel` と同じく `LabelsSession`（ルートのサービス）を注入して使う。ホスト要素は `display: contents`。
- フォームの定義と `addColumn`・`addItem` などの処理は `Board` に残す（既存のテストが呼ぶ）。

## テスト

1. 変更前の `npm test`（172 ファイル 2188 件）が緑であることを基準にする。
2. 分ける前に `board-split-wiring.spec.ts` を足して緑にする。`Board` の DOM を操作して、列フォームの送信、説明欄への貼り付け、ファイルの選択と削除、テンプレートの選択、ラベルの変更と再読み込み、resize・scroll・外側のクリック・Escape でコマンドメニューが閉じること、開いていないときの scroll が書き込み中の結果を捨てないことを固定する。分けた後は内容を変えない。レビューで足す照合は、分ける前のコードでも緑であることを確かめて追加する。
3. `command-menu.spec.ts`: 位置の計算（下に開く・上に開く・端の 8px）、`CommandMenu` の開閉、古い読み込みの結果を捨てること、閉じる条件。
4. `column-drag.directive.spec.ts`: 並べ替えできないときに始まらないこと、左右キー、範囲外。
5. 既存のテストは変えない（固定テストの追加は行う）。

## 受け入れ条件

- `board`・`backlog` のコマンドメニューの開閉・位置・複写の処理が `command-menu.ts` の 1 か所にあり、`board.ts`・`backlog.ts` に `fixedCommandMenuStyle`・`openCommandMenuAfterList` が無い（`item-detail` は表示の共通化だけ）。
- 列ドラッグのイベントの処理が `column-drag.directive.ts` にある。
- 追加フォームのテンプレートが 2 つのパネルにある。
- 既存のテストを変えずに `npm test` と `npm run build` が通る。

## 対象外

- `backlog.ts` の追加フォームと行のドラッグ。
- `item-detail.ts` の開閉の条件の統一。
- アイテムのカードのドラッグ（CDK）。
