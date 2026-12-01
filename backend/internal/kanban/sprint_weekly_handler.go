package kanban

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func sprintWeeklyRulePathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || n <= 0 {
		invalid(w, "週次ルールIDが不正です。")
		return 0, false
	}
	return n, true
}

func (h handler) requireSprintWeeklyProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		fail(w, err)
		return 0, false
	}
	if !scoped {
		invalid(w, "projectId を指定してください。")
		return 0, false
	}
	projects, err := h.repo.ListProjects(r.Context())
	if err != nil {
		fail(w, err)
		return 0, false
	}
	if !projectIDExists(projects, pid) {
		fail(w, ErrProject)
		return 0, false
	}
	return pid, true
}

func (h handler) listSprintWeeklyRules(w http.ResponseWriter, r *http.Request) {
	projectID, ok := h.requireSprintWeeklyProjectID(w, r)
	if !ok {
		return
	}
	list, err := h.repo.ListSprintWeeklyRules(r.Context(), projectID)
	if err != nil {
		fail(w, err)
		return
	}
	if list == nil {
		list = []SprintWeeklyRule{}
	}
	reply(w, 200, map[string][]SprintWeeklyRule{"rules": list})
}

func (h handler) patchSprintWeeklyRule(w http.ResponseWriter, r *http.Request) {
	n, ok := sprintWeeklyRulePathID(w, r)
	if !ok {
		return
	}
	projectID, ok := h.requireSprintWeeklyProjectID(w, r)
	if !ok {
		return
	}
	var body struct {
		Enabled json.RawMessage `json:"enabled"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Enabled) == 0 {
		invalid(w, "enabled を指定してください。")
		return
	}
	if string(body.Enabled) == "null" {
		invalid(w, "enabled は true または false で指定してください。")
		return
	}
	var enabled bool
	if err := json.Unmarshal(body.Enabled, &enabled); err != nil {
		invalid(w, "enabled は true または false で指定してください。")
		return
	}
	if enabled {
		invalid(w, "enabled:false のみ指定できます。")
		return
	}
	updated, err := h.repo.DisableSprintWeeklyRule(r.Context(), projectID, n)
	if err != nil {
		failSprintWeekly(w, err)
		return
	}
	reply(w, 200, updated)
}

func (h handler) runWeeklySprints(w http.ResponseWriter, r *http.Request) {
	if !h.requireJobRunnerAuth(w, r) {
		return
	}
	created, err := h.repo.RunWeeklySprints(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]int{"created": created})
}

func failSprintWeekly(w http.ResponseWriter, err error) {
	if err == ErrNotFound {
		reply(w, 404, map[string]string{"message": "週次ルールが見つかりません。"})
		return
	}
	fail(w, err)
}