# AI の項目ツールを 1 つの表にまとめる（カード #327）

## 目的

プロジェクトチャットのツール名は、定義（`ai_project_tools.go`）、実行の振り分け（`ai_project_tool_executor.go`）、提案の振り分け（`ai_project_tool_propose.go`）の 3 か所に手で書かれている。提案の振り分けの `default` は、知らない名前を「定期ルールの削除」として扱う。1 つの表にまとめ、知らない名前は明示的なエラーにする。

## 決めたこと

- 表は `ai_project_tool_table.go` に置く。1 件は `{name, spec, run, draft}`。
  - `spec(crossProject)`: モデルに渡す説明と入力スキーマ（`Name` は持たない。表の `name` を入れる）。
  - `run`: 読み取りのツールの実行。結果の文字数の残り（`room`）を受ける。
  - `draft`: 提案のツールの確認。`run` と `draft` はどちらか一方だけを持つ。
- 表はパッケージ変数 `projectTools`。`run`・`draft` になるメソッドとその呼び先は表を引かないので、初期化の循環は起きない。表を引くのは `projectChatTools`、`Run`、`proposalDraft` だけにする。
- `projectChatTools` は表を順に読んで作る。順序は今と同じ（search_items、get_item、propose_status_change、propose_description_edit、propose_item_create、list_recurring_rules、propose_recurring_create、propose_recurring_set_enabled、propose_recurring_delete）。
- `Run` は表を名前で引く。無ければ今と同じ `toolErrUnknownTool`。`run` を持つ項目は `run` を呼ぶ。`draft` を持つ項目は今と同じく `e.propose(ctx, call.Name, call.Input)` を呼ぶ（`draft` を呼ぶのは `proposalDraft` だけ。提案の上限の確認と追加は `propose` に残る）。
- `proposalDraft` は表を名前で引く。無い、または `draft` を持たない名前は `toolErrUnknownTool` を返し、提案は増やさない。
- 説明の文字列、入力スキーマ、エラー文、提案の上限の確認の順序は変えない。ツール名の定数は今のファイルに残す。
- `spec` の関数は `ai_project_tools.go` に残し、表のファイルは `{name, spec, run, draft}` の対応だけを持つ。今の `projectChatTools` の中の `str` と `proposeScope` はパッケージの関数にして共有する（各 `spec` へ写さない）。
- `ai_project_tools.go`・`ai_project_tool_executor.go`・`ai_project_tool_table.go` の冒頭コメントを、分けた後の役割に合わせる。

## テスト

- 知らない名前と読み取りのツール名で `propose` を呼ぶと `toolErrUnknownTool` になり、提案が増えないことを先に書く（今のコードでは定期ルールの削除の処理に入るので失敗する）。
- `projectChatTools` の全ツール名が、`Run` で `toolErrUnknownTool` にならないことを固定する。
- `projectChatTools(false)` と `projectChatTools(true)` の JSON が分割の前後で一致することを、前後の出力の比較で確かめる（コミットしない一時テスト）。

## 範囲外

ツールの追加、説明の書き換え、提案の適用側（`ai_project_proposal*.go`）の変更。
