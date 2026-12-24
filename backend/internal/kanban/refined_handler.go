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

func (h handler) formatItemDraft(w http.ResponseWriter, r *http.Request, create bool) {
	if !isJSONRequest(r) {
		refinedError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Typeはapplication/jsonにしてください。")
		return
	}
	var draft Draft
	if !decode(w, r, &draft) {
		return
	}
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
	if h.formatter == nil {
		refinedError(w, http.StatusServiceUnavailable, "ai_not_configured", "AI整形が設定されていません。サーバーにANTHROPIC_API_KEYを設定してください。")
		return
	}
	if h.rejectIfAICreditLimitReached(w, r, refinedError) {
		return
	}
	rateUser, rateAt, rateReserved, rateLimited := h.reserveAIRateLimit(r)
	if rateLimited {
		writeAIRateLimited(w, refinedError)
		return
	}
	keepRate := false
	defer func() {
		if !keepRate {
			h.releaseAIRateLimit(rateUser, rateAt, rateReserved)
		}
	}()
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
	keepRate = true // model call starts; reservation counts even if Format fails
	refined, inTok, outTok, err := h.formatter.Format(aiCtx, draft)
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
	if err != nil {
		storageFailed(w, "create")
		return
	}
	reply(w, http.StatusCreated, card)
}
