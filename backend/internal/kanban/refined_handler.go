package kanban

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"
)

const todoColumnName = "Todo"

// refinedError writes the fixed {message, code} body. It never includes upstream text, drafts or keys.
func refinedError(w http.ResponseWriter, status int, code, message string) {
	reply(w, status, map[string]string{"message": message, "code": code})
}

// aiFailed is the one response for every way the AI step can fail, so callers cannot tell failures apart or learn upstream details.
func aiFailed(w http.ResponseWriter) {
	refinedError(w, http.StatusBadGateway, "ai_failed", "AIによる整形に失敗しました。時間をおいて再試行してください。")
}

// storageFailed answers a repository failure with a fixed 500; only the stage is logged, never the error text.
func storageFailed(w http.ResponseWriter, stage string) {
	slog.Error("refined card storage failed", "stage", stage)
	refinedError(w, http.StatusInternalServerError, "server_error", "処理に失敗しました。時間をおいて再試行してください。")
}

func isJSONRequest(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

// aiContext limits one AI call to maxAIDuration, and to what the request has left after keeping createReserve for storing the card.
func aiContext(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	limit := maxAIDuration
	if deadline, ok := ctx.Deadline(); ok {
		left := time.Until(deadline) - createReserve
		if left <= 0 {
			return ctx, func() {}, false
		}
		limit = min(limit, left)
	}
	aiCtx, cancel := context.WithTimeout(ctx, limit)
	return aiCtx, cancel, true
}

// acquireSlot takes one of the limited concurrent AI call slots without waiting.
func (h handler) acquireSlot() (release func(), ok bool) {
	select {
	case h.slots <- struct{}{}:
		return func() { <-h.slots }, true
	default:
		return nil, false
	}
}

func logFormatFailure(err error) {
	kind, status := "unknown", 0
	var failure FormatFailure
	if errors.As(err, &failure) {
		kind, status = failure.FailureKind(), failure.UpstreamStatus()
	}
	reason := ""
	var reasoned interface{ FailureReason() string }
	if errors.As(err, &reasoned) {
		reason = reasoned.FailureReason()
	}
	logAIFailure(kind, status, reason)
}

// logAIFailure logs only fixed words and the status: error strings may carry the key, the draft or the upstream body.
func logAIFailure(kind string, status int, reason string) {
	attrs := []any{"kind", kind, "upstream_status", status}
	if reason != "" {
		attrs = append(attrs, "reason", reason)
	}
	slog.Error("ai card formatting failed", attrs...)
}

// createRefinedItem files a Todo card whose title and description were tidied by the AI from the caller's draft.
func (h handler) createRefinedItem(w http.ResponseWriter, r *http.Request) {
	h.formatItemDraft(w, r, true)
}

func (h handler) proofreadItem(w http.ResponseWriter, r *http.Request) {
	h.formatItemDraft(w, r, false)
}

// proofreadRequest is the body of POST /api/items/proofread: a draft and, optionally, the AI to
// tidy it with. POST /api/items/refined takes a Draft only.
type proofreadRequest struct {
	Draft
	Provider *string `json:"provider"`
	Model    *string `json:"model"`
}

// decodeFormatRequest reads the draft and, for proofreading, the AI it names. It answers 415 or
// 400 itself.
func decodeFormatRequest(w http.ResponseWriter, r *http.Request, create bool) (proofreadRequest, bool) {
	var req proofreadRequest
	if !isJSONRequest(r) {
		refinedError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Typeはapplication/jsonにしてください。")
		return req, false
	}
	if create {
		return req, decode(w, r, &req.Draft)
	}
	if !decode(w, r, &req) {
		return req, false
	}
	if problem := checkChatModelChoice(req.Provider, req.Model); problem != "" {
		invalid(w, problem)
		return req, false
	}
	return req, true
}

// formatterFor is the formatter of the named model, or the configured Claude one when no provider
// is named. It answers a rejection itself. A provider without a usable model is never replaced by
// another one: the person chose who gets the draft.
func (h handler) formatterFor(w http.ResponseWriter, r *http.Request, provider, name *string) (ItemFormatter, bool) {
	if provider == nil {
		h = h.withStoredClaude(r.Context())
		if h.formatter == nil {
			refinedError(w, http.StatusServiceUnavailable, "ai_not_configured", "AI整形が設定されていません。管理者にClaudeのキー設定と保存先の確認を依頼してください。")
			return nil, false
		}
		return h.formatter, true
	}
	var userID int64
	if u, ok := CurrentUser(r.Context()); ok {
		userID = u.ID
	}
	_, visible, err := h.chatModelsFor(r.Context(), userID, *provider)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	model, ok := visible.choose(*provider, name)
	if !ok && name != nil {
		invalid(w, msgChooseChatModel)
		return nil, false
	}
	if !ok || model.Formatter == nil {
		refinedError(w, http.StatusServiceUnavailable, "ai_not_configured", "選んだAIは設定されていません。")
		return nil, false
	}
	return model.Formatter, true
}

func (h handler) formatItemDraft(w http.ResponseWriter, r *http.Request, create bool) {
	req, ok := decodeFormatRequest(w, r, create)
	if !ok {
		return
	}
	draft := req.Draft
	var problem string
	if create {
		draft, problem = normalizeDraft(draft)
	} else {
		draft, problem = normalizeDraftLimit(draft, 4000) // Chat composer limit.
	}
	if problem != "" {
		invalid(w, problem)
		return
	}
	formatter, ok := h.formatterFor(w, r, req.Provider, req.Model)
	if !ok {
		return
	}
	if h.rejectIfAICreditLimitReached(w, r, refinedError) {
		return
	}
	use, ok := h.reserveAIUse(w, r, AIDailyFormat, refinedError)
	if !ok {
		return
	}
	defer use.release()
	// Resolve the project and the column before spending money on the AI call.
	var project int64
	var todo Column
	if create {
		var err error
		project, err = h.repo.ActiveProjectID(r.Context())
		if err != nil {
			storageFailed(w, "project")
			return
		}
		if project == 0 {
			fail(w, ErrProject)
			return
		}
		todo, err = h.repo.GetColumnByName(r.Context(), project, todoColumnName)
		if err != nil {
			storageFailed(w, "column")
			return
		}
	}
	release, acquired := h.acquireSlot()
	if !acquired {
		refinedError(w, http.StatusTooManyRequests, "ai_busy", "AI整形が混み合っています。少し待って再試行してください。")
		return
	}
	defer release()
	aiCtx, cancel, hasTime := aiContext(r.Context())
	defer cancel()
	if !hasTime {
		slog.Error("ai card formatting skipped", "kind", "no_time")
		aiFailed(w)
		return
	}
	use.count() // model call starts; counts even if Format fails
	refined, inTok, outTok, err := formatter.Format(aiCtx, draft)
	h.applyAIUsageAfterCall(r.Context(), err, inTok, outTok, RefinedEstimateInput(draft))
	if err != nil {
		logFormatFailure(err)
		aiFailed(w)
		return
	}
	stored, kept, reason := normalizeRefined(draft, refined)
	if reason != "" {
		logAIFailure("invalid_output", 0, reason)
		aiFailed(w)
		return
	}
	if kept {
		slog.Info("ai card formatting kept draft description")
	}
	if !create {
		reply(w, http.StatusOK, stored)
		return
	}
	// The project of the column: the active one may have changed while the AI was working.
	in := ItemInput{ProjectID: &project, ColumnID: todo.ID, Title: stored.Title, Description: stored.Description}
	if u, ok := CurrentUser(r.Context()); ok {
		id := u.ID
		in.CreatedByUserID = &id
	}
	card, err := h.repo.CreateItem(r.Context(), in)
	if errors.Is(err, ErrItemLimit) {
		fail(w, err)
		return
	}
	if err != nil {
		storageFailed(w, "create")
		return
	}
	reply(w, http.StatusCreated, card)
}
