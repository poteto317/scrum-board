package kanban

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWeeklyReportPUTRoundTrip(t *testing.T) {
	h := NewHandler(fresh())
	ws := "2026-11-29"
	body := `{"fields":{"accomplishments":"ship","nextWeek":"more","blockers":""}}`
	rec := request(h, "PUT", "/api/weekly-reports?weekStart="+ws, body)
	if rec.Code != 200 {
		t.Fatalf("put %d %s", rec.Code, rec.Body.String())
	}
	var got WeeklyReport
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.WeekStart != ws || got.Fields.Accomplishments != "ship" {
		t.Fatalf("%+v", got)
	}
	rec = request(h, "GET", "/api/weekly-reports?weekStart="+ws, "")
	if rec.Code != 200 {
		t.Fatalf("get %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Fields.NextWeek != "more" {
		t.Fatalf("%+v", got.Fields)
	}
}

func TestWeeklyReportWeekStartValidation(t *testing.T) {
	h := NewHandler(fresh())
	cases := []struct {
		week string
	}{
		{""},
		{"2026-12-01"},
		{"nope"},
		{"2026/11/30"},
	}
	for _, tc := range cases {
		path := "/api/weekly-reports"
		if tc.week != "" {
			path += "?weekStart=" + tc.week
		}
		rec := request(h, "GET", path, "")
		if rec.Code != 400 {
			t.Fatalf("weekStart=%q -> %d", tc.week, rec.Code)
		}
	}
}

func TestWeeklyReportPUTValidation(t *testing.T) {
	h := NewHandler(fresh())
	ws := "2026-11-23"
	long := strings.Repeat("x", maxWeeklyReportFieldLen+1)
	rec := request(h, "PUT", "/api/weekly-reports?weekStart="+ws, `{"fields":{"accomplishments":"`+long+`","nextWeek":"","blockers":""}}`)
	if rec.Code != 400 {
		t.Fatalf("long field %d", rec.Code)
	}
	rec = request(h, "PUT", "/api/weekly-reports?weekStart="+ws, `{"fields":null}`)
	if rec.Code != 400 {
		t.Fatalf("null fields %d", rec.Code)
	}
	rec = request(h, "PUT", "/api/weekly-reports?weekStart="+ws, `{"fields":{"accomplishments":"","unknown":1,"nextWeek":"","blockers":""}}`)
	if rec.Code != 400 {
		t.Fatalf("unknown key %d", rec.Code)
	}
}

func TestWeeklyReportSuggestionsDoneInWeek(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	ws := now.AddDate(0, 0, -int(now.Weekday()))
	ws = time.Date(ws.Year(), ws.Month(), ws.Day(), 0, 0, 0, 0, time.UTC)
	doneAt := ws.Add(24 * time.Hour)
	updatedAt := doneAt
	uid := int64(1)
	repo.cards[1] = Item{
		ID: 1, Number: 7, Title: "weekly done", ColumnID: 3, ProjectID: 1,
		ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen,
		CreatedByUserID: &uid, Assignee: "cursor", UpdatedAt: updatedAt, DoneAt: &doneAt,
	}
	// An archived item still belongs to the week it was finished in; a trashed one does not.
	archivedItem := repo.cards[1]
	archivedItem.ID, archivedItem.Number, archivedItem.Title, archivedItem.ArchivedAt = 2, 6, "archived the same week", &now
	repo.cards[2] = archivedItem
	trashed := repo.cards[1]
	trashed.ID, trashed.Number, trashed.Title, trashed.DeletedAt = 3, 5, "trashed", &now
	repo.cards[3] = trashed
	h := NewHandler(repo)
	rec := request(h, "GET", "/api/weekly-reports/suggestions?weekStart="+ws.Format("2006-01-02"), "")
	if rec.Code != 200 {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Suggestions []WeeklyReportSuggestion `json:"suggestions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Suggestions) != 2 || body.Suggestions[0].Title != "weekly done" || body.Suggestions[1].Title != "archived the same week" {
		t.Fatalf("%+v", body.Suggestions)
	}
}