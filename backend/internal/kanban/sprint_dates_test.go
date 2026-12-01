package kanban

import "testing"

func TestSprintWeeklyFirstStart(t *testing.T) {
	t.Parallel()
	cases := []struct {
		base string
		want string
	}{
		{"2026-01-04", "2026-01-04"}, // Sunday
		{"2026-01-07", "2026-01-11"}, // Wednesday → next Sunday
		{"2026-01-10", "2026-01-11"}, // Saturday → next Sunday
	}
	for _, tc := range cases {
		got, err := sprintWeeklyFirstStart(tc.base)
		if err != nil || got != tc.want {
			t.Fatalf("sprintWeeklyFirstStart(%q) = %q, %v; want %q", tc.base, got, err, tc.want)
		}
	}
}

func TestAddCalendarDays(t *testing.T) {
	t.Parallel()
	got, err := addCalendarDays("2026-01-05", 13) // 2 weeks inclusive: 14 days - 1
	if err != nil || got != "2026-01-18" {
		t.Fatalf("addCalendarDays = %q, %v; want 2026-01-18", got, err)
	}
}