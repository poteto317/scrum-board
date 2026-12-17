package kanban

import (
	"encoding/json"
	"testing"
	"time"
)

// Saturday 09:00 JST weekly rule, every 2 weeks from the week of Mon 2026-12-21.
func TestShouldFireEveryTwoWeeksSkipsOffWeeks(t *testing.T) {
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	last := time.Date(2026, 12, 12, 9, 0, 5, 0, tokyo).UTC()
	start := strPtr("2026-12-21")
	cases := []struct {
		now  time.Time
		last time.Time
		want bool
	}{
		// This week's Saturday (12/19) is before the start week → no fire.
		{time.Date(2026, 12, 19, 9, 5, 0, 0, tokyo), last, false},
		// 12/26 is in the start week → fire (walks past skipped 12/19).
		{time.Date(2026, 12, 26, 9, 5, 0, 0, tokyo), last, true},
		// After firing on 12/26, 1/2 is an off week.
		{time.Date(2027, 1, 2, 9, 5, 0, 0, tokyo), time.Date(2026, 12, 26, 9, 0, 5, 0, tokyo).UTC(), false},
		// 1/9 is two weeks after → fire.
		{time.Date(2027, 1, 9, 9, 5, 0, 0, tokyo), time.Date(2026, 12, 26, 9, 0, 5, 0, tokyo).UTC(), true},
	}
	for _, c := range cases {
		got, err := shouldFire("0 9 * * 6", "Asia/Tokyo", &c.last, last, c.now, 2, start)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Fatalf("now=%v want %v got %v", c.now, c.want, got)
		}
	}
}

// Sunday belongs to the week that started the previous Monday.
func TestShouldFireEveryTwoWeeksSundayUsesMondayWeek(t *testing.T) {
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	last := time.Date(2026, 12, 13, 9, 0, 6, 0, tokyo).UTC()
	start := strPtr("2026-12-21")
	for _, c := range []struct {
		now  time.Time
		want bool
	}{
		{time.Date(2026, 12, 20, 9, 5, 0, 0, tokyo), false},
		{time.Date(2026, 12, 27, 9, 5, 0, 0, tokyo), true},
	} {
		got, err := shouldFire("0 9 * * 0", "Asia/Tokyo", &last, last, c.now, 2, start)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Fatalf("now=%v want %v got %v", c.now, c.want, got)
		}
	}
}

func TestShouldFireIntervalDefaultsAnchorToCreatedAt(t *testing.T) {
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) // Tuesday
	// Next Monday 12/7 is week 1 → skip; 12/14 is week 2 → fire.
	got, err := shouldFire("0 9 * * 1", "UTC", nil, created, time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC), 2, nil)
	if err != nil || got {
		t.Fatalf("12/7 got=%v err=%v", got, err)
	}
	got, err = shouldFire("0 9 * * 1", "UTC", nil, created, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC), 2, nil)
	if err != nil || !got {
		t.Fatalf("12/14 got=%v err=%v", got, err)
	}
}

func TestShouldFireRejectsBadIntervalStart(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	if _, err := shouldFire("0 9 * * 1", "UTC", nil, now.Add(-30*24*time.Hour), now, 2, strPtr("2026/12/21")); err == nil {
		t.Fatal("want error")
	}
}

func TestNormalizeRecurringIntervalStart(t *testing.T) {
	for _, bad := range []string{"", "2026-13-01", "2026-02-30", "2026-1-1", "2026-12-21T00:00:00Z"} {
		if _, err := normalizeRecurringIntervalStart(&bad); err == nil {
			t.Fatalf("want error for %q", bad)
		}
	}
	got, err := normalizeRecurringIntervalStart(strPtr(" 2026-12-21 "))
	if err != nil || *got != "2026-12-21" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if got, err := normalizeRecurringIntervalStart(nil); err != nil || got != nil {
		t.Fatalf("nil: got=%v err=%v", got, err)
	}
}

func TestRecurringRulesIntervalCreateAndPatch(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	for _, body := range []string{
		`{"name":"n","title":"t","cron":"0 9 * * 6","columnId":1,"intervalWeeks":0}`,
		`{"name":"n","title":"t","cron":"0 9 * * 6","columnId":1,"intervalWeeks":53}`,
		`{"name":"n","title":"t","cron":"0 9 * * 6","columnId":1,"intervalStart":"12/21"}`,
	} {
		if w := request(h, "POST", "/api/recurring-rules", body); w.Code != 400 {
			t.Fatalf("want 400 for %s, got %d %s", body, w.Code, w.Body)
		}
	}
	w := request(h, "POST", "/api/recurring-rules", `{"name":"n","title":"t","cron":"0 9 * * 6","columnId":1}`)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var rule RecurringRule
	if err := json.Unmarshal(w.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}
	if rule.IntervalWeeks != 1 || rule.IntervalStart != nil {
		t.Fatalf("defaults=%+v", rule)
	}
	path := "/api/recurring-rules/" + itoa(rule.ID)
	for _, body := range []string{`{"intervalWeeks":null}`, `{"intervalWeeks":0}`, `{"intervalWeeks":"2"}`, `{"intervalStart":"x"}`} {
		if w := request(h, "PATCH", path, body); w.Code != 400 {
			t.Fatalf("want 400 for %s, got %d %s", body, w.Code, w.Body)
		}
	}
	w = request(h, "PATCH", path, `{"intervalWeeks":2,"intervalStart":"2026-12-21"}`)
	if w.Code != 200 {
		t.Fatalf("patch: %d %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}
	if rule.IntervalWeeks != 2 || rule.IntervalStart == nil || *rule.IntervalStart != "2026-12-21" || rule.Cron != "0 9 * * 6" {
		t.Fatalf("patched=%+v", rule)
	}
	w = request(h, "PATCH", path, `{"intervalStart":null}`)
	if w.Code != 200 {
		t.Fatalf("clear start: %d %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rule); err != nil {
		t.Fatal(err)
	}
	if rule.IntervalWeeks != 2 || rule.IntervalStart != nil {
		t.Fatalf("cleared=%+v", rule)
	}
}

func TestRecurringRulesProjectIDQuery(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	other, err := repo.CreateProject(t.Context(), "other-pj")
	if err != nil {
		t.Fatal(err)
	}
	created, err := repo.CreateRecurringRule(t.Context(), other.ID, RecurringRuleInput{
		Name: "n", Title: "t", Cron: "0 9 * * 6", ColumnID: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	w := request(h, "GET", "/api/recurring-rules?projectId="+itoa(other.ID), "")
	if w.Code != 200 {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	var list struct {
		Rules []RecurringRule `json:"rules"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Rules) != 1 || list.Rules[0].ID != created.ID {
		t.Fatalf("list=%+v", list)
	}
	path := "/api/recurring-rules/" + itoa(created.ID)
	if w := request(h, "PATCH", path, `{"intervalWeeks":2}`); w.Code != 404 {
		t.Fatalf("active project patch want 404, got %d %s", w.Code, w.Body)
	}
	if w := request(h, "PATCH", path+"?projectId="+itoa(other.ID), `{"intervalWeeks":2}`); w.Code != 200 {
		t.Fatalf("projectId patch: %d %s", w.Code, w.Body)
	}
	if w := request(h, "GET", "/api/recurring-rules?projectId=99999", ""); w.Code < 400 {
		t.Fatalf("unknown project want error, got %d", w.Code)
	}
}
