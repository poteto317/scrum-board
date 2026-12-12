# カード #323: Repository インターフェースを業務ごとに分ける（第 1 段: カバレッジ）設計書

## 背景

`Repository`（`backend/internal/kanban/model.go`）は 170 メソッドを持つ（カードの記載は 168）。本番の実装は `MySQLRepository`、テスト用の実装は `memoryRepo`。片方の振る舞いがずれても、コンパイルは通る。

## 目的

業務ごとのインターフェースに分ける最初の段として、カバレッジ記録の 4 メソッドを分ける。動きは変えない。

## 受け入れ条件（カードの完了条件）

1. カバレッジの 4 メソッドが `CoverageRepository` として分かれ、カバレッジのハンドラはそれだけを受け取る。
2. 既存のテストが通る。
3. 分けた範囲で、`memoryRepo` と `MySQLRepository` の振る舞いを突き合わせるテストがある。

## 決めたこと

1. `coverage.go` に `CoverageRepository`（`ListCoverageRecords`・`GetCoverageRecord`・`CreateCoverageRecord`・`DeleteCoverageRecord`）を定義し、`Repository` に埋め込む。本番の実装と配線は変えない。
2. カバレッジの 4 ハンドラを `coverageHandler` に移す。フィールドは `repo CoverageRepository` と `requireProjectID func(http.ResponseWriter, *http.Request) (int64, bool)`。プロジェクトの検査は業務をまたぐので、関数で受け取る。`requireCoverageProjectID` は削除し、ルーティングで `h.requireQueryProjectID` を渡す。
3. 突き合わせは、1 つの検査関数 `checkCoverageRepositoryContract` を `memoryRepo` と `MySQLRepository` の両方に実行する。MySQL 側は `KANBAN_TEST_DSN` が無ければ skip する。検査する振る舞い:
   - 作成の戻り値（値、`PackageCount`、空の `Packages` は非 nil の空配列、作成者の表示名）。
   - 種別の違う内訳 2 件以上を名前順でない並びで作成し、作成の戻り値と取得の `Packages` が、順序と全フィールドまで一致する。
   - 一覧の各行は、`Packages` を除く全フィールドが作成の戻り値と一致する（文字列のフィールドには互いに違う値を入れる）。
   - 利用者の表示名を変えたあとの取得と一覧は、新しい名前を返す（改名の操作は fixture が持つ）。
   - 取得は作成と同じ内容。別のプロジェクトの ID と無い ID は `ErrNotFound`。
   - 一覧は新しい順で、`Packages` は空配列、`PackageCount` は件数。記録の無いプロジェクトは非 nil の空配列。
   - 存在しないプロジェクト・存在しない利用者への作成は `ErrNotFound` で、何も残らない。
   - 一覧は、201 件あるとき新しい 200 件。
   - 削除は、別のプロジェクトの ID が `ErrNotFound`、成功のあとの取得と再削除が `ErrNotFound`。
4. 突き合わせで差が出た場合は、`MySQLRepository` を正として `memoryRepo` を直す（本番の振る舞いは変えない）。コードの読解では、差は 2 つ。存在しない利用者への作成（`memoryRepo` は作成者名を空にして作る）と、改名後の表示名（`memoryRepo` は作成時の名前を保存したまま返し、MySQL は読むたびに `users` から取る）。
5. `packages_json` の列の空の形と不正な JSON の扱いは MySQL だけのもので、既存のテストが固定しているので、突き合わせには入れない。

## 対象外

ほかの業務の分割。`memoryRepo` を業務ごとの型に分けること。性能計測（`perf`）のハンドラ。プロジェクト削除で記録が消えるかの差（MySQL は外部キーの CASCADE で消し、`memoryRepo` は残す。HTTP からは観測できない）。

## テスト

突き合わせテストを先に書き、現状の差を失敗として確かめてから `memoryRepo` を直す。ハンドラの移動は、既存の `coverage_handler_test.go` が通ることで確かめる。
