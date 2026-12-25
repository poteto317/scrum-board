# #396 「AIに聞く」で OpenAI のモデルも選べるようにする 設計

## 目的

「AIに聞く」（プロジェクトのチャット）で、Claude のほかに OpenAI のモデルを選べるようにする。

## 決めたこと

利用者が決めたこと。

- 「AIに聞く」で、Claude と OpenAI のモデルを選べる。
- 鍵はサーバーに 1 つ設定する。
- 1 日 20 件の上限は、どちらを選んでも共通。

仮に決めたこと（変えるときは環境変数か、この設計を直す）。

- モデルは、提供元ごとに 1 つ。OpenAI の既定は `gpt-6-luna`（いちばん安い小型のモデル。Claude の既定も小型の `claude-haiku-5-5`）。`OPENAI_MODEL` で変える。
- 既定の選択は Claude。OpenAI は、本人が選んだときだけ使う。プロジェクトの内容の送り先が変わるため、サーバーの設定を足しただけで切り替わることは無い。Claude の鍵が無く OpenAI の鍵だけがあるときは、OpenAI が唯一の選択肢になり、画面にそう出す。
- 選択はブラウザーに、利用者ごとに覚える。同じブラウザーを次に使う人へ、前の人の送り先を引き継がない。会話の途中で変えてもよい。それまでのやりとりは、文章と画像だけを渡すので、どちらでも続けられる。

対象にしないこと。

- 校正、AI での起票、アイテムのチャットの API（画面からは使っていない）は、今のまま Claude だけ。
- どちらが答えたかの記録、提供元ごとの使用量や金額。全体の上限（トークン数）は、両方の合計で数える。
- OpenAI の会話の保存機能やウェブ検索などの内蔵ツール。

## API

`POST /api/projects/{id}/ai-chat` の本文に、任意の `provider` を足す。

- 値は `"claude"` か `"openai"`。ほかの値と空文字は 400。
- 省くと、設定されている中の先頭（Claude、OpenAI の順）。外からの呼び出しと古い画面のためのもので、今と同じ動きになる。今の画面はいつも指定する。
- 選んだ提供元の鍵が無いときは 503 `ai_not_configured`「選んだAIは設定されていません。」。ほかの提供元へ黙って切り替えない（送り先が、選んだ相手と変わるため）。
- どちらの鍵も無いときの 503 は今と同じ code で、プロジェクトのチャットだけ、文を「サーバーにANTHROPIC_API_KEYかOPENAI_API_KEYを設定してください。」に直す。
- 確かめる順番は変えない。400（値の誤り）は本文を読むとき、503 は今の「設定されているか」と同じ所。

`GET /api/ai/credits` の応答に `chatModels` を足す。選べる順の配列で、要素は `{"provider": "claude", "model": "claude-haiku-5-5"}`。設定が無ければ空の配列。モデルの名前は秘密ではなく、送り先を選ぶ人に必要なので、全員に返す（お試しを含む）。

`GET /api/ai/credits` と `GET /api/ai/usage` の `configured` は、どちらかの鍵があれば `true` にする。画面はこの値で「AIに聞く」を使えるか決めている。アイテムのチャットの `configured` は、Claude の鍵の有無のまま。

`GET /api/ai/credits` の応答に `formatConfigured`（校正と AI での起票が使えるか。Claude の鍵の有無）も足す。OpenAI の鍵だけのとき、「Todoアイテムの作成」は校正をせずに原文で作るので、画面は校正の案内の代わりに「校正は使えないため、入力したまま作ります。」と出し、校正の要求を送らない。値が無い応答（前の版のサーバー）は、使えるものとして扱う。

1 日の件数、毎分の上限、同時の数、全体の上限、お試しの 3 回は、`admitProjectChat` を通るので、提供元によらず同じに掛かる。

## OpenAI との通信

`backend/internal/openaichat` を作り、`kanban.ProjectChatter` と `kanban.ProjectChatStreamer` を実装する。

**SDK を使わない。** 使うのは 1 つの経路だけで、標準の `net/http` で足りる。依存を増やさない。

`POST https://api.openai.com/v1/responses`（公式の文書が新しい開発に勧めている API）。

- `model`、`instructions`（システムの指示）、`input`、`tools`、`max_output_tokens`（Claude と同じ `AI_CHAT_MAX_OUTPUT_TOKENS`）、`stream: true`。
- `store: false`。既定の `true` では、会話が OpenAI に 30 日以上保存される。不正利用の監視の記録（最大 30 日）は、これとは別に残る。
- `include: ["reasoning.encrypted_content"]`。保存しないので、ツールを使って往復するときに、推論の項目を自分で送り返す必要がある。
- `reasoning: {"effort": "low"}`。推論のトークンも `max_output_tokens` と料金に入る。`none` を受け付けないモデルがあるので `low` にする。
- ツールは `type: "function"`、`strict: false`（今のツールの定義には、省略できる項目がある）。

`input` の組み立て。

- 過去の発言は `{"role": "user" | "assistant", "content": …}`。
- 画像は `input_image` に data URL と `detail: "auto"` で入れる。動画は、Claude と同じ一文だけを入れる。画像は今と同じく、アップロードのときに種類を JPEG・PNG・GIF・WebP に絞ってある。
- OpenAI が受け取る GIF は動かないものだけなので、GIF は先頭のコマを PNG にして送る（Claude も先頭のコマだけを見る）。読み取れないものと、2048×2048 画素を超えるものは送らず、省いたことを一文で伝える。大きさは、展開する前にヘッダーで確かめる。
- ツールを使った往復では、`response.output_item.done` で届いた項目を全部、受け取った JSON のまま `output_index` の順に足し、続けて `function_call_output` を足す。暗号化された推論は、このイベントのものを使うよう公式の型の説明にある。

繰り返しの決まりは Claude の実装と同じ。

- 多くて `maxModelCalls` 回。最後の 1 回は `tool_choice: "none"`。
- 1 回の応答のツールは `MaxToolCallsPerResponse` 件まで動かし、残りには断りの結果を返す。
- 途中の文章は、2 回目以降の呼び出し、最後の呼び出し、ツールが無い呼び出しのときだけ画面へ流す。1 回目はツールの前置きのことが多いため。

**応答の読み取り。** いつも SSE で受け取る。経路を 1 つにするため、流さないときも同じ読み方をする。

- `response.output_text.delta` の `delta` を流す。途中の説明（`phase` が `commentary` の発言）は、画面へ流さず、回答にも入れない。回答がそれしか無いときは、それを回答にする。
- `response.output_item.done` の `item` を集め、文章、ツールの呼び出し、断りはここから読む。
- `response.completed`、`response.incomplete`、`response.failed` の `response` から、状態と使用量を読む。どれも来ないまま切れたら失敗。
- `error` は失敗。知らない種類は読み飛ばす。
- 1 つのイベントは 8 MiB、応答の全体は 32 MiB まで。

| 受け取ったもの | 扱い |
| --- | --- |
| `completed` で `function_call` がある | ツールを動かして続ける。最後の呼び出しなら `invalid_output` |
| `completed` で文章がある | 回答 |
| `completed` で `refusal` がある | `refusal` |
| `completed` でどれも無い | `invalid_output` |
| `incomplete`、理由が `max_output_tokens` | `truncated` |
| `incomplete`、理由が `content_filter` | `refusal` |
| `incomplete` のほかの理由 | `invalid_output` |
| `failed`、`error` | code が混雑か残高の不足（HTTP なら 429 になるもの）なら `rate_limit`、ほかは `server` |
| HTTP 401・403 / 429 / 5xx / ほかの 4xx | `auth` / `rate_limit` / `server` / `invalid_request` |
| HTTP 3xx（リダイレクトはたどらない） | `server` |
| 最後のイベントの前に切れた | `connect` |
| 大きすぎる、JSON として読めない | `invalid_output` |
| 時間切れ、中断 / つながらない | `timeout` / `connect` |

失敗は `Failure`（種類、HTTP の番号、決めた一覧にある code だけ）にし、OpenAI の文章や鍵を含めない。画面の文は今と同じ。

サーバーの記録には、今の種類と HTTP の番号に加えて、`provider` と `model` を書く。鍵の誤り、残高の不足、モデル名の誤りを見分けられるよう、OpenAI の `error.code` も書く。書くのは決めておいた値（`invalid_api_key`、`model_not_found`、`insufficient_quota`、`credit_balance_exhausted`、`rate_limit_exceeded`、`unsupported_parameter`、`context_length_exceeded` など）のときだけで、ほかは `other` にする。再試行はしない（要求の時間の上限があるため。Claude と同じ）。

**使用量。** `usage.input_tokens` と `usage.output_tokens` をそのまま足す。キャッシュの分は `input_tokens` に、推論の分は `output_tokens` に含まれる。Claude はキャッシュの分が別なので、足し方が違う。使用量が返らなかった呼び出しは、送った文章から見積もる（Claude と同じ規則）。

**鍵の扱い。** `Authorization: Bearer` で送る。リダイレクトはたどらない。接続先は固定で、テストのときだけ差し替える。

## 共通の部品

Claude の実装から、提供元によらない部分を `backend/internal/aicall` へ移し、両方で使う。振る舞いは変えない。

- `Failure` と種類、HTTP の番号からの分類。
- 使用量の合計と、失敗した呼び出しの見積もり。
- ツールの実行（1 回の応答での件数の上限、送った文章への加算）。
- 動画の案内の文。

移す前に、Claude の今の振る舞いのうちテストで固定されていないもの（HTTP の番号ごとの分類、つながらないとき、画像の見積もり、件数の上限を超えたツールの文の加算）をテストに足し、元のコードで通してから移す。

校正の `aiformat` にも似た失敗の分類があるが、理由の項目が付いた別の型なので、触らない。

`kanban` は、提供元の一覧を持つ。

```go
// ProjectChatModel is one model people can choose in the project chat.
type ProjectChatModel struct {
	Provider string // "claude" or "openai"
	Model    string
	Chatter  ProjectChatter
}
```

`WithProjectChatModels(...ProjectChatModel)` で渡し、起動時の配線はいつもこれを使う。順番は渡し方によらず Claude、OpenAI に固定する。`WithAIChat` は残し、`ProjectChatter` を兼ねるものを渡したときは、モデル名の無い Claude として入れる（`WithAIChat` を使う今のテストはそのまま動く）。両方が Claude を渡したときは、適用の順によらず `WithProjectChatModels` のものを使う。

## 設定

- `OPENAI_API_KEY`: 空なら OpenAI は選べない。前後の空白と改行を除く。
- `OPENAI_MODEL`: 前後の空白と改行を除き、空なら `gpt-6-luna`。画像の入力、ツール、`low` の推論に対応したモデルを使う。
- `deploy-gcp.sh`: 鍵は Secret Manager（`scrum-board-openai-api-key`）からだけ渡し、平文の環境変数にしない。デプロイの後に、秘密の参照であること（渡さなかったときは無いこと）を、Claude の鍵と同じように確かめる。`OPENAI_MODEL` は空でなければ平文で渡す。
- `deploy-gcp.sh` の出力に、OpenAI を有効にしたかを出す。シェルに `export` した別の用途の鍵が、気付かないうちに使われるのを防ぐ。
- `compose.yaml`、`.env.example` にも足し、`export` した鍵が使われる注意を書く。
- README に、鍵の作り方と渡し方、デプロイのたびに渡すこと（渡さないと外れる）、差し替え方、外し方を書く。`docs/ai-ops-limits.md` に、OpenAI の管理画面で費用の上限を確かめる手順を書く。
- `docs/openapi.yaml` と `docs/api.md` に、`provider`、`chatModels`、`formatConfigured`、503 の条件を書く。

## 画面

「AIに聞く」の入力欄の下の並び（「プロジェクト横断で検索」の所）に、「使うAI」の選択を出す。

- 選べるものが 2 つ以上あるときだけ出す。
- 表示は「Claude（claude-haiku-5-5）」「OpenAI（gpt-6-luna）」。
- 実際の送り先が OpenAI のときは、選べるものが 1 つでも、下に「質問とこの会話のやりとり、添付した画像、答えるために読んだアイテムの内容を OpenAI へ送ります。」と出す。文は 1 つだけにする（どちらが答えたかを記録しないので、途中で変えたかは分からない）。
- 「Todoアイテムの作成」のときは使わないので、選べなくする。
- 一覧は後から届くので、選択欄は `<option>` の `[selected]` で結び、表示と送る値を一致させる。
- 覚えた選択が一覧に無いときは先頭を使い、「前に選んだ OpenAI は今は使えないため、Claude を使います。」のように出す。覚えた値は消さない（鍵を戻せば元の選択になる）。
- `provider` は、実際の送り先をいつも送る。画面を開いた後にサーバーの鍵が変わっても、見ていたものと違う相手へは送られず、503 になる。
- 一覧を読めなかったときは、覚えた選択があればそれを、無ければ `claude` を送る。省くと、OpenAI だけのサーバーで、案内を出さないまま OpenAI へ送ってしまう。前の版のサーバーの答えには `chatModels` が無く、`provider` を付けると 400 になる。このときは Claude しか無いので、覚えた選択があっても付けずに送る。

送るときの選択は、送信を押した時点のものを使う。答えを待つ間に続けて送った分も、押した時点の選択で送る。送り先は、押した人が見ていたものと同じでなければならない。

未設定の案内（設定画面と「AIに聞く」）は、「AI は未設定です。サーバーに ANTHROPIC_API_KEY か OPENAI_API_KEY を設定するとチャットが使えます。整形には ANTHROPIC_API_KEY が必要です。」に直す。設定画面の使用量の注記は、「トークン数は概算で、Claude と OpenAI の合計です。各社の請求と一致しない場合があります。」に直す。

## 安全

- OpenAI へは、プロジェクトの内容が送られる。README と SECURITY.md に、送るもの、`store: false` にしていること、監視の記録は残ること、費用の上限は OpenAI の管理画面で設定することを書く。
- API で送ったデータは、組織が自分で許可しない限り、学習に使われない（公式の文書）。
- 鍵を足すと、ログインした全員（お試しを含む）が OpenAI を選べる。

## テスト

- 偽の OpenAI（`httptest`）で、要求の中身（`store`、`include`、`strict`、`effort`、画像、過去の発言、最後の `tool_choice`）、ツールの往復で `output` が変わらずに戻ること、件数の上限、表の全部の終わり方、使用量、見積もり、途中で切れた応答、大きすぎる応答、鍵と相手の文章が失敗に出ないこと、リダイレクトをたどらないこと。
- 経路のテストで、`provider` の省略・指定・不正・未設定、選んだ方だけが呼ばれること、1 日の件数が共通であること、`chatModels` と `configured`。
- 起動時の配線のテストで、鍵の組み合わせ 4 通りの一覧、`Authorization` に鍵が入ること、既定のモデル、接続先の既定値。
- 画面のテストで、選択の表示の条件、利用者ごとに覚えること、一覧が後から届いたときの表示と送る値の一致、続けて送った分の選択、一覧に無い値、OpenAI だけのときの注意と校正の扱い。
- `scripts/check-deploy-anthropic-optional.sh` で、鍵が秘密としてだけ渡ること。

本物の OpenAI とは、鍵が無いので通信していない。鍵を設定した後に確かめることを README に書く（質問、ツールを使う質問、画像、途中で切り替えた会話）。

## 参照した公式の文書（2026-12-25 に確認）

- Responses API: https://developers.openai.com/api/reference/resources/responses/methods/create
- 型の定義: https://github.com/openai/openai-python の `src/openai/types/responses`
- モデル: https://developers.openai.com/api/docs/models/gpt-6-luna
- データの扱い: https://developers.openai.com/api/docs/guides/your-data
- エラー: https://developers.openai.com/api/docs/guides/error-codes
