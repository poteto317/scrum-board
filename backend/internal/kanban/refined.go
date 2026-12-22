package kanban

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Draft is the caller's rough title and description; both are already trimmed when they reach a ItemFormatter.
type Draft struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// RefinedItem is the formatter's result, validated again by the handler before anything is stored.
type RefinedItem struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// ItemFormatter turns a draft into a tidy title and description (the AI behind POST /api/items/refined).
// inTok/outTok are provider usage for the call (0,0 when unknown); the handler adds them to ai_usage.
type ItemFormatter interface {
	Format(context.Context, Draft) (item RefinedItem, inTok, outTok int64, err error)
}

// FormatFailure lets a formatter report why it failed without exposing upstream text.
type FormatFailure interface {
	error
	FailureKind() string
	UpstreamStatus() int
}

const (
	maxDraftTitleRunes       = 200
	maxDraftDescriptionRunes = 2000
	maxConcurrentFormats     = 4
	// maxAIDuration plus createReserve must stay below RequestTimeout so the AI call can never use the whole request.
	maxAIDuration = 10 * time.Second
	createReserve = 3 * time.Second
	// RequestTimeout is the overall limit the server applies to every request.
	RequestTimeout = 15 * time.Second
)

// normalizeDraft trims the caller's draft and checks the draft rules. A non-empty problem is the 400 message.
func normalizeDraft(d Draft) (Draft, string) {
	return normalizeDraftLimit(d, maxDraftDescriptionRunes)
}

func normalizeDraftLimit(d Draft, limit int) (Draft, string) {
	d.Title, d.Description = strings.TrimSpace(d.Title), strings.TrimSpace(d.Description)
	if d.Title == "" && d.Description == "" {
		return d, "タイトルか説明のどちらかを入力してください。"
	}
	if utf8.RuneCountInString(d.Title) > maxDraftTitleRunes || utf8.RuneCountInString(d.Description) > limit {
		return d, fmt.Sprintf("下書きのタイトルは200文字以内、説明は%d文字以内で入力してください。", limit)
	}
	return d, ""
}

// normalizeRefined applies the storage rules to what the AI returned for a draft: trimmed values, the stored title and
// description limits, and no invented description for an empty draft description. An empty description for a non-empty
// draft keeps the draft's own text, reported as kept. A non-empty reason names the check that rejected the output.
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
