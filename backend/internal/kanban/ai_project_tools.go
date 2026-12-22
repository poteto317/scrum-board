package kanban

// Tools of the project chat. The read tools (search_items, get_item) only read, and only what
// the asking user may view. When cross-project search is off they stay inside the URL project;
// when on they cover every project. Trashed items do not exist for them; archived ones do.
//
// The proposal tools (propose_*) change nothing: they collect proposals that are stored with
// the answer and applied by the user on the screen (ai_project_tool_proposals.go). Proposals
// always target the URL project only. list_recurring_rules and recurring propose_* also stay on
// the URL project even when cross-project search is on.
//
// This file is what the model is told about each tool (description and input schema). Which
// name has which of them, and what runs, is the table in ai_project_tool_table.go. Reading an
// input and building a result live with each tool (ai_project_tool_search_items.go,
// ai_project_tool_get_item.go).

import "fmt"

const (
	toolSearchItems = "search_items"
	toolGetItem     = "get_item"

	sortUpdated = "updated"
	sortDue     = "due"
)

// projectChatTools is the tool list given to the model.
func projectChatTools(crossProject bool) []ChatTool {
	tools := make([]ChatTool, 0, len(projectTools))
	for _, t := range projectTools {
		tool := t.spec(crossProject)
		tool.Name = t.name
		tools = append(tools, tool)
	}
	return tools
}

// stringProperty is the schema of one string input.
func stringProperty(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

// proposeScopeNote keeps proposals on the URL project when the chat reads across projects.
func proposeScopeNote(crossProject bool) string {
	if !crossProject {
		return ""
	}
	return "提案は現在のプロジェクトのアイテムだけ。他プロジェクトの番号では提案しない。"
}

func searchItemsSpec(crossProject bool) ChatTool {
	searchDesc := "このプロジェクトのアイテムを検索する。結果は {matchCount, total, truncated, items} で、items は {number, projectId, projectName, title, status, labels, assignee, dueAt, doneAt, archived, updatedAt, snippet}。" +
		"total が items の件数より多いときは offset で続きを取れる。truncated が true のときは、全件は見ていない。件数を答えるときは matchCount（条件に合う全件の数）を使う。本文やコメントを読むには get_item を使う。"
	if crossProject {
		searchDesc = "閲覧できる全プロジェクトのアイテムを検索する。結果は {matchCount, total, truncated, items} で、items は {number, projectId, projectName, title, status, labels, assignee, dueAt, doneAt, archived, updatedAt, snippet}。" +
			"total が items の件数より多いときは offset で続きを取れる。truncated が true のときは、全件は見ていない。件数を答えるときは matchCount（条件に合う全件の数）を使う。本文やコメントを読むには get_item（projectId 必須）を使う。"
	}
	return ChatTool{
		Description: searchDesc,
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"query":  stringProperty("検索語。空白区切りはすべて含むもの（AND）。タイトル・説明・ソリューション・コメントの部分一致。#12 のような語は番号にも一致する。省略すると絞り込まない。"),
				"status": stringProperty("列の名前（例: Todo、Doing、Done）で絞り込む。"),
				"labels": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "ラベルの名前（配列。複数指定時はすべて付いているもの＝AND で絞り込む。省略または空配列なら絞り込まない）。",
				},
				"assignee": stringProperty("担当の名前（完全一致）で絞り込む。"),
				"dueFrom":  stringProperty("期限がこの日以降のものに絞る。YYYY-MM-DD（日本時間）。"),
				"dueTo":    stringProperty("期限がこの日以前のものに絞る。YYYY-MM-DD（日本時間）。"),
				"doneFrom": stringProperty("完了日時（Done/Close に入った時刻）がこの日以降のものに絞る。YYYY-MM-DD（日本時間）。"),
				"doneTo":   stringProperty("完了日時（Done/Close に入った時刻）がこの日以前のものに絞る。YYYY-MM-DD（日本時間）。"),
				"sort": map[string]any{
					"type": "string", "enum": []string{sortUpdated, sortDue},
					"description": "updated は更新の新しい順（既定）。due は期限の近い順（期限なしは最後）。",
				},
				"limit": map[string]any{"type": "integer", "description": fmt.Sprintf(
					"返す件数。%d〜%d、既定は %d。", searchItemsMinLimit, searchItemsMaxLimit, searchItemsDefaultLimit)},
				"offset": map[string]any{"type": "integer", "description": fmt.Sprintf(
					"先頭から飛ばす件数。0〜%d、既定は 0。", searchItemsMaxOffset)},
			},
		},
	}
}

func getItemSpec(crossProject bool) ChatTool {
	getDesc := "このプロジェクトのアイテム 1 件を番号で開き、タイトル・説明・ソリューション・状態・ラベル・担当・期限・コメント（新しい 30 件）を返す。"
	getProps := map[string]any{
		"number": map[string]any{"type": "integer", "description": "アイテムの番号（#12 なら 12）。"},
	}
	getRequired := []string{"number"}
	if crossProject {
		getDesc = "閲覧できるプロジェクトのアイテム 1 件を projectId と番号で開き、タイトル・説明・ソリューション・状態・ラベル・担当・期限・コメント（新しい 30 件）を返す。projectId は必須。"
		getProps["projectId"] = map[string]any{"type": "integer", "description": "アイテムが属するプロジェクトの ID。"}
		getRequired = []string{"number", "projectId"}
	}
	return ChatTool{
		Description: getDesc,
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties":           getProps,
			"required":             getRequired,
		},
	}
}

func proposeStatusChangeSpec(crossProject bool) ChatTool {
	// The screen applies it right after the answer, except after a cross-project search.
	applied := "画面の応答直後に変更され、利用者は元に戻せる。"
	if crossProject {
		applied = "利用者が画面で適用するまで反映されない。"
	}
	return ChatTool{
		Description: "アイテム 1 件のステータス（列）の変更を提案する。ツール実行時点ではアイテムは変わらない。" + applied +
			"利用者が頼んだときだけ使う。結果は {proposed, kind}。" + proposeScopeNote(crossProject),
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"number": map[string]any{"type": "integer", "description": "アイテムの番号（#12 なら 12）。"},
				"status": stringProperty("移動先の列の名前（例: Todo、Doing、Done）。"),
			},
			"required": []string{"number", "status"},
		},
	}
}

func proposeDescriptionEditSpec(crossProject bool) ChatTool {
	return ChatTool{
		Description: "アイテム 1 件の説明の書き換えを提案する。ツール実行時点ではアイテムは変わらない。利用者が画面で適用するまで反映されない。" +
			"利用者が頼んだときだけ使う。先に get_item で今の説明を読む。結果は {proposed, kind}。" + proposeScopeNote(crossProject),
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"number":      map[string]any{"type": "integer", "description": "アイテムの番号（#12 なら 12）。"},
				"description": stringProperty("置き換え後の説明の全文（10000 文字以内）。変える部分だけではなく、全体を書く。"),
			},
			"required": []string{"number", "description"},
		},
	}
}

func proposeItemCreateSpec(_ bool) ChatTool {
	return ChatTool{
		Description: "アイテムの新規作成を提案する。作られるのは Todo の列（列は選べない）。ツール実行時点では作られない。画面の応答直後に起票され、利用者は Undo できる。" +
			"利用者が頼んだときだけ使う。結果は {proposed, kind}。",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"title":       stringProperty("タイトル（1〜200 文字）。"),
				"description": stringProperty("説明（10000 文字以内）。省略すると空。"),
			},
			"required": []string{"title"},
		},
	}
}

func proposeColumnCreateSpec(_ bool) ChatTool {
	return ChatTool{
		Description: "ボードの列の追加を提案する。ツール実行時点では作られない。利用者が画面で適用するまで反映されない。" +
			"追加した列は全プロジェクトに表示され、削除できない。利用者が頼んだときだけ使う。結果は {proposed, kind}。",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"name": stringProperty("列の名前（1〜60 文字）。Done と Close は使えない。"),
			},
			"required": []string{"name"},
		},
	}
}

func listRecurringRulesSpec(_ bool) ChatTool {
	return ChatTool{
		Description: "このプロジェクトの繰り返しルール一覧を返す（id, name, title, cron, timezone, enabled, lastFiredAt, columnId）。停止・削除の提案の前に必ず呼ぶ。" + recurringToolsDescription(),
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties":           map[string]any{},
		},
	}
}

func proposeRecurringCreateSpec(_ bool) ChatTool {
	return ChatTool{
		Description: "繰り返しルールの新規作成を提案する。ツール実行時点では作られない。利用者が画面で適用するまで反映されない。" +
			"利用者が頼んだときだけ使う。結果は {proposed, kind}。列は columnName（既定 Todo）。タイムゾーン省略時は Asia/Tokyo。" + recurringToolsDescription(),
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"name":        stringProperty("管理用の名称（1〜80 文字）。"),
				"title":       stringProperty("起票タイトル（1〜200 文字）。"),
				"description": stringProperty("起票説明（10000 文字以内）。省略すると空。"),
				"cron":        stringProperty("cron 式（5 フィールド）。"),
				"timezone":    stringProperty("タイムゾーン（IANA）。省略すると Asia/Tokyo。"),
				"columnName":  stringProperty("起票先の列の名前。省略すると Todo。"),
			},
			"required": []string{"name", "title", "cron"},
		},
	}
}

func proposeRecurringSetEnabledSpec(_ bool) ChatTool {
	return ChatTool{
		Description: "繰り返しルールの有効／無効の切り替えを提案する。先に list_recurring_rules で対象を確認する。利用者が画面で適用するまで反映されない。" +
			"利用者が頼んだときだけ使う。結果は {proposed, kind}。" + recurringToolsDescription(),
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"id":      map[string]any{"type": "integer", "description": "繰り返しルールの id。"},
				"enabled": map[string]any{"type": "boolean", "description": "true で有効化、false で無効化。"},
			},
			"required": []string{"id", "enabled"},
		},
	}
}

func proposeRecurringDeleteSpec(_ bool) ChatTool {
	return ChatTool{
		Description: "繰り返しルールの削除を提案する。先に list_recurring_rules で対象を確認する。利用者が画面で適用するまで反映されない。" +
			"利用者が頼んだときだけ使う。結果は {proposed, kind}。" + recurringToolsDescription(),
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"id": map[string]any{"type": "integer", "description": "繰り返しルールの id。"},
			},
			"required": []string{"id"},
		},
	}
}
