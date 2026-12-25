package kanban

import (
	"errors"
	"net/http"
)

// trialForbiddenRoutes are the routes a trial may not use: they involve other people, outlive the
// trial, store files or show what is not the trial's. A test makes sure that every route is decided.
var trialForbiddenRoutes = []string{
	"POST /api/projects/{id}/members", "DELETE /api/projects/{id}/members/{userId}",
	"GET /api/projects/{id}/invitations", "POST /api/projects/{id}/invitations",
	"DELETE /api/projects/{id}/invitations/{invitationId}",
	"GET /api/invitations", "POST /api/invitations/{id}/accept", "POST /api/invitations/{id}/decline",
	"GET /api/users/me/api-keys", "POST /api/users/me/api-keys",
	"POST /api/users/me/api-keys/projects/{projectId}", "DELETE /api/users/me/api-keys/{id}",
	"GET /api/users/me/google", "POST /api/users/me/google",
	"GET /api/users/me/github", "POST /api/users/me/github/start",
	"GET /api/users/me/apple", "POST /api/users/me/apple/start",
	"GET /api/users/me/x", "POST /api/users/me/x/start",
	"POST /api/auth/change-password",
	"POST /api/items/by-number/{number}/attachments",
	"POST /api/items/by-number/{number}/attachments/from-ai-chat-images",
	"POST /api/projects/{id}/ai-chat-images",
	"GET /api/ai/usage",
	"PUT /api/items/by-number/{number}/command-templates",
}

// trialUncountedRoutes change nothing, though they are not GETs, or end the session.
var trialUncountedRoutes = []string{
	"POST /api/auth/logout-all", "POST /api/item-search", "POST /api/link-previews", "POST /api/pr-titles",
}

var (
	isTrialForbidden = newPatternMatcher(trialForbiddenRoutes)
	isTrialUncounted = newPatternMatcher(trialUncountedRoutes)
)

// trialGate limits what the account of a trial may do. It answers the request itself when it returns
// false. Every authenticated request goes through it; the routes of sessionExempt do not.
func (h handler) trialGate(w http.ResponseWriter, r *http.Request, u User) bool {
	if u.Trial == nil {
		return true
	}
	if !h.trialConfig.Enabled {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return false
	}
	if isTrialForbidden(r) {
		replyCode(w, 403, "trial_forbidden", "お試しでは使えない機能です。")
		return false
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead || isTrialUncounted(r) {
		return true
	}
	err := h.repo.CountTrialWrite(r.Context(), u.ID)
	if errors.Is(err, ErrTrialWriteLimit) {
		replyCode(w, 429, "trial_write_limit", "お試しで変更できる回数の上限に達しました。")
		return false
	}
	if err != nil {
		fail(w, err)
		return false
	}
	return true
}

func callerOnTrial(r *http.Request) bool {
	u, ok := CurrentUser(r.Context())
	return ok && u.Trial != nil
}

// prTitlesFor and linkPreviewsFor resolve titles for the caller, within the limits of that person. For a
// trial they have no resolver, which means no request to the outside: anyone can start a trial.
func (h handler) prTitlesFor(r *http.Request) prTitleSource {
	if callerOnTrial(r) {
		return prTitleSource{}
	}
	return prTitleSource{resolver: h.prTitleResolver, allow: h.prTitleLimit.allowFor(r.Context(), h.now)}
}

func (h handler) linkPreviewsFor(r *http.Request) linkPreviewSource {
	if callerOnTrial(r) {
		return linkPreviewSource{}
	}
	return linkPreviewSource{resolver: h.linkPreviewResolver, allow: h.linkTitleLimit.allowFor(r.Context(), h.now)}
}

// trialAICredits hides what the whole workspace used, except that nothing is left.
func trialAICredits(v AICreditsView) AICreditsView {
	exhausted := v.RemainingTokens != nil && *v.RemainingTokens == 0
	v.LimitTokens, v.RemainingTokens, v.UsedTokens, v.Unlimited = nil, nil, 0, !exhausted
	if exhausted {
		v.RemainingTokens = new(int64)
	}
	return v
}
