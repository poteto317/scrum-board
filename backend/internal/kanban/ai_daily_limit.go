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

// aiRelease gives one counted use back.
type aiRelease func(context.Context) error

// reserveOwnAIUse counts one use of u in the allowance a and returns how to give it back (nil when there is
// no limit). It answers the request itself (429 ai_daily_limit, or the storage failure) and returns false
// when the model may not be called.
func (h handler) reserveOwnAIUse(w http.ResponseWriter, r *http.Request, u User, a aiAllowance, writeErr func(http.ResponseWriter, int, string, string)) (aiRelease, bool) {
	if a.limit == 0 {
		return nil, true
	}
	allowed, err := h.repo.ReserveAIDailyUse(r.Context(), u.ID, a.countAs, a.day, a.limit)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	if !allowed {
		writeErr(w, http.StatusTooManyRequests, "ai_daily_limit", a.refusal())
		return nil, false
	}
	return func(ctx context.Context) error { return h.repo.ReleaseAIDailyUse(ctx, u.ID, a.countAs, a.day) }, true
}

func aiDailyLimitMessage(kind AIDailyKind, limit int, reset time.Time) string {
	what := "AIに聞くのは"
	if kind == AIDailyFormat {
		what = "AIでの校正と起票は、合わせて"
	}
	return fmt.Sprintf("%s1日%d件までです。%d月%d日0時（日本時間）から、また使えます。", what, limit, reset.Month(), reset.Day())
}

// run gives the use back, also once the client is gone. If that fails, the limit has one use less that
// day. A nil aiRelease holds nothing.
func (give aiRelease) run(limit string) {
	if give == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), aiDailyReleaseTimeout)
	defer cancel()
	if err := give(ctx); err != nil {
		slog.Error("ai daily use not released", "limit", limit)
	}
}

// AIDailyQuota is a daily limit and what is left of it today: a user's limit of one kind, or the shared one.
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
	// SharedUsedUp is true when the caller is under the shared limit of sign-ups and trials and it is
	// reached. The count itself is only for admins (AICreditsView.SelfSignUpDaily).
	SharedUsedUp bool `json:"sharedUsedUp"`
}

// aiDailyView is what the caller has left today, or nil when no daily limit applies to the caller.
func (h handler) aiDailyView(ctx context.Context) (*AIDailyView, error) {
	u, ok := CurrentUser(ctx)
	if !ok {
		return nil, nil
	}
	now := h.now()
	chat, format := h.aiAllowanceFor(u, AIDailyChat, now), h.aiAllowanceFor(u, AIDailyFormat, now)
	usedUp, shares, err := h.sharedAIUsedUp(ctx, u, now)
	if err != nil {
		return nil, err
	}
	if chat.limit == 0 && format.limit == 0 && !shares {
		return nil, nil
	}
	uses, err := h.repo.AIDailyUses(ctx, u.ID, chat.day) // the day is the same for both
	if err != nil {
		return nil, err
	}
	view := &AIDailyView{
		Chat:   newAIDailyQuota(chat.limit, uses[chat.countAs]),
		Format: newAIDailyQuota(format.limit, uses[format.countAs]),

		SharedUsedUp: usedUp,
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
