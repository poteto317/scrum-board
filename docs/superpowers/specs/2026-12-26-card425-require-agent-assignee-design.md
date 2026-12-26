# Todo から動かすとき、対応中のエージェントを必須にする（#425）

## 目的

カードの「対応」に、どのエージェントが対応中かがほとんど入っていない。Todo から状態を変えるときの必須のパラメーターにし、Cursor / Claude / Codex / Antigravity のどれかを、エージェント自身に指定させる。

## 原因

- 状態の変更と対応者の設定が別の API で、対応者を送らなくても状態を変えられる。
- エージェントが使う `scrum-board.sh move` と `move-card.py` は、列だけを送る。
- `task-start` の手順は「`SCRUM_ASSIGNEE` か `--assignee` がある場合のみ設定する。値が無ければ触らない」としている。環境変数を設定している環境は無い。

## 受け入れ条件

1. エージェントの要求で、Todo のアイテムをほかの列へ動かすとき、`assignee` が無ければ 400 になり、アイテムは変わらない。
2. 指定できるのは Cursor / Claude / Codex / Antigravity（大文字と小文字は区別しない）。空文字とほかの名前は、無いときと同じ 400。
3. 400 の応答だけで、エージェントが直せる。`code` は `assignee_required`、`message` に 4 つの名前と、自分に当たるものを送ることを書く。
4. 指定した対応者は、列の変更と同じ更新で保存する。片方だけが変わることは無い。
5. 画面での操作（ドラッグ、詳細のステータス変更）は変えない。
6. Todo 以外からの移動、Todo の中での更新、Todo へ戻す移動では、`assignee` は任意のまま。
7. `scrum-board.sh move`、`move-card.py`、MCP の `update_status`、`task-start` / `task-review` / `task-finish` の手順が、対応者を送れる。

## 決めたこと

| 事項 | 採用 | 理由 |
| --- | --- | --- |
| エージェントの見分け方 | `Origin` も `Sec-Fetch-Site` も無い要求 | ブラウザーは変更の要求に必ず `Origin` を付ける。#172 の検証（`csrf_origin.go`）が、同じ基準で curl・MCP・スクリプトを区別している。エージェントは利用者のログインを使うので、利用者では見分けられない |
| 既に対応者が入っているとき | それでも必須 | 前の担当が残っているだけのことがある。「状態を変える場合は、パラメーターとして必須」という依頼のとおりにする |
| 人の名前 | この経路では不可 | 依頼は 4 つのどれか。人は画面で動かせる。対応者だけを変える API は、自由な名前のまま |
| 対象の API | `PATCH /api/items/by-number/{number}/status` と `PATCH /api/items/{id}` | 前者は文書で案内する入口、後者はスクリプトが使っている入口 |
| `status` API の `assignee` | 任意の項目として足す。Todo 以外からの移動でも、送れば保存する | 今は未知の項目として 400 になる |
| スクリプトの自動判定 | しない。Todo から動かすのに `--assignee` も `SCRUM_ASSIGNEE` も無ければ、更新の要求を送らずに終了コード 2 | 環境変数からの推測は、エディターの中の端末などで外れる。依頼は「エージェントに認識させる」こと |
| 反映の順 | dev-flow-kit のマージと版数上げ、`~/.gemini` のスキルの更新、各エージェントに入っているプラグインの更新、サーバーのデプロイ、MCP の再ビルドの順 | 今のサーバーの `PATCH /api/items/{id}` は、`columnId` と `assignee` を一緒に受け取れる。逆の順だと、古いスクリプトの着手が 400 で止まる。プラグインはエージェントごとに写しを持つので、リポジトリを直すだけでは届かない。今の `status` API は `assignee` を未知の項目として 400 にするので、`assignee` を送る MCP はサーバーより先に使えない |

## 方式

### サーバー

`backend/internal/kanban/agent_assignee.go` に規則を置く。

- `fromBrowser(r)`: `Origin` か `Sec-Fetch-Site` があれば true。
- `requireAgentAssignee(r, item, patch)`: 次をすべて満たすと `ErrAgentAssignee` を返す。
  - ブラウザーからではない
  - `patch.ColumnID` があり、今の列と違う
  - 今の列が、アイテムのプロジェクトの Todo（`GetColumnByName(…, todoColumnName)`）。Todo の列が無いプロジェクトには規則が無い
  - 移動先が、移動先のプロジェクトの Todo ではない（`projectId` と一緒に送った場合）
  - `patch.Assignee` が無いか、`PresetAssignees` に含まれない
- `fail` が `ErrAgentAssignee` を 400 / `assignee_required` にする。
- 呼ぶのは、権限と入力の検査の後、`UpdateItem` の前。`UpdateItem` は列と対応者を 1 つのトランザクションで書く。

### MCP

- `update_status` に任意の `assignee`（4 つの enum）を足し、説明に「Todo から動かすときは必須。自分に当たるものを指定する」と書く。
- 失敗時に返すのは短い固定文だけ、という今の方針を保つ。応答の `code` が `assignee_required` のときだけ、理由を固定文 `assignee_required` にし、`update_status` は直し方を添えた固定文を返す。

### スクリプトと手順書（dev-flow-kit と `~/.gemini` のスキル）

- `move` に `--assignee <名前>` を足す。4 つ以外の値は、どの移動でも終了コード 2。
- Todo から動かすとき: `--assignee`、無ければ `SCRUM_ASSIGNEE` を使う。どちらも無い、または 4 つ以外なら、更新の要求を送らずに終了コード 2。
- Todo 以外から動かすとき: `--assignee` があれば列と一緒に送る。`SCRUM_ASSIGNEE` は使わない（設定してあるだけで、前の対応者を書き換えない）。
- 既に移動先の列にあるとき: 今と同じく何も送らない（`unchanged`）。
- 列と対応者を 1 回の PATCH で送り、再取得で両方を確かめる。
- `task-start` の「値が無ければ触らない」を、自分に当たる名前を必ず指定する手順に替える。`task-review` と `task-finish` は、Todo から直接動かすときだけ指定する。

## 対象外

- 画面で動かすときの必須化。
- `PUT /api/items/order`（ボードの並び替え）。列の全件の並びを送る画面用の API で、エージェントの手順では使わない。
- `POST /api/items` で最初から Todo 以外の列に作る場合。状態の変更ではない。
- `projectId` だけを送る移動。所属を変える操作で、同じ名前の列に入る。
- 既に動かしたカードの対応者の補完。誰が対応したかを確かめられない。
