package kanban

import (
	"errors"
	"net/http"
	"strconv"
)

func failPerf(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		reply(w, 404, map[string]string{"message": "計測記録が見つかりません。"})
		return
	}
	fail(w, err)
}

func perfPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || n <= 0 {
		invalid(w, "計測記録IDが不正です。")
		return 0, false
	}
	return n, true
}

func (h handler) requirePerfProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return h.requireQueryProjectID(w, r)
}

func (h handler) listPerfRecords(w http.ResponseWriter, r *http.Request) {
	if _, ok := CurrentUser(r.Context()); !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	projectID, ok := h.requirePerfProjectID(w, r)
	if !ok {
		return
	}
	list, err := h.repo.ListPerfRecords(r.Context(), projectID)
	if err != nil {
		fail(w, err)
		return
	}
	if list == nil {
		list = []PerfRecord{}
	}
	for i := range list {
		if list[i].Samples == nil {
			list[i].Samples = []PerfSample{}
		}
	}
	reply(w, 200, map[string][]PerfRecord{"items": list})
}

func (h handler) getPerfRecord(w http.ResponseWriter, r *http.Request) {
	if _, ok := CurrentUser(r.Context()); !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	id, ok := perfPathID(w, r)
	if !ok {
		return
	}
	projectID, ok := h.requirePerfProjectID(w, r)
	if !ok {
		return
	}
	rec, err := h.repo.GetPerfRecord(r.Context(), projectID, id)
	if err != nil {
		failPerf(w, err)
		return
	}
	reply(w, 200, rec)
}

// Fits maxPerfSamples paths of maxPerfPath runes fully \u-escaped (~310KiB) plus other fields.
const perfCreateMaxBodyBytes = 1 << 20

func (h handler) createPerfRecord(w http.ResponseWriter, r *http.Request) {
	actor, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	projectID, ok := h.requirePerfProjectID(w, r)
	if !ok {
		return
	}
	var body PerfRecordInput
	if !decodeWithLimit(w, r, &body, perfCreateMaxBodyBytes) {
		return
	}
	prepared, problem := preparePerfRecordInput(body)
	if problem != "" {
		invalid(w, problem)
		return
	}
	created, err := h.repo.CreatePerfRecord(r.Context(), projectID, actor.ID, prepared)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, created)
}

func (h handler) deletePerfRecord(w http.ResponseWriter, r *http.Request) {
	_, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	id, ok := perfPathID(w, r)
	if !ok {
		return
	}
	projectID, ok := h.requirePerfProjectID(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeletePerfRecord(r.Context(), projectID, id); err != nil {
		failPerf(w, err)
		return
	}
	w.WriteHeader(204)
}

// registerPerfRoutes registers the performance record routes.
func registerPerfRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/perf-records", h.listPerfRecords)
	mux.HandleFunc("POST /api/perf-records", h.createPerfRecord)
	mux.HandleFunc("GET /api/perf-records/{id}", h.getPerfRecord)
	mux.HandleFunc("DELETE /api/perf-records/{id}", h.deletePerfRecord)
}
