package kanban

import (
	"testing"
	"time"
)

func TestParseWeeklyReportWeekStartSunday(t *testing.T) {
	got, ok := parseWeeklyReportWeekStart("2026-11-29")
	if !ok || got.Format("2006-01-02") != "2026-11-29" {
		t.Fatalf("%v %v", got, ok)
	}
	if _, ok = parseWeeklyReportWeekStart("2026-12-01"); ok {
		t.Fatal("Monday should fail")
	}
}

func TestItemTouchedByUserAssignee(t *testing.T) {
	user := User{ID: 2, LoginName: "mash", DisplayName: "Mash"}
	weekStart := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	weekEnd := weeklyReportWeekEnd(weekStart)
	updated := weekStart.Add(12 * time.Hour)
	item := Item{Assignee: "Mash", UpdatedAt: updated}
	if !itemTouchedByUser(item, user, weekStart, weekEnd) {
		t.Fatal("assignee match expected")
	}
}