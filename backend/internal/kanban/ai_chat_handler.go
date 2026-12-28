package kanban

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// aiChatError writes the fixed {message, code} body. It never includes upstream text.
func aiChatError(w http.ResponseWriter, status int, code, message string) {
	replyCode(w, status, code, message)
}

const msgAIChatFailed = "AIチャットに失敗しました。時間をおいて再試行してください。"

func aiChatFailed(w http.ResponseWriter) {
	aiChatError(w, http.StatusBadGateway, "ai_failed", msgAIChatFailed)
}

// msgAIBusy is the 429 ai_busy text of both chats (no free slot, or the user's chat still runs).
const msgAIBusy = "AIが混み合っています。少し待って再試行してください。"

// The fixed answers below are shared by the item chat and the project chat.

// aiChatUnsupportedMediaType answers a request whose body is not JSON (415).
func aiChatUnsupportedMediaType(w http.ResponseWriter) {
	aiChatError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", msgUnsupportedContentType)
}

// aiChatInvalidMessage answers a message NormalizeAIChatMessage refused (400).
func aiChatInvalidMessage(w http.ResponseWriter, messageMax int) {
	invalid(w, fmt.Sprintf("メッセージは1〜%d文字で、制御文字を含めず入力してください。", messageMax))
}

// aiChatNotConfigured answers an item chat without an API key (503): it is Claude only.
func aiChatNotConfigured(w http.ResponseWriter) {
	aiChatError(w, http.StatusServiceUnavailable, "ai_not_configured", "AIチャットが設定されていません。管理者にClaudeのキー設定と保存先の確認を依頼してください。")
}

// aiChatBusy answers 429 ai_busy.
func aiChatBusy(w http.ResponseWriter) {
	aiChatError(w, http.StatusTooManyRequests, "ai_busy", msgAIBusy)
}

// aiChatServerError answers a failure of the server's own storage after the model was asked (500 server_error).
func aiChatServerError(w http.ResponseWriter) {
	aiChatError(w, http.StatusInternalServerError, "server_error", "処理に失敗しました。時間をおいて再試行してください。")
}

// logChatFailure logs a failed model call; attrs are added to the entry. The provider's error code
// is added when the failure has one: the provider packages only let known codes through, never
// upstream text.
func logChatFailure(err error, attrs ...any) {
	kind, status := "unknown", 0
	var failure FormatFailure
	if errors.As(err, &failure) {
		kind, status = failure.FailureKind(), failure.UpstreamStatus()
	}
	attrs = append([]any{"kind", kind, "upstream_status", status}, attrs...)
	var coded interface{ UpstreamCode() string }
	if errors.As(err, &coded) && coded.UpstreamCode() != "" {
		attrs = append(attrs, "upstream_code", coded.UpstreamCode())
	}
	slog.Error("ai chat failed", attrs...)
}

func (h handler) aiChatParentItem(w http.ResponseWriter, r *http.Request, needEdit bool) (Item, bool) {
	number, ok := taskNumber(w, r)
	if !ok {
		return Item{}, false
	}
	pid, err := h.resolveByNumberProjectID(r)
	if err != nil {
		fail(w, err)
		return Item{}, false
	}
	card, err := h.repo.GetItemByNumber(r.Context(), number, pid)
	if err != nil {
		fail(w, err)
		return Item{}, false
	}
	if needEdit {
		if _, ok := h.requireActiveEdit(w, r, card); !ok {
			return Item{}, false
		}
	} else if _, _, ok := h.requireView(w, r, card); !ok {
		return Item{}, false
	}
	return card, true
}

func (h handler) listAIChat(w http.ResponseWriter, r *http.Request) {
	card, ok := h.aiChatParentItem(w, r, false)
	if !ok {
		return
	}
	list, err := h.repo.ListAIMessages(r.Context(), card.ID)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"messages": list})
}

func (h handler) clearAIChat(w http.ResponseWriter, r *http.Request) {
	card, ok := h.aiChatParentItem(w, r, true)
	if !ok {
		return
	}
	if err := h.repo.ClearAIMessages(r.Context(), card.ID); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type aiChatRequest struct {
	Message string `json:"message"`
}

func (h handler) postAIChat(w http.ResponseWriter, r *http.Request) {
	if !isJSONRequest(r) {
		aiChatUnsupportedMediaType(w)
		return
	}
	var req aiChatRequest
	if !decode(w, r, &req) {
		return
	}
	msg, ok := NormalizeAIChatMessage(req.Message, h.messageMax)
	if !ok {
		aiChatInvalidMessage(w, h.messageMax)
		return
	}
	card, ok := h.aiChatParentItem(w, r, true)
	if !ok {
		return
	}
	h = h.withStoredClaude(r.Context())
	if h.chatter == nil {
		aiChatNotConfigured(w)
		return
	}
	if h.rejectIfAICreditLimitReached(w, r, aiChatError) {
		return
	}
	use, ok := h.reserveAIUse(w, r, AIDailyChat, aiChatError)
	if !ok {
		return
	}
	defer use.release()
	release, acquired := h.acquireSlot()
	if !acquired {
		aiChatBusy(w)
		return
	}
	defer release()

	comments, err := h.repo.ListComments(r.Context(), card.ID)
	if err != nil {
		fail(w, err)
		return
	}
	history, err := h.repo.ListAIMessages(r.Context(), card.ID)
	if err != nil {
		fail(w, err)
		return
	}
	system := buildAIChatSystem(card, comments)
	turns := selectAIChatHistoryForModel(history, h.historyTurns)
	turns = append(turns, ChatTurn{Role: AIRoleUser, Body: msg})

	aiCtx, cancel, hasTime := aiContext(r.Context())
	defer cancel()
	if !hasTime {
		slog.Error("ai chat skipped", "kind", "no_time")
		aiChatFailed(w)
		return
	}
	use.count() // model call starts; counts even if Chat fails
	replyText, inTok, outTok, err := h.chatter.Chat(aiCtx, system, turns)
	h.applyAIUsageAfterCall(r.Context(), err, inTok, outTok, AIChatEstimateInput(system, turns))
	if err != nil {
		logChatFailure(err)
		aiChatFailed(w)
		return
	}
	if err := h.repo.AppendAITurn(r.Context(), card.ID, msg, replyText, inTok, outTok); err != nil {
		slog.Error("ai chat storage failed", "stage", "append")
		aiChatServerError(w)
		return
	}
	list, err := h.repo.ListAIMessages(r.Context(), card.ID)
	if err != nil {
		// Turn is already stored; avoid 500 so clients do not retry and duplicate.
		slog.Error("ai chat list after append failed", "stage", "list")
		assistant := AIMessage{Role: AIRoleAssistant, Body: replyText}
		if inTok > 0 {
			v := int(inTok)
			assistant.InputTokens = &v
		}
		if outTok > 0 {
			v := int(outTok)
			assistant.OutputTokens = &v
		}
		reply(w, http.StatusOK, map[string]any{
			"assistant": assistant,
			"messages":  append(append([]AIMessage{}, history...), AIMessage{Role: AIRoleUser, Body: msg}, assistant),
		})
		return
	}
	var assistant AIMessage
	if len(list) > 0 {
		assistant = list[len(list)-1]
	}
	reply(w, http.StatusOK, map[string]any{
		"assistant": assistant,
		"messages":  list,
	})
}

func (h handler) getAIUsage(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireAdmin(w, r); !ok {
		return
	}
	u, err := h.repo.GetAIUsage(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{
		"requestCount": u.RequestCount,
		"inputTokens":  u.InputTokens,
		"outputTokens": u.OutputTokens,
		"configured":   h.aiChatConfigured() || h.withStoredClaude(r.Context()).withStoredOpenAI(r.Context()).aiChatConfigured(),
	})
}

// registerItemAIChatRoutes registers the item AI chat routes.
func registerItemAIChatRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/items/by-number/{number}/ai-chat", h.listAIChat)
	mux.HandleFunc("POST /api/items/by-number/{number}/ai-chat", h.postAIChat)
	mux.HandleFunc("DELETE /api/items/by-number/{number}/ai-chat", h.clearAIChat)
}
