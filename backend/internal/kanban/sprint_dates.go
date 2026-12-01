package kanban

import "time"

// sprintWeeklyNow is Asia/Tokyo calendar "now" for run-weekly (overridden in tests).
var sprintWeeklyNow = func() time.Time {
	return time.Now().In(tokyo)
}

// sprintTokyoTodayYYYYMMDD returns the Asia/Tokyo calendar date for t.
func sprintTokyoTodayYYYYMMDD(t time.Time) string {
	return t.In(tokyo).Format("2006-01-02")
}

// sprintIsTokyoSunday reports whether t falls on Sunday in Asia/Tokyo.
func sprintIsTokyoSunday(t time.Time) bool {
	return t.In(tokyo).Weekday() == time.Sunday
}

// sprintWeeklyFirstStart returns the first instance start_date from a base YYYY-MM-DD (Tokyo calendar).
// Sunday base stays; otherwise next Sunday (inclusive forward).
func sprintWeeklyFirstStart(base string) (string, error) {
	t, err := time.ParseInLocation("2006-01-02", base, tokyo)
	if err != nil {
		return "", ErrSprint
	}
	if t.Weekday() != time.Sunday {
		days := 7 - int(t.Weekday())
		t = t.AddDate(0, 0, days)
	}
	return t.Format("2006-01-02"), nil
}

// addCalendarDays adds days to a YYYY-MM-DD civil date (Tokyo location; date-only, no DST edge for DATE).
func addCalendarDays(start string, days int) (string, error) {
	t, err := time.ParseInLocation("2006-01-02", start, tokyo)
	if err != nil {
		return "", ErrSprint
	}
	return t.AddDate(0, 0, days).Format("2006-01-02"), nil
}

func sprintEndDateArg(end *string) any {
	if end == nil {
		return nil
	}
	return *end
}