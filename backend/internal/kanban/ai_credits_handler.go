package kanban

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
)

func (h handler) getAICredits(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireUser(w, r); !ok {
		return
	}
	h.replyAICredits(w, r)
}

func (h handler) putAICredits(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	if !isJSONRequest(r) {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"message": "Content-Typeはapplication/jsonにしてください。"})
		return
	}
	var body struct {
		LimitTokens json.RawMessage `json:"limitTokens"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.LimitTokens == nil {
		invalid(w, "limitTokens が必要です。")
		return
	}
	raw := strings.TrimSpace(string(body.LimitTokens))
	if raw == "null" {
		if err := h.repo.SetAICreditLimit(r.Context(), nil); err != nil {
			fail(w, err)
			return
		}
		auditAICreditsUpdate(actor.ID, clientIP(r), true, nil)
		h.replyAICredits(w, r)
		return
	}
	lim, ok := parseAICreditLimitJSON(w, body.LimitTokens)
	if !ok {
		return
	}
	if err := h.repo.SetAICreditLimit(r.Context(), &lim); err != nil {
		fail(w, err)
		return
	}
	auditAICreditsUpdate(actor.ID, clientIP(r), false, &lim)
	h.replyAICredits(w, r)
}

func (h handler) replyAICredits(w http.ResponseWriter, r *http.Request) {
	u, err := h.repo.GetAIUsage(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	// configured matches GET /api/ai/usage (a chat is wired when a provider's API key is set).
	h = h.withStoredClaude(r.Context()).withStoredOpenAI(r.Context())
	view := BuildAICreditsView(u, h.aiChatConfigured())
	actor, ok := requireUser(w, r)
	if !ok {
		return
	}
	if actor.Role != RoleAdmin {
		view = hideWorkspaceUsage(view)
	} else {
		view.CanSaveClaudeKey = h.claudeStore != nil
		view.CanSaveOpenAIKey = h.openAIStore != nil
	}
	hidden, err := h.repo.HiddenChatModels(r.Context(), actor.ID)
	if err != nil {
		fail(w, err)
		return
	}
	view.AvailableChatModels = h.projectModels.views()
	visible := h.projectModels.visible(hidden)
	view.ChatModels, view.FormatConfigured = visible.views(), h.formatter != nil || visible.canFormat()
	if view.Daily, err = h.aiDailyView(r.Context()); err != nil {
		fail(w, err)
		return
	}
	if view.SelfSignUpDaily, err = h.selfSignUpDailyView(r.Context()); err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, view)
}

func parseAICreditLimitJSON(w http.ResponseWriter, raw json.RawMessage) (int64, bool) {
	var num json.Number
	if err := json.Unmarshal(raw, &num); err != nil {
		invalid(w, "limitTokens は0以上の整数、または null で指定してください。")
		return 0, false
	}
	f, err := num.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f > float64(math.MaxInt64) {
		invalid(w, "limitTokens は0以上の整数、または null で指定してください。")
		return 0, false
	}
	return int64(f), true
}

// rejectIfAICreditLimitReached writes 429 ai_credit_limit when the workspace token budget is exhausted.
// Call before acquireSlot so a rejected request does not consume the shared semaphore.
func (h handler) rejectIfAICreditLimitReached(w http.ResponseWriter, r *http.Request, writeErr func(http.ResponseWriter, int, string, string)) bool {
	_, ok := h.aiUsageUnlessCreditLimitReached(w, r, writeErr)
	return !ok
}

// aiUsageUnlessCreditLimitReached reads the workspace AI usage and returns it while the credit
// limit is not reached (ok is true). Otherwise it answers the request itself (429 ai_credit_limit,
// or the read failure) and ok is false. Like rejectIfAICreditLimitReached, call it before acquireSlot.
func (h handler) aiUsageUnlessCreditLimitReached(w http.ResponseWriter, r *http.Request, writeErr func(http.ResponseWriter, int, string, string)) (AIUsage, bool) {
	u, err := h.repo.GetAIUsage(r.Context())
	if err != nil {
		fail(w, err)
		return AIUsage{}, false
	}
	if u.CreditLimitExceeded() {
		writeErr(w, http.StatusTooManyRequests, "ai_credit_limit", "AI利用上限に達しています。")
		return AIUsage{}, false
	}
	return u, true
}

// registerAICreditRoutes registers the AI usage and credit routes.
func registerAICreditRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/ai/usage", h.getAIUsage)
	mux.HandleFunc("GET /api/ai/credits", h.getAICredits)
	mux.HandleFunc("PUT /api/ai/chat-models", h.putChatModels)
	mux.HandleFunc("GET /api/ai/openai-key", h.getOpenAIKey)
	mux.HandleFunc("GET /api/ai/claude-key", h.getClaudeKey)
	mux.HandleFunc("PUT /api/ai/claude-key", h.putClaudeKey)
	mux.HandleFunc("PUT /api/ai/openai-key", h.putOpenAIKey)
	mux.HandleFunc("PUT /api/ai/credits", h.putAICredits)
}
