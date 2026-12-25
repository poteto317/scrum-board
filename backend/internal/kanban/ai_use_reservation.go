package kanban

import (
	"net/http"
	"time"
)

// aiUse is what one AI request of a user reserves before the model is called: a rate limit
// slot and a use of the day in each limit that applies.
type aiUse struct {
	h            handler
	rateUser     int64
	rateAt       time.Time
	rateReserved bool
	own, shared  aiRelease // nil when nothing was counted in that limit
	counted      bool
}

// reserveAIUse reserves in this order: the rate limit, the caller's own daily limit, the one that
// sign-ups and trials share. It answers a rejection itself (429, or the storage failure) and then holds
// nothing. The caller must release what it got.
func (h handler) reserveAIUse(w http.ResponseWriter, r *http.Request, kind AIDailyKind, writeErr func(http.ResponseWriter, int, string, string)) (*aiUse, bool) {
	use := &aiUse{h: h}
	var limited, ok bool
	use.rateUser, use.rateAt, use.rateReserved, limited = h.reserveAIRateLimit(r)
	if limited {
		writeAIRateLimited(w, writeErr)
		return nil, false
	}
	u, signedIn := CurrentUser(r.Context())
	if !signedIn {
		return use, true
	}
	now := h.now()
	if use.own, ok = h.reserveOwnAIUse(w, r, u, h.aiAllowanceFor(u, kind, now), writeErr); !ok {
		use.release()
		return nil, false
	}
	if use.shared, ok = h.reserveSharedAIUse(w, r, u, now, writeErr); !ok {
		use.release()
		return nil, false
	}
	return use, true
}

// count makes the use count, also when the model call fails. Call it right before the model.
func (u *aiUse) count() { u.counted = true }

// release gives the use back unless it counts. A limit that fails to take it back does not keep the
// others from doing so.
func (u *aiUse) release() {
	if u.counted {
		return
	}
	u.h.releaseAIRateLimit(u.rateUser, u.rateAt, u.rateReserved)
	u.own.run("own")
	u.shared.run("shared")
}
