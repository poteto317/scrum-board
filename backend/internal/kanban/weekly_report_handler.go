package kanban

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func (h handler) getWeeklyReport(w http.ResponseWriter, r *http.Request) {
	actor, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	weekStart, ok := weeklyReportWeekStartFromQuery(w, r)
	if !ok {
		return
	}
	out, err := h.repo.GetWeeklyReport(r.Context(), actor.ID, weekStart)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, out)
}

func (h handler) putWeeklyReport(w http.ResponseWriter, r *http.Request) {
	actor, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	weekStart, ok := weeklyReportWeekStartFromQuery(w, r)
	if !ok {
		return
	}
	var body struct {
		Fields json.RawMessage `json:"fields"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Fields) == 0 {
		invalid(w, "fields を指定してください。")
		return
	}
	if string(body.Fields) == "null" {
		invalid(w, "fields はオブジェクトで指定してください。")
		return
	}
	var fields WeeklyReportFields
	dec := json.NewDecoder(strings.NewReader(string(body.Fields)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fields); err != nil {
		invalid(w, "fields の形式が不正です。")
		return
	}
	normalized, ok := normalizeWeeklyReportFields(fields)
	if !ok {
		invalid(w, "各欄は10000文字以内で指定してください。")
		return
	}
	out, err := h.repo.PutWeeklyReport(r.Context(), actor.ID, weekStart, normalized)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, out)
}

func (h handler) listWeeklyReportSuggestions(w http.ResponseWriter, r *http.Request) {
	actor, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	weekStart, ok := weeklyReportWeekStartFromQuery(w, r)
	if !ok {
		return
	}
	items, err := h.repo.ListWeeklyReportSuggestions(r.Context(), actor, weekStart)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]any{"suggestions": items})
}

func weeklyReportWeekStartFromQuery(w http.ResponseWriter, r *http.Request) (weekStart time.Time, ok bool) {
	values, exists := r.URL.Query()["weekStart"]
	if !exists || len(values) != 1 {
		invalid(w, "weekStart を指定してください。")
		return time.Time{}, false
	}
	parsed, valid := parseWeeklyReportWeekStart(values[0])
	if !valid {
		invalid(w, "weekStart が不正です。")
		return time.Time{}, false
	}
	return parsed, true
}

// registerWeeklyReportRoutes registers the weekly report routes.
func registerWeeklyReportRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/weekly-reports/suggestions", h.listWeeklyReportSuggestions)
	mux.HandleFunc("GET /api/weekly-reports", h.getWeeklyReport)
	mux.HandleFunc("PUT /api/weekly-reports", h.putWeeklyReport)
}
