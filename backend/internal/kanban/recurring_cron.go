package kanban

import (
	"fmt"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// validateCronAndTimezone checks 5-field cron and IANA timezone (L-044).
// Empty timezone is invalid; callers that want a default must omit the field before calling.
// Pure: uses a fixed epoch so validation does not depend on wall-clock time.
func validateCronAndTimezone(cronSpec, timezone string) error {
	_, err := nextFireAfter(cronSpec, timezone, time.Unix(0, 0).UTC())
	return err
}

// nextFireAfter returns the next fire time strictly after `after`, in UTC,
// evaluating the cron schedule in the given IANA timezone.
func nextFireAfter(cronSpec, timezone string, after time.Time) (time.Time, error) {
	spec := strings.TrimSpace(cronSpec)
	tz := strings.TrimSpace(timezone)
	if spec == "" {
		return time.Time{}, fmt.Errorf("%w: empty cron", ErrRecurring)
	}
	if tz == "" {
		return time.Time{}, fmt.Errorf("%w: empty timezone", ErrRecurring)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: timezone: %v", ErrRecurring, err)
	}
	sched, err := cron.ParseStandard(spec)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: cron: %v", ErrRecurring, err)
	}
	afterLocal := after.In(loc)
	next := sched.Next(afterLocal)
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("%w: no next fire", ErrRecurring)
	}
	return next.UTC(), nil
}

// shouldFire reports whether the rule should create an item at now.
// T0 is lastFiredAt, or createdAt when lastFiredAt is nil.
// intervalWeeks > 1 keeps only the cron occurrences whose local week (Monday start)
// is a multiple of intervalWeeks away from the anchor week; occurrences dated before
// the anchor are skipped. The anchor is intervalStart, or createdAt's local date when nil.
func shouldFire(cronSpec, timezone string, lastFiredAt *time.Time, createdAt, now time.Time, intervalWeeks int, intervalStart *string) (bool, error) {
	t0 := createdAt
	if lastFiredAt != nil {
		t0 = *lastFiredAt
	}
	next, err := nextFireAfter(cronSpec, timezone, t0)
	if err != nil {
		return false, err
	}
	if intervalWeeks <= 1 {
		return !next.After(now), nil
	}
	loc, err := time.LoadLocation(strings.TrimSpace(timezone))
	if err != nil {
		return false, fmt.Errorf("%w: timezone: %v", ErrRecurring, err)
	}
	anchor, err := recurringAnchorDate(intervalStart, createdAt, loc)
	if err != nil {
		return false, err
	}
	for i := 0; i < maxIntervalScan && !next.After(now); i++ {
		if inIntervalWeek(next.In(loc), anchor, intervalWeeks) {
			return true, nil
		}
		next, err = nextFireAfter(cronSpec, timezone, next)
		if err != nil {
			return false, err
		}
	}
	return false, nil
}

// maxIntervalScan bounds how many skipped occurrences one evaluation walks through.
const maxIntervalScan = 10000

// recurringAnchorDate returns the anchor as a local midnight date.
func recurringAnchorDate(intervalStart *string, createdAt time.Time, loc *time.Location) (time.Time, error) {
	if intervalStart != nil {
		d, err := time.ParseInLocation(time.DateOnly, *intervalStart, loc)
		if err != nil {
			return time.Time{}, fmt.Errorf("%w: intervalStart: %v", ErrRecurring, err)
		}
		return d, nil
	}
	c := createdAt.In(loc)
	return time.Date(c.Year(), c.Month(), c.Day(), 0, 0, 0, 0, loc), nil
}

// inIntervalWeek reports whether local time t falls on or after anchor and in a week
// (Monday start) that is a multiple of intervalWeeks after the anchor's week.
func inIntervalWeek(t, anchor time.Time, intervalWeeks int) bool {
	day := civilDays(t)
	anchorDay := civilDays(anchor)
	if day < anchorDay {
		return false
	}
	weeks := (mondayOf(day) - mondayOf(anchorDay)) / 7
	return weeks%int64(intervalWeeks) == 0
}

// civilDays counts calendar days since 1970-01-01 for t's local date (DST-safe).
func civilDays(t time.Time) int64 {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// mondayOf returns the civil day number of the Monday of the week containing day.
// 1970-01-01 was a Thursday, so (day+3) mod 7 is days since Monday.
func mondayOf(day int64) int64 {
	return day - ((day+3)%7+7)%7
}
