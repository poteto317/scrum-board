package kanban

import (
	"errors"
	"net/http"
	"strconv"
)

func failCoverage(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		reply(w, 404, map[string]string{"message": "カバレッジ記録が見つかりません。"})
		return
	}
	fail(w, err)
}

func coveragePathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || n <= 0 {
		invalid(w, "カバレッジ記録IDが不正です。")
		return 0, false
	}
	return n, true
}

// coverageHandler serves the coverage records. The project check is shared with other features,
// so it is passed in.
type coverageHandler struct {
	repo             CoverageRepository
	requireProjectID func(http.ResponseWriter, *http.Request) (int64, bool)
}

func (h coverageHandler) listCoverageRecords(w http.ResponseWriter, r *http.Request) {
	if _, ok := CurrentUser(r.Context()); !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	projectID, ok := h.requireProjectID(w, r)
	if !ok {
		return
	}
	list, err := h.repo.ListCoverageRecords(r.Context(), projectID)
	if err != nil {
		fail(w, err)
		return
	}
	if list == nil {
		list = []CoverageRecord{}
	}
	for i := range list {
		if list[i].Packages == nil {
			list[i].Packages = []CoveragePackage{}
		}
	}
	reply(w, 200, map[string][]CoverageRecord{"items": list})
}

func (h coverageHandler) getCoverageRecord(w http.ResponseWriter, r *http.Request) {
	if _, ok := CurrentUser(r.Context()); !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	id, ok := coveragePathID(w, r)
	if !ok {
		return
	}
	projectID, ok := h.requireProjectID(w, r)
	if !ok {
		return
	}
	rec, err := h.repo.GetCoverageRecord(r.Context(), projectID, id)
	if err != nil {
		failCoverage(w, err)
		return
	}
	if rec.Packages == nil {
		rec.Packages = []CoveragePackage{}
	}
	reply(w, 200, rec)
}

// coverageCreateMaxBodyBytes fits the largest valid create body: maxCoveragePackageCount lines whose
// maxCoveragePackageName-rune names are fully \u-escaped surrogate pairs (12 bytes a rune, about 1.2 MB)
// plus the other fields. Revisit it when either limit changes. The proxies allow 6 MB
// (frontend/nginx.conf, deploy/nginx.conf).
const coverageCreateMaxBodyBytes = 2 << 20

func (h coverageHandler) createCoverageRecord(w http.ResponseWriter, r *http.Request) {
	actor, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	projectID, ok := h.requireProjectID(w, r)
	if !ok {
		return
	}
	var body CoverageRecordInput
	if !decodeWithLimit(w, r, &body, coverageCreateMaxBodyBytes) {
		return
	}
	prepared, problem := prepareCoverageRecordInput(body)
	if problem != "" {
		invalid(w, problem)
		return
	}
	created, err := h.repo.CreateCoverageRecord(r.Context(), projectID, actor.ID, prepared)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, created)
}

func (h coverageHandler) deleteCoverageRecord(w http.ResponseWriter, r *http.Request) {
	_, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	id, ok := coveragePathID(w, r)
	if !ok {
		return
	}
	projectID, ok := h.requireProjectID(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteCoverageRecord(r.Context(), projectID, id); err != nil {
		failCoverage(w, err)
		return
	}
	w.WriteHeader(204)
}

// registerCoverageRoutes registers the coverage record routes.
func registerCoverageRoutes(mux routeRegistrar, h handler) {
	coverage := coverageHandler{repo: h.repo, requireProjectID: h.requireQueryProjectID}
	mux.HandleFunc("GET /api/coverage-records", coverage.listCoverageRecords)
	mux.HandleFunc("POST /api/coverage-records", coverage.createCoverageRecord)
	mux.HandleFunc("GET /api/coverage-records/{id}", coverage.getCoverageRecord)
	mux.HandleFunc("DELETE /api/coverage-records/{id}", coverage.deleteCoverageRecord)
}
