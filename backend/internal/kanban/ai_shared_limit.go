package kanban

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// aiSharedReserveTimeout is how long counting one use in the shared limit may take.
const aiSharedReserveTimeout = 10 * time.Second

// sharedAILimitFor is the daily limit u shares with all sign-ups and trials, or 0 when it does not
// apply to u (an admin, a user an admin added, or no limit).
func (h handler) sharedAILimitFor(ctx context.Context, u User) (int, error) {
	if h.sharedAILimit == 0 || u.Role == RoleAdmin {
		return 0, nil
	}
	if u.Trial == nil {
		if signedUp, err := h.repo.SignedUpThemselves(ctx, u.ID); err != nil || !signedUp {
			return 0, err
		}
	}
	return h.sharedAILimit, nil
}

// reserveSharedAIUse counts one use of u in the shared limit, if u has one, and returns how to give it
// back (nil when nothing was counted). It answers the request itself (429 ai_shared_daily_limit, or the
// storage failure) and returns false when the model may not be called.
func (h handler) reserveSharedAIUse(w http.ResponseWriter, r *http.Request, u User, now time.Time, writeErr func(http.ResponseWriter, int, string, string)) (aiRelease, bool) {
	limit, err := h.sharedAILimitFor(r.Context(), u)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	if limit == 0 {
		return nil, true
	}
	day := tokyoDay(now) // also in a trial, whose own uses stay on the day it started
	// Not cancelled with the request: MySQL finishes an UPDATE whose client is gone, and a use whose
	// result nobody read would never be given back to the others.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), aiSharedReserveTimeout)
	defer cancel()
	used, ok, err := h.repo.ReserveSharedAIUse(ctx, day, limit)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	if !ok {
		writeErr(w, http.StatusTooManyRequests, "ai_shared_daily_limit", sharedAILimitMessage(u.Trial != nil, nextTokyoMidnight(now)))
		return nil, false
	}
	if sharedAIUseIsWorthAWarning(used, limit) {
		slog.Warn("shared ai daily limit", "used", used, "limit", limit)
	}
	release := aiRelease(func(ctx context.Context) error { return h.repo.ReleaseSharedAIUse(ctx, day) })
	if err := r.Context().Err(); err != nil { // the client left meanwhile
		release.run("shared")
		fail(w, err)
		return nil, false
	}
	return release, true
}

// sharedAIUseIsWorthAWarning picks the use that reaches 80% of the limit and the one that reaches it,
// so that a day has two lines in the log and not one per request.
func sharedAIUseIsWorthAWarning(used, limit int) bool {
	return used == (limit*4+4)/5 || used == limit
}

func sharedAILimitMessage(trial bool, reset time.Time) string {
	const reached = "今日は、会員登録した人とお試しの人が使える AI の件数（全員の合計）に達しました。"
	if trial { // it may end before the count starts again
		return reached
	}
	return reached + fmt.Sprintf("%d月%d日0時（日本時間）から、また使えます。", reset.Month(), reset.Day())
}

// sharedAIUsedUp reports whether the shared limit applies to u (applies) and is reached (usedUp).
func (h handler) sharedAIUsedUp(ctx context.Context, u User, now time.Time) (usedUp, applies bool, err error) {
	limit, err := h.sharedAILimitFor(ctx, u)
	if err != nil || limit == 0 {
		return false, false, err
	}
	used, err := h.repo.SharedAIUses(ctx, tokyoDay(now))
	return used >= limit, true, err
}

// selfSignUpDailyView is today's count against the shared limit. Only admins get it, because it shows how
// much other people use the AI. It is also nil when there is no limit, or when sign-up and trials are both
// off and nothing was counted today.
func (h handler) selfSignUpDailyView(ctx context.Context) (*AIDailyQuota, error) {
	u, ok := CurrentUser(ctx)
	if !ok || u.Role != RoleAdmin || h.sharedAILimit == 0 {
		return nil, nil
	}
	used, err := h.repo.SharedAIUses(ctx, tokyoDay(h.now()))
	if err != nil || (used == 0 && !h.signUpConfig.Enabled && !h.trialConfig.Enabled) {
		return nil, err
	}
	return newAIDailyQuota(h.sharedAILimit, used), nil
}
