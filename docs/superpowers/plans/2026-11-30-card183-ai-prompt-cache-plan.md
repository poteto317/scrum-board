# カード 183: プロンプトキャッシュ実装プラン

設計: `docs/superpowers/specs/2026-11-30-card183-ai-prompt-cache-design.md`

## 順序

A（usage 合算）→ B（request breakpoints）→ C（kanban 回帰）。コミットはしない（`/feature`）。

## タスク

- [x] A. `usageTotal.add`（`backend/internal/aichat/chatter_tools.go`）が `InputTokens + CacheCreationInputTokens + CacheReadInputTokens` を `in` に入れる（`anthropic.Usage`）。`estimateFailedCall` は現状のまま（cache 不加算）。breakpoint は `toolParams` ではなく **`toolLoopRequest`**（または同ファイル非公開ヘルパ）側。テストは **`chatter_tools_test.go`**:
  - フェイク `Usage` で合算
  - `TestChatWithToolsLaterFailureKeepsUsageAndEstimatesTheFailedCall` を拡張（成功呼び出し fixture に cache 分を載せ、成功分の合算が残り、失敗推定に cache が混ざらないこと）。必要なら `toolUseJSON` の usage フィールドを更新
  - 検証: `cd backend && go test ./internal/aichat/ -count=1 -run 'Usage|Cache|ToolLoop|ChatWithTools'`
- [x] B. `toolLoopRequest` で breakpoint（`toolDefs` はループ外 1 回組み立てた配列の末尾 Tool に付与）。テストは **`chatter_tools_test.go`** table-driven（`-run 'Cache|ToolLoop'`）:
  - system 末尾 TextBlock に ephemeral
  - tools あり → 最後の Tool に ephemeral
  - messages 末尾が text → その text に ephemeral
  - messages 末尾が tool_result のみ → messages 側は無し（system/tools は有り）
  - tools なし / messages 空でも system（と該当するもの）は有り
  - ツールループ後の `[]MessageParam`（assistant tool_use + user tool_result）でも規則どおり
- [x] C. kanban: プロジェクトチャットの fake usage が **合算後 input** で記録・GET usage に載ることは既存 `TestProjectAIChatRunsToolsAndStoresOnlyTheFinalAnswer`（assistant / GetAIUsage が chatter 返却値を固定）で充足。追加差分なし。既存 Project AI / AIUsage テスト GREEN。
  - 検証: `cd backend && go test ./internal/kanban/ -count=1 -run 'ProjectAI|AIChat|AIUsage'`
## 受け入れ対応

| 設計 | タスク |
| --- | --- |
| breakpoint 規則・2 回目以降も載る | B |
| Usage 合算・失敗時の扱い | A |
| record / GET usage の過小計上回避 | A + C |
| 既存 HTTP GREEN・FE/nginx 非変更 | C（差分なし確認） |

## 全体検証

```sh
cd backend && go test ./internal/aichat/ -count=1 -run 'Usage|Cache|ToolLoop|ChatWithTools'
cd backend && go test ./internal/kanban/ -count=1 -run 'ProjectAI|AIChat|AIUsage'
```

## 範囲外

- #218 ストリーミング
- アイテム AI キャッシュ
- OpenAPI usage 形の変更
- 実 API の `cache_read > 0` 必須化
