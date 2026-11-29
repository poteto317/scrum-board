# カード 183: プロジェクト AI チャットのプロンプトキャッシュ

## 決めたこと

- **今回の範囲はプロンプトキャッシュと利用量集計のみ。** 回答のストリーミング（SSE・TimeoutHandler・nginx buffering・FE 逐次表示）はスコープ外。切り出し: [Todo #218](https://scrum-board-ajs5phscdq-an.a.run.app/items/218?project=1)。
- 対象は **プロジェクト AI チャット**（`ChatWithTools` / `postProjectAIChat`）。アイテム単発 `Messages.New` は今回触らない。
- Anthropic の `cache_control: ephemeral` を、安定プレフィックスの末尾に付ける（下記「リクエスト」）。最小トークン未満で **書き込み／読み取りが 0** でもエラーにしない。カード完了条件の「キャッシュの読み取りが使われ」は、**(1) リクエストに breakpoint を載せる**ことと **(2) Usage の cache 分を合算する**ことで満たす（実 API で `cache_read_input_tokens > 0` はモデル／サイズ依存のため受け入れ必須にしない）。
- 利用量: API の `cache_creation_input_tokens` / `cache_read_input_tokens` を集計に含める。課金・表示上の **input 合計**は「通常 input + cache creation + cache read」とし、既存の `inputTokens` 集計・メッセージ行・GET usage が過小にならないようにする（別フィールド公開は必須ではないが、内部では区別して合算する）。
- HTTP 応答形は現状どおり一括 JSON。FE・nginx・`TimeoutHandler` は変更しない。

## 背景

ツールループ（最大 4 回）のたびに system・tools・履歴を全部送り直しており、`cache_control` が無い。2 回目以降も同じ先頭にフル料金が掛かる。ストリーミングは #218。

## 設計

### リクエスト

`toolLoopRequest` で（現状 system は常に TextBlock 1 個）:

1. `System` の **末尾 TextBlock**（現状は唯一のブロック）に `CacheControl: ephemeral` を付ける。将来複数ブロックになっても末尾の TextBlock に付ける。
2. `Tools` があるとき、**最後のツール**に `CacheControl: ephemeral` を付ける（定義列の安定プレフィックス末尾）。
3. `Messages` が空でなければ、**最後の Message の Content を後ろから走査**し、最初に見つかった **text ブロック**に `CacheControl: ephemeral` を付ける。末尾が `tool_result` / `tool_use` のみで text が無いときは **メッセージ側の breakpoint は付けない**（system・tools の breakpoint は残す）。ツール結果追加後の次呼び出しでも、この規則をそのまま適用する。

SDK は `backend/go.mod` の `github.com/anthropics/anthropic-sdk-go/v2`（安定 API の `CacheControlEphemeralParam` / `NewCacheControlEphemeralParam`）を使う。

### 利用量

Anthropic `Usage` では `input_tokens` と `cache_creation_input_tokens` / `cache_read_input_tokens` は **排他**（cache 分は `input_tokens` に含まれない）。`usageTotal.add` は `InputTokens + CacheCreationInputTokens + CacheReadInputTokens` を **記録用 input 合計**とする。出力は `OutputTokens` のみ。

- **Limit / クレジット**: 既存どおり `UsedTokens = input合計 + output`。cache_read の請求単価が安くても limit は「過小計上回避」側（生トークン合算）を維持する。請求金額の近似は今回やらない。
- **失敗時**: `estimateFailedCall` は従来の本文推定のみ。cache フィールドは足さない。ループ途中の成功呼び出し分だけ `add` 済みの cache 合算を残し、失敗分は推定 input のみ加算する。
- **混在**: アイテム AI・refined など cache 非対応経路も同じ `AIUsage` に入る。GET usage の `inputTokens` は経路混在の合算であり、cache 専用内訳は出さない。

`recordProjectChatUsage` / アシスタント行の `inputTokens` は合算後の値。OpenAPI の usage 形は変えない。

### テスト

- `toolLoopRequest`（または同等の組み立て）が system / 末尾 tool / 末尾 message に `cache_control` を載せる単体テスト。
- `usageTotal.add` が cache creation/read を input 合計に入れる単体テスト（フェイク Usage）。
- 既存のプロジェクトチャット HTTP テストが壊れないこと（モック usage は従来フィールドで足りる）。

## 受け入れ

- 各モデル呼び出しのリクエストに、上記規則どおり breakpoint がある（単体で固定。2 回目以降も同様に載る）。
- Usage 合算が cache creation/read を input に含める（単体で固定）。実 API の `cache_read > 0` は必須にしない。
- ストリーミング・TimeoutHandler・nginx・FE は未変更。

## 範囲外

- SSE / 逐次表示（#218）
- アイテム AI チャット・refined 等へのキャッシュ（usage 集計には混在しうるが breakpoint は付けない）
- モデル・maxTokens・ツール上限の変更
- usage API への cache 専用フィールド追加（必要なら後続）
- 請求金額（単価差）の近似
