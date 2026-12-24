package kanban

import (
	"net/http"
	"time"
)

// aiUse is what one AI request of a user reserves before the model is called: a rate limit
// slot and a use of the day.
type aiUse struct {
	h            handler
	rateUser     int64
	rateAt       time.Time
	rateReserved bool
	daily        aiDailyReservation
	counted      bool
}

// reserveAIUse reserves in this order: the rate limit, the daily limit. It answers a rejection
// itself (429, or the storage failure) and then holds nothing. The caller must release what it got.
func (h handler) reserveAIUse(w http.ResponseWriter, r *http.Request, kind AIDailyKind, writeErr func(http.ResponseWriter, int, string, string)) (*aiUse, bool) {
	use := &aiUse{h: h}
	var limited, ok bool
	use.rateUser, use.rateAt, use.rateReserved, limited = h.reserveAIRateLimit(r)
	if limited {
		writeAIRateLimited(w, writeErr)
		return nil, false
	}
	if use.daily, ok = h.reserveAIDailyUse(w, r, kind, writeErr); !ok {
		use.release()
		return nil, false
	}
	return use, true
}

// count makes the use count, also when the model call fails. Call it right before the model.
func (u *aiUse) count() { u.counted = true }

// release gives the use back unless it counts.
func (u *aiUse) release() {
	if u.counted {
		return
	}
	u.h.releaseAIRateLimit(u.rateUser, u.rateAt, u.rateReserved)
	u.daily.release()
}
