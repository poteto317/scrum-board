# 起票時の AI 校正の失敗対策（#369）実装プラン

**Goal:** モデルが説明を空で返しても校正を失敗にせず、失敗した場合は理由をログで特定できるようにする。

設計: `docs/superpowers/specs/2026-12-22-card369-proofread-fallback-design.md`

## Global Constraints

- ログに下書き・応答の文面・鍵を含めない。`reason` は固定の語だけ。
- HTTP の応答（ステータス、本文の形）は、空の説明の補完以外は変えない。
- テストを先に書き、失敗を確かめてから実装する。コミットは後の手順で行う。

## Task 1: 空の説明を下書きで補い、検査の理由を返す

Files: `backend/internal/kanban/refined.go`, `refined_handler.go`, `refined_rules_test.go`, `refined_handler_test.go`

Interface: `normalizeRefined(draft Draft, refined RefinedItem) (item RefinedItem, kept bool, reason string)`
（`kept` は下書きの説明で補ったこと。`reason` が空なら合格。値は `title` / `description`）。失敗ログは `logAIFailure(kind, status, reason)` にまとめる。

- [ ] `refined_rules_test.go` の `lost description` / `blank description` を「下書きの説明を使う」期待に変え、理由の文字列を検査する。
      `refined_handler_test.go` の `TestProofreadRejectsLostDescription` を、200 で下書きの説明が返り Info ログ
      `ai card formatting kept draft description` が出るテストに変える。タイトルが空なら 502 で `reason=title`、Info は出ないことも確かめる。
      proofread に 4000 文字の説明を送り、モデルの説明が空なら 200 で同じ 4000 文字が返ることも確かめる。
      `TestRefinedItemRejectsUnusableAIOutputWithoutCreatingACard` から `description lost` と `description became blank` を外し、
      `POST /api/items/refined` が 201 で下書きの説明のカードを作るテストを足す。
- [ ] `go test ./internal/kanban/ -run 'Refined|Proofread'` で失敗を確認する。
- [ ] 実装:

```go
func normalizeRefined(draft Draft, refined RefinedItem) (item RefinedItem, kept bool, reason string) {
	title, description := strings.TrimSpace(refined.Title), strings.TrimSpace(refined.Description)
	if draft.Description == "" {
		description = ""
	} else if description == "" {
		description, kept = draft.Description, true
	}
	if !validTitle(title) {
		return RefinedItem{}, false, "title"
	}
	if !validDescription(description) {
		return RefinedItem{}, false, "description"
	}
	return RefinedItem{Title: title, Description: description}, kept, ""
}
```

  ハンドラ:

```go
stored, kept, reason := normalizeRefined(draft, refined)
if reason != "" {
	logAIFailure("invalid_output", 0, reason)
	aiFailed(w)
	return
}
if kept {
	slog.Info("ai card formatting kept draft description")
}
```

- [ ] テストの成功を確認する。

## Task 2: aiformat の失敗に理由を持たせてログに出す

Files: `backend/internal/aiformat/failure.go`, `formatter.go`, `formatter_test.go`, `backend/internal/kanban/refined.go`, `refined_handler.go`, `refined_handler_test.go`

Interface: `Failure{Kind string; Status int; Reason string}`、`FailureReason() string`。
`kanban.FormatFailure` は変えない（チャットのログと課金見積もりも使い、`aichat.Failure` が外れるため）。
`logFormatFailure` だけが `interface{ FailureReason() string }` を `errors.As` で調べる。

- [ ] `formatter_test.go` の `invalid_output` の各ケースで `Reason` を検査する:
      `response`（壊れた 200 の本文）、`empty_body`（`null`）、`stop_reason`、`no_text`（text ブロック無し）、`parse`（JSON の不備）。
      ハンドラのテストで、ログに `reason=parse` が出て下書きの文面が出ないことを確かめる。
- [ ] 失敗を確認する。
- [ ] 実装: `classify` の末尾は `Reason: "response"`。`formatter.go` は `json.Marshal` 失敗 `encode`、`message == nil` は `empty_body`、
      想定外の `StopReason` は `stop_reason`、`text.Len() == 0` は `no_text`（`parse` の前）、`parse` の失敗は `parse`。
      `logFormatFailure` は理由が空でなければ `"reason"` を足す。
- [ ] テストの成功を確認する。

## Task 3: プロンプトと文書

Files: `backend/internal/aiformat/prompt.go`, `docs/api.md`

- [ ] プロンプトの「下書きの description が空なら…」の行の後ろに
      「下書きの description が空でなければ、title と同じ内容でも description を空にしない。」を足す。
- [ ] `docs/api.md` と `docs/openapi.yaml` に、空の説明を 502 とする記述があれば直す。
- [ ] `cd backend && go vet ./... && go test ./...`、`python3 scripts/check-openapi-routes.py`。
