# 「projectId 必須」の確認と「見つからないとき 404」の重複をまとめる 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/382?project=1

## 目的

`backend/internal/kanban` のハンドラには、同じ処理が機能ごとに書かれている。

- `?projectId=` を必須として読み、2 種類の 400 を返す処理。`requireQueryProjectID`、`requireItemTemplateProjectID`、`requireRoadmapProject` の 3 か所に同じ本文がある。`requirePerfProjectID` は `requireQueryProjectID` を呼ぶだけである。
- 「`ErrNotFound` なら 404 と文言、ほかは `fail`」の処理。関数が 8 個と、インラインが 1 か所ある。

これを `queryProjectID` と `failNotFound` の 2 つにまとめる。`fail` と同じ分岐を重ねて書いている `failSprint` も整理する。振る舞いは変えない。

### カードの記述との違い

件数と関数名は実コードと一致した。補足が 2 つある。

- `requireItemTemplateProjectID` は、解釈だけでなくプロジェクトの存在確認（`ListProjects`、無ければ 404）まで `requireQueryProjectID` と同じである。
- `failSprintWeekly` の `==` は `errors.Is` に変えても応答が変わらない（後述）。

## 変えないこと

- HTTP のステータス。
- エラーの JSON の形（`{"message": ...}`）と文言。404 の文言は箇所ごとに違うので、引数で渡す。
- `?projectId=` の扱い。クエリの名前は 3 か所とも `projectId` で、どれも `optionalQueryProjectID` で読む。

| 入力 | 応答 |
| --- | --- |
| クエリが無い | 400 `projectId を指定してください。` |
| 空（`?projectId=`）、`0`、負の数、数字以外、2 個以上 | 400 `projectId は正の整数で指定してください。` |
| 正の整数で、プロジェクトが無い | 404 `プロジェクトが見つかりません。` |

- 見つからない以外のエラー。今と同じく `fail` に渡す（対応表の応答。表に無ければ 500 とエラーログ）。
- 確認の順序。ログイン・管理者の確認、ID の解釈、`?projectId=` の確認、本文の解釈の順は箇所ごとに違う。呼び出しの行は動かさない。
- 400 のときにリポジトリを読まないこと。
- `failCoverage` などの既存の関数名と、`coverageHandler` / `codeLineHandler` の `requireProjectID` の形。

## 変わること（決めたこと）

振る舞いの変更は無い。コードの形は次のとおり。

1. `queryProjectID` を足し、解釈と 2 種類の 400 をそこに置く。`requireQueryProjectID` と `requireRoadmapProject` が使う。
2. `requireItemTemplateProjectID` と `requirePerfProjectID` は消し、呼び出し側（5 か所と 4 か所）が `requireQueryProjectID` を直接呼ぶ。
3. `failNotFound` を足す。8 個の関数は名前を残し、中身を `failNotFound` の呼び出し 1 行にする。インラインの 1 か所は `failNotFound` を直接呼ぶ。
4. `failSprint` も `failNotFound` の呼び出し 1 行にする。
5. `failSprintWeekly` の比較は `==` から `errors.Is` になる。

### `failSprintWeekly` の比較を変えてよい理由

`failSprintWeekly` の呼び出しは `patchSprintWeeklyRule` の 1 か所で、エラーは `DisableSprintWeeklyRule` の戻り値だけである。実装は 2 つある。

- `MySQLRepository`（`sprint_weekly.go`）: 更新した行が無ければ `ErrNotFound` をそのまま返す。読み直しの `sql.ErrNoRows` は `dbError` が `ErrNotFound` そのものに置き換える。ほかのエラーは `ErrNotFound` を含まない（`dbError` は包まない）。
- テスト用の `memoryRepo`: `ErrNotFound` をそのまま返す。

`Repository` を包んで `DisableSprintWeeklyRule` のエラーを加工する実装は無い。したがって、包まれた `ErrNotFound` は来ず、`==` と `errors.Is` の結果は同じになる。

将来、リポジトリがエラーを包んで返すようになった場合は、今の「アイテムが見つかりません。」（`fail` の 404）ではなく「週次ルールが見つかりません。」になる。これはほかの機能の 404 とそろう向きである。

### `failSprint` を 1 行にしてよい理由

`failSprint` の分岐のうち、`ErrSprint`（400）と `ErrSprintConflict`（409）は、ステータスも文言も `fail` の対応表と同じである。`ErrProject` と `default` は `fail(w, err)` を呼ぶだけである。残る固有の処理は、`ErrNotFound` の文言だけになる。

`fail` は対応表を上から順に `errors.Is` で調べるので、複数の番兵を同時に含むエラーでは、順序の違いで結果が変わりうる。`errors.Join` や複数の `%w` で `ErrSprint` / `ErrSprintConflict` をほかの番兵と合わせる箇所は、本番のコードに無い。`errSprintInput` が `Unwrap` で返すのは `ErrSprint` だけである。

## 新しい関数

新しい本番のファイルは作らない。

`http_transport.go`（`fail` の後）:

```go
// failNotFound answers ErrNotFound as 404 with message. Any other error goes through fail.
func failNotFound(w http.ResponseWriter, err error, message string) {
	if errors.Is(err, ErrNotFound) {
		reply(w, 404, map[string]string{"message": message})
		return
	}
	fail(w, err)
}
```

`handler.go`（`optionalQueryProjectID` の直後）:

```go
// queryProjectID requires ?projectId= to be a positive id. It answers 400 itself.
// It does not check that the project exists.
func queryProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		invalid(w, "projectId は正の整数で指定してください。")
		return 0, false
	}
	if !scoped {
		invalid(w, "projectId を指定してください。")
		return 0, false
	}
	return pid, true
}
```

`http.StatusNotFound` を使っている箇所も値は 404 で同じ。

## 置き換える場所

すべて `backend/internal/kanban`。

### `?projectId=` の確認

| ファイル | 関数 | 置き換え |
| --- | --- | --- |
| `handler.go` | `requireQueryProjectID` | 前半を `queryProjectID` にする。存在確認は残す。 |
| `roadmap_access.go` | `requireRoadmapProject` | 前半を `queryProjectID` にする。後の `loadRoadmapProject` は残す。 |
| `item_template_handler.go` | `requireItemTemplateProjectID` | 関数を消す。 |
| `item_template_handler.go` | `listItemTemplates`、`createItemTemplate`、`updateItemTemplate`、`reorderItemTemplates`、`deleteItemTemplate` | `h.requireQueryProjectID` を呼ぶ。 |
| `perf_handler.go` | `requirePerfProjectID` | 関数を消す。 |
| `perf_handler.go` | `listPerfRecords`、`getPerfRecord`、`createPerfRecord`、`deletePerfRecord` | `h.requireQueryProjectID` を呼ぶ。 |

`requireQueryProjectID` の上のコメントは、対象の機能を列挙せず、存在確認まですることを書く。

### `failNotFound`

| ファイル | 関数 | 文言 |
| --- | --- | --- |
| `coverage_handler.go` | `failCoverage` | `カバレッジ記録が見つかりません。` |
| `perf_handler.go` | `failPerf` | `計測記録が見つかりません。` |
| `item_template_handler.go` | `failItemTemplate` | `テンプレートが見つかりません。` |
| `command_template_handler.go` | `failCommandTemplate` | `テンプレートが見つかりません。` |
| `project_handler.go` | `failProject` | `プロジェクトが見つかりません。` |
| `label_handler.go` | `failLabel` | `msgLabelNotFound` |
| `ai_project_conversation_handler.go` | `failProjectAIConversation` | `msgProjectAIConversationNotFound` |
| `sprint_weekly_handler.go` | `failSprintWeekly` | `週次ルールが見つかりません。` |
| `sprint_handler.go` | `failSprint` | `スプリントが見つかりません。` |
| `code_lines_handler.go` | `deleteCodeLineRecord`（インライン） | `コード行数の記録が見つかりません。` |

`failProjectAIConversation` の上のコメント（`fail` はアイテムの文言になる、という理由）は残す。`errors` を使わなくなるファイルは import を消す（コンパイルエラーで分かる）。

## 触らない場所と理由

| 場所 | 理由 |
| --- | --- |
| `sprint_weekly_handler.go` の `requireSprintWeeklyProjectID` | 不正な値は `fail(w, ErrProject)` の文言、存在しないプロジェクトは 404 ではなく 400。同じなのは「指定してください」の 1 つだけで、`queryProjectID` に載せると応答が変わる。 |
| `resolveSprintProjectID`、`loadSprintScoped`、`optionalQueryProjectID` を直接使うほかの箇所 | `?projectId=` が任意で、省略時の扱いが違う。 |
| `project_key_scope.go`、`item_titles.go` | 文言が `projectId は正の整数を1つ指定してください。` で違う。 |
| `recurring_handler.go` の `failRecurring` | 404 のほかに `ErrRecurring` の固有の文言がある。`fail` の対応表とは文言が違う。 |
| `attachment_handler.go` の `failAttachment`、`users_handler.go` の `failUserWrite`、`ai_project_proposal_handler.go` の `updateProjectAIProposal` の `switch` | 404 のほかに固有の分岐がある。 |
| `api_keys_handler.go` の `issueAPIKey`（`createProjectAPIKey` から来る `projectID != 0` の側）、`revokeMyAPIKey` | ほかのエラーは `failUserWrite` に渡る（`issueAPIKey`）、または ID の解釈の 404 と組になっている（`revokeMyAPIKey`）。前者は `fail` ではないので形が違う。後者はカードの列挙に無く、ID の 404 とまとめて別に扱う。 |
| `item_template_handler.go` の `listItemTemplates`・`reorderItemTemplates`、`roadmap_embed_handler.go`、`roadmap_access.go` の `loadRoadmapProject`、`ai_project_chat_image_handler.go` の `failProjectAIChatImage` | `ErrNotFound` の分岐で `failProject` を呼んでおり、404 の文言は既に 1 か所にある。 |
| `sprint_handler_helpers.go` のアイテムの `ErrNotFound` の分岐 | `fail` の 404 と同じ文言の書き下しで、機能固有の文言を渡す形ではない。 |

## テスト

### 既存のテストで分かること

作業ツリーの写し（`backend` と `database`）で、対象の 1 か所ずつステータスを 418 に、または文言の先頭に文字を足して、`internal/kanban` のテストを実行した（`KANBAN_TEST_DSN` なし。実 MySQL のテストは動いていない）。テストが落ちれば、その箇所は確かめられている。

| 対象（404） | ステータスを変えて落ちる | 文言を変えて落ちる |
| --- | --- | --- |
| `failCoverage` | 落ちる | 落ちない |
| `failPerf` | 落ちる | 落ちない |
| `failItemTemplate` | 落ちる | 落ちる |
| `failCommandTemplate` | 落ちる | 落ちる |
| `failProject` | 落ちる | 落ちる |
| `failLabel` | 落ちる | 落ちない |
| `failProjectAIConversation` | 落ちる | 落ちる |
| `failSprintWeekly` | 落ちる | 落ちない |
| `deleteCodeLineRecord` のインライン | 落ちる | 落ちない |
| `failSprint` の 404 | 落ちる | 落ちない |

| 対象（`?projectId=` の 400） | 不正な値の 400 | クエリ無しの 400 |
| --- | --- | --- |
| `requireQueryProjectID` | ステータスも文言も落ちない | ステータスは落ちる。文言は落ちない |
| `requireItemTemplateProjectID` | ステータスも文言も落ちない | ステータスは落ちる。文言は落ちない |
| `requireRoadmapProject` | ステータスは落ちる。文言は落ちない | ステータスは落ちる。文言は落ちない |

`?projectId=` の 2 つの文言は、どこを変えても落ちない。

### 足すテスト `handler_notfound_projectid_test.go`

**置き換える前に** 書き、置き換える前のコードで通ることを確かめる。置き換えの後も、後述の 1 点を除いて変えずに通す。応答の比較は、`handler_preamble_test.go` の `assertPreambleReply`（ステータス、本文の全体、`Content-Type`）を再利用する。期待する文言は、定数ではなく文字列で書く。

1. **404 の関数（表）。** `failCoverage`、`failPerf`、`failItemTemplate`、`failCommandTemplate`、`failProject`、`failLabel`、`failProjectAIConversation`、`failSprintWeekly`、`failSprint` を直接呼ぶ。
   - `ErrNotFound` は 404 とその文言。
   - 包んだ `ErrNotFound`（`fmt.Errorf("x: %w", ErrNotFound)`）も同じ 404。`failSprintWeekly` だけは、置き換える前は `アイテムが見つかりません。` になる。この行は置き換える前のコードでは通らないので、置き換える前は `failSprintWeekly` を除き、置き換えと同時に全関数で確かめる形にする。
   - 対応表にあるエラー（`ErrDuplicate`）は `fail` と同じ 409 と `同じ名前の列がすでにあります。`。
   - 対応表に無いエラーは 500 と `処理に失敗しました。時間をおいて再試行してください。`。
2. **`failSprint` の残りの分岐。** `ErrSprint` と `errSprintInput` は 400 と `スプリントの入力内容を確認してください。`、`ErrSprintConflict` は 409 と `スプリントの状態またはメンバーの重複を確認してください。`、`ErrProject` は 400 と `プロジェクト名は1〜80文字、または存在するプロジェクトを指定してください。`。
3. **インラインの 1 か所。** `deleteCodeLineRecord` を、利用者あり・`requireProjectID` は固定の ID を返すスタブ・リポジトリはエラーを返すスタブ、で直接呼ぶ。`ErrNotFound` は 404 とコード行数の文言、ほかのエラーは 500。
4. **`?projectId=` の確認（表）。** `requireQueryProjectID` と `requireRoadmapProject` を直接呼ぶ。
   - リポジトリなし（`handler{}`）で、クエリ無し、`?projectId=`、`0`、`-1`、`x`、`9223372036854775808`、2 個指定を送り、400 と文言、戻り値が「続けてよい」でないことを確かめる。リポジトリを先に読むと panic で落ちる。
   - `fresh()` で、存在しない ID は 404 と `プロジェクトが見つかりません。`、`1` は応答を書かずに「続けてよい」になる。
5. **呼び出し側。** 消す 2 つの関数の呼び出し 9 か所（テンプレート 5、性能 4）を、管理者の利用者と、`fresh()` を包んだリポジトリで直接呼び、`?projectId=` 無しで 400 と文言になることを確かめる。要求は `preambleRequest`（パスの値は `x`）と壊れた本文で作り、確認の順序が変わると別の応答になるようにする。`updateItemTemplate` と `deleteItemTemplate` は `?projectId=` の確認が ID の解釈より先なので、`x` のままで `?projectId=` の 400 になる。`getPerfRecord` と `deletePerfRecord` は ID の解釈が先なので、`id` を `5` にした行で `?projectId=` の 400 を、`x` のままの行で `計測記録IDが不正です。` の 400 を確かめる。
   - 9 か所すべてで、`?projectId=999`（`fresh()` に無い ID）が 404 `プロジェクトが見つかりません。` になることも確かめる。`queryProjectID`（存在確認なし）と `requireQueryProjectID` はシグネチャが同じで、取り違えてもコンパイルが通り、400 の応答も同じになるためである。`getPerfRecord` と `deletePerfRecord` は `id` を `5` にする。
   - 包むリポジトリは `ListItemTemplatesEnsuringSeeds` だけを「どのプロジェクトでも成功」にする。`memoryRepo` のこのメソッドは存在しないプロジェクトに `ErrNotFound` を返すので、そのままでは `listItemTemplates` の存在確認が抜けても同じ 404 になる。
   - テンプレートの書き込み 4 か所（`createItemTemplate`、`updateItemTemplate`、`reorderItemTemplates`、`deleteItemTemplate`）は、`?projectId=` 無しで、未ログインが 401 `ログインが必要です。`、一般の利用者が 403 `権限がありません。` になることも確かめる（管理者の確認が先、という順序を固定する）。性能の 4 か所のログイン確認との順は、`TestHandlerLoginRequired` が固定している。

足したテストは、実装を壊すと落ちることを確かめる（`failNotFound` のステータス・文言・`return`、`fail` への受け渡し、`queryProjectID` の 2 つの文言と `return`、`requireQueryProjectID` の戻り値、ある `fail*` の文言の取り違え、呼び出し側を `queryProjectID` に替える、管理者の確認と `?projectId=` の確認の入れ替え）。

検証は `cd backend && go build ./... && go vet ./... && go test -count=1 ./...`。最後に 1 回、`KANBAN_TEST_DSN` を付けて実 MySQL の全件も実行する。

## 気をつける知見

- L-296（リファクタリングで検証が抜ける）: 文言を 1 件ずつ書き写すので、置き換える前にテストを書き、壊すと落ちることを確かめる。
- L-8000（ルーター経由では届かない箇所がある）: 対象ごとに壊して調べ、直接呼ぶテストを足す。
- L-7999（到達しないことのスタブ、bool の戻り値）: 400 の後の戻り値も確かめる。
- L-7721（拒否の順を不正な入力で固定する）: 呼び出し側の表は、全行に順序を崩す入力を付ける。
- L-7991（プランのコード例は置き換える範囲だけにする）。
- L-309（共通化しない判断は根拠ごと記録する）、L-7600（変更の理由が違う経路を 1 つのヘルパーに載せない）: 応答の違う箇所は載せず、「触らない場所と理由」に書いた。

## 範囲外

- `requireSprintWeeklyProjectID` の応答を、ほかの `?projectId=` の確認にそろえること。
- `failProject` を呼ぶだけの `if errors.Is(err, ErrNotFound)` の分岐を消すこと。
- `failRecurring`、`failAttachment`、`failUserWrite` の 404 の分岐を `failNotFound` に寄せること。
- `DisableSprintWeeklyRule` は更新した行数が 0 なら 404 にする。無効化済みのルールをもう一度無効にしたときの応答は、今回は確かめず、変えない（L-7871 の形の可能性がある）。
