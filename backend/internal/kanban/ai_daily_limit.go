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

// aiDailyLimitFor is the user's limit for kind; 0 means none. Admins have none.
func (h handler) aiDailyLimitFor(u User, kind AIDailyKind) int {
	if u.Role == RoleAdmin {
		return 0
	}
	return h.aiDailyLimits[kind]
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
	limit := h.aiDailyLimitFor(u, kind)
	if limit == 0 {
		return aiDailyReservation{}, true
	}
	now := h.now()
	day := tokyoDay(now)
	allowed, err := h.repo.ReserveAIDailyUse(r.Context(), u.ID, kind, day, limit)
	if err != nil {
		fail(w, err)
		return aiDailyReservation{}, false
	}
	if !allowed {
		writeErr(w, http.StatusTooManyRequests, "ai_daily_limit", aiDailyLimitMessage(kind, limit, nextTokyoMidnight(now)))
		return aiDailyReservation{}, false
	}
	return aiDailyReservation{repo: h.repo, userID: u.ID, kind: kind, day: day}, true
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
	ResetAt string        `json:"resetAt"`
	Chat    *AIDailyQuota `json:"chat"`
	Format  *AIDailyQuota `json:"format"`
}

// aiDailyView is what the caller has left today, or nil when no daily limit applies to the caller.
func (h handler) aiDailyView(ctx context.Context) (*AIDailyView, error) {
	u, ok := CurrentUser(ctx)
	if !ok {
		return nil, nil
	}
	chat, format := h.aiDailyLimitFor(u, AIDailyChat), h.aiDailyLimitFor(u, AIDailyFormat)
	if chat == 0 && format == 0 {
		return nil, nil
	}
	now := h.now()
	uses, err := h.repo.AIDailyUses(ctx, u.ID, tokyoDay(now))
	if err != nil {
		return nil, err
	}
	return &AIDailyView{
		ResetAt: tokyoTime(nextTokyoMidnight(now)),
		Chat:    newAIDailyQuota(chat, uses[AIDailyChat]),
		Format:  newAIDailyQuota(format, uses[AIDailyFormat]),
	}, nil
}

func newAIDailyQuota(limit, used int) *AIDailyQuota {
	if limit == 0 {
		return nil
	}
	return &AIDailyQuota{Limit: limit, Used: used, Remaining: max(0, limit-used)}
}
