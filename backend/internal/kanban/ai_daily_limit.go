package kanban

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// aiDailyReleaseTimeout is how long giving a reservation back may take.
const aiDailyReleaseTimeout = 3 * time.Second

// nextTokyoMidnight is when the daily AI uses counted at t start again from zero.
func nextTokyoMidnight(t time.Time) time.Time {
	y, m, d := t.In(tokyo).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, tokyo)
}

// trialAILimit is how often a trial may use the AI, all kinds together.
const trialAILimit = 3

// aiAllowance is how often a user may use the AI for one kind of work, and how the uses are counted.
type aiAllowance struct {
	countAs AIDailyKind
	day     string    // the day the uses are kept under
	limit   int       // 0 means none
	resetAt time.Time // zero when used up is used up
}

// aiAllowanceFor returns the allowance of u. Admins have no limit. A trial keeps the day it started, so its
// uses do not start again from zero at midnight, and the limits of the environment do not matter to it.
func (h handler) aiAllowanceFor(u User, kind AIDailyKind, now time.Time) aiAllowance {
	if u.Trial != nil {
		return aiAllowance{countAs: aiTrial, day: tokyoDay(u.Trial.StartedAt), limit: trialAILimit}
	}
	a := aiAllowance{countAs: kind, day: tokyoDay(now), limit: h.aiDailyLimits[kind], resetAt: nextTokyoMidnight(now)}
	if u.Role == RoleAdmin {
		a.limit = 0
	}
	return a
}

func (a aiAllowance) refusal() string {
	if a.countAs == aiTrial {
		return fmt.Sprintf("お試しで AI を使えるのは %d 回までです。", a.limit)
	}
	return aiDailyLimitMessage(a.countAs, a.limit, a.resetAt)
}

// aiDailyReservation is one use counted before the model is called. The zero value holds nothing.
type aiDailyReservation struct {
	repo   Repository
	userID int64
	kind   AIDailyKind
	day    string
}

// reserveAIDailyUse counts one use of the caller, or answers the request itself (429 ai_daily_limit,
// or the storage failure) and returns false. Release the reservation when the model is not called.
func (h handler) reserveAIDailyUse(w http.ResponseWriter, r *http.Request, kind AIDailyKind, writeErr func(http.ResponseWriter, int, string, string)) (aiDailyReservation, bool) {
	u, ok := CurrentUser(r.Context())
	if !ok {
		return aiDailyReservation{}, true
	}
	a := h.aiAllowanceFor(u, kind, h.now())
	if a.limit == 0 {
		return aiDailyReservation{}, true
	}
	allowed, err := h.repo.ReserveAIDailyUse(r.Context(), u.ID, a.countAs, a.day, a.limit)
	if err != nil {
		fail(w, err)
		return aiDailyReservation{}, false
	}
	if !allowed {
		writeErr(w, http.StatusTooManyRequests, "ai_daily_limit", a.refusal())
		return aiDailyReservation{}, false
	}
	return aiDailyReservation{repo: h.repo, userID: u.ID, kind: a.countAs, day: a.day}, true
}

func aiDailyLimitMessage(kind AIDailyKind, limit int, reset time.Time) string {
	what := "AIに聞くのは"
	if kind == AIDailyFormat {
		what = "AIでの校正と起票は、合わせて"
	}
	return fmt.Sprintf("%s1日%d件までです。%d月%d日0時（日本時間）から、また使えます。", what, limit, reset.Month(), reset.Day())
}

// release gives the use back, also once the client is gone. If that fails, the user has one use
// less that day.
func (a aiDailyReservation) release() {
	if a.repo == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), aiDailyReleaseTimeout)
	defer cancel()
	if err := a.repo.ReleaseAIDailyUse(ctx, a.userID, a.kind, a.day); err != nil {
		slog.Error("ai daily use not released", "kind", string(a.kind))
	}
}

// AIDailyQuota is a user's daily limit of one kind and what is left of it today.
type AIDailyQuota struct {
	Limit     int `json:"limit"`
	Used      int `json:"used"`
	Remaining int `json:"remaining"`
}

// AIDailyView is the caller's part of the AICreditsView. A kind without a limit is nil.
type AIDailyView struct {
	ResetAt string        `json:"resetAt"` // empty when the uses never come back (a trial)
	Chat    *AIDailyQuota `json:"chat"`
	Format  *AIDailyQuota `json:"format"`
}

// aiDailyView is what the caller has left today, or nil when no daily limit applies to the caller.
func (h handler) aiDailyView(ctx context.Context) (*AIDailyView, error) {
	u, ok := CurrentUser(ctx)
	if !ok {
		return nil, nil
	}
	now := h.now()
	chat, format := h.aiAllowanceFor(u, AIDailyChat, now), h.aiAllowanceFor(u, AIDailyFormat, now)
	if chat.limit == 0 && format.limit == 0 {
		return nil, nil
	}
	uses, err := h.repo.AIDailyUses(ctx, u.ID, chat.day) // the day is the same for both
	if err != nil {
		return nil, err
	}
	view := &AIDailyView{
		Chat:   newAIDailyQuota(chat.limit, uses[chat.countAs]),
		Format: newAIDailyQuota(format.limit, uses[format.countAs]),
	}
	if !chat.resetAt.IsZero() {
		view.ResetAt = tokyoTime(chat.resetAt)
	}
	return view, nil
}

func newAIDailyQuota(limit, used int) *AIDailyQuota {
	if limit == 0 {
		return nil
	}
	return &AIDailyQuota{Limit: limit, Used: used, Remaining: max(0, limit-used)}
}
