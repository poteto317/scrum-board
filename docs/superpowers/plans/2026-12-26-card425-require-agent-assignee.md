# Todo から動かすとき、対応中のエージェントを必須にする 実装プラン（#425）

設計: `docs/superpowers/specs/2026-12-26-card425-require-agent-assignee-design.md`

気をつける知見: L-035（公開番号と内部 ID）、L-454（部分更新）、L-059（smoke も直す）

## タスク 1: サーバーの規則

- [x] `backend/internal/kanban/agent_assignee_test.go` を先に書き、失敗を確かめる。
  - 両方の API で、`assignee` なし・空・`Taro` は 400 と `assignee_required`、`message` に 4 つの名前、アイテムは変わらない
  - `claude` を付けると 200、列が Doing、対応者が `Claude`
  - 既に対応者が入っていても、送らなければ 400
  - `Origin` 付きなら、`assignee` 無しで 200
  - `Sec-Fetch-Site: same-origin` だけでも 200
  - Doing→Review、Todo→Todo、Todo のままの題名の変更は、無しで 200
  - Doing→Todo（戻す）は、両方の API で、無しで 200
  - 別のプロジェクトの Todo への移動（`projectId` と `columnId`）は、無しで 200。別のプロジェクトの Doing への移動は、無しなら 400 で変わらない
  - Todo の列が無いプロジェクトでは、無しで 200（アイテムに `ProjectID` を入れて確かめる）。移動先だけに Todo が無いときは 400
  - `status` API の Doing→Review で `assignee` を送ると保存する。不正な値は 400
- [x] `agent_assignee.go` に `ErrAgentAssignee`、`fromBrowser`、`requireAgentAssignee` を実装する。今の列を調べるときの `ErrColumn`（Todo の列が無い）は「規則なし」として通す。移動先のプロジェクトに Todo が無いときは「Todo ではない」とみなし、必須のまま。`message` には、4 つの名前と、自分に当たるものを送ることを書く。
- [x] `status_handler.go` に `assignee` を足し、`parseAssigneeField` と同じ検査をする。
- [x] `updateItem` と `changeStatusByNumber` から呼ぶ。`fail` に対応を足す。
- [x] Todo から動かしている既存のテストに `assignee` を足す。

## タスク 2: smoke と文書

- [x] `scripts/smoke.py`: 無しの 400 と、付けたときの 200 を確かめる。
- [x] `docs/openapi.yaml`（2 つの PATCH）、`docs/api.md`、`README.md`。

## タスク 3: MCP

- [x] `mcp/src/http.test.ts` と `tools.test.ts` を先に書く。`code` が `assignee_required` のときだけ固定文にし、ほかの `code` や本文は出さない。
  - `update_status`: `assignee` を付けると本文に載る。省くと載らない。4 つ以外は enum で弾く。`assignee_required` のとき、直し方を添えた固定文を返す
- [x] `http.ts`、`tools.ts`（enum と説明文）、`mcp/README.md`。

## タスク 4: スクリプトと手順書（dev-flow-kit は別 PR）

- [x] `dev/move-card.test.mjs` を先に書く（仮のサーバーで、送る本文と終了コードを確かめる）。Todo から: 指定なし・4 つ以外は更新を送らず 2、`--assignee`、`SCRUM_ASSIGNEE` は 1 回の PATCH。Todo 以外から: 指定なしは列だけ、`SCRUM_ASSIGNEE` は無視、`--assignee` は送る。同じ列なら送らない。4 つ以外の `--assignee` は、Todo 以外からでも更新を送らず 2。再取得で対応者が違えば 4。
- [x] `scripts/scrum-board/move-card.py`、`scripts/README.md`、`commands/task-{start,review,finish}.md`、`npm run sync`。手順書は、共通の手順（task-start の 3・5・6、ほかの 3）、MCP の節、Cloud Run 版の説明を直す。古い版の `/api/cards/` の例には `assignee` を足さない。
- [ ] （dev-flow-kit のマージの直後）`~/.gemini/config/skills/scrum-board/` の `scrum-board.sh` と `SKILL.md`（git の管理外なので、直す前に控えを取る）。同じ仮のサーバーで、`scrum-board.sh` も同じ場合を確かめる。必須にするのは `/items/` の URL だけで、`/cards/` の動きは変えない。
- [x] `plugin.json` の版数を 0.15.0 に上げる。入っているプラグインの更新は、マージの後、本番へのデプロイの前に行う（この PR のマージだけでは本番は変わらない）。

## 検証

- Go の全テスト、MCP のテストと型検査（`mcp/dist` は書き換えない）、`scripts/check-openapi-routes.py`、`./scripts/security-checks.sh`、dev-flow-kit の `npm test`。
- 直したスクリプトを、今の本番に対して使って確かめる（カード #425 の Review への移動に `--assignee Claude` を付け、対応者の保存まで見る）。
- 使い捨ての MySQL に対して、`KANBAN_TEST_DSN` を付けた Go のテストと、`scripts/smoke.py` を流す。

## マージの後の順番

1. dev-flow-kit の PR をマージし、`~/Desktop/dev-flow-kit` を最新にして、`board_session.py` に `assignee_for_move` があることを確かめる（無いと、次のスクリプトは `get` も動かない）。
2. `~/.gemini/config/skills/scrum-board` を更新する（同じ場所の `task-*` は dev-flow-kit へのリンクなので、1 で新しくなる）。
3. 各エージェントに入っているプラグインを 0.15.0 に更新し、版を確かめる。
4. サーバーを本番へデプロイする（利用者の指示を受けてから）。
5. `mcp/` で `npm run build` をやり直す。
