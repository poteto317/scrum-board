package kanban

import (
	"context"
	"log/slog"
	"time"
)

const (
	// titleFetchesPerPersonHour is for the titles of links, and again for the titles of PRs.
	titleFetchesPerPersonHour = 60
	// prTitleFetchesPerHour is for everyone but admins together. GitHub answers a token 5,000 times an hour.
	prTitleFetchesPerHour = 1000

	// sharedLimitKey is the one key in titleFetchLimit.shared, and that limit in warned, beside the user IDs.
	sharedLimitKey = -1
)

// titleFetchLimit limits how often people make the server fetch a title from outside. It counts in the
// memory of the process, like the other limits per hour.
type titleFetchLimit struct {
	kind   string // for the log
	person *slidingLimiter
	shared *slidingLimiter // nil: none
	warned *slidingLimiter // one line an hour for each person and for the shared limit
}

func newTitleFetchLimit(kind string) *titleFetchLimit {
	return &titleFetchLimit{
		kind:   kind,
		person: newSlidingLimiter(titleFetchesPerPersonHour, time.Hour),
		warned: newSlidingLimiter(1, time.Hour),
	}
}

func newPRTitleFetchLimit() *titleFetchLimit {
	l := newTitleFetchLimit("pr")
	l.shared = newSlidingLimiter(prTitleFetchesPerHour, time.Hour)
	return l
}

// allowFor is the allowance of the caller of ctx. Admins have no limit and do not count.
func (l *titleFetchLimit) allowFor(ctx context.Context, now func() time.Time) fetchAllowance {
	if !limitedCaller(ctx) {
		return unlimitedFetches
	}
	u, _ := CurrentUser(ctx)
	return func() (func(), bool) {
		at := now()
		if !l.person.Try(u.ID, at) {
			if l.warned.Try(u.ID, at) {
				slog.Warn("title fetches: person limit reached", "kind", l.kind, "user_id", u.ID)
			}
			return nil, false
		}
		if l.shared != nil && !l.shared.Try(sharedLimitKey, at) {
			l.person.Release(u.ID, at)
			if l.warned.Try(sharedLimitKey, at) {
				slog.Warn("title fetches: shared limit reached", "kind", l.kind)
			}
			return nil, false
		}
		return func() {
			l.person.Release(u.ID, at)
			if l.shared != nil {
				l.shared.Release(sharedLimitKey, at)
			}
		}, true
	}
}

func unlimitedFetches() (refund func(), ok bool) { return func() {}, true }
