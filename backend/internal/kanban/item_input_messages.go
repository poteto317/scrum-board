package kanban

// Rejections of item input. Some are shared between handlers and fail().
const (
	msgAssigneeRequired   = "assignee を指定してください。"
	msgAccessNotHere      = "アクセス設定は専用 API で更新してください。"
	msgInvalidRelated     = "関連の内容を確認してください（アイテム番号・URL・重複・自分自身は不可）。"
	msgInvalidAssignee    = "対応者は60文字以内で、制御文字を含めず入力してください。"
	msgInvalidCloseReason = "Close理由は2000文字以内で入力してください。"
	msgInvalidFavorite    = "お気に入りは true または false で指定してください。"
	msgInvalidDueAt       = "期限はタイムゾーン付きの日時（例: 2026-11-17T08:30:00Z）で指定してください。"
	msgNoChange           = "変更するプロパティが必要です。"
	msgInvalidPRURL       = "GitHub PRのURLを入力してください。例: https://github.com/owner/repo/pull/1"
	msgInvalidTitle       = "タイトルは1〜200文字で入力してください。"
	msgInvalidDescription = "説明は10000文字以内で入力してください。"
	msgInvalidSolution    = "ソリューションは10000文字以内で入力してください。"
	msgInvalidColumn      = "ステータスを選んでください。"
	msgInvalidProject     = "プロジェクトを確認してください。"
	msgInvalidNewItem     = "タイトルは1〜200文字、説明は10000文字以内で入力し、ステータスを選んでください。"
)
