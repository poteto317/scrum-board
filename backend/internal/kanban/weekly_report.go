package kanban

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxWeeklyReportFieldLen   = 10000
	weeklyReportSuggestionsMax = 100
)

// WeeklyReportFields is the three free-text sections of a weekly report.
type WeeklyReportFields struct {
	Accomplishments string `json:"accomplishments"`
	NextWeek        string `json:"nextWeek"`
	Blockers        string `json:"blockers"`
}

// WeeklyReport is one user's saved report for a week (Sunday weekStart, YYYY-MM-DD).
type WeeklyReport struct {
	WeekStart string             `json:"weekStart"`
	Fields    WeeklyReportFields `json:"fields"`
	UpdatedAt time.Time          `json:"updatedAt"`
}

// WeeklyReportSuggestion is a finished (Done or Close) item title the user may insert into the form.
type WeeklyReportSuggestion struct {
	Number int64  `json:"number"`
	Title  string `json:"title"`
}

func emptyWeeklyReportFields() WeeklyReportFields {
	return WeeklyReportFields{}
}

func normalizeWeeklyReportFields(in WeeklyReportFields) (WeeklyReportFields, bool) {
	var ok bool
	out := WeeklyReportFields{}
	if out.Accomplishments, ok = normalizeWeeklyReportField(in.Accomplishments); !ok {
		return WeeklyReportFields{}, false
	}
	if out.NextWeek, ok = normalizeWeeklyReportField(in.NextWeek); !ok {
		return WeeklyReportFields{}, false
	}
	if out.Blockers, ok = normalizeWeeklyReportField(in.Blockers); !ok {
		return WeeklyReportFields{}, false
	}
	return out, true
}

func normalizeWeeklyReportField(raw string) (string, bool) {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	if utf8.RuneCountInString(s) > maxWeeklyReportFieldLen {
		return "", false
	}
	return s, true
}

// parseWeeklyReportWeekStart parses YYYY-MM-DD; weekStart must be a Sunday (UTC calendar date).
func parseWeeklyReportWeekStart(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, false
	}
	if t.Weekday() != time.Sunday {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
}

func weeklyReportWeekEnd(weekStart time.Time) time.Time {
	return weekStart.AddDate(0, 0, 7)
}

func userAssigneeTokens(u User) []string {
	var out []string
	for _, s := range []string{u.DisplayName, u.LoginName} {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		lower := strings.ToLower(s)
		found := false
		for _, existing := range out {
			if existing == lower {
				found = true
				break
			}
		}
		if !found {
			out = append(out, lower)
		}
	}
	return out
}

func itemUpdatedInWeek(item Item, weekStart, weekEnd time.Time) bool {
	at := item.UpdatedAt.UTC()
	return !at.Before(weekStart) && at.Before(weekEnd)
}

func itemDoneInWeek(item Item, weekStart, weekEnd time.Time) bool {
	if item.DoneAt == nil {
		return false
	}
	at := item.DoneAt.UTC()
	return !at.Before(weekStart) && at.Before(weekEnd)
}

func itemTouchedByUser(item Item, user User, weekStart, weekEnd time.Time) bool {
	if !itemUpdatedInWeek(item, weekStart, weekEnd) {
		return false
	}
	if item.CreatedByUserID != nil && *item.CreatedByUserID == user.ID {
		return true
	}
	assignee := strings.ToLower(strings.TrimSpace(item.Assignee))
	if assignee == "" {
		return false
	}
	for _, token := range userAssigneeTokens(user) {
		if assignee == token {
			return true
		}
	}
	return false
}

func isWeeklyReportFinishedColumn(name string) bool {
	return isFinishedColumnName(name)
}